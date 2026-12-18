package suburl

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"

	"github.com/sbgayhub/vray/internal/core/configgen"
)

// EncodeOutbound 将节点出站配置与凭据编码为通用分享链接（vless / vmess / trojan / ss / hysteria2）。
func EncodeOutbound(o configgen.Outbound) (string, error) {
	host := strings.TrimSpace(o.Address)
	if host == "" || o.Port <= 0 || o.Port > 65535 {
		return "", fmt.Errorf("节点地址或端口无效")
	}
	addr := net.JoinHostPort(host, strconv.Itoa(o.Port))
	proto := strings.ToLower(strings.TrimSpace(o.Protocol))

	switch proto {
	case "vless":
		q := buildOutboundQuery(o)
		if o.Flow != "" {
			q.Set("flow", o.Flow)
		}
		u := &url.URL{
			Scheme:   "vless",
			User:     url.User(o.Secret),
			Host:     addr,
			RawQuery: q.Encode(),
			Fragment: o.Name,
		}
		return u.String(), nil

	case "trojan":
		q := buildOutboundQuery(o)
		u := &url.URL{
			Scheme:   "trojan",
			User:     url.User(o.Secret),
			Host:     addr,
			RawQuery: q.Encode(),
			Fragment: o.Name,
		}
		return u.String(), nil

	case "vmess":
		netType := o.Network
		if netType == "" {
			netType = "tcp"
		}
		tlsVal := ""
		if o.Security == "tls" {
			tlsVal = "tls"
		}
		pathVal := o.Path
		if netType == "grpc" && o.Service != "" {
			pathVal = o.Service
		}
		payload := map[string]any{
			"v":    "2",
			"ps":   o.Name,
			"add":  host,
			"port": strconv.Itoa(o.Port),
			"id":   o.Secret,
			"aid":  "0",
			"scy":  "auto",
			"net":  netType,
			"type": "none",
			"host": o.Host,
			"path": pathVal,
			"tls":  tlsVal,
			"sni":  o.SNI,
			"alpn": o.ALPN,
			"fp":   o.Fingerprint,
		}
		raw, err := json.Marshal(payload)
		if err != nil {
			return "", err
		}
		return "vmess://" + base64.StdEncoding.EncodeToString(raw), nil

	case "shadowsocks", "ss":
		method := strings.TrimSpace(o.Method)
		if method == "" {
			method = "aes-256-gcm"
		}
		userInfo := base64.RawURLEncoding.EncodeToString([]byte(method + ":" + o.Secret))
		frag := ""
		if o.Name != "" {
			frag = "#" + url.PathEscape(o.Name)
		}
		return "ss://" + userInfo + "@" + addr + frag, nil

	case "hysteria2", "hysteria", "hy2":
		q := url.Values{}
		if o.SNI != "" {
			q.Set("sni", o.SNI)
		}
		if o.ALPN != "" {
			q.Set("alpn", o.ALPN)
		}
		if o.AllowInsecure {
			q.Set("insecure", "1")
		}
		if o.PinnedPeerCertSHA256 != "" {
			q.Set("pinSHA256", o.PinnedPeerCertSHA256)
		}
		u := &url.URL{
			Scheme:   "hysteria2",
			User:     url.User(o.Secret),
			Host:     addr,
			RawQuery: q.Encode(),
			Fragment: o.Name,
		}
		return u.String(), nil

	default:
		return "", fmt.Errorf("不支持导出协议 %q", o.Protocol)
	}
}

func buildOutboundQuery(o configgen.Outbound) url.Values {
	q := url.Values{}
	netType := strings.TrimSpace(o.Network)
	if netType == "" {
		netType = "tcp"
	}
	q.Set("type", netType)
	if o.Path != "" {
		q.Set("path", o.Path)
	}
	if o.Host != "" {
		q.Set("host", o.Host)
	}
	if o.Service != "" {
		q.Set("serviceName", o.Service)
	}
	if o.XHTTPMode != "" {
		q.Set("mode", o.XHTTPMode)
	}
	if o.Security != "" && o.Security != "none" {
		q.Set("security", o.Security)
	}
	if o.SNI != "" {
		q.Set("sni", o.SNI)
	}
	if o.Fingerprint != "" {
		q.Set("fp", o.Fingerprint)
	}
	if o.ALPN != "" {
		q.Set("alpn", o.ALPN)
	}
	if o.AllowInsecure {
		q.Set("allowInsecure", "1")
	}
	if o.PublicKey != "" {
		q.Set("pbk", o.PublicKey)
	}
	if o.ShortID != "" {
		q.Set("sid", o.ShortID)
	}
	if o.SpiderX != "" {
		q.Set("spx", o.SpiderX)
	}
	return q
}
