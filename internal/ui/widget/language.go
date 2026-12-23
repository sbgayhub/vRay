package widget

import (
	"github.com/egoist/mygo/ui"

	"github.com/sbgayhub/vray/locales"
)

func SetLanguage(c *ui.Context, language string) {
	if language == "" {
		language = "zh-Hans"
	}
	*ui.Local(c.Root(), "vray.language", func() string { return "zh-Hans" }) = language
}

func Tr(c *ui.Context, source string) string {
	language := *ui.Local(c.Root(), "vray.language", func() string { return "zh-Hans" })
	return locales.Translate(language, source)
}
