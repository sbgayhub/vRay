package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sbgayhub/vray/internal/app/prefs"
	"github.com/sbgayhub/vray/internal/app/probe"
	"github.com/sbgayhub/vray/internal/app/telemetry"
	"github.com/sbgayhub/vray/internal/app/updates"
	xcore "github.com/sbgayhub/vray/internal/core"
	"github.com/sbgayhub/vray/internal/core/apiclient"
	"github.com/sbgayhub/vray/internal/core/configgen"
	"github.com/sbgayhub/vray/internal/core/effects"
	"github.com/sbgayhub/vray/internal/diag"
	"github.com/sbgayhub/vray/internal/geo"
	"github.com/sbgayhub/vray/internal/paths"
	"github.com/sbgayhub/vray/internal/secrets"
	"github.com/sbgayhub/vray/internal/store"
)

// Engine 是服务所需的内核能力；真实实现是 internal/core.Engine，
// 测试用假实现替换。
type Engine interface {
	Start(cfg []byte) error
	Stop() error
	Running() bool
}

// Service 是视图调用的对象。所有方法立即返回；工作在 goroutine 中执行，
// 结果写入 State。
type Service struct {
	policyCounterNodes map[string]string
	dashboardMu        sync.Mutex
	dashboardBusy      bool
	memoryRelease      chan struct{}
	dnsCancel          context.CancelFunc
	addresses          map[string]string
	noResolve          bool
	inspectCancel      context.CancelFunc
	batchInspectCancel context.CancelFunc
	inspectGeneration  uint64
	ipRetryAt          time.Time
	ipFallbackRetryAt  time.Time
	ipEndpoint         string
	nodeClient         nodeClientFactory
	downloadCancel     context.CancelFunc
	downloadGeneration uint64
	downloadEndpoint   string
	downloadLimits     downloadLimits
	updateMu           sync.Mutex
	updateBackend      updates.Backend
	updateRelease      *updates.Release
	updateBusy         bool
	updateRootContext  context.Context
	updateScheduleOnce sync.Once
	lastAutoUpdateDate string
	postConsentOnce    sync.Once
	postConsentStart   func()
	dataRootBusy       atomic.Bool
	trafficDirty       atomic.Bool
	state              *State
	store              store.Store
	secrets            secrets.Keeper
	engine             Engine
	paths              paths.Paths

	// logs 非空时是日志页读取的缓冲。使用接口是为了让测试无需启动内核
	// 也能提供自己的实现。
	logs LogSource

	// mu 串行化连接/断开，避免两次点击交错。
	mu sync.Mutex
	// viewMu 只保护帧使用的指针，独立于 mu 下缓慢的内核操作。
	viewMu sync.RWMutex

	// apiPort 与 dnsPort 是本地辅助入站的端口。零值表示“连接时选一个
	// 空闲端口”；测试会显式设置。
	apiPort int
	dnsPort int

	// geo 下载 Xray 数据文件；不需要它的测试中为 nil。
	geo *geo.Downloader

	// stats 与 sampler 驱动流量图。stats 在客户端挂载前保持 nil，因此
	// 没有统计源的连接只显示零流量；sampler 每次连接重建，因为它的
	// 基线必须在每次内核启动时从零开始。
	stats   telemetry.StatsSource
	sampler *telemetry.Sampler
	// 只有本服务创建的客户端会随连接关闭。注入的计数源仍归调用方所有。
	statsClient      *apiclient.Client
	statsOwnedEngine bool
	windowHidden     atomic.Bool

	// noRealStats 阻止服务创建自己的 API 客户端。测试会设置它，
	// 因为假内核从不启动 API 入站。
	noRealStats bool

	// prober 测量节点延迟，供列表的测速按钮使用。首次使用时创建，
	// 因此从不测速的服务不会持有 goroutine。
	prober *probe.Runner

	// effectsJournal 记录我们对系统所做的变更；需要前为 nil。
	effectsJournal *effects.Journal

	// systemProxy 与 dns 是平台层。使用接口是为了让测试无需改动本机
	// 设置也能驱动副作用日志。
	systemProxy EffectLayer
	dns         EffectLayer

	// loginSetter 应用开机自启选择；不需要它的测试中为 nil。
	loginSetter func(bool) error

	// httpClient 用于抓取订阅。共享一个客户端以复用连接池；测试可
	// 指向自己的服务器。
	httpClient *http.Client
}

// EffectLayer 是一类可撤销的系统变更，例如系统代理或 DNS 设置。
//
// 服务从不执行日志中的命令字符串：变更通过对应类型的类型化方法还原，
// 因此缺陷或其他程序写入的日志文件无法让 vRay 执行任何命令。
type EffectLayer interface {
	// Restore 撤销一条已记录的变更。
	Restore(effects.Entry) error
}

// noEffect 是平台无事可做时使用的层。
type noEffect struct{}

// Restore 什么也不做。
func (noEffect) Restore(effects.Entry) error { return nil }

// New 在真实依赖之上构建服务。
func New(st *State, storer store.Store, keeper secrets.Keeper, engine Engine, p paths.Paths) *Service {
	return &Service{
		state: st, store: storer, secrets: keeper, engine: engine, paths: p,
		// 默认使用什么都不做的层：没有平台层时服务不能在还原时 panic，
		// 外壳会在首次连接前换成真实实现。
		systemProxy: noEffect{},
		dns:         noEffect{},
		// 抓取订阅共享一个客户端：每次新建会丢掉连接池，多抓一次就多
		// 一轮 TLS 握手。测试可以替换成指向自己服务器的客户端。
		httpClient: &http.Client{Timeout: subscriptionTimeout},
	}
}

// AttachEffectLayers 安装负责还原系统变更的平台层。
func (s *Service) AttachEffectLayers(systemProxy, dns EffectLayer) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if systemProxy != nil {
		s.systemProxy = systemProxy
	}
	if dns != nil {
		s.dns = dns
	}
}

// AttachLoginSetter 安装应用开机自启选择的函数。
func (s *Service) AttachLoginSetter(fn func(bool) error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loginSetter = fn
}

// State 暴露状态，供外壳挂接失效通知。
func (s *Service) State() *State { return s.state }

// runAsync 在后台 goroutine 中执行 fn，返回的通道在 fn 结束后关闭。
//
// 各个 SaveXxx/SetXxx 都以完成信号告知 UI 操作结束，这里是那份共用样板。
func (s *Service) runAsync(fn func()) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		fn()
	}()
	return done
}

// Load 把数据库读入状态。启动时调用一次。
func (s *Service) Load() error {
	d, err := s.store.Load()
	if err != nil {
		return err
	}
	views := make([]ProfileView, 0, len(d.Profiles))
	names := make(map[string]string, len(d.Sources))
	for _, src := range d.Sources {
		names[src.ID] = src.Name
	}
	counts := make(map[string]int, len(d.Sources))
	for _, p := range d.Profiles {
		view := viewOf(p)
		s.viewMu.RLock()
		view.IP = s.addresses[p.Address]
		s.viewMu.RUnlock()
		view.SourceName = names[p.SourceID]
		if view.SourceName == "" {
			view.SourceName = "手动导入"
		}
		views = append(views, view)
		counts[p.SourceID]++
	}
	sources := make([]SourceView, 0, len(d.Sources))
	for _, src := range d.Sources {
		// 节点数量在这里统计，而不是读订阅记录：逐个删除过节点的订阅
		// 否则会继续声称拥有已不存在的节点。
		sources = append(sources, SourceView{
			Host:   src.Host,
			Upload: src.Upload, Download: src.Download, Total: src.Total,
			ExpireAt: src.ExpireAt, LastFetchedAt: src.LastFetchedAt,
			IntervalMinutes: src.IntervalMinutes,
			FetchMode:       src.FetchMode,
			ExcludeRegex:    src.ExcludeRegex,
			IncludeRegex:    src.IncludeRegex,
			FilteredCount:   src.FilteredCount,
			AutoProbe:       src.AutoProbe,
			AutoExit:        src.AutoExit,
			ID:              src.ID, Name: src.Name, Enabled: src.Enabled,
			NodeCount: counts[src.ID], LastError: src.LastError,
		})
	}

	consentRequired := d.Settings.TermsAcceptedVersion < store.LegalVersion
	s.state.Update(func(sn *Snapshot) {
		sn.Groups = append([]store.PolicyGroup(nil), d.Groups...)
		if sn.Usage == nil {
			sn.Usage = make(map[string]store.Transfer, len(d.Usage))
			for id, usage := range d.Usage {
				sn.Usage[id] = usage
			}
		}
		sn.Profiles = views
		details := make(map[string]IPDetails, len(d.NodeDetails))
		for _, view := range views {
			info, saved := d.NodeDetails[view.ID]
			previous, inSession := sn.NodeDetails[view.ID]
			if !saved && !inSession {
				continue
			}
			loaded := ipDetailsFromStore(info)
			loaded.Address, loaded.revision = view.Address, view.revision
			if previous.revision.Equal(view.revision) {
				loaded.Loading, loaded.Error, loaded.request = previous.Loading, previous.Error, previous.request
			}
			details[view.ID] = loaded
		}
		sn.NodeDetails = details
		speeds := make(map[string]DownloadTest, len(d.NodeSpeeds))
		for _, view := range views {
			stored, saved := d.NodeSpeeds[view.ID]
			previous, inSession := sn.NodeSpeeds[view.ID]
			if !saved && !inSession {
				continue
			}
			loaded := DownloadTest{DownloadSpeed: stored, revision: view.revision}
			if previous.revision.Equal(view.revision) {
				loaded.Running, loaded.Error, loaded.request = previous.Running, previous.Error, previous.request
				loaded.CurrentBytes, loaded.CurrentBytesPerSecond = previous.CurrentBytes, previous.CurrentBytesPerSecond
			}
			speeds[view.ID] = loaded
		}
		sn.NodeSpeeds = speeds
		for i := range sources {
			for _, previous := range sn.Sources {
				if previous.ID == sources[i].ID {
					sources[i].Updating = previous.Updating
					break
				}
			}
		}
		sn.Sources = sources
		sn.Rules = ruleViews(d.Rules)
		sn.Settings = prefs.FromStore(d.Settings)
		sn.ConsentRequired = consentRequired
		sn.Mode = d.Settings.Mode
		if sn.Phase != PhaseConnected || sn.Active == "" {
			sn.Active = d.Settings.ActiveProfile
		}
		sn.DataRoot = s.paths.Root
		sn.DataRootDefault = s.paths.DefaultRoot
		sn.DataRootEditable = s.paths.Editable()
		sn.DataRootNotice = dataRootNotice(s.paths)
		sn.GeoReady = s.paths.HasGeoData()
		if ver, ok := s.engine.(interface{ Version() string }); ok && ver.Version() != "" {
			sn.CoreVer = ver.Version()
		}
	})
	if len(d.LatencyHistory) > 0 {
		s.Prober().SeedHistory(d.LatencyHistory)
	}
	if !s.noResolve && !consentRequired {
		s.resolveProfiles(views)
	}
	s.configureLogLevel(d.Settings.LogLevel)
	s.configureProcessTracking(d.Settings.TrackProcesses)
	return nil
}

// Toggle 空闲时连接、否则断开：首页只有一个按钮。
func (s *Service) Toggle() {
	if s.state.Snapshot().Phase == PhaseConnected {
		s.Disconnect()
		return
	}
	s.Connect("")
}

// Connect 用指定节点（或当前节点）启动内核。
//
// 它立即返回。结果以 PhaseConnected 或 PhaseFailed + Problem 出现在 State 中。
func (s *Service) Connect(profileID string) {
	go func() {
		s.mu.Lock()
		defer s.mu.Unlock()

		// 双击或重放请求：连接中或已连接时忽略。否则第二次 Start 会被
		// 内核拒绝（已在运行），把正常运行的隧道报告成 CORE_START_FAILED，
		// 阶段翻成 Failed。
		switch s.state.Snapshot().Phase {
		case PhaseConnected, PhaseConnecting:
			return
		}

		s.state.SetPhase(PhaseConnecting, nil)

		if err := s.connectLocked(profileID); err != nil {
			slog.Error("连接节点失败", "错误", err)
		}
	}()
}

// connectLocked 执行实际工作；调用方持有 mu。
func (s *Service) connectLocked(profileID string) error {
	d, err := s.store.Load()
	if err != nil {
		s.fail("STORE_ERROR", "读取配置失败", err)
		return err
	}
	if check, ok := s.engine.(interface{ CheckMode(string) error }); ok {
		if err := check.CheckMode(d.Settings.Mode); err != nil {
			s.fail("TUN_UNAVAILABLE", err.Error(), nil)
			return err
		}
	}

	if profileID == "" {
		profileID = d.Settings.ActiveProfile
	}
	if profileID == "" && len(d.Profiles) > 0 {
		profileID = d.Profiles[0].ID
	}
	if profileID == "" {
		s.fail("NO_PROFILE", "还没有节点", nil)
		return fmt.Errorf("没有可连接的节点")
	}

	var prof *store.Profile
	for i := range d.Profiles {
		if d.Profiles[i].ID == profileID {
			prof = &d.Profiles[i]
			break
		}
	}
	if prof == nil {
		s.fail("NO_PROFILE", "找不到该节点", nil)
		return fmt.Errorf("找不到节点 %s", profileID)
	}

	secret, err := s.secretOfForOutbound(*prof)
	if err != nil {
		s.fail("SECRET_MISSING", "节点缺少凭据", err)
		return err
	}

	in := s.buildInputWithRules(*prof, secret, d.Settings, d.Rules)
	needsPolicyEngine := d.Settings.ActiveGroup != ""
	if !needsPolicyEngine {
		for _, r := range in.Rules {
			if strings.HasPrefix(r.Outbound, configgen.PolicyTargetPrefix) || strings.HasPrefix(r.Outbound, configgen.NodeTargetPrefix) {
				needsPolicyEngine = true
				break
			}
		}
	}
	if needsPolicyEngine && d.Settings.RoutingMode != "direct" {
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		err = s.preparePolicyInput(ctx, &in, d)
		cancel()
		if err != nil {
			s.fail("POLICY_INVALID", "策略组无法使用", err)
			return err
		}
	} else if provider, ok := s.engine.(interface {
		PrepareNode(context.Context, configgen.Outbound) (configgen.Outbound, error)
	}); ok {
		if d.Settings.EffectiveStealth().NoStdTLSProbe {
			if in.Active.AllowInsecure && in.Active.Security != "reality" && in.Active.PinnedPeerCertSHA256 == "" {
				err = fmt.Errorf("已禁止使用 Go 标准 TLS 探针获取自签证书指纹，请先手动配置证书指纹或关闭限制")
				s.fail("NODE_TLS_FAILED", "已禁止标准 TLS 预握手取证", err)
				return err
			}
		} else {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			in.Active, err = provider.PrepareNode(ctx, in.Active)
			cancel()
			if err != nil {
				s.fail("NODE_TLS_FAILED", "无法读取节点服务器证书", err)
				return err
			}
		}
	}
	cfg, diags, err := configgen.Build(in)
	if err != nil {
		msg := "配置无效"
		if len(diags) > 0 {
			msg = diags[0].Message
		}
		s.fail("CONFIG_INVALID", msg, err)
		return err
	}

	if err := s.engine.Start(s.prepareConfig(cfg)); err != nil {
		s.fail("CORE_START_FAILED", "内核启动失败", err)
		return err
	}
	s.policyCounterNodes = map[string]string{}
	if len(in.PolicyNodes) > 0 && in.Settings.RoutingMode != "direct" {
		for _, node := range in.PolicyNodes {
			s.policyCounterNodes[configgen.PolicyNodePrefix+node.ID] = node.ID
		}
		if in.ActivePolicy == "" && profileID != "" {
			s.policyCounterNodes[configgen.TagProxy] = profileID
		}
	}
	if monitor, ok := s.engine.(interface{ SetConnectionNode(string, string) }); ok {
		monitor.SetConnectionNode(prof.Name, string(prof.Protocol))
	}

	// 只有在系统代理模式下、且内核启动后，才把系统代理指向混合入站：
	// 指向一个无人监听的端口会在变更期间中断浏览器。
	//
	// 这里的失败只报告，不让连接失败：内核已在运行；即使操作系统拒绝
	// 修改代理设置，用户仍可手动把浏览器设为 127.0.0.1:端口。
	if d.Settings.Mode == "system-proxy" {
		if layer, ok := s.systemProxy.(*proxyLayer); ok {
			if err := s.applySystemProxyLocked(layer, "127.0.0.1", d.Settings.MixedPort); err != nil {
				slog.Error("应用系统代理失败", "错误", err)
			}
		}
	}

	s.state.Update(func(sn *Snapshot) {
		sn.Phase = PhaseConnected
		sn.Since = time.Now()
		sn.Active = profileID
		sn.Problem = nil
		sn.Traffic = Traffic{}
		sn.History = nil
	})

	// API 入站此时已监听，可以读取计数。先前挂载的统计源（测试中的假实现）
	// 保留；否则为本次连接创建真实客户端。
	if s.stats == nil && !s.noRealStats {
		s.attachRealStatsLocked()
	}
	s.startSamplingLocked()
	return nil
}

// Disconnect 停止内核并清空计数。
func (s *Service) Disconnect() {
	go func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		_ = s.disconnectLocked()
	}()
}

// disconnectLocked 在停止内嵌内核前还原系统设置。调用方持有 mu，
// 包括因路由变更而重启时。
func (s *Service) disconnectLocked() error {
	// 空闲时无事可做：重复的断开请求不应把阶段翻转成 Disconnecting，
	// 也不应再次执行还原。内核运行中时阶段必然不是 Idle，因此这里
	// 不会漏掉真实的断开。
	if s.state.Snapshot().Phase == PhaseIdle {
		return nil
	}

	// 在内核停止前停止采样，否则下一次读取会打到已关闭的端口，
	// UI 会把旧速率当成当前值。
	s.stopSamplingLocked()
	s.closeStatsLocked()

	// 在内核停止之前撤销系统变更（计划 S9：先还原副作用再 Close）。
	// 顺序很重要：还原后的 DNS 与代理在恢复期间仍必须有可指向的对象；
	// 半还原且内核已消失，正是“既没网也没代理”的状态。
	if err := s.effectsLocked().RestoreAll(s.restorer()); err != nil {
		slog.Error("断开时还原系统变更失败", "错误", err)
	}

	s.state.SetPhase(PhaseDisconnecting, nil)
	if err := s.engine.Stop(); err != nil {
		s.fail("CORE_STOP_FAILED", "内核停止失败", err)
		return err
	}
	s.state.Update(func(sn *Snapshot) {
		sn.Phase = PhaseIdle
		sn.Problem = nil
		sn.Traffic = Traffic{}
	})
	return nil
}

// reconnectLocked 断开并重新连接当前活动节点；调用方必须持有 mu。
func (s *Service) reconnectLocked() error {
	active := s.state.Snapshot().Active
	if err := s.disconnectLocked(); err != nil {
		return err
	}
	s.state.SetPhase(PhaseConnecting, nil)
	return s.connectLocked(active)
}

// secretOf 从凭据保管器读回节点凭据。
func (s *Service) secretOf(p store.Profile) (string, error) {
	if p.SecretRef == "" {
		return "", fmt.Errorf("节点 %s 缺少凭据", p.ID)
	}
	raw, err := s.secrets.Get(p.SecretRef)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

// secretOfForOutbound 允许无认证的 SOCKS/HTTP/MASQUE 节点在 SecretRef 为空时返回空凭据。
func (s *Service) secretOfForOutbound(p store.Profile) (string, error) {
	if p.SecretRef == "" {
		switch strings.ToLower(string(p.Protocol)) {
		case "socks", "http", "masque":
			return "", nil
		}
	}
	return s.secretOf(p)
}

// SetActive 记录连接按钮使用的节点。
func (s *Service) SetActive(id string) <-chan struct{} {
	return s.runAsync(func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		d, err := s.store.Load()
		if err != nil {
			return
		}
		d.Settings.ActiveProfile = id
		d.Settings.ActiveGroup = ""
		if err := s.store.SetSettings(d.Settings); err != nil {
			slog.Error("保存选中节点失败", "错误", err)
			return
		}
		s.state.Update(func(sn *Snapshot) { sn.Active = id; sn.Settings.ActiveGroup = "" })
	})
}

// SetMode 在系统代理与 TUN 之间切换，必要时重连。
func (s *Service) SetMode(mode string) {
	go func() {
		if s.saveMode(mode) {
			s.Disconnect()
			waitFor(s.state, PhaseIdle, 5*time.Second)
			s.Connect("")
		}
	}()
}

// saveMode 与设置保存、节点变更共用读-改-写锁。先返回再重连，
// 因为重连需要同一把操作锁。
func (s *Service) saveMode(mode string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch mode {
	case "system-proxy", "local-proxy", "tun":
	default:
		s.setProblem("SETTINGS_INVALID", "不支持的代理模式", nil)
		return false
	}
	d, err := s.store.Load()
	if err != nil {
		s.setProblem("STORE_ERROR", "读取配置失败", err)
		return false
	}
	d.Settings.Mode = mode
	if err := s.store.SetSettings(d.Settings); err != nil {
		s.setProblem("STORE_ERROR", "保存模式失败", err)
		return false
	}
	s.state.Update(func(sn *Snapshot) {
		sn.Mode = mode
		sn.Settings.Mode = mode
	})
	return s.state.Snapshot().Phase == PhaseConnected
}

// fail 在状态中记录一个问题。
func (s *Service) fail(code, message string, cause error) {
	p := &Problem{Code: code, Message: message}
	if cause != nil {
		p.Detail = cause.Error()
	}
	s.state.SetPhase(PhaseFailed, p)
}

// waitFor 阻塞到状态到达指定阶段或超时。
func waitFor(st *State, phase Phase, timeout time.Duration) {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if st.Snapshot().Phase == phase {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// newID 返回 128 位随机标识的十六进制字符串。
func newID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("id-%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b[:])
}

var _ Engine = (*xcore.Engine)(nil)

// setProblem 记录问题但不改变连接阶段：这些操作发生时内核可能正在运行，
// 切到 Failed 会错误地暗示隧道已断开。
func (s *Service) setProblem(code, message string, cause error) {
	p := &Problem{Code: code, Message: message}
	if cause != nil {
		p.Detail = diag.TrimDetail(cause.Error())
	}
	s.state.Update(func(sn *Snapshot) { sn.Problem = p })
}
