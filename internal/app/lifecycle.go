package app

import (
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/sbgayhub/vray/internal/diag"
	"github.com/sbgayhub/vray/internal/geo"
	"github.com/sbgayhub/vray/internal/paths"
	"github.com/sbgayhub/vray/internal/stealth"
	"github.com/sbgayhub/vray/internal/store"
)

// SetPostConsentStart 注册同意后可能访问网络的一次性工作。外壳在显示首帧
// 之前安装它，因此接受条款后能启动与正常启动相同的工作。
func (s *Service) SetPostConsentStart(fn func()) {
	s.mu.Lock()
	s.postConsentStart = fn
	s.mu.Unlock()
}

// StartPostConsent 恰好执行一次同意后的启动工作。用户接受首次运行对话框
// 时，调度器会再次调用它。
func (s *Service) StartPostConsent() {
	if s.state.Snapshot().ConsentRequired {
		return
	}
	s.postConsentOnce.Do(func() {
		s.mu.Lock()
		fn := s.postConsentStart
		s.mu.Unlock()
		if fn != nil {
			fn()
		}
	})
}

// AcceptTerms 保存当前法律条款版本。在原子写入设置成功之前，
// ConsentRequired 保持为 true。
func (s *Service) AcceptTerms() <-chan struct{} {
	return s.runAsync(func() {
		s.mu.Lock()
		d, err := s.store.Load()
		if err != nil {
			s.mu.Unlock()
			s.setProblem("STORE_ERROR", "读取法律协议状态失败", err)
			return
		}
		d.Settings.TermsAcceptedVersion = store.LegalVersion
		d.Settings.TermsAcceptedAt = time.Now()
		if err := s.store.SetSettings(d.Settings); err != nil {
			s.mu.Unlock()
			s.setProblem("STORE_ERROR", "保存法律协议确认失败", err)
			return
		}
		s.mu.Unlock()
		s.state.Update(func(sn *Snapshot) { sn.ConsentRequired = false })
		s.StartPostConsent()
	})
}

// SetDataRoot 记录下一次启动使用的数据目录。
//
// 操作只写入稳定定位文件；应用重启后，路径层会在打开数据库、日志和
// 凭据之前复制旧目录中的文件。这样不会在运行中的存储、日志写入器
// 仍在工作时搬动文件。
func (s *Service) SetDataRoot(target string) <-chan error {
	return s.changeDataRoot(func() error {
		return s.paths.SetCustomRoot(target)
	})
}

// ResetDataRoot 记录下一次启动迁回平台默认数据目录。
func (s *Service) ResetDataRoot() <-chan error {
	return s.changeDataRoot(func() error {
		return s.paths.SetDefaultRoot()
	})
}

// changeDataRoot 串行执行目录变更，并把结果发布到 UI 状态。
func (s *Service) changeDataRoot(change func() error) <-chan error {
	done := make(chan error, 1)
	if !s.dataRootBusy.CompareAndSwap(false, true) {
		err := errors.New("数据目录正在更改，请稍候")
		done <- err
		close(done)
		return done
	}

	s.state.Update(func(sn *Snapshot) {
		sn.DataRootSaving = true
		sn.DataRootError = ""
	})
	go func() {
		defer s.dataRootBusy.Store(false)

		err := change()
		if err != nil {
			slog.Error("保存数据目录设置失败", "错误", err)
			s.state.Update(func(sn *Snapshot) {
				sn.DataRootSaving = false
				sn.DataRootError = err.Error()
			})
			done <- err
			close(done)
			return
		}

		slog.Info("已保存数据目录设置，重启后将迁移现有文件", "原目录", s.paths.Root)
		s.state.Update(func(sn *Snapshot) {
			sn.DataRootSaving = false
			sn.DataRootPending = true
			sn.DataRootError = ""
		})
		done <- nil
		close(done)
	}()
	return done
}

// dataRootNotice 组合固定原因和路径层警告，供设置页直接显示。
func dataRootNotice(p paths.Paths) string {
	notice := p.ChangeDisabledReason()
	if p.Warning == "" {
		return notice
	}
	if notice == "" {
		return p.Warning
	}
	return notice + "；" + p.Warning
}

// AttachGeo 给服务注入 geo 下载器并发布当前下载状态。启动时调用一次；
// 测试可跳过。
func (s *Service) AttachGeo(d *geo.Downloader) {
	s.mu.Lock()
	s.geo = d
	s.mu.Unlock()
	if d == nil {
		return
	}
	d.PrepareRequest = func(req *http.Request) {
		stealth.ApplyHTTPHeaders(req, s.effectiveStealthConfig(), stealth.ScopeGeo)
	}
	d.SetProgress(s.onGeoStatus)
	s.onGeoStatus(d.Status())
}

// EnsureGeo 在文件缺失时启动后台下载。它立即返回：文件到达前应用仍可用。
func (s *Service) EnsureGeo() {
	s.mu.Lock()
	d := s.geo
	s.mu.Unlock()
	if d == nil {
		return
	}
	if d.Present() {
		s.state.Update(func(sn *Snapshot) {
			sn.GeoReady = true
			sn.GeoState = "ready"
			sn.GeoDone, sn.GeoTotal, sn.GeoError = 0, 0, ""
		})
		return
	}
	d.Start()
}

// RetryGeo 取消卡住或失败的下载并重新开始。
func (s *Service) RetryGeo() {
	s.mu.Lock()
	d := s.geo
	s.mu.Unlock()
	if d == nil {
		return
	}
	d.Cancel()
	s.state.Update(func(sn *Snapshot) { sn.GeoError = "" })
	d.Start()
}

// onGeoStatus 把下载器状态同步到 UI 状态。
func (s *Service) onGeoStatus(st geo.Status) {
	s.state.Update(func(sn *Snapshot) {
		sn.GeoState = st.State
		sn.GeoDone, sn.GeoTotal = st.Done, st.Total
		sn.GeoError = geoMessage(st.Err)
		if st.State == "ready" {
			sn.GeoReady = true
		}
	})
}

// geoMessage 把下载错误转换为用户可据以行动的文字。
func geoMessage(err string) string {
	if err == "" {
		return ""
	}
	return "规则库下载失败，将先使用不带 geoip/geosite 的规则（" + diag.TrimDetail(err) + "）"
}
