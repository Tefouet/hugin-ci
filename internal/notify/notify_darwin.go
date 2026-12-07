package notify

type darwinNotifier struct{}

func systemNotifier() Notifier { return darwinNotifier{} }

func (darwinNotifier) Notify(title, body string) error {
	return run(nil, "osascript", appleScriptArgs(title, body)...)
}
