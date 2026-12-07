// Package notify sends desktop notifications. Errors are never fatal for a
// hook: callers ignore them.
package notify

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// Notifier shows a desktop notification.
type Notifier interface {
	Notify(title, body string) error
}

// System returns the notifier of the current platform.
func System() Notifier { return systemNotifier() }

// Recorder is a Notifier fake for tests. It is safe for concurrent use.
type Recorder struct {
	mu    sync.Mutex
	Calls [][2]string // {title, body}
}

// Notify records the call.
func (r *Recorder) Notify(title, body string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.Calls = append(r.Calls, [2]string{title, body})
	return nil
}

// commandTimeout bounds a notifier command so it cannot stall a hook.
const commandTimeout = 5 * time.Second

// run executes name with args (and extra env entries) under commandTimeout.
func run(env []string, name string, args ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), commandTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = append(os.Environ(), env...)
	return cmd.Run()
}

// escapeAppleScript returns s as a double-quoted AppleScript string literal.
// Line breaks become spaces so the text cannot break out of the script.
func escapeAppleScript(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	s = strings.NewReplacer("\r", " ", "\n", " ").Replace(s)
	return `"` + s + `"`
}

// appleScriptArgs builds the osascript arguments for a notification.
func appleScriptArgs(title, body string) []string {
	return []string{"-e", "display notification " + escapeAppleScript(body) + " with title " + escapeAppleScript(title)}
}

// toastScript shows a ToastText02 toast. Title and body come from the
// environment, never from the script text. The AppId is PowerShell's own so
// the toast displays without a registered application.
const toastScript = `$ErrorActionPreference = 'Stop'
[Windows.UI.Notifications.ToastNotificationManager, Windows.UI.Notifications, ContentType = WindowsRuntime] | Out-Null
$xml = [Windows.UI.Notifications.ToastNotificationManager]::GetTemplateContent([Windows.UI.Notifications.ToastTemplateType]::ToastText02)
$text = $xml.GetElementsByTagName('text')
$text.Item(0).AppendChild($xml.CreateTextNode($env:HUGIN_CI_TITLE)) | Out-Null
$text.Item(1).AppendChild($xml.CreateTextNode($env:HUGIN_CI_BODY)) | Out-Null
$toast = [Windows.UI.Notifications.ToastNotification]::new($xml)
$appId = '{1AC14E77-02E7-4E5D-B744-2EB1AE5198B7}\WindowsPowerShell\v1.0\powershell.exe'
[Windows.UI.Notifications.ToastNotificationManager]::CreateToastNotifier($appId).Show($toast)`

// toastEnv returns the environment entries read by toastScript.
func toastEnv(title, body string) []string {
	return []string{"HUGIN_CI_TITLE=" + title, "HUGIN_CI_BODY=" + body}
}
