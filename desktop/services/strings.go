package services

import "github.com/Tefouet/hugin-ci/internal/i18n"

func Strings() map[string]string {
	return i18n.Messages("app.")
}
