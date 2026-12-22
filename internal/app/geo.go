package app

import (
	"net/http"

	"github.com/sbgayhub/vray/internal/diag"
	"github.com/sbgayhub/vray/internal/geo"
	"github.com/sbgayhub/vray/internal/stealth"
)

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
