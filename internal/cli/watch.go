package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/record"
	"github.com/Tefouet/hugin-ci/internal/watch"
)

const watchRefresh = 500 * time.Millisecond

type watchOptions struct {
	project, prefix string
	once, log       bool
}

func newWatchCmd() *cobra.Command {
	var opts watchOptions
	c := &cobra.Command{
		Use:   "watch [--project <text>] [--once] [--log [<id>]]",
		Short: i18n.T("watch.short"),
		RunE: func(cmd *cobra.Command, args []string) error {
			opts.log = cmd.Flags().Changed("log")
			if opts.log && opts.once {
				return errors.New(i18n.T("watch.err.logonce"))
			}
			opts.prefix = strings.TrimSpace(opts.prefix)
			if len(args) > 0 {
				if !opts.log || len(args) != 1 || opts.prefix != "" {
					return errors.New(i18n.T("watch.err.args"))
				}
				opts.prefix = strings.TrimSpace(args[0])
			}
			dir, err := DataDir()
			if err != nil {
				return err
			}
			ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			return runWatch(ctx, cmd.OutOrStdout(), dir, opts)
		},
	}
	c.Flags().StringVar(&opts.project, "project", "", i18n.T("watch.flag.project"))
	c.Flags().BoolVar(&opts.once, "once", false, i18n.T("watch.flag.once"))
	c.Flags().StringVar(&opts.prefix, "log", "", i18n.T("watch.flag.log"))
	c.Flags().Lookup("log").NoOptDefVal = " "
	return c
}

type watchView struct {
	watchOptions
	out        io.Writer
	file       *os.File
	tty        bool
	lines      *watch.Lines
	start      time.Time
	waitSince  time.Time
	cursor     int64
	lastNotice string
}

func runWatch(ctx context.Context, out io.Writer, dir string, opts watchOptions) error {
	v := watchView{watchOptions: opts, out: out, start: time.Now(), cursor: -1}
	if !opts.log {
		v.file, _ = out.(*os.File)
		if v.file != nil {
			restore := saveTermMode(v.file)
			defer restore()
			v.tty, _ = termInfo(v.file)
		}
		if !opts.once {
			if v.tty {
				fmt.Fprint(out, "\x1b[?25l")
				defer fmt.Fprint(out, "\x1b[?25h")
			} else {
				v.lines = watch.NewLines(out, v.start)
			}
		}
	}

	var s *record.Store
	defer func() {
		if s != nil {
			s.Close()
		}
	}()
	ticker := time.NewTicker(watchRefresh)
	defer ticker.Stop()
	for ctx.Err() == nil {
		var err error
		if s == nil {
			s, err = record.OpenReadOnly(dir)
		}
		switch {
		case errors.Is(err, record.ErrNoHistory):
			if opts.log && opts.prefix != "" {
				return errors.New(i18n.T("logs.err.unknown", opts.prefix))
			}
			if opts.log && v.waitSince.IsZero() {
				v.waitSince = v.start
			}
			v.notice(i18n.T("watch.nohistory"))
		case err == nil:
			var done bool
			done, err = v.refresh(ctx, s)
			if done {
				return err
			}
		}
		if err != nil && !errors.Is(err, record.ErrNoHistory) {
			v.notice(i18n.T("watch.err.query", err))
		}
		if opts.once {
			return nil
		}
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
	return nil
}

// A pipe receives a notice once per change. A terminal replaces its last frame.
func (v *watchView) notice(message string) {
	if message == v.lastNotice {
		return
	}
	if v.tty && !v.once {
		fmt.Fprint(v.out, "\x1b[H\x1b[2J")
	}
	fmt.Fprintln(v.out, message)
	v.lastNotice = message
}

// refresh returns done for a final result. Other errors are retried next poll.
func (v *watchView) refresh(ctx context.Context, s *record.Store) (done bool, err error) {
	now := time.Now()
	finished := watch.FinishedQuery
	if v.lines != nil || v.log {
		finished = -1 // line output and ID-prefix lookup need all matching runs
	}
	if v.lines != nil && v.cursor < 0 {
		seq, err := s.LastEventSeqBefore(v.start)
		if err != nil {
			return false, err
		}
		v.cursor = seq
	}
	runs, err := s.Active(v.project, finished, now)
	if err != nil {
		return false, err
	}
	if v.log {
		id, wait, err := watch.PickRun(runs, v.prefix, v.waitSince, record.PIDAlive)
		if err != nil {
			return true, err
		}
		if wait {
			if v.waitSince.IsZero() {
				v.waitSince = now
			}
			v.notice(i18n.T("watch.log.waiting"))
			return false, nil
		}
		return true, codeErr(watch.Follow(ctx, s, id, v.out, 250*time.Millisecond, record.PIDAlive))
	}
	if v.lines != nil {
		events, err := s.EventsAfter(v.cursor, v.project)
		if err != nil {
			return false, err
		}
		v.cursor = max(v.cursor, v.lines.Update(runs, events, record.PIDAlive, now))
	} else {
		ids := make([]string, 0, len(runs))
		for _, r := range runs {
			ids = append(ids, r.ID)
		}
		events, err := s.Events(ids)
		if err != nil {
			return false, err
		}
		width := 80
		if v.tty {
			_, width = termInfo(v.file)
			if !v.once {
				fmt.Fprint(v.out, "\x1b[H\x1b[2J")
			}
		}
		_, noColor := os.LookupEnv("NO_COLOR")
		watch.RenderScreen(v.out, watch.Build(runs, events, now, record.PIDAlive), width, v.tty && !noColor)
	}
	v.lastNotice = ""
	return v.once, nil
}
