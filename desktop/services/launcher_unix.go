//go:build !windows

package services

import (
	"errors"
	"os"
	"time"

	"github.com/Tefouet/hugin-ci/internal/i18n"
)

// The timer captures this child's handle. A later run for the same project
// can never receive the escalation.
func stopLaunch(r *launch, _ bool) error {
	if r == nil || !r.state.Active {
		return errors.New(i18n.T("app.err.inactive"))
	}
	if r.state.Stopping {
		return nil
	}
	p := r.process
	if err := p.Signal(os.Interrupt); err != nil && !errors.Is(err, os.ErrProcessDone) {
		return errors.New(i18n.T("app.err.stop", err))
	}
	r.state.Stopping = true
	r.killTimer = time.AfterFunc(5*time.Second, func() { _ = p.Kill() })
	return nil
}
