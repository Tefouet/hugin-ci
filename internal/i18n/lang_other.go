//go:build !darwin && !windows

package i18n

// osLanguage has no OS-level source on this platform.
func osLanguage() string { return "" }
