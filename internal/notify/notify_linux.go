package notify

import "os/exec"

type linuxNotifier struct{}

func systemNotifier() Notifier { return linuxNotifier{} }

func (linuxNotifier) Notify(title, body string) error {
	if _, err := exec.LookPath("notify-send"); err != nil {
		return nil // no notification daemon tooling: stay silent
	}
	return run(nil, "notify-send", title, body)
}
