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
		if enc := strings.TrimSpace(o.Encryption); enc != "" && !strings.EqualFold(enc, "none") {
			q.Set("encryption", enc)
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
			q.Set("insecure", "1")
		}
		if o.PinnedPeerCertSHA256 != "" {
			q.Set("pinSHA256", o.PinnedPeerCertSHA256)
		}
		appendAntiCensorshipQuery(q, o)
		u := &url.URL{
			Scheme:   "hysteria2",
			User:     url.User(o.Secret),
			Host:     addr,
			RawQuery: q.Encode(),
			Fragment: o.Name,
		}
		return u.String(), nil

	case "wireguard", "wg":
		q := url.Values{}
		if o.PeerPublicKey != "" {
			q.Set("publickey", o.PeerPublicKey)
		}
		if o.PreSharedKey != "" {
			q.Set("presharedkey", o.PreSharedKey)
		}
		if len(o.LocalAddress) > 0 {
			q.Set("address", strings.Join(o.LocalAddress, ","))
		}
		if o.MTU > 0 {
			q.Set("mtu", strconv.Itoa(o.MTU))
		}
		if len(o.Reserved) > 0 {
			parts := make([]string, len(o.Reserved))
			for i, b := range o.Reserved {
				parts[i] = strconv.Itoa(int(b))
			}
			q.Set("reserved", strings.Join(parts, ","))
		}
		appendAntiCensorshipQuery(q, o)
		u := &url.URL{
			Scheme:   "wireguard",
			User:     url.User(o.Secret),
			Host:     addr,
			RawQuery: q.Encode(),
			Fragment: o.Name,
		}
		return u.String(), nil

	case "masque":
		q := buildOutboundQuery(o)
		if o.PeerPublicKey != "" {
			q.Set("pbk", o.PeerPublicKey)
		}
		if len(o.LocalAddress) > 0 {
			q.Set("address", strings.Join(o.LocalAddress, ","))
		}
		if o.MTU > 0 {
			q.Set("mtu", strconv.Itoa(o.MTU))
		}
		var userInfo *url.Userinfo
		if o.Username != "" {
			userInfo = url.UserPassword(o.Username, o.Secret)
		} else if o.Secret != "" {
			userInfo = url.User(o.Secret)
		}
		u := &url.URL{
			Scheme:   "masque",
			User:     userInfo,
			Host:     addr,
			RawQuery: q.Encode(),
			Fragment: o.Name,
		}
		return u.String(), nil

	case "socks", "socks5":
		q := url.Values{}
		appendAntiCensorshipQuery(q, o)
		u := &url.URL{
			Scheme:   "socks5",
			User:     encodeUserPass(o.Username, o.Secret),
			Host:     addr,
			RawQuery: q.Encode(),
			Fragment: o.Name,
		}
		return u.String(), nil

	case "http", "https":
		scheme := "http"
		if proto == "https" || o.Security == "tls" {
			scheme = "https"
		}
		q := url.Values{}
		if o.SNI != "" {
			q.Set("sni", o.SNI)
		}
		if o.AllowInsecure {
			q.Set("allowInsecure", "1")
		}
		appendAntiCensorshipQuery(q, o)
		u := &url.URL{
			Scheme:   scheme,
			User:     encodeUserPass(o.Username, o.Secret),
			Host:     addr,
			RawQuery: q.Encode(),
			Fragment: o.Name,
		}
		return u.String(), nil

	default:
		return "", fmt.Errorf("不支持导出协议 %q", o.Protocol)
	}
}

func encodeUserPass(user, pass string) *url.Userinfo {
	if user != "" && pass != "" {
		return url.UserPassword(user, pass)
	}
	if user != "" {
		return url.User(user)
	}
	if pass != "" {
		return url.UserPassword("", pass)
	}
	return nil
}

func appendAntiCensorshipQuery(q url.Values, o configgen.Outbound) {
	if o.Mldsa65Verify != "" {
		q.Set("pqv", o.Mldsa65Verify)
	}
	if o.ECHConfigList != "" {
		q.Set("ech", o.ECHConfigList)
	}
	if o.PinnedPeerCertSHA256 != "" && q.Get("pinSHA256") == "" {
		q.Set("pcs", o.PinnedPeerCertSHA256)
	}
	if o.VerifyPeerCertByName != "" {
		q.Set("vcn", o.VerifyPeerCertByName)
	}
	if o.FinalMask != "" {
		q.Set("finalmask", o.FinalMask)
	}
	if o.FinalMaskParam != "" {
		q.Set("finalmaskParam", o.FinalMaskParam)
	}
	if o.DialerProxy != "" {
		q.Set("dialerProxy", o.DialerProxy)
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
	appendAntiCensorshipQuery(q, o)
	return q
}
