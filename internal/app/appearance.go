package app

import (
	"fmt"
	"regexp"

	"github.com/sbgayhub/vray/internal/store"
)

var accentPattern = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// SaveAppearance 只修改外观字段，保留设置草稿以及同时发生的连接或订阅变更。
func (s *Service) SaveAppearance(theme, material, accent string) <-chan struct{} {
	return s.SaveAppearanceWithOpacity(theme, material, accent, 0)
}

// SaveAppearanceWithOpacity 修改主题、窗口材质、控件通透度（传 0 时保留当前值）与强调色。
func (s *Service) SaveAppearanceWithOpacity(theme, material, accent string, opacity int) <-chan struct{} {
	return s.runAsync(func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		validTheme := theme == "system" || theme == "light" || theme == "dark"
		validMaterial := material == "none" || material == "mica" || material == "micaAlt" ||
			material == "acrylic" || material == "liquidGlass"
		validAccent := accent == "system" || accentPattern.MatchString(accent)
		validOpacity := opacity == 0 || (opacity >= store.MinMaterialOpacity && opacity <= store.MaxMaterialOpacity)
		if !validTheme || !validMaterial || !validAccent || !validOpacity {
			s.setProblem("APPEARANCE_INVALID", "外观设置无效", nil)
			return
		}
		d, err := s.store.Load()
		savedOpacity := opacity
		if err == nil {
			d.Settings.Theme, d.Settings.Material, d.Settings.Accent = theme, material, accent
			if opacity > 0 {
				d.Settings.MaterialOpacity = opacity
			} else if d.Settings.MaterialOpacity <= 0 {
				d.Settings.MaterialOpacity = store.DefaultMaterialOpacity
			}
			savedOpacity = d.Settings.MaterialOpacity
			err = s.store.SetSettings(d.Settings)
		}
		if err != nil {
			s.setProblem("STORE_ERROR", "无法保存外观", fmt.Errorf("保存外观：%w", err))
			return
		}
		s.state.Update(func(sn *Snapshot) {
			sn.Settings.Theme, sn.Settings.Material, sn.Settings.Accent = theme, material, accent
			sn.Settings.MaterialOpacity = savedOpacity
		})
	})
}
