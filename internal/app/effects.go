package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"

	"github.com/sbgayhub/vray/internal/core/effects"
	"github.com/sbgayhub/vray/internal/devnet"
	"github.com/sbgayhub/vray/internal/sysproxy"
)

// Effects 是 vRay 记录系统变更的地方。
//
// 三层崩溃补偿都经由这里：
//
//  1. 断开连接时在停止内核前撤销已记录的效果；
//  2. 外壳在退出钩子里调用 RestoreEffects；
//  3. 启动时执行 RecoverEffects，这是能扛住进程被杀的最后防线。
//
// 日志按需打开，从不改系统设置的服务就不会碰磁盘。

// Effects 返回效果日志，首次使用时打开。
//
// 无法读取的日志由日志自身隔离，并在这里报告一次；服务保留一个可用的
// （空的）日志，应用照常运行。
func (s *Service) Effects() *effects.Journal {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.effectsLocked()
}

// effectsLocked 在日志尚未打开时打开它。调用方持有 mu。
func (s *Service) effectsLocked() *effects.Journal {
	if s.effectsJournal != nil {
		return s.effectsJournal
	}
	j, entries, err := effects.Open(s.paths.Effects())
	if err != nil {
		// 只报告，不终止：日志读不出来只值得警告，不值得拒绝启动代理。
		slog.Warn("读取系统变更日志失败", "错误", err)
	}
	s.effectsJournal = j
	if len(entries) > 0 {
		slog.Warn("系统变更日志中存在未还原的条目", "数量", len(entries))
	}
	return j
}

// restorer 是本构建撤销一条日志记录的方式。
//
// 绝不通过执行命令字符串来还原：携带 shell 命令的日志一旦被缺陷或恶意
// 文件写入就会被执行。每种变更都有各自的类型化撤销。
func (s *Service) restorer() effects.Restorer {
	return func(e effects.Entry) error {
		switch e.Kind {
		case effects.KindSystemProxy:
			return s.systemProxy.Restore(e)
		case effects.KindDNS:
			return s.dns.Restore(e)
		case effects.KindRoute, effects.KindTun:
			// 路由和设备随 tun 接口消失而移除，Stop() 正是这么做的；
			// 这里没有剩余工作。
			return nil
		default:
			// 日志在打开时会拒绝未知类型，因此实际到不了这里；返回 nil
			// 是为了让一条意外记录不阻塞其余恢复。
			return nil
		}
	}
}

// RecoverEffects 是启动自检：若上次运行留下了系统变更，现在撤销。
//
// 它返回已还原的记录，让外壳能告诉用户发生过什么。悄悄把别人的代理
// 设置改回去比崩溃本身更糟：用户将无从知道网络为何变化。
func (s *Service) RecoverEffects() ([]effects.Entry, error) {
	s.mu.Lock()
	j := s.effectsLocked()
	entries := j.Entries()
	if len(entries) == 0 {
		s.mu.Unlock()
		return nil, nil
	}
	err := j.RestoreAll(s.restorer())
	s.mu.Unlock()
	if len(entries) > 0 {
		s.state.Update(func(sn *Snapshot) {
			sn.Recovered = len(entries)
		})
	}
	return entries, err
}

// RestoreEffects 撤销全部已记录的变更，可重复执行。
func (s *Service) RestoreEffects() error {
	s.mu.Lock()
	j := s.effectsLocked()
	s.mu.Unlock()
	return j.RestoreAll(s.restorer())
}

// SaveLoginItem 记录用户的开机自启选择并立即应用。
func (s *Service) SaveLoginItem(on bool) {
	go func() {
		s.mu.Lock()
		defer s.mu.Unlock()

		if s.loginSetter != nil {
			if err := s.loginSetter(on); err != nil {
				s.setProblem("LOGIN_ITEM_FAILED", "设置开机自启失败", err)
				return
			}
		}
		d, err := s.store.Load()
		if err != nil {
			s.setProblem("STORE_ERROR", "读取配置失败", err)
			return
		}
		d.Settings.OpenAtLogin = on
		if err := s.store.SetSettings(d.Settings); err != nil {
			s.setProblem("STORE_ERROR", "保存设置失败", err)
			return
		}
		if err := s.Load(); err != nil {
			s.setProblem("STORE_ERROR", "读取配置失败", err)
		}
	}()
}

// proxyLayer 是效果日志中的系统代理部分。
//
// 它是唯一写入本机代理设置的地方，并且总是先记录：在“已记录”与“已变更”
// 之间崩溃会留下一条还原未发生变更的条目（无害）；反过来则会留下无人
// 知晓的代理——这正是整套机制要避免的故障。
type proxyLayer struct {
	backend sysproxy.Backend
}

// NewProxyLayer 在代理后端之上返回一层。应用使用平台实现；测试传入假实现。
func NewProxyLayer(b sysproxy.Backend) EffectLayer { return &proxyLayer{backend: b} }

// Enable 为给定本地端口开启系统代理。
func (p *proxyLayer) Enable(set sysproxy.Settings) (effects.Entry, error) {
	// 先捕获当前状态：它既是日志需要的备份，也是还原时要放回去的内容。
	before, err := p.backend.Current()
	if err != nil {
		return effects.Entry{}, fmt.Errorf("读取当前系统代理失败：%w", err)
	}
	backup, err := json.Marshal(before)
	if err != nil {
		return effects.Entry{}, err
	}
	entry := effects.Entry{
		Kind:   effects.KindSystemProxy,
		Target: fmt.Sprintf("%s:%d", set.Host, set.Port),
		Backup: string(backup),
	}
	if _, err := p.backend.Enable(set); err != nil {
		return entry, fmt.Errorf("启用系统代理失败：%w", err)
	}
	return entry, nil
}

// Restore 实现 EffectLayer。
func (p *proxyLayer) Restore(e effects.Entry) error {
	if e.Kind != effects.KindSystemProxy {
		return fmt.Errorf("代理层收到无法还原的条目类型 %s", e.Kind)
	}
	// 开机自启条目不是代理变更；应用自行处理它们，只是为了共用一份日志
	// 才归到本类型下。
	if e.Target == "login-item" {
		return nil
	}
	if e.Backup == "" {
		// 没有捕获任何内容，也就没有东西要放回。在这里报错会让该条目
		// 永远卡在日志里。
		return nil
	}
	var prev sysproxy.Previous
	if err := json.Unmarshal([]byte(e.Backup), &prev); err != nil {
		return fmt.Errorf("副作用日志中的系统代理备份无法读取：%w", err)
	}
	if err := p.backend.Restore(prev); err != nil {
		return fmt.Errorf("还原系统代理失败：%w", err)
	}
	return nil
}

// ApplySystemProxy 开启系统代理并记录到日志。
//
// 只由显式的用户操作调用（在系统代理模式下连接），绝不从每帧绘制中调用。
func (s *Service) ApplySystemProxy(host string, port int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	layer, ok := s.systemProxy.(*proxyLayer)

	if !ok {
		// 没有平台层：无需变更，也无需失败。
		return nil
	}
	return s.applySystemProxyLocked(layer, host, port)
}

// applySystemProxyLocked 是供已持有 mu 的调用方使用的 ApplySystemProxy
// （connect 通过 connectLocked 持有）。
//
// 它本身绝不能获取 mu，否则连接路径会自锁。
func (s *Service) applySystemProxyLocked(layer *proxyLayer, host string, port int) error {
	j := s.effectsLocked()
	bypass := sysproxy.BypassDefault
	if d, err := s.store.Load(); err == nil && d.Settings.DevNet != nil && d.Settings.DevNet.Enabled {
		customNICs := devnet.CustomInterfacesFromExtras(d.Settings.DevNet.Extras)
		plan := devnet.Compile(*d.Settings.DevNet, devnet.ProbeLocal(customNICs...))
		bypass = devnet.WinINETBypass(sysproxy.BypassDefault, plan)
	}
	entry, err := layer.Enable(sysproxy.Settings{
		Host: host, Port: port, Bypass: bypass,
	})
	if err != nil {
		return err
	}
	// 这次在变更之后记录，因为只有读取当前状态后才有备份——enable 调用
	// 负责读取。两者之间的窗口只是一次注册表写入的时长。
	if err := j.Record(entry); err != nil {
		// 变更已应用但未能记入日志：撤销它，而不是留下一个崩溃后会
		// 被困住的代理。
		_ = layer.Restore(entry)
		return fmt.Errorf("记录系统代理变更失败：%w", err)
	}
	return nil
}

// SystemProxyEnabled 报告系统代理当前是否指向 vRay 的本地端口。
//
// 它读取实际状态而不是依赖记忆，因此在 Windows 设置中手动关闭代理的用户
// 看到的是真相，而不是过期的勾选状态。
func (s *Service) SystemProxyEnabled() bool {
	s.mu.Lock()
	layer, ok := s.systemProxy.(*proxyLayer)
	s.mu.Unlock()
	if !ok {
		return false
	}
	cur, err := layer.backend.Current()
	if err != nil {
		return false
	}
	return cur.Enabled
}

// ErrNoSystemProxy 表示当前平台不允许 vRay 设置系统代理。
var ErrNoSystemProxy = errors.New("当前平台不支持设置系统代理")
