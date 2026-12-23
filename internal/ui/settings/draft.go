package settings

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/sbgayhub/vray/internal/app"
	"github.com/sbgayhub/vray/internal/app/prefs"
	"github.com/sbgayhub/vray/internal/app/probe"
	"github.com/sbgayhub/vray/internal/devnet"
	"github.com/sbgayhub/vray/internal/store"
)

// Draft 是设置页面的可编辑副本。
//
// 它采用副本而非实时绑定：页面显示已存储的值，用户编辑草稿，保存时写入。
// 直接编辑快照会让输入到一半的端口进入重连流程。
type Draft struct {
	Checks                []prefs.Check
	Tab                   string
	Search                string
	lookupKey             string
	Pending               bool
	Mode                  string
	Port                  string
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
	LogLevel              string
	ProbeURL              string
	AutoLatency           bool
	LatencyIntervalMin    string
	LatencyConcurrency    string
	LatencyTimeoutMS      string
	CloseTray             bool
	openLogin             bool
	autoRecon             bool
	AutoUpdate            bool
	TrackProcesses        bool
	devNet                devnet.Config
	devNetExtraInput      string
	devNetShell           string
	devNetDetected        []devnet.DetectedNetwork
	devNetProbed          bool
	devNetProbing         bool
	devNetProbeCh         <-chan []devnet.DetectedNetwork
	envCopiedUntil        time.Time
	PathCopiedUntil       time.Time

	// Loaded 表示草稿已填充过一次。此后草稿归用户所有：参见 Sync。
	Loaded bool

	// Result 是最近一次保存的结果，显示在按钮旁边。
	Result string
}

// loadOnce 仅在首次时用快照填充草稿。
//
// 过去只要快照版本变化就会重新同步，这意味着任何状态变化——流量采样、
// 日志行、托盘刷新——都会重置草稿并丢弃用户刚点击的内容。页面上的每个按钮和
// 复选框因此看起来都失效了。从第一帧起，草稿就归用户所有；`Reload` 是重新
// 拉取已存储值的明确方式。
func (f *Draft) loadOnce(snap app.Snapshot) {
	if f.Loaded {
		return
	}
	f.Reload(snap)
}

// Reload 将已存储的值重新拉取到草稿中，并丢弃编辑。
func (f *Draft) Reload(snap app.Snapshot) {
	if f.Tab == "" {
		f.Tab = "general"
	}
	if f.devNetShell == "" {
		f.devNetShell = "powershell"
	}
	f.Mode = snap.Settings.Mode
	if f.Mode == "" {
		f.Mode = "system-proxy"
	}
	f.Port = strconv.Itoa(snap.Settings.MixedPort)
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
	} else {
		f.stealth = prefs.CloneStealth(f.stealth)
	}
	f.dns = snap.Settings.DNS
	if f.dns.Mode == "" {
		f.dns = store.DefaultDNSKernelConfig()
	} else {
		f.dns = prefs.CloneDNS(f.dns)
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
	f.LogLevel = snap.Settings.LogLevel
	f.ProbeURL = snap.Settings.ProbeURL
	f.AutoLatency = snap.Settings.AutoLatencyTest
	intervalMin := snap.Settings.LatencyIntervalMinutes
	if intervalMin <= 0 {
		intervalMin = store.DefaultLatencyIntervalMinutes
	}
	f.LatencyIntervalMin = strconv.Itoa(intervalMin)
	f.LatencyConcurrency = strconv.Itoa(snap.Settings.LatencyConcurrency)
	f.LatencyTimeoutMS = strconv.Itoa(snap.Settings.LatencyTimeoutMS)
	f.CloseTray = snap.Settings.CloseToTray
	f.openLogin = snap.Settings.OpenAtLogin
	f.autoRecon = snap.Settings.AutoReconnect
	f.AutoUpdate = snap.Settings.AutoUpdateChecks
	f.TrackProcesses = snap.Settings.TrackProcesses
	f.devNet = snap.Settings.DevNet
	f.devNet.Extras = append([]string(nil), snap.Settings.DevNet.Extras...)
	f.Loaded = true
}

// View 按服务所需的形式返回草稿。
func (f *Draft) View() prefs.View {
	port, _ := strconv.Atoi(strings.TrimSpace(f.Port))
	latencyIntervalMin, _ := strconv.Atoi(strings.TrimSpace(f.LatencyIntervalMin))
	latencyConcurrency, _ := strconv.Atoi(strings.TrimSpace(f.LatencyConcurrency))
	latencyTimeoutMS, _ := strconv.Atoi(strings.TrimSpace(f.LatencyTimeoutMS))
	dn := f.devNet
	dn.Rebind = dn.Loopback
	dn.Extras = append([]string(nil), f.devNet.Extras...)
	st := prefs.CloneStealth(f.stealth)
	dnsCfg := prefs.CloneDNS(f.dns)
	if n, err := strconv.Atoi(strings.TrimSpace(f.muxConcStr)); err == nil && n > 0 {
		dnsCfg.MuxConcurrency = n
	}
	if n, err := strconv.Atoi(strings.TrimSpace(f.xudpConcStr)); err == nil && n > 0 {
		dnsCfg.XUDPConcurrency = n
	}
	return prefs.View{
		Mode:                   f.Mode,
		MixedPort:              port,
		AllowLAN:               f.allowLAN,
		LANAuth:                f.lanAuth,
		LANUser:                strings.TrimSpace(f.lanUser),
		Tun:                    f.tun,
		Stealth:                st,
		DNS:                    dnsCfg,
		LogLevel:               f.LogLevel,
		ProbeURL:               strings.TrimSpace(f.ProbeURL),
		AutoLatencyTest:        f.AutoLatency,
		LatencyIntervalMinutes: latencyIntervalMin,
		LatencyConcurrency:     latencyConcurrency,
		LatencyTimeoutMS:       latencyTimeoutMS,
		CloseToTray:            f.CloseTray,
		OpenAtLogin:            f.openLogin,
		AutoReconnect:          f.autoRecon,
		AutoUpdateChecks:       f.AutoUpdate,
		TrackProcesses:         f.TrackProcesses,
		DevNet:                 dn,
	}
}

func (f *Draft) FirstProblem() string {
	if p := f.PortProblem(); p != "" {
		return p
	}
	if p := f.LatencyIntervalProblem(); p != "" {
		return p
	}
	if p := f.LatencyConcurrencyProblem(); p != "" {
		return p
	}
	if p := f.LatencyTimeoutProblem(); p != "" {
		return p
	}
	return ""
}

func (f *Draft) IsDirty(snap app.Snapshot) bool {
	if !f.Loaded {
		return false
	}
	if f.FirstProblem() != "" {
		return true
	}
	cur := f.View()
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
	if !prefs.StealthEqual(cur.Stealth, saved.Stealth) || !prefs.DNSEqual(cur.DNS, saved.DNS) {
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

// PortProblem 在端口可用时返回 ""。
func (f *Draft) PortProblem() string {
	raw := strings.TrimSpace(f.Port)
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

// LatencyIntervalProblem 在自动测速间隔分钟数可用时返回 ""。
func (f *Draft) LatencyIntervalProblem() string {
	raw := strings.TrimSpace(f.LatencyIntervalMin)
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

// LatencyConcurrencyProblem 在并发数量可用时返回 ""。
func (f *Draft) LatencyConcurrencyProblem() string {
	raw := strings.TrimSpace(f.LatencyConcurrency)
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

// LatencyTimeoutProblem 在超时毫秒数可用时返回 ""。
func (f *Draft) LatencyTimeoutProblem() string {
	raw := strings.TrimSpace(f.LatencyTimeoutMS)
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

// Sync 在固定页面标题绘制保存和取消操作之前，
// 更新草稿的待保存结果。
func (f *Draft) Sync(snap app.Snapshot) {
	f.loadOnce(snap)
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
	if f.Pending && !snap.SettingsSaving {
		f.Pending = false
		f.Result = "已保存"
		if snap.SettingsError != "" {
			f.Result = snap.SettingsError
		}
	}
}

func (f *Draft) Save(svc *app.Service) {
	if f.Pending || f.FirstProblem() != "" {
		return
	}
	svc.SaveSettings(f.View())
	f.Pending = true
	f.Result = ""
}

func (f *Draft) ShowCard(tabID string, keywords string) bool {
	q := strings.ToLower(strings.TrimSpace(f.Search))
	if q == "" {
		if f.Tab == "" {
			return tabID == "general"
		}
		return f.Tab == tabID
	}
	return strings.Contains(strings.ToLower(keywords), q)
}
