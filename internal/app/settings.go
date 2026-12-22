package app

import (
	"fmt"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/sbgayhub/vray/internal/app/prefs"
	"github.com/sbgayhub/vray/internal/app/probe"
	"github.com/sbgayhub/vray/internal/devnet"
	"github.com/sbgayhub/vray/internal/store"
)

const lanAuthPassSecretKey = "lan-auth-pass"

// SaveSettings 写入可编辑设置并重新加载。
//
// 越界端口会以字段错误拒绝，而不是截断：悄悄改掉用户输入，正是代理
// 在意外位置监听的原因。
func (s *Service) SaveSettings(v prefs.View) <-chan struct{} {
	done := make(chan struct{})
	s.state.Update(func(sn *Snapshot) {
		sn.SettingsSaving = true
		sn.SettingsError = ""
	})
	go func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		defer func() {
			s.state.Update(func(sn *Snapshot) { sn.SettingsSaving = false })
			close(done)
		}()
		fail := func(code, message string, cause error) {
			s.setProblem(code, message, cause)
			s.state.Update(func(sn *Snapshot) { sn.SettingsError = message })
		}

		d, err := s.store.Load()
		if err != nil {
			fail("STORE_ERROR", "读取配置失败", err)
			return
		}
		if v.MixedPort <= 0 || v.MixedPort > 65535 {
			fail("SETTINGS_INVALID", "本地端口需在 1–65535 之间", nil)
			return
		}
		switch v.Mode {
		case "system-proxy", "local-proxy", "tun":
		default:
			fail("SETTINGS_INVALID", fmt.Sprintf("不支持的模式 %q", v.Mode), nil)
			return
		}
		switch v.LogLevel {
		case "debug", "info", "warning", "error", "none":
		default:
			fail("SETTINGS_INVALID", fmt.Sprintf("不支持的日志级别 %q", v.LogLevel), nil)
			return
		}
		if v.ProbeURL != "" && !prefs.IsHTTPURL(v.ProbeURL) {
			fail("SETTINGS_INVALID", "探测地址必须是 http(s) 链接", nil)
			return
		}
		if v.LatencyConcurrency < probe.ConcurrencyMin || v.LatencyConcurrency > probe.ConcurrencyMax {
			fail("SETTINGS_INVALID", "并行数量需在 1–64 之间", nil)
			return
		}
		if v.LatencyTimeoutMS < probe.TimeoutMSMin || v.LatencyTimeoutMS > probe.TimeoutMSMax {
			fail("SETTINGS_INVALID", "单节点超时需在 1–60000 毫秒之间", nil)
			return
		}
		if v.LatencyIntervalMinutes == 0 {
			v.LatencyIntervalMinutes = d.Settings.LatencyIntervalMinutes
			if v.LatencyIntervalMinutes <= 0 {
				v.LatencyIntervalMinutes = store.DefaultLatencyIntervalMinutes
			}
		} else if v.LatencyIntervalMinutes < probe.IntervalMinutesMin || v.LatencyIntervalMinutes > probe.IntervalMinutesMax {
			fail("SETTINGS_INVALID", "自动测速间隔需在 1–1440 分钟之间", nil)
			return
		}
		if v.Theme == "" {
			v.Theme = d.Settings.Theme
			if v.Theme == "" {
				v.Theme = "system"
			}
		}
		if v.Material == "" {
			v.Material = d.Settings.Material
			if v.Material == "" {
				v.Material = "none"
			}
		}
		if v.Accent == "" {
			v.Accent = d.Settings.Accent
		}
		if v.MaterialOpacity == 0 {
			v.MaterialOpacity = d.Settings.MaterialOpacity
			if v.MaterialOpacity <= 0 {
				v.MaterialOpacity = store.DefaultMaterialOpacity
			}
		} else if v.MaterialOpacity < store.MinMaterialOpacity || v.MaterialOpacity > store.MaxMaterialOpacity {
			fail("SETTINGS_INVALID", "材质通透度需在 15–88% 之间", nil)
			return
		}
		switch v.Theme {
		case "system", "light", "dark":
		default:
			fail("SETTINGS_INVALID", "不支持的主题", nil)
			return
		}
		switch v.Material {
		case "none", "mica", "micaAlt", "acrylic", "liquidGlass":
		default:
			fail("SETTINGS_INVALID", "不支持的窗口材质", nil)
			return
		}
		if msg := prefs.ValidateExtended(v.Tun, v.Stealth, v.DNS); msg != "" {
			fail("SETTINGS_INVALID", msg, nil)
			return
		}

		next := d.Settings
		next.Accent = v.Accent
		next.Theme = v.Theme
		next.Material = v.Material
		next.MaterialOpacity = v.MaterialOpacity
		next.Mode = v.Mode
		next.MixedPort = v.MixedPort
		next.AllowLAN = v.AllowLAN
		next.LANAuth = v.LANAuth
		next.LANUser = strings.TrimSpace(v.LANUser)
		next.LogLevel = v.LogLevel
		next.ProbeURL = v.ProbeURL
		next.AutoLatencyOff = !v.AutoLatencyTest
		next.LatencyIntervalMinutes = v.LatencyIntervalMinutes
		next.LatencyConcurrency = v.LatencyConcurrency
		next.LatencyTimeoutMS = v.LatencyTimeoutMS
		next.CloseToTray = v.CloseToTray
		next.OpenAtLogin = v.OpenAtLogin
		next.AutoReconnect = v.AutoReconnect
		next.AutoUpdateChecks = v.AutoUpdateChecks
		next.TrackProcesses = v.TrackProcesses
		hasDevNetFields := v.DevNet.Enabled || v.DevNet.Loopback || v.DevNet.LAN || v.DevNet.DevTLD ||
			v.DevNet.Containers || v.DevNet.Mesh || v.DevNet.EasyTier || v.DevNet.ZeroTier ||
			v.DevNet.VPN || len(v.DevNet.Extras) > 0
		if hasDevNetFields || d.Settings.DevNet != nil {
			dn := v.DevNet
			dn.Rebind = dn.Loopback
			dn.Extras = append([]string(nil), v.DevNet.Extras...)
			next.DevNet = &dn
		}
		if !prefs.IsZeroTun(v.Tun) {
			tun := v.Tun
			if tun.MTU == 0 {
				if d.Settings.Tun != nil && d.Settings.Tun.MTU > 0 {
					tun.MTU = d.Settings.Tun.MTU
				} else {
					tun.MTU = store.DefaultTunSettings().MTU
				}
			}
			if d.Settings.Tun != nil || tun != store.DefaultTunSettings() {
				next.Tun = &tun
			}
		}
		if !prefs.IsZeroStealth(v.Stealth) {
			st := prefs.CloneStealth(v.Stealth)
			if d.Settings.Stealth != nil || !prefs.StealthEqual(st, store.DefaultStealthConfig()) {
				next.Stealth = &st
			}
		}
		if !prefs.IsZeroDNS(v.DNS) {
			dnsCfg := prefs.CloneDNS(v.DNS)
			if d.Settings.DNS != nil || !prefs.DNSEqual(dnsCfg, store.DefaultDNSKernelConfig()) {
				next.DNS = &dnsCfg
			}
		}
		changedLogin := next.OpenAtLogin != d.Settings.OpenAtLogin && s.loginSetter != nil
		if changedLogin {
			if err := s.loginSetter(next.OpenAtLogin); err != nil {
				fail("SETTINGS_ERROR", "无法更改开机启动设置", err)
				return
			}
		}

		if err := s.store.SetSettings(next); err != nil {
			if changedLogin {
				if restoreErr := s.loginSetter(d.Settings.OpenAtLogin); restoreErr != nil {
					fail("SETTINGS_ERROR", "保存失败，开机启动设置还原失败", restoreErr)
					return
				}
			}
			fail("STORE_ERROR", "保存设置失败", err)
			return
		}
		wasConnected := s.state.Snapshot().Phase == PhaseConnected
		active := s.state.Snapshot().Active
		if err := s.Load(); err != nil {
			fail("STORE_ERROR", "读取配置失败", err)
			return
		}
		if wasConnected && prefs.CoreChanged(d.Settings, next) {
			if err := s.disconnectLocked(); err != nil {
				fail("CORE_STOP_FAILED", "重启内核失败", err)
				return
			}
			s.state.SetPhase(PhaseConnecting, nil)
			if err := s.connectLocked(active); err != nil {
				s.state.Update(func(sn *Snapshot) { sn.SettingsError = "设置已保存，但内核重连失败" })
			}
		}
	}()
	return done
}

// SaveLANPassword 将局域网代理认证密码写入凭据保管器，并仅在存储设置中记录引用键名；
// 明文密码绝不写入 db.json 或 Snapshot。传入空字符串时删除已保存的密码。
func (s *Service) SaveLANPassword(pass string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if pass == "" {
		if err := s.secrets.Delete(lanAuthPassSecretKey); err != nil {
			return fmt.Errorf("清除局域网认证密码失败：%w", err)
		}
	} else {
		if err := s.secrets.Set(lanAuthPassSecretKey, []byte(pass)); err != nil {
			return fmt.Errorf("保存局域网认证密码失败：%w", err)
		}
	}

	d, err := s.store.Load()
	if err != nil {
		return fmt.Errorf("读取配置失败：%w", err)
	}
	if pass == "" {
		d.Settings.LANPassRef = ""
	} else {
		d.Settings.LANPassRef = lanAuthPassSecretKey
	}
	if err := s.store.SetSettings(d.Settings); err != nil {
		return fmt.Errorf("保存局域网认证设置失败：%w", err)
	}
	s.state.Update(func(sn *Snapshot) {
		sn.Settings.LANPassConfigured = d.Settings.LANPassRef != ""
	})
	if snap := s.state.Snapshot(); snap.Phase == PhaseConnected && d.Settings.AllowLAN && d.Settings.LANAuth {
		if err := s.reconnectLocked(); err != nil {
			return fmt.Errorf("局域网认证密码已保存，但重启内核失败：%w", err)
		}
	}
	return nil
}

// SelfCheck 检查应用当前所处的环境。
//
// 每一行都说明检查对象以及是否正常。只检查真正影响行为的事项：
// geo 数据缺失会让 geo 规则不可用，端口被占用会导致连接失败，
// 平台不支持会改变可用模式。
func (s *Service) SelfCheck() []prefs.Check {
	var out []prefs.Check

	out = append(out, prefs.Check{
		Name:  "运行平台",
		State: prefs.CheckOK,
		Detail: fmt.Sprintf("%s/%s · Go %s",
			runtime.GOOS, runtime.GOARCH, runtime.Version()),
	})

	// geo 数据：缺失时规则回退为字面范围。
	if s.paths.HasGeoData() {
		out = append(out, prefs.Check{
			Name: "规则数据（geoip/geosite）", State: prefs.CheckOK,
			Detail: "已就绪，可使用 geoip:/geosite: 规则",
		})
	} else {
		out = append(out, prefs.Check{
			Name:   "规则数据（geoip/geosite）",
			State:  prefs.CheckWarn,
			Detail: "未下载：geoip:/geosite: 规则暂不可用，私网仍按内置网段直连",
		})
	}

	// 混合入站需要的端口。
	set, err := s.store.Load()
	if err != nil {
		out = append(out, prefs.Check{Name: "配置文件", State: prefs.CheckFail, Detail: err.Error()})
	} else {
		out = append(out, prefs.Check{Name: "配置文件", State: prefs.CheckOK, Detail: "可读写"})
		port := set.Settings.MixedPort
		snap := s.state.Snapshot()
		ownListening := snap.Phase == PhaseConnected && snap.Mode != "tun" && snap.Settings.MixedPort == port
		if ownListening {
			out = append(out, prefs.Check{
				Name:   fmt.Sprintf("本地端口 %d", port),
				State:  prefs.CheckOK,
				Detail: "正在由 vRay 监听",
			})
		} else if prefs.PortInUse(port) {
			out = append(out, prefs.Check{
				Name:   fmt.Sprintf("本地端口 %d", port),
				State:  prefs.CheckWarn,
				Detail: "已被占用：连接时可能失败，可在上面换一个",
			})
		} else {
			out = append(out, prefs.Check{
				Name:   fmt.Sprintf("本地端口 %d", port),
				State:  prefs.CheckOK,
				Detail: "空闲",
			})
		}
	}

	// TUN 需要普通用户没有的权限；在用户选择该模式前说明，
	// 好过连接时才失败。
	out = append(out, prefs.TUNCheck())

	if runtime.GOOS != "windows" {
		out = append(out, prefs.Check{
			Name: "系统代理", State: prefs.CheckWarn,
			Detail: "当前平台暂未自动写入系统代理，请手动指向本地端口",
		})
	} else {
		out = append(out, prefs.Check{Name: "系统代理", State: prefs.CheckOK, Detail: "可用"})
	}

	out = append(out, prefs.Check{Name: "数据目录", State: prefs.CheckOK, Detail: s.paths.Root})
	return out
}

// RunSelfCheck 把磁盘与套接字检查移出 UI 线程。
func (s *Service) RunSelfCheck() {
	s.state.Update(func(sn *Snapshot) { sn.Checking = true })
	go func() {
		checks := s.SelfCheck()
		s.state.Update(func(sn *Snapshot) {
			sn.Checks = checks
			sn.Checking = false
		})
	}()
}

// SetTrackProcesses 动态切换实时连接的应用/进程追踪开关并持久化保存，不重启当前隧道。
func (s *Service) SetTrackProcesses(enabled bool) <-chan struct{} {
	return s.runAsync(func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		d, err := s.store.Load()
		if err != nil {
			s.setProblem("STORE_ERROR", "读取配置失败", err)
			return
		}
		d.Settings.TrackProcesses = enabled
		if err := s.store.SetSettings(d.Settings); err != nil {
			s.setProblem("STORE_ERROR", "保存设置失败", err)
			return
		}
		s.configureProcessTracking(enabled)
		s.state.Update(func(sn *Snapshot) {
			sn.Settings.TrackProcesses = enabled
		})
	})
}

// ProbeDevNet 返回本机实时探测到的异地组网、容器网桥与企业 VPN 接口。
func (s *Service) ProbeDevNet() []devnet.DetectedNetwork {
	snap := s.state.Snapshot()
	customNICs := devnet.CustomInterfacesFromExtras(snap.Settings.DevNet.Extras)
	return devnet.ProbeLocal(customNICs...)
}

// DevNetEnvSnippet 生成包含当前混合端口与开发者放行 NO_PROXY 的终端环境变量命令。
func (s *Service) DevNetEnvSnippet(shell string) string {
	snap := s.state.Snapshot()
	customNICs := devnet.CustomInterfacesFromExtras(snap.Settings.DevNet.Extras)
	plan := devnet.Compile(snap.Settings.DevNet, devnet.ProbeLocal(customNICs...))
	port := snap.Settings.MixedPort
	if port <= 0 {
		port = 2080
	}
	return devnet.EnvSnippet(shell, "127.0.0.1", port, plan)
}

func (s *Service) SaveLanguage(language string) <-chan struct{} {
	return s.runAsync(func() {
		if language != "zh-Hans" && language != "zh-Hant" && language != "en" {
			s.setProblem("LANGUAGE_INVALID", "不支持的语言", nil)
			return
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		d, err := s.store.Load()
		if err == nil {
			d.Settings.Language = language
			err = s.store.SetSettings(d.Settings)
		}
		if err != nil {
			s.setProblem("STORE_ERROR", "保存语言失败", err)
			return
		}
		s.state.Update(func(sn *Snapshot) { sn.Settings.Language = language })
	})
}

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

// SaveIPLookupKey 把可选的 IP 查询服务商密钥保存到凭据保管器。
func (s *Service) SaveIPLookupKey(key string) <-chan struct{} {
	return s.runAsync(func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		key = strings.TrimSpace(key)
		var err error
		if key == "" {
			err = s.secrets.Delete("preferences/ipapi-key")
		} else {
			err = s.secrets.Set("preferences/ipapi-key", []byte(key))
		}
		if err != nil {
			s.setProblem("IP_KEY_ERROR", "无法保存 IP 查询密钥", nil)
			return
		}
		d, err := s.store.Load()
		if err == nil {
			d.Settings.LookupKeyConfigured = key != ""
			err = s.store.SetSettings(d.Settings)
		}
		if err != nil {
			s.setProblem("IP_KEY_ERROR", "无法保存 IP 查询设置", nil)
			return
		}
		s.state.Update(func(sn *Snapshot) { sn.Settings.LookupKeyConfigured = key != "" })
		s.viewMu.Lock()
		s.ipRetryAt = time.Time{}
		s.viewMu.Unlock()
	})
}
