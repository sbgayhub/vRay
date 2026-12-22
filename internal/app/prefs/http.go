package prefs

import "net/url"

// UserAgent 是我们声明的客户端标识。部分面板对匿名客户端
// 返回不同内容或 403。
const UserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 Chrome/131.0.0.0 Safari/537.36 vRay/0.3.0"

// IsHTTPURL 只接受探测可用的两种协议。
func IsHTTPURL(s string) bool {
	u, err := url.ParseRequestURI(s)
	if err != nil || u.Hostname() == "" {
		return false
	}
	return u.Scheme == "http" || u.Scheme == "https"
}
