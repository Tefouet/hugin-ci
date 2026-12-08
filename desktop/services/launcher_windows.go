package services

import (
	"errors"
	"os"

	"github.com/Tefouet/hugin-ci/internal/i18n"
)

func stopLaunch(r *launch, quitting bool) error {
	if !quitting {
		return errors.New(i18n.T("app.err.stopunsupported"))
	}
	if err := r.process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
		return errors.New(i18n.T("app.err.stop", err))
	}
	r.state.Stopping = true
	return nil
}
