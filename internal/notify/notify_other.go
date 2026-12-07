//go:build !darwin && !linux && !windows

package notify

type noopNotifier struct{}

func systemNotifier() Notifier { return noopNotifier{} }

func (noopNotifier) Notify(string, string) error { return nil }
