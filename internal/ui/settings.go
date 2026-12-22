package ui

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Cyenoch/mygoicons/lucide"
	"github.com/ELY-Open-Source/CrychicUI/form"
	"github.com/ELY-Open-Source/CrychicUI/layout"
	"github.com/egoist/mygo/ui"

	"github.com/sbgayhub/vray/internal/app"
	"github.com/sbgayhub/vray/internal/app/prefs"
	"github.com/sbgayhub/vray/internal/app/probe"
	"github.com/sbgayhub/vray/internal/devnet"
	"github.com/sbgayhub/vray/internal/store"
)

// settingsForm 是设置页面的可编辑副本。
//
// 它采用副本而非实时绑定：页面显示已存储的值，用户编辑草稿，保存时写入。
// 直接编辑快照会让输入到一半的端口进入重连流程。
type settingsForm struct {
	tab                   string
	search                string
	lookupKey             string
	pending               bool
	mode                  string
	port                  string
	allowLAN              bool
	lanAuth               bool
	lanUser               string
	lanPassInput          string
	lanPassMsg            string
	lanCopiedUntil        time.Time
	tun                   store.TunSettings
	stealth               store.StealthConfig
	dns                   store.DNSKernelConfig
	muxConcStr            string
	xudpConcStr           string
	hostDomainInput       string
	hostIPInput           string
	sniffExcludeInput     string
	headerCopiedUntil     time.Time
	backupIncludeProfiles bool
	backupText            string
	backupMsg             string
	backupErr             bool
	logLevel              string
	probeURL              string
	autoLatency           bool
	latencyIntervalMin    string
	latencyConcurrency    string
	latencyTimeoutMS      string
	closeTray             bool
	openLogin             bool
	autoRecon             bool
	autoUpdate            bool
	trackProcesses        bool
	devNet                devnet.Config
	devNetExtraInput      string
	devNetShell           string
	devNetDetected        []devnet.DetectedNetwork
	devNetProbed          bool
	devNetProbing         bool
	devNetProbeCh         <-chan []devnet.DetectedNetwork
	envCopiedUntil        time.Time
	pathCopiedUntil       time.Time

	// loaded 表示草稿已填充过一次。此后草稿归用户所有：参见 sync。
	loaded bool

	// result 是最近一次保存的结果，显示在按钮旁边。
	result string
}

// sync 仅在首次时用快照填充草稿。
//
// 过去只要快照版本变化就会重新同步，这意味着任何状态变化——流量采样、
// 日志行、托盘刷新——都会重置草稿并丢弃用户刚点击的内容。页面上的每个按钮和
// 复选框因此看起来都失效了。从第一帧起，草稿就归用户所有；`Reload` 是重新
// 拉取已存储值的明确方式。
func (f *settingsForm) sync(snap app.Snapshot) {
	if f.loaded {
		return
	}
	f.fromSnapshot(snap)
}

// Reload 将已存储的值重新拉取到草稿中，并丢弃编辑。
func (f *settingsForm) Reload(snap app.Snapshot) {
	f.fromSnapshot(snap)
}

func (f *settingsForm) fromSnapshot(snap app.Snapshot) {
	if f.tab == "" {
		f.tab = "general"
	}
	if f.devNetShell == "" {
		f.devNetShell = "powershell"
	}
	f.mode = snap.Settings.Mode
	if f.mode == "" {
		f.mode = "system-proxy"
	}
	f.port = strconv.Itoa(snap.Settings.MixedPort)
	f.allowLAN = snap.Settings.AllowLAN
	f.lanAuth = snap.Settings.LANAuth
	f.lanUser = snap.Settings.LANUser
	f.tun = snap.Settings.Tun
	if f.tun.MTU <= 0 {
		f.tun.MTU = store.DefaultTunSettings().MTU
	}
	if f.tun.OutInterface == "" {
		f.tun.OutInterface = store.DefaultTunSettings().OutInterface
	}
	if f.tun.RouteTable == "" {
		f.tun.RouteTable = store.DefaultTunSettings().RouteTable
	}
	f.stealth = snap.Settings.Stealth
	if f.stealth.UAPreset == "" {
		f.stealth = store.DefaultStealthConfig()
	} else if f.stealth.Scopes != nil {
		f.stealth.Scopes = maps.Clone(f.stealth.Scopes)
	}
	f.dns = snap.Settings.DNS
	if f.dns.Mode == "" {
		f.dns = store.DefaultDNSKernelConfig()
	} else {
		f.dns.SniffExcluded = append([]string(nil), f.dns.SniffExcluded...)
		f.dns.Hosts = append([]store.StaticHost(nil), f.dns.Hosts...)
	}
	if f.dns.MuxConcurrency <= 0 {
		f.dns.MuxConcurrency = store.DefaultDNSKernelConfig().MuxConcurrency
	}
	if f.dns.XUDPConcurrency <= 0 {
		f.dns.XUDPConcurrency = store.DefaultDNSKernelConfig().XUDPConcurrency
	}
	if f.dns.XUDPProxyUDP443 == "" {
		f.dns.XUDPProxyUDP443 = store.DefaultDNSKernelConfig().XUDPProxyUDP443
	}
	f.muxConcStr = strconv.Itoa(f.dns.MuxConcurrency)
	f.xudpConcStr = strconv.Itoa(f.dns.XUDPConcurrency)
	f.logLevel = snap.Settings.LogLevel
	f.probeURL = snap.Settings.ProbeURL
	f.autoLatency = snap.Settings.AutoLatencyTest
	intervalMin := snap.Settings.LatencyIntervalMinutes
	if intervalMin <= 0 {
		intervalMin = 5
	}
	f.latencyIntervalMin = strconv.Itoa(intervalMin)
	f.latencyConcurrency = strconv.Itoa(snap.Settings.LatencyConcurrency)
	f.latencyTimeoutMS = strconv.Itoa(snap.Settings.LatencyTimeoutMS)
	f.closeTray = snap.Settings.CloseToTray
	f.openLogin = snap.Settings.OpenAtLogin
	f.autoRecon = snap.Settings.AutoReconnect
	f.autoUpdate = snap.Settings.AutoUpdateChecks
	f.trackProcesses = snap.Settings.TrackProcesses
	f.devNet = snap.Settings.DevNet
	f.devNet.Extras = append([]string(nil), snap.Settings.DevNet.Extras...)
	f.loaded = true
}

// view 按服务所需的形式返回草稿。
func (f *settingsForm) view() prefs.View {
	port, _ := strconv.Atoi(strings.TrimSpace(f.port))
	latencyIntervalMin, _ := strconv.Atoi(strings.TrimSpace(f.latencyIntervalMin))
	latencyConcurrency, _ := strconv.Atoi(strings.TrimSpace(f.latencyConcurrency))
	latencyTimeoutMS, _ := strconv.Atoi(strings.TrimSpace(f.latencyTimeoutMS))
	dn := f.devNet
	dn.Rebind = dn.Loopback
	dn.Extras = append([]string(nil), f.devNet.Extras...)
	st := f.stealth
	if st.Scopes != nil {
		st.Scopes = maps.Clone(st.Scopes)
	}
	dnsCfg := f.dns
	if n, err := strconv.Atoi(strings.TrimSpace(f.muxConcStr)); err == nil && n > 0 {
		dnsCfg.MuxConcurrency = n
	}
	if n, err := strconv.Atoi(strings.TrimSpace(f.xudpConcStr)); err == nil && n > 0 {
		dnsCfg.XUDPConcurrency = n
	}
	dnsCfg.SniffExcluded = append([]string(nil), f.dns.SniffExcluded...)
	dnsCfg.Hosts = append([]store.StaticHost(nil), f.dns.Hosts...)
	return prefs.View{
		Mode:                   f.mode,
		MixedPort:              port,
		AllowLAN:               f.allowLAN,
		LANAuth:                f.lanAuth,
		LANUser:                strings.TrimSpace(f.lanUser),
		Tun:                    f.tun,
		Stealth:                st,
		DNS:                    dnsCfg,
		LogLevel:               f.logLevel,
		ProbeURL:               strings.TrimSpace(f.probeURL),
		AutoLatencyTest:        f.autoLatency,
		LatencyIntervalMinutes: latencyIntervalMin,
		LatencyConcurrency:     latencyConcurrency,
		LatencyTimeoutMS:       latencyTimeoutMS,
		CloseToTray:            f.closeTray,
		OpenAtLogin:            f.openLogin,
		AutoReconnect:          f.autoRecon,
		AutoUpdateChecks:       f.autoUpdate,
		TrackProcesses:         f.trackProcesses,
		DevNet:                 dn,
	}
}

func (f *settingsForm) firstProblem() string {
	if p := f.portProblem(); p != "" {
		return p
	}
	if p := f.latencyIntervalProblem(); p != "" {
		return p
	}
	if p := f.latencyConcurrencyProblem(); p != "" {
		return p
	}
	if p := f.latencyTimeoutProblem(); p != "" {
		return p
	}
	return ""
}

func (f *settingsForm) isDirty(snap app.Snapshot) bool {
	if !f.loaded {
		return false
	}
	if f.firstProblem() != "" {
		return true
	}
	cur := f.view()
	saved := snap.Settings
	if cur.Mode != saved.Mode || cur.MixedPort != saved.MixedPort || cur.LogLevel != saved.LogLevel ||
		cur.AllowLAN != saved.AllowLAN || cur.LANAuth != saved.LANAuth || cur.LANUser != saved.LANUser ||
		cur.Tun != saved.Tun ||
		cur.ProbeURL != saved.ProbeURL || cur.AutoLatencyTest != saved.AutoLatencyTest ||
		cur.LatencyIntervalMinutes != saved.LatencyIntervalMinutes ||
		cur.LatencyConcurrency != saved.LatencyConcurrency ||
		cur.LatencyTimeoutMS != saved.LatencyTimeoutMS || cur.CloseToTray != saved.CloseToTray ||
		cur.OpenAtLogin != saved.OpenAtLogin || cur.AutoReconnect != saved.AutoReconnect ||
		cur.AutoUpdateChecks != saved.AutoUpdateChecks || cur.TrackProcesses != saved.TrackProcesses {
		return true
	}
	sa, sb := cur.Stealth, saved.Stealth
	if sa.UAPreset != sb.UAPreset || sa.CustomUA != sb.CustomUA || sa.AlignHeaders != sb.AlignHeaders ||
		sa.UTLS != sb.UTLS || sa.SyncUTLS != sb.SyncUTLS || sa.TLSFragment != sb.TLSFragment ||
		sa.FragMode != sb.FragMode || sa.FragLen != sb.FragLen || sa.FragInterval != sb.FragInterval ||
		sa.ECHEnabled != sb.ECHEnabled || sa.ECHDoH != sb.ECHDoH || sa.NoStdTLSProbe != sb.NoStdTLSProbe ||
		sa.UDPNoise != sb.UDPNoise || sa.NoiseType != sb.NoiseType || sa.NoisePacket != sb.NoisePacket ||
		!maps.Equal(sa.Scopes, sb.Scopes) {
		return true
	}
	da, db := cur.DNS, saved.DNS
	if da.Mode != db.Mode || da.DomainStrategy != db.DomainStrategy || da.QueryStrategy != db.QueryStrategy ||
		da.EnableParallelQuery != db.EnableParallelQuery || da.DomesticDNS != db.DomesticDNS ||
		da.RemoteDNS != db.RemoteDNS || da.ExpectIPs != db.ExpectIPs || da.ServeStale != db.ServeStale ||
		da.RouteOnly != db.RouteOnly || da.BlockQUIC != db.BlockQUIC ||
		da.MuxEnabled != db.MuxEnabled || da.MuxConcurrency != db.MuxConcurrency ||
		da.XUDPEnabled != db.XUDPEnabled || da.XUDPConcurrency != db.XUDPConcurrency ||
		da.XUDPProxyUDP443 != db.XUDPProxyUDP443 || da.TCPFastOpen != db.TCPFastOpen ||
		da.TCPMPTCP != db.TCPMPTCP || da.HappyEyeballs != db.HappyEyeballs ||
		!slices.Equal(da.SniffExcluded, db.SniffExcluded) || !slices.Equal(da.Hosts, db.Hosts) {
		return true
	}
	a, b := cur.DevNet, saved.DevNet
	if a.Enabled != b.Enabled || a.Loopback != b.Loopback || a.LAN != b.LAN || a.DevTLD != b.DevTLD ||
		a.Containers != b.Containers || a.Mesh != b.Mesh ||
		a.EasyTier != b.EasyTier || a.ZeroTier != b.ZeroTier || a.VPN != b.VPN ||
		!slices.Equal(a.Extras, b.Extras) {
		return true
	}
	return false
}

// portProblem 在端口可用时返回 ""。
func (f *settingsForm) portProblem() string {
	raw := strings.TrimSpace(f.port)
	if raw == "" {
		return "端口不能为空"
	}
	port, err := strconv.Atoi(raw)
	if err != nil {
		return "端口必须是数字"
	}
	if port <= 0 || port > 65535 {
		return "端口需在 1–65535 之间"
	}
	return ""
}

// latencyIntervalProblem 在自动测速间隔分钟数可用时返回 ""。
func (f *settingsForm) latencyIntervalProblem() string {
	raw := strings.TrimSpace(f.latencyIntervalMin)
	if raw == "" {
		return "自动测速间隔不能为空"
	}
	value, err := strconv.Atoi(raw)
	if err != nil {
		return "自动测速间隔必须是数字"
	}
	if value < probe.IntervalMinutesMin || value > probe.IntervalMinutesMax {
		return fmt.Sprintf("自动测速间隔需在 %d–%d 分钟之间", probe.IntervalMinutesMin, probe.IntervalMinutesMax)
	}
	return ""
}

// latencyConcurrencyProblem 在并发数量可用时返回 ""。
func (f *settingsForm) latencyConcurrencyProblem() string {
	raw := strings.TrimSpace(f.latencyConcurrency)
	if raw == "" {
		return "并行数量不能为空"
	}
	value, err := strconv.Atoi(raw)
	if err != nil {
		return "并行数量必须是数字"
	}
	if value < probe.ConcurrencyMin || value > probe.ConcurrencyMax {
		return fmt.Sprintf("并行数量需在 %d–%d 之间", probe.ConcurrencyMin, probe.ConcurrencyMax)
	}
	return ""
}

// latencyTimeoutProblem 在超时毫秒数可用时返回 ""。
func (f *settingsForm) latencyTimeoutProblem() string {
	raw := strings.TrimSpace(f.latencyTimeoutMS)
	if raw == "" {
		return "单节点超时不能为空"
	}
	value, err := strconv.Atoi(raw)
	if err != nil {
		return "单节点超时必须是数字"
	}
	if value < probe.TimeoutMSMin || value > probe.TimeoutMSMax {
		return fmt.Sprintf("单节点超时需在 %d–%d 毫秒之间", probe.TimeoutMSMin, probe.TimeoutMSMax)
	}
	return ""
}

// syncSettings 在固定页面标题绘制保存和取消操作之前，
// 更新草稿的待保存结果。
func (r *Root) syncSettings(snap app.Snapshot) {
	f := &r.settingsF
	f.sync(snap)
	if f.devNetProbeCh != nil {
		select {
		case detected := <-f.devNetProbeCh:
			f.devNetDetected = detected
			f.devNetProbeCh = nil
			f.devNetProbing = false
			f.devNetProbed = true
		default:
		}
	}
	if f.pending && !snap.SettingsSaving {
		f.pending = false
		f.result = "已保存"
		if snap.SettingsError != "" {
			f.result = snap.SettingsError
		}
	}
}

func (r *Root) triggerDevNetProbe() {
	f := &r.settingsF
	if f.devNetProbing {
		return
	}
	f.devNetProbing = true
	extras := append([]string(nil), f.devNet.Extras...)
	ch := make(chan []devnet.DetectedNetwork, 1)
	f.devNetProbeCh = ch
	state := r.svc.State()
	go func() {
		customNICs := devnet.CustomInterfacesFromExtras(extras)
		ch <- devnet.ProbeLocal(customNICs...)
		state.Update(func(*app.Snapshot) {})
	}()
}

func (r *Root) settingsSave() {
	f := &r.settingsF
	if f.pending || f.firstProblem() != "" {
		return
	}
	r.svc.SaveSettings(f.view())
	f.pending = true
	f.result = ""
}

func (r *Root) settingsCancel(snap app.Snapshot) {
	f := &r.settingsF
	f.Reload(snap)
	f.result = ""
	r.dataRoot.clear()
}

func (f *settingsForm) showCard(tabID string, keywords string) bool {
	q := strings.ToLower(strings.TrimSpace(f.search))
	if q == "" {
		if f.tab == "" {
			return tabID == "general"
		}
		return f.tab == tabID
	}
	return strings.Contains(strings.ToLower(keywords), q)
}

// settingsPage 绘制清爽无编号的分页签设置页面。
func (r *Root) settingsPage(c *ui.Context, snap app.Snapshot) {
	t := c.Theme()
	f := &r.settingsF
	if f.tab == "" {
		f.tab = "general"
	}
	if (f.tab == "devnet" || strings.TrimSpace(f.search) != "") && !f.devNetProbed && !f.devNetProbing {
		r.triggerDevNetProbe()
	}

	w, _ := c.Size()
	searchW := float32(224)
	tabPad := float32(9)
	if w < 1080 {
		searchW = 160
		tabPad = 6
	}
	ui.Column(c).FillWidth().Grow(1).Basis(0).MinHeight(0).Gap(12).Children(func() {
		ui.Row(c).FillWidth().Shrink(0).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Row(c).MinHeight(32).Gap(2).Padding(2).Radius(9).AlignItems(ui.Center).
				Background(t.Background.Alpha(0.55)).Border(1, t.Border).Wrap().Children(func() {
				for _, tab := range []struct{ id, label string }{
					{"general", "常规与代理"},
					{"stealth", "抗审查"},
					{"dns", "DNS 与内核"},
					{"devnet", "开发者网络"},
					{"telemetry", "观测与测速"},
					{"storage", "存储与自检"},
					{"about", "更新与关于"},
				} {
					active := strings.TrimSpace(f.search) == "" && f.tab == tab.id
					bg, ink := ui.Transparent, t.TextMuted
					if active {
						bg, ink = t.Surface, t.Text
					}
					btn := ui.ButtonBase(c).Label("设置分类 "+tab.label).Height(26).Padding(0, tabPad).
						Radius(7).Background(bg)
					if btn.Hovered() && !active {
						btn.Background(t.SurfaceHover)
					}
					btn.Children(func() {
						txt := ui.Text(c, tr(c, tab.label)).FontSize(11).SingleLine().TextColor(ink)
						if active {
							txt.Bold()
						}
					})
					if btn.Clicked() {
						f.tab = tab.id
						f.search = ""
					}
				}
			})
			ui.Spacer(c)
			ui.Box(c).Width(searchW).Children(func() {
				searchInput(c, "搜索设置", &f.search, "搜索设置（如 EasyTier / 端口）")
			})
		})

		scrollKey := "settings-tab:" + f.tab
		if q := strings.TrimSpace(f.search); q != "" {
			scrollKey = "settings-search"
		}
		r.vScrollKeyed(c, scrollKey).Grow(1).Basis(0).FillWidth().Children(func() {
			ui.Column(c).FillWidth().Gap(14).Padding(0, 0, 8, 0).Children(func() {
				shown := 0

				if f.showCard("general", "连接 代理模式 系统代理 仅代理 TUN WFP MTU 路由表 本地端口 2080 HTTP SOCKS5 断线后自动重连") {
					shown++
					r.settingsProxySection(c)
				}
				if f.showCard("general", "窗口 桌面窗口与开机启动 关闭窗口时留在托盘继续运行 开机时自动启动") {
					shown++
					r.settingsWindowSection(c)
				}
				if f.showCard("general", "局域网共享 LAN 0.0.0.0 认证 账号 密码") {
					shown++
					r.settingsLANSection(c, snap)
				}
				if f.showCard("stealth", "抗审查 伪装 UA User-Agent Sec-CH-UA WAF uTLS random android Fragment 分片 ECH finalmask UDP Noise 钉扎") {
					shown++
					r.settingsStealthSection(c, snap)
				}
				if f.showCard("dns", "DNS 内核调优 FakeDNS DoH domainStrategy queryStrategy expectIPs expectedIPs serveStale Hosts 嗅探 routeOnly QUIC Mux XUDP TFO MPTCP HappyEyeballs") {
					shown++
					r.settingsDNSSection(c)
				}
				if f.showCard("devnet", "开发者网络直连放行 Tailscale EasyTier Astral ZeroTier Docker WSL VPN NO_PROXY 内网 局域网 MagicDNS") {
					shown++
					r.settingsDevNetSection(c)
				}
				if f.showCard("telemetry", "实时连接追踪与出口情报 进程 追踪应用 PID ipapi.is IP 信息查询 密钥") {
					shown++
					r.settingsTelemetrySection(c, snap)
				}
				if f.showCard("telemetry", "延迟测试 定时自动测速 自动测速间隔 分钟 最近10次 诊断 日志级别 连通性探测地址 204 并行数量 单节点超时 毫秒") {
					shown++
					r.settingsProbeAndLogSection(c)
				}
				if f.showCard("storage", "数据目录 存储 迁移 便携 portable VRAY_DATA vray.json") {
					shown++
					r.dataDirectorySection(c, snap)
				}
				if f.showCard("storage", "环境自检 运行自检 平台 geoip geosite 端口 wintun") {
					shown++
					r.selfCheckCard(c, snap)
				}
				if f.showCard("storage", "配置预览 Xray config.json 脱敏 备份 恢复 导出 导入") {
					shown++
					r.settingsConfigAndBackupSection(c, snap)
				}
				if f.showCard("about", "软件更新 自动检查更新 版本 发布") {
					shown++
					r.updateSettingsSection(c, snap)
				}
				if f.showCard("about", "故障诊断与法律条款 免责声明与使用协议 诊断包 GitHub Xray") {
					shown++
					r.aboutSettingsSection(c, snap)
				}

				if shown == 0 {
					r.emptyState(c, "没有匹配的设置项", "换个搜索词试试，或点击上方分类页签浏览全部设置。")
				}
			})
		})
	})
}

func settingsCard(c *ui.Context, glyph, title string, badge func(), body func()) {
	t := c.Theme()
	layout.Card(c, func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, lucideSVG(glyph)).Size(15, 15).TextColor(accentForeground(t))
			ui.Text(c, tr(c, title)).Bold().FontSize(13.5)
			ui.Spacer(c)
			if badge != nil {
				badge()
			}
		})
		body()
	}).FillWidth().Padding(17, 20).Gap(13).Radius(cardRadius).Background(t.Surface).Border(1, t.Border)
}

func (r *Root) settingsProxySection(c *ui.Context) {
	t := c.Theme()
	f := &r.settingsF
	w, _ := c.Size()
	settingsCard(c, "network", "代理接管与本地监听", func() {
		pillBadge(c, "127.0.0.1 : "+strings.TrimSpace(f.port), t.TextMuted)
	}, func() {
		ui.Text(c, tr(c, "代理模式")).Bold().FontSize(12).TextColor(t.TextMuted)
		modes := []struct{ value, title, desc string }{
			{"system-proxy", "系统代理", "启动本地混合端口并自动配置操作系统代理，支持 PAC 备份与异常退出恢复。"},
			{"local-proxy", "仅代理", "仅监听本地 HTTP / SOCKS5 入口供浏览器扩展或终端工具接入，不改系统设置、不开 TUN。"},
			{"tun", "TUN", "创建虚拟网卡透明接管全局应用流量，需要管理员权限与 wintun 支持。"},
		}
		drawCard := func(m struct{ value, title, desc string }) {
			chosen := f.mode == m.value
			bg, border := t.Background.Alpha(0.45), t.Border
			if chosen {
				bg, border = t.Accent.Alpha(0.13), t.Accent
			}
			card := ui.ButtonBase(c).Label(m.title).Grow(1).Basis(0).Padding(12, 13).
				Radius(11).Background(bg).Border(1, border).Checked(chosen)
			if card.Hovered() && !chosen {
				card.Background(t.SurfaceHover)
			}
			card.Children(func() {
				ui.Column(c).FillWidth().Gap(6).Children(func() {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
						ui.Text(c, tr(c, m.title)).Bold().FontSize(13).SingleLine()
						ui.Spacer(c)
						radioBg, radioBorder := ui.Transparent, t.TextMuted
						if chosen {
							radioBg, radioBorder = t.Accent, t.Accent
						}
						ui.Box(c).Size(15, 15).Radius(7.5).Center().Background(radioBg).Border(1.5, radioBorder).Children(func() {
							if chosen {
								ui.Box(c).Size(5, 5).Radius(2.5).Background(ui.RGB(255, 255, 255))
							}
						})
					})
					ui.Text(c, tr(c, m.desc)).FontSize(11).TextColor(t.TextMuted).MaxLines(3)
				})
			})
			if card.Clicked() {
				f.mode = m.value
			}
		}
		if w-r.sidebarWidth() >= 660 {
			ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Stretch).Children(func() {
				for _, m := range modes {
					drawCard(m)
				}
			})
		} else {
			ui.Column(c).FillWidth().Gap(8).Children(func() {
				for _, m := range modes {
					drawCard(m)
				}
			})
		}
		r.settingsTunSubpanel(c)

		ui.Divider(c)
		ui.Row(c).FillWidth().Gap(16).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Column(c).Grow(1).Basis(220).Gap(3).Children(func() {
				ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
					ui.Text(c, tr(c, "本地端口")).Bold().FontSize(13)
					pillBadge(c, "HTTP + SOCKS5", t.TextMuted)
				})
				ui.Text(c, tr(c, "系统代理与仅代理模式共用的本地回环端口（1–65535，默认 2080）。")).FontSize(11.5).TextColor(t.TextMuted)
				if prob := f.portProblem(); prob != "" {
					ui.Text(c, tr(c, prob)).FontSize(11).TextColor(t.Danger)
				}
			})
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "127.0.0.1 :").FontSize(12).FontFeatures("tnum").TextColor(t.TextMuted)
				ui.TextInput(c, &f.port).Label("本地端口").Width(96).Height(32).Placeholder("2080")
			})
		})

		ui.Divider(c)
		settingsToggleRow(c, "断线后自动重连", "网络切换或设备休眠唤醒导致连接中断时自动尝试重连。", &f.autoRecon)
	})
}

func (r *Root) settingsWindowSection(c *ui.Context) {
	f := &r.settingsF
	settingsCard(c, "house", "桌面窗口与开机启动", nil, func() {
		settingsToggleRow(c, "关闭窗口时留在托盘继续运行", "点击窗口关闭按钮仅隐藏界面而不断开代理连接；可通过托盘菜单退出。", &f.closeTray)
		ui.Divider(c)
		settingsToggleRow(c, "开机时自动启动", "登录系统后静默驻留系统托盘，不自动弹出主窗口打断工作。", &f.openLogin)
	})
}

func settingsToggleRow(c *ui.Context, title, help string, value *bool) {
	t := c.Theme()
	ui.Row(c).FillWidth().Gap(16).AlignItems(ui.Center).Children(func() {
		infoBtn := ui.ButtonBase(c).Label(title).Grow(1).Basis(0).Justify(ui.Start).Background(ui.Transparent)
		infoBtn.Children(func() {
			ui.Column(c).FillWidth().Gap(3).Children(func() {
				ui.Text(c, tr(c, title)).Bold().FontSize(13)
				ui.Text(c, tr(c, help)).FontSize(11.5).TextColor(t.TextMuted).MaxLines(2)
			})
		})
		if infoBtn.Clicked() {
			*value = !*value
		}
		if toggleSwitch(c, title+" 开关", *value, false) {
			*value = !*value
		}
	})
}

func (r *Root) settingsDevNetSection(c *ui.Context) {
	t := c.Theme()
	f := &r.settingsF
	w, _ := c.Size()

	activeCount := 0
	for _, on := range []bool{
		f.devNet.Loopback, f.devNet.LAN, f.devNet.DevTLD, f.devNet.Containers,
		f.devNet.Mesh, f.devNet.EasyTier, f.devNet.ZeroTier, f.devNet.VPN,
	} {
		if on {
			activeCount++
		}
	}

	settingsCard(c, "git-branch", "开发者网络直连放行", func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			if f.devNet.Enabled {
				pillBadge(c, fmt.Sprintf(tr(c, "已启用 · %d 项场景生效"), activeCount), t.Success)
			} else {
				pillBadge(c, "已关闭", t.TextMuted)
			}
			if toggleSwitch(c, "启用开发者网络直连放行", f.devNet.Enabled, false) {
				f.devNet.Enabled = !f.devNet.Enabled
			}
		})
	}, func() {
		ui.Text(c, tr(c, "开启系统代理、TUN 或全局出站模式后，自动保护本地开发服务器、Docker / K8s 容器、局域网主机、Tailscale / EasyTier / ZeroTier 异地组网与公司 VPN 走原有路径直连，且内网域名不经海外 DoH 解析。显式指向代理的自定义规则优先。")).
			FontSize(11.5).TextColor(t.TextMuted).MaxLines(3)
		ui.Row(c).FillWidth().Gap(6).Wrap().Children(func() {
			for _, path := range []struct{ tag, text string }{
				{"路径 A", "系统代理绕过列表"},
				{"路径 B", "终端与 IDE NO_PROXY"},
				{"路径 C", "Xray 规则与全局直连叠加层"},
				{"路径 D", "内网与 MagicDNS 本机 DNS 分流"},
			} {
				ui.Row(c).Padding(3, 8).Radius(5).Gap(5).AlignItems(ui.Center).
					Background(t.Background.Alpha(0.55)).Border(1, t.Border.Alpha(0.75)).Children(func() {
					ui.Text(c, tr(c, path.tag)).Bold().FontSize(10.5).TextColor(t.TextMuted)
					ui.Text(c, tr(c, path.text)).FontSize(10.5).SingleLine()
				})
			}
		})
	})

	settingsCard(c, "globe", "本机实时推导的组网与专网接口", func() {
		label := "重新探测接口"
		opts := []buttonOption{withIcon(lucide.RefreshCw())}
		if f.devNetProbing {
			label = "探测中…"
			opts = append(opts, disabled())
		}
		if textButton(c, label, opts...).Height(26).FontSize(11).Clicked() {
			r.triggerDevNetProbe()
		}
	}, func() {
		if len(f.devNetDetected) == 0 {
			msg := "当前未检测到活动的 Tailscale / EasyTier (Astral) / ZeroTier / 容器或 VPN 虚拟网卡；启动组网软件后点击右上角即可自动推导。"
			if f.devNetProbing {
				msg = "正在扫描本机活动网卡与系统路由表…"
			}
			ui.Text(c, tr(c, msg)).FontSize(11.5).TextColor(t.TextMuted).MaxLines(2)
			return
		}
		ui.Column(c).FillWidth().Gap(8).Children(func() {
			for _, det := range f.devNetDetected {
				ui.Row(c).FillWidth().Padding(9, 12).Radius(10).Gap(10).AlignItems(ui.Center).
					Background(t.Background.Alpha(0.45)).Border(1, t.Border.Alpha(0.75)).Children(func() {
					ui.Column(c).Grow(1).Basis(0).Gap(3).Children(func() {
						ui.Row(c).Gap(7).AlignItems(ui.Center).Wrap().Children(func() {
							ui.Text(c, devNetKindLabel(c, det.Kind)).Bold().FontSize(12)
							pillBadge(c, det.Interface, accentForeground(t))
						})
						cidrs := strings.Join(det.CIDRs, " · ")
						if len(det.RouteCIDRs) > 0 {
							cidrs += " + " + tr(c, "路由 ") + strings.Join(det.RouteCIDRs, ", ")
						}
						ui.Text(c, cidrs).FontSize(11).FontFeatures("tnum").TextColor(t.TextMuted).MaxLines(2)
					})
					if det.DNS != "" {
						pillBadge(c, "DNS "+det.DNS, t.Success)
					} else {
						pillBadge(c, "直连放行", t.Success)
					}
				})
			}
		})
	})

	type scenarioItem struct {
		title, badge, desc, tags string
		flag                     *bool
	}
	scenarios := []scenarioItem{
		{"本机回环与泛解析", "", "本机开发端口及解析至 127.0.0.1 的公共回环泛域名直通本机", "localhost · 127.0.0.0/8 · ::1 · nip.io · sslip.io · lvh.me", &f.devNet.Loopback},
		{"局域网与内网域名", "", "私网地址与内网后缀直连，并交由本机 DNS 解析", "192.168.0.0/16 · 10.0.0.0/8 · .local · .lan · .corp", &f.devNet.LAN},
		{"本地开发专用后缀", "", "兼容 Valet / Caddy / dnsmasq，不含 .dev 等公网域", ".test · .example · .invalid", &f.devNet.DevTLD},
		{"容器与集群环境", "", "Docker Desktop、WSL2 网桥与本地 K8s 服务域名", "host.docker.internal · .docker · .svc · .cluster.local", &f.devNet.Containers},
		{"Tailscale / Headscale", "自动探测", "CGNAT 网段与子网路由直连，MagicDNS 分流至 100.100.100.100", "100.64.0.0/10 · fd7a:115c:a1e0::/48 · *.ts.net", &f.devNet.Mesh},
		{"EasyTier / Astral 异地组网", "自动识别自定义网段", "自动识别 easytier 与 Astral 虚拟网卡及子网代理路由，*.et.net 分流至 100.100.100.101", "自动推导自定义网段 + 子网代理 · *.et.net", &f.devNet.EasyTier},
		{"ZeroTier 异地组网", "自动识别自定义网段", "从 ZeroTier / zt* 网卡与路由表自动提取 Central 自定义网段及 Managed Routes", "自动推导自定义网段 + 托管路由 · *.zt", &f.devNet.ZeroTier},
		{"企业 VPN 与其他专网", "自动探测", "自动识别活跃 WireGuard / NetBird / Nebula / OpenVPN 非默认路由专网子网", "自动推导隧道网卡路由", &f.devNet.VPN},
	}

	settingsCard(c, "layers", "放行场景目录", func() {
		ui.Text(c, tr(c, "EasyTier / Astral / ZeroTier 自定义网段由网卡和路由表自动推导，无需手填")).FontSize(10.5).TextColor(t.TextMuted)
	}, func() {
		cols := 1
		if w-r.sidebarWidth() >= 660 {
			cols = 2
		}
		ui.Grid(c).Columns(cols).Gap(10).FillWidth().Children(func() {
			for idx := range scenarios {
				sc := scenarios[idx]
				on := f.devNet.Enabled && *sc.flag
				tile := ui.Row(c).Label("放行场景卡片 "+sc.title).FillWidth().MinWidth(0).
					Padding(11, 13).Radius(11).Gap(10).AlignItems(ui.Start).
					Background(t.Background.Alpha(0.45)).Border(1, t.Border.Alpha(0.8))
				if !on {
					tile.Opacity(0.62)
				}
				tile.Children(func() {
					ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(4).Children(func() {
						ui.Row(c).Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
							ui.Text(c, tr(c, sc.title)).Bold().FontSize(12.5)
							if sc.badge != "" {
								pillBadge(c, sc.badge, accentForeground(t))
							}
						})
						ui.Text(c, tr(c, sc.desc)).FontSize(11).TextColor(t.TextMuted).MaxLines(2)
						ui.Text(c, sc.tags).FontSize(10).FontFeatures("tnum").TextColor(t.TextMuted).SingleLine()
					})
					if toggleSwitch(c, "切换放行场景 "+sc.title, *sc.flag, false) {
						*sc.flag = !*sc.flag
						if *sc.flag && !f.devNet.Enabled {
							f.devNet.Enabled = true
						}
					}
				})
			}
		})
	})

	settingsCard(c, "scroll-text", "补充放行项与终端环境变量", nil, func() {
		ui.Text(c, tr(c, "本机装有虚拟网卡时无需在此手填网段；仅当使用 EasyTier --no-tun 无网卡模式、旁路由组网，或改了非标网卡名（填 iface:网卡名）时在此补充。")).
			FontSize(11).TextColor(t.TextMuted).MaxLines(2)
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.TextInput(c, &f.devNetExtraInput).Label("补充放行项").Grow(1).Height(32).
				Placeholder(tr(c, "输入旁路由网段（如 10.126.126.0/24）、内网后缀（.corp.cn）或自定义网卡（iface:my-et0）"))
			opts := []buttonOption{primary(), withIcon(lucide.Plus())}
			if strings.TrimSpace(f.devNetExtraInput) == "" {
				opts = append(opts, disabled())
			}
			if textButton(c, "添加放行项", opts...).Height(32).Clicked() {
				val := strings.TrimSpace(f.devNetExtraInput)
				if val != "" && !slices.Contains(f.devNet.Extras, val) {
					f.devNet.Extras = append(f.devNet.Extras, val)
					if strings.HasPrefix(strings.ToLower(val), "iface:") || strings.HasPrefix(strings.ToLower(val), "nic:") {
						r.triggerDevNetProbe()
					}
				}
				f.devNetExtraInput = ""
			}
		})
		if len(f.devNet.Extras) > 0 {
			ui.Row(c).FillWidth().Gap(6).Wrap().Children(func() {
				removeAt := -1
				for i, item := range f.devNet.Extras {
					idx := i
					ui.Row(c).Padding(3, 8).Radius(6).Gap(6).AlignItems(ui.Center).
						Background(t.Background.Alpha(0.55)).Border(1, t.Border).Children(func() {
						ui.Text(c, item).FontSize(11).FontFeatures("tnum")
						if homeIconButton(c, homeActionOptions{
							label: "移除放行项 " + item, glyph: "x", hint: "移除此放行项",
						}) {
							removeAt = idx
						}
					})
				}
				if removeAt >= 0 {
					f.devNet.Extras = slices.Delete(f.devNet.Extras, removeAt, removeAt+1)
				}
			})
		}

		ui.Divider(c)
		port, err := strconv.Atoi(strings.TrimSpace(f.port))
		if err != nil || port <= 0 || port > 65535 {
			port = 2080
		}
		plan := devnet.Compile(f.devNet, f.devNetDetected)
		snippet := devnet.EnvSnippet(f.devNetShell, "127.0.0.1", port, plan)
		copied := c.Now().Before(f.envCopiedUntil)

		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Text(c, tr(c, "终端与 CLI 代理环境变量（自动附带完整 NO_PROXY）")).Bold().FontSize(12.5)
			ui.Spacer(c)
			ui.Row(c).Height(28).Gap(2).Padding(2).Radius(7).AlignItems(ui.Center).
				Background(t.Background.Alpha(0.55)).Border(1, t.Border).Children(func() {
				for _, sh := range []struct{ id, label string }{
					{"powershell", "PowerShell"},
					{"bash", "Bash / Zsh"},
					{"cmd", "CMD"},
				} {
					active := f.devNetShell == sh.id
					bg, ink := ui.Transparent, t.TextMuted
					if active {
						bg, ink = t.Surface, t.Text
					}
					b := ui.ButtonBase(c).Label("切换终端类型 "+sh.label).Height(22).Padding(0, 8).Radius(5).Background(bg)
					b.Children(func() {
						txt := ui.Text(c, sh.label).FontSize(10.5).SingleLine().TextColor(ink)
						if active {
							txt.Bold()
						}
					})
					if b.Clicked() {
						f.devNetShell = sh.id
					}
				}
			})
			copyLabel := "复制命令"
			copyIcon := lucide.Copy()
			if copied {
				copyLabel = "已复制"
				copyIcon = lucide.Check()
			}
			if textButton(c, copyLabel, tinted(), withIcon(copyIcon)).Height(28).FontSize(11).Clicked() {
				c.WriteClipboard(snippet)
				f.envCopiedUntil = c.Now().Add(2 * time.Second)
			}
		})
		ui.Box(c).FillWidth().Padding(10, 12).Radius(9).Background(t.Background.Alpha(0.65)).Border(1, t.Border).Children(func() {
			ui.Text(c, snippet).FontSize(11).FontFeatures("tnum").MaxLines(4)
		})
	})
}

func devNetKindLabel(c *ui.Context, kind string) string {
	switch kind {
	case "tailscale":
		return tr(c, "Tailscale 组网")
	case "easytier":
		return tr(c, "EasyTier / Astral 组网")
	case "zerotier":
		return tr(c, "ZeroTier 组网")
	case "container":
		return tr(c, "容器与 WSL2 网桥")
	case "vpn":
		return tr(c, "企业专网 VPN")
	default:
		return tr(c, "自定义专网网卡")
	}
}

func (r *Root) settingsTelemetrySection(c *ui.Context, snap app.Snapshot) {
	t := c.Theme()
	f := &r.settingsF
	settingsCard(c, "activity", "实时连接追踪与出口情报", nil, func() {
		ui.Row(c).FillWidth().Gap(16).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).Basis(0).Gap(3).Children(func() {
				ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
					ui.Text(c, tr(c, "追踪实时连接所属应用 / 进程")).Bold().FontSize(13)
					pillBadge(c, "默认关闭", t.TextMuted)
				})
				ui.Text(c, tr(c, "开启后在「连接」页实时解析本机套接字对应的进程名、PID 与可执行路径，支持按应用筛选及一键生成进程规则；关闭时无系统表查询开销。")).
					FontSize(11.5).TextColor(t.TextMuted).MaxLines(3)
			})
			if toggleSwitch(c, "追踪实时连接所属应用", f.trackProcesses, false) {
				f.trackProcesses = !f.trackProcesses
			}
		})

		ui.Divider(c)
		ui.Column(c).FillWidth().Gap(8).Children(func() {
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, tr(c, "出口 IP 查询密钥 (ipapi.is)")).Bold().FontSize(13)
				if snap.Settings.LookupKeyConfigured {
					pillBadge(c, "已配置", t.Success)
				}
			})
			ui.Text(c, tr(c, "可选：配置密钥可获取完整网络类型（住宅 / 原生 ISP / 数据中心）与信誉评分；不填写时使用匿名查询并支持 ipwho.is 回退。")).
				FontSize(11.5).TextColor(t.TextMuted).MaxLines(2)
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
				ui.TextInput(c, &f.lookupKey).Password().Width(240).Height(32).Label("IP 查询密钥").Placeholder(tr(c, "输入密钥更新…"))
				opts := []buttonOption{withIcon(lucide.Save())}
				if strings.TrimSpace(f.lookupKey) == "" {
					opts = append(opts, disabled())
				}
				if textButton(c, "保存查询密钥", opts...).Height(32).Clicked() {
					r.svc.SaveIPLookupKey(f.lookupKey)
					f.lookupKey = ""
				}
				if snap.Settings.LookupKeyConfigured {
					if textButton(c, "移除密钥", dangerous(), withIcon(lucide.Trash2())).Height(32).Clicked() {
						r.svc.SaveIPLookupKey("")
					}
				}
			})
			if snap.Problem != nil && snap.Problem.Code == "IP_KEY_ERROR" {
				ui.Text(c, snap.Problem.Message).FontSize(12).TextColor(t.Danger)
			}
		})
	})
}

func (r *Root) settingsProbeAndLogSection(c *ui.Context) {
	t := c.Theme()
	f := &r.settingsF
	w, _ := c.Size()
	settingsCard(c, "gauge", "延迟测试与内核日志", nil, func() {
		ui.Row(c).FillWidth().Gap(16).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).Basis(0).Gap(3).Children(func() {
				ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
					ui.Text(c, tr(c, "定时自动测试所有节点延迟")).Bold().FontSize(13)
					pillBadge(c, "默认 5 分钟", accentForeground(t))
				})
				ui.Text(c, tr(c, "按设定间隔在后台自动测量全部节点延迟：普通协议测 TCP 端口建连耗时，Hysteria2 测经节点请求探测地址的代理延迟 (HTTP TTFB)，并更新「最近 10 次」迷你图。")).
					FontSize(11.5).TextColor(t.TextMuted).MaxLines(2)
			})
			if toggleSwitch(c, "定时自动测试所有节点延迟", f.autoLatency, false) {
				f.autoLatency = !f.autoLatency
			}
		})

		cols := 1
		if w-r.sidebarWidth() >= 680 {
			cols = 3
		}
		ui.Grid(c).Columns(cols).Gap(14).FillWidth().Children(func() {
			ui.Box(c).FillWidth().MinWidth(0).Children(func() {
				form.FieldGroup(c, tr(c, "自动测速间隔（分钟）"), form.FieldGroupOptions{
					Help:  tr(c, "定时测速周期（1–1440 分钟，默认 5）"),
					Error: tr(c, f.latencyIntervalProblem()),
				}, func() {
					ui.Row(c).Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
						ui.TextInput(c, &f.latencyIntervalMin).Label("自动测速间隔（分钟）").Width(88).Height(32).
							Placeholder("5").Disabled(!f.autoLatency)
						for _, mins := range []string{"3", "5", "10", "30"} {
							opts := []buttonOption{}
							if strings.TrimSpace(f.latencyIntervalMin) == mins {
								opts = append(opts, tinted())
							}
							if !f.autoLatency {
								opts = append(opts, disabled())
							}
							if textButton(c, mins+"m", opts...).Label("测速间隔预设 "+mins+" 分钟").
								Height(26).Padding(0, 7).FontSize(10.5).Clicked() {
								f.latencyIntervalMin = mins
							}
						}
					})
				})
			})
			ui.Box(c).FillWidth().MinWidth(0).Children(func() {
				form.FieldGroup(c, tr(c, "并行数量"), form.FieldGroupOptions{
					Help:  tr(c, "同时探测的节点数（1–64）"),
					Error: tr(c, f.latencyConcurrencyProblem()),
				}, func() {
					ui.TextInput(c, &f.latencyConcurrency).Label("并行数量").Width(120).Height(32).Placeholder("8")
				})
			})
			ui.Box(c).FillWidth().MinWidth(0).Children(func() {
				form.FieldGroup(c, tr(c, "单节点超时（毫秒）"), form.FieldGroupOptions{
					Help:  tr(c, "单个节点探测的最长等待时间（1–60000 毫秒）"),
					Error: tr(c, f.latencyTimeoutProblem()),
				}, func() {
					ui.TextInput(c, &f.latencyTimeoutMS).Label("单节点超时（毫秒）").Width(120).Height(32).Placeholder("5000")
				})
			})
		})

		ui.Divider(c)
		form.FieldGroup(c, tr(c, "连通性探测地址"), form.FieldGroupOptions{
			Help: tr(c, "供自动策略周期性检验代理链路可用性与往返延迟（HTTP 204）"),
		}, func() {
			ui.Column(c).FillWidth().Gap(6).Children(func() {
				ui.TextInput(c, &f.probeURL).Label("连通性探测地址").FillWidth().Height(32)
				ui.Row(c).Gap(6).Wrap().Children(func() {
					for _, preset := range []struct{ name, url string }{
						{"Gstatic", "https://www.gstatic.com/generate_204"},
						{"Cloudflare", "https://cp.cloudflare.com/generate_204"},
						{"Apple", "http://www.apple.com/library/test/success.html"},
					} {
						if textButton(c, preset.name).Height(24).FontSize(10.5).Clicked() {
							f.probeURL = preset.url
						}
					}
				})
			})
		})

		ui.Divider(c)
		form.FieldGroup(c, tr(c, "日志级别"), form.FieldGroupOptions{
			Help: tr(c, "统一控制内核日志采集，保存后立即生效；日志页只能在此基础上进一步收窄筛选。"),
		}, func() {
			ui.Row(c).Gap(t.Space(2)).AlignItems(ui.Center).Wrap().Children(func() {
				for _, level := range []string{"debug", "info", "warning", "error", "none"} {
					r.choiceButton(c, &f.logLevel, level, logLevelName(level))
				}
			})
		})
	})
}

// section 是带标题的字段区块。
func section(c *ui.Context, title string, body func()) {
	settingsCard(c, "settings", title, nil, body)
}

// choiceButton 是小范围单选行中的一个按钮。
//
// 使用按钮行而非下拉框：必须让所选值直接显示为已选中，而收起状态的下拉框
// 无法做到这一点。对勾重复了边框提示，因此状态不只依赖颜色。
func (r *Root) choiceButton(c *ui.Context, current *string, value, label string) {
	chosen := *current == value

	// 对勾表示“已选中”，因此作为按钮内容的一部分绘制，而不是事后添加：
	// 控件必须自行显示状态，而且仅靠颜色无法让所有人分辨。
	text := label
	if chosen {
		text = "✓ " + label
	}
	opts := []buttonOption{}
	if chosen {
		opts = append(opts, tinted())
	}
	if textButton(c, text, opts...).Height(30).FontSize(11.5).Clicked() {
		*current = value
	}
}

// logLevelName 返回日志级别的中文名称。
func logLevelName(level string) string {
	switch level {
	case "debug":
		return "调试"
	case "info":
		return "信息"
	case "warning":
		return "警告"
	case "error":
		return "错误"
	case "none":
		return "关闭"
	default:
		return level
	}
}

// selfCheckCard 是环境报告：每项检查一行，每行带文字说明，
// 使状态不只依赖颜色。
func (r *Root) selfCheckCard(c *ui.Context, snap app.Snapshot) {
	t := c.Theme()
	w, _ := c.Size()
	if snap.Checks != nil {
		r.checks = snap.Checks
	}

	settingsCard(c, "shield", "环境自检", func() {
		if snap.Checking {
			textButton(c, "检查中…", disabled(), withIcon(lucide.RefreshCw())).Height(26).FontSize(11)
		} else if textButton(c, "运行自检", withIcon(lucide.RefreshCw())).Height(26).FontSize(11).Clicked() {
			r.svc.RunSelfCheck()
		}
	}, func() {
		if len(r.checks) == 0 {
			ui.Text(c, tr(c, "还没有运行过自检。")).
				TextColor(t.TextMuted).FontSize(t.Rem(0.85))
			return
		}

		cols := 1
		if w-r.sidebarWidth() >= 660 {
			cols = 2
		}
		ui.Grid(c).Columns(cols).Gap(10).FillWidth().Children(func() {
			for _, check := range r.checks {
				ui.Row(c).Label("自检项卡片 "+check.Name).FillWidth().MinWidth(0).
					Padding(10, 12).Radius(10).Gap(10).AlignItems(ui.Start).
					Background(t.Background.Alpha(0.45)).Border(1, t.Border.Alpha(0.8)).Children(func() {
					label, colour := checkLabel(check.State, t)
					pillBadge(c, label, colour)
					ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(2).Children(func() {
						ui.Text(c, check.Name).Bold().FontSize(12)
						if check.Detail != "" {
							ui.Text(c, check.Detail).TextColor(t.TextMuted).
								FontSize(11).MaxLines(2).Tooltip(check.Detail)
						}
					})
				})
			}
		})
	})
}

// checkLabel 将检查状态转换为文字和颜色。文字承载含义；
// 颜色只起强化作用。
func checkLabel(state prefs.CheckState, t *ui.Theme) (string, ui.Color) {
	switch state {
	case prefs.CheckOK:
		return "正常", t.Success
	case prefs.CheckWarn:
		return "注意", t.Warning
	case prefs.CheckFail:
		return "失败", t.Danger
	default:
		return string(state), t.TextMuted
	}
}
