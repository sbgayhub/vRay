// Package stealth 集中管理 vRay 的抗审查浏览器伪装预设、请求头对齐、
// uTLS 指纹同步、作用域开关、请求头快照与网关风控自检。
//
// 浏览器版本号与 GREASE Sec-CH-UA 复用 xray-core/common/utils 的实时计算结果，
// 避免写死过期版本号，并按请求场景（网页导航 / WebSocket 握手 / XHTTP Fetch）
// 输出符合真实浏览器语义的 Sec-Fetch-* 与 Accept 请求头。
package stealth

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"

	xutils "github.com/xtls/xray-core/common/utils"

	"github.com/sbgayhub/vray/internal/store"
)

// 常用作用域常量。
const (
	ScopeSub       = "sub"
	ScopeProbe     = "probe"
	ScopeSpeed     = "speed"
	ScopeExitIP    = "exitip"
	ScopeGeo       = "geo"
	ScopeTransport = "transport"
)

const (
	defaultAccept         = "text/html,application/xhtml+xml,application/xml;q=0.9,image/avif,image/webp,*/*;q=0.8"
	defaultAcceptLanguage = "zh-CN,zh;q=0.9,en-US;q=0.8,en;q=0.7"
)

// Preset 描述一个浏览器伪装预设及其对应的请求头与 uTLS 指纹。
type Preset struct {
	ID        string
	Label     string
	UserAgent string
	SecCHUA   string
	Platform  string
	Accept    string
	UTLS      string
}

var (
	chromeMajor  = xutils.AnchoredChromeVersion
	firefoxMajor = xutils.AnchoredFirefoxVersion
	safariVer    = xutils.SafariVersion()
	chromeUA     = xutils.ChromeUA
	// xray-core 的 MSEdgeUA 漏掉了 Safari/537.36 与 Edg/ 之间的空格，这里规范补齐。
	edgeUA    = chromeUA + " Edg/" + strconv.Itoa(chromeMajor) + ".0.0.0"
	firefoxUA = xutils.FirefoxUA
	safariUA  = xutils.SafariUA
)

var builtinPresets = []Preset{
	{
		ID:        "chrome-win",
		Label:     fmt.Sprintf("Chrome %d (Windows)", chromeMajor),
		UserAgent: chromeUA,
		SecCHUA:   xutils.ChromeUACH,
		Platform:  "Windows",
		Accept:    "text/html,application/xhtml+xml,application/xml;q=0.9,image/avif,image/webp,image/apng,*/*;q=0.8",
		UTLS:      "chrome",
	},
	{
		ID:        "edge-win",
		Label:     fmt.Sprintf("Edge %d (Windows)", chromeMajor),
		UserAgent: edgeUA,
		SecCHUA:   xutils.MSEdgeUACH,
		Platform:  "Windows",
		Accept:    "text/html,application/xhtml+xml,application/xml;q=0.9,image/avif,image/webp,image/apng,*/*;q=0.8",
		UTLS:      "edge",
	},
	{
		ID:        "firefox-win",
		Label:     fmt.Sprintf("Firefox %s (Windows)", firefoxMajor),
		UserAgent: firefoxUA,
		SecCHUA:   "",
		Platform:  "Windows",
		Accept:    "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8",
		UTLS:      "firefox",
	},
	{
		ID:        "safari-mac",
		Label:     fmt.Sprintf("Safari %s (macOS)", safariVer),
		UserAgent: safariUA,
		SecCHUA:   "",
		Platform:  "macOS",
		Accept:    "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8",
		UTLS:      "safari",
	},
	{
		ID:        "rotate",
		Label:     "主流浏览器轮换",
		UserAgent: "",
		SecCHUA:   "",
		Platform:  "",
		Accept:    defaultAccept,
		// 使用 Xray 官方 "random"（启动时从支持 MLKEM 的现代浏览器指纹池中随机选取），
		// 同时兼容 TLS 与 REALITY 服务端。
		UTLS: "random",
	},
	{
		ID:        "custom",
		Label:     "自定义 User-Agent",
		UserAgent: "",
		SecCHUA:   "",
		Platform:  "Windows",
		Accept:    defaultAccept,
		UTLS:      "chrome",
	},
}

// SupportedFingerprints 返回 Xray 官方 TLSObject / REALITY 推荐的 uTLS 指纹选项列表。
func SupportedFingerprints() []string {
	return []string{"chrome", "firefox", "safari", "edge", "ios", "android", "random", "randomized"}
}

var rotatePool = []string{"chrome-win", "edge-win", "firefox-win", "safari-mac"}

var rotateCounter atomic.Uint64

// Presets 返回所有内置浏览器伪装预设的副本。
func Presets() []Preset {
	out := make([]Preset, len(builtinPresets))
	copy(out, builtinPresets)
	return out
}

// LookupPreset 按 ID 查找预设，未命中时回退到 chrome-win。
func LookupPreset(id string) Preset {
	norm := strings.ToLower(strings.TrimSpace(id))
	for _, p := range builtinPresets {
		if p.ID == norm {
			return p
		}
	}
	return builtinPresets[0]
}

// resolveEffectivePreset 将配置解析为本次请求实际使用的具体预设与 UA。
func resolveEffectivePreset(cfg store.StealthConfig) (Preset, string) {
	id := strings.ToLower(strings.TrimSpace(cfg.UAPreset))
	switch id {
	case "rotate":
		idx := rotateCounter.Add(1) - 1
		p := LookupPreset(rotatePool[idx%uint64(len(rotatePool))])
		return p, p.UserAgent
	case "custom":
		ua := strings.TrimSpace(cfg.CustomUA)
		if ua == "" {
			p := LookupPreset("chrome-win")
			return p, p.UserAgent
		}
		p := LookupPreset("custom")
		p.UserAgent = ua
		return p, ua
	default:
		p := LookupPreset(id)
		return p, p.UserAgent
	}
}

// ResolveUA 根据伪装配置解析最终使用的 User-Agent。
// rotate 模式按确定性轮换选取主流浏览器 UA，custom 为空时回退 chrome-win。
func ResolveUA(cfg store.StealthConfig) string {
	_, ua := resolveEffectivePreset(cfg)
	return ua
}

// ResolveUTLS 根据伪装配置解析最终使用的 uTLS 指纹名称。
// 当 SyncUTLS 为真时与当前浏览器预设自动对齐。
func ResolveUTLS(cfg store.StealthConfig) string {
	if cfg.SyncUTLS {
		id := strings.ToLower(strings.TrimSpace(cfg.UAPreset))
		switch id {
		case "chrome-win", "edge-win", "firefox-win", "safari-mac", "rotate":
			return LookupPreset(id).UTLS
		case "custom":
			if u := strings.ToLower(strings.TrimSpace(cfg.UTLS)); u != "" {
				return u
			}
			return "chrome"
		default:
			return LookupPreset("chrome-win").UTLS
		}
	}
	if u := strings.ToLower(strings.TrimSpace(cfg.UTLS)); u != "" {
		return u
	}
	return "chrome"
}

// ScopeEnabled 判断指定作用域是否启用伪装。Scopes 为 nil 时默认全部启用。
func ScopeEnabled(cfg store.StealthConfig, scope string) bool {
	if cfg.Scopes == nil {
		return true
	}
	key := strings.ToLower(strings.TrimSpace(scope))
	if key == "" {
		return false
	}
	return cfg.Scopes[key]
}

// ApplyHTTPHeaders 按作用域将伪装 User-Agent 及对齐浏览器请求头写入 HTTP 请求。
func ApplyHTTPHeaders(req *http.Request, cfg store.StealthConfig, scope string) {
	if req == nil || !ScopeEnabled(cfg, scope) {
		return
	}
	if req.Header == nil {
		req.Header = make(http.Header)
	}
	preset, ua := resolveEffectivePreset(cfg)
	req.Header.Set("User-Agent", ua)
	if !cfg.AlignHeaders {
		return
	}
	if preset.SecCHUA != "" {
		req.Header.Set("Sec-CH-UA", preset.SecCHUA)
		req.Header.Set("Sec-CH-UA-Mobile", "?0")
		if preset.Platform != "" {
			req.Header.Set("Sec-CH-UA-Platform", fmt.Sprintf("%q", preset.Platform))
		}
	}
	accept := preset.Accept
	if accept == "" {
		accept = defaultAccept
	}
	req.Header.Set("Accept", accept)
	req.Header.Set("Accept-Language", defaultAcceptLanguage)
	req.Header.Set("Sec-Fetch-Dest", "document")
	req.Header.Set("Sec-Fetch-Mode", "navigate")
	req.Header.Set("Sec-Fetch-Site", "none")
}

// TransportHeaders 当 transport 作用域启用时，返回适合注入 Xray WebSocket / HTTPUpgrade
// 传输层的伪装请求头（严格不包含 Host）。
func TransportHeaders(cfg store.StealthConfig) map[string]string {
	return TransportHeadersFor(cfg, "ws")
}

// TransportHeadersFor 按具体传输层类型（ws / httpupgrade / xhttp / splithttp / masque）
// 生成符合真实浏览器语义的伪装请求头（严格不包含 Host），避免向 WebSocket/Fetch 写入
// 矛盾的页面导航头（document / navigate / text/html）。
func TransportHeadersFor(cfg store.StealthConfig, network string) map[string]string {
	if !ScopeEnabled(cfg, ScopeTransport) {
		return nil
	}
	preset, ua := resolveEffectivePreset(cfg)
	headers := map[string]string{
		"User-Agent": ua,
	}
	if !cfg.AlignHeaders {
		return headers
	}
	headers["Accept-Language"] = defaultAcceptLanguage
	if preset.SecCHUA != "" {
		headers["Sec-CH-UA"] = preset.SecCHUA
		headers["Sec-CH-UA-Mobile"] = "?0"
		if preset.Platform != "" {
			headers["Sec-CH-UA-Platform"] = fmt.Sprintf("%q", preset.Platform)
		}
	}
	switch strings.ToLower(strings.TrimSpace(network)) {
	case "ws", "websocket", "httpupgrade", "":
		headers["Accept"] = "*/*"
		headers["Cache-Control"] = "no-cache"
		headers["Pragma"] = "no-cache"
		headers["Sec-Fetch-Mode"] = "websocket"
		if preset.ID == "safari-mac" {
			headers["Sec-Fetch-Dest"] = "websocket"
		} else {
			headers["Sec-Fetch-Dest"] = "empty"
		}
		headers["Sec-Fetch-Site"] = "same-origin"
	case "xhttp", "splithttp":
		headers["Accept"] = "*/*"
		headers["Cache-Control"] = "no-cache"
		headers["Pragma"] = "no-cache"
		headers["Sec-Fetch-Mode"] = "cors"
		headers["Sec-Fetch-Dest"] = "empty"
		headers["Sec-Fetch-Site"] = "same-origin"
	default:
		headers["Accept"] = "*/*"
	}
	return headers
}

// HeaderSnapshot 生成可读的 HTTP/2 请求头与 TLS 伪装快照文本，供设置页实时展示。
func HeaderSnapshot(cfg store.StealthConfig, sampleHost string) string {
	host := strings.TrimSpace(sampleHost)
	if host == "" {
		host = "example.com"
	}
	preset, ua := resolveEffectivePreset(cfg)
	utls := ResolveUTLS(cfg)

	var b strings.Builder
	b.WriteString(":method: GET\n")
	b.WriteString(":scheme: https\n")
	b.WriteString(":authority: " + host + "\n")
	b.WriteString(":path: /\n")
	b.WriteString("user-agent: " + ua + "\n")
	if cfg.AlignHeaders {
		accept := preset.Accept
		if accept == "" {
			accept = defaultAccept
		}
		b.WriteString("accept: " + accept + "\n")
		b.WriteString("accept-language: " + defaultAcceptLanguage + "\n")
		if preset.SecCHUA != "" {
			b.WriteString("sec-ch-ua: " + preset.SecCHUA + "\n")
			b.WriteString("sec-ch-ua-mobile: ?0\n")
			if preset.Platform != "" {
				b.WriteString(fmt.Sprintf("sec-ch-ua-platform: %q\n", preset.Platform))
			}
		}
		b.WriteString("sec-fetch-dest: document (WS 握手自动切换为 empty / websocket)\n")
		b.WriteString("sec-fetch-mode: navigate (WS 握手自动切换为 websocket)\n")
		b.WriteString("sec-fetch-site: none\n")
	}

	b.WriteString("\n[TLS ClientHello / 传输伪装]\n")
	b.WriteString("uTLS fingerprint: " + utls + " (仅作用于 TLS/REALITY ClientHello)\n")
	if cfg.TLSFragment {
		b.WriteString(fmt.Sprintf("TLS Fragment: enabled (mode=%s, len=%s, interval=%s)\n",
			cfg.FragMode, cfg.FragLen, cfg.FragInterval))
	} else {
		b.WriteString("TLS Fragment: disabled\n")
	}
	if cfg.ECHEnabled {
		b.WriteString("ECH: enabled (" + strings.TrimSpace(cfg.ECHDoH) + ")\n")
	} else {
		b.WriteString("ECH: disabled\n")
	}
	if cfg.UDPNoise {
		b.WriteString(fmt.Sprintf("UDP Noise: enabled (type=%s, packet=%s)\n", cfg.NoiseType, cfg.NoisePacket))
	}
	return b.String()
}

var riskyUATokens = []string{
	"go-http-client",
	"curl/",
	"python-requests",
	"python-urllib",
	"python/",
	"wget/",
}

// AuditGatewayRisk 对当前伪装配置执行网关风控自检，返回是否安全及风险项列表。
func AuditGatewayRisk(cfg store.StealthConfig) (safe bool, issues []string) {
	ua := ResolveUA(cfg)
	lowerUA := strings.ToLower(ua)

	for _, tok := range riskyUATokens {
		if strings.Contains(lowerUA, tok) {
			issues = append(issues, fmt.Sprintf("User-Agent 包含明显自动化指纹: %s", tok))
			break
		}
	}
	if len(strings.TrimSpace(ua)) < 24 {
		issues = append(issues, "User-Agent 过短，易被网关风控识别为非浏览器客户端")
	}
	if !cfg.AlignHeaders {
		issues = append(issues, "未开启浏览器请求头对齐（缺少 Sec-CH-UA / Accept-Language / Sec-Fetch-*）")
	}
	if !cfg.SyncUTLS && strings.TrimSpace(cfg.UTLS) == "" {
		issues = append(issues, "未配置 uTLS 指纹且未开启自动同步，TLS 握手易暴露 Go 标准库特征")
	}
	return len(issues) == 0, issues
}
