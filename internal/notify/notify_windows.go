package notify

type windowsNotifier struct{}

func systemNotifier() Notifier { return windowsNotifier{} }

func (windowsNotifier) Notify(title, body string) error {
	return run(toastEnv(title, body), "powershell", "-NoProfile", "-WindowStyle", "Hidden", "-Command", toastScript)
}
