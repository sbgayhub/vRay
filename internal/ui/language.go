package ui

import (
	"github.com/Cyenoch/mygoicons/lucide"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/sbgayhub/vray/internal/app"
	"github.com/sbgayhub/vray/locales"
)

func setUILanguage(c *ui.Context, language string) {
	if language == "" {
		language = "zh-Hans"
	}
	*ui.Local(c.Root(), "vray.language", func() string { return "zh-Hans" }) = language
}

func tr(c *ui.Context, source string) string {
	language := *ui.Local(c.Root(), "vray.language", func() string { return "zh-Hans" })
	return locales.Translate(language, source)
}

func (r *Root) languageButton(c *ui.Context) {
	t := c.Theme()
	r.languageAnchor = ui.ButtonBase(c).Label("切换语言").Tooltip(tr(c, "切换语言")).
		Size(40, captionHeight).Background(ui.Transparent).Center().Children(func() {
		ui.Icon(c, lucide.Languages()).Size(17, 17).TextColor(t.TextMuted)
	})
	if r.languageAnchor.Hovered() {
		r.languageAnchor.Background(t.SurfaceHover)
	}
	if r.languageAnchor.Clicked() {
		if r.togglePopup("语言设置", &r.languageOpen) {
			r.lookOpen = false
			r.quickSwitchOpen = false
		}
	}
}

func (r *Root) activeLanguage(snap app.Snapshot) string {
	if r.pendingLanguage != "" {
		return r.pendingLanguage
	}
	if snap.Settings.Language != "" {
		return snap.Settings.Language
	}
	return "zh-Hans"
}

func (r *Root) languagePopover(c *ui.Context, snap app.Snapshot) {
	if !r.languageOpen {
		return
	}
	t := c.Theme()
	current := r.activeLanguage(snap)
	r.popover(c, r.languageAnchor, &r.languageOpen, func() {
		ui.Column(c).FillWidth().Gap(4).Label("语言菜单列表").Children(func() {
			ui.Row(c).FillWidth().Padding(2, 6, 4, 6).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, lucide.Languages()).Size(13.5, 13.5).TextColor(t.TextMuted)
				ui.Text(c, tr(c, "界面语言")).Bold().FontSize(11.5).TextColor(t.TextMuted)
			})
			for _, language := range []struct{ code, flag, name string }{
				{code: "zh-Hans", flag: "cn", name: "简体中文"},
				{code: "zh-Hant", flag: "hk", name: "繁體中文"},
				{code: "en", flag: "us", name: "English"},
			} {
				active := current == language.code
				item := ui.ButtonBase(c).Label(language.name).FillWidth().Height(34).
					Padding(0, 10).Radius(8)
				bg := ui.Transparent
				if active {
					bg = t.Accent.Alpha(0.14)
				} else if item.Pressed() {
					bg = t.SurfacePressed
				} else if item.Hovered() {
					bg = t.SurfaceHover
				}
				item.Background(bg)
				if active {
					item.Border(1, t.Accent.Alpha(0.38))
				}
				item.Children(func() {
					ui.Row(c).FillWidth().Gap(9).AlignItems(ui.Center).Children(func() {
						countryFlag(c, language.flag, 18, 13)
						// 语言选项始终展示各语种原生自称（Autonym），不随当前界面语言二次翻译。
						txt := ui.Text(c, language.name).FontSize(13).SingleLine().Grow(1).Basis(0)
						if active {
							txt.Bold().TextColor(accentForeground(t))
							ui.Icon(c, lucide.Check()).Size(14, 14).TextColor(accentForeground(t)).Shrink(0)
						}
					})
				})
				if item.Clicked() {
					r.pendingLanguage = language.code
					setUILanguage(c, language.code)
					r.languageSaving = r.svc.SaveLanguage(language.code)
					r.languageOpen = false
					if r.win != nil {
						r.win.Invalidate()
					}
				}
			}
		})
	})
}

func (r *Root) applyLanguage(c *ui.Context, snap app.Snapshot) {
	if r.languageSaving != nil {
		select {
		case <-r.languageSaving:
			r.languageSaving = nil
			latest := r.svc.State().Snapshot().Settings.Language
			if latest == r.pendingLanguage || latest != "" {
				snap.Settings.Language = latest
				r.pendingLanguage = ""
			}
		default:
			c.Invalidate()
		}
	} else if r.pendingLanguage != "" && snap.Settings.Language == r.pendingLanguage {
		r.pendingLanguage = ""
	}
	language := r.activeLanguage(snap)
	setUILanguage(c, language)
	if r.win != nil && r.appliedLanguage != language {
		r.appliedLanguage = language
		mygo.App.SetLocale(language)
	}
}
