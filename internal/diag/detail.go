package diag

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// TrimDetail 把错误文本压缩成 UI 可用的一行短文本。
func TrimDetail(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	if len(s) > 200 {
		s = s[:200]
	}
	return s
}

var (
	credentialPairRe = regexp.MustCompile(`(?i)((?:^|[^A-Za-z0-9_-])["']?(?:proxy-authorization|authorization|x-api-key|x-auth-token|api[_-]?key|access[_-]?token|token|password|secret|key)["']?\s*[:=]\s*["']?)(?:(?:bearer|basic|digest)\s+)?([^\s"'&;,)}\]]+)`)
	bearerRe         = regexp.MustCompile(`(?i)((?:^|[^A-Za-z0-9_-])\bbearer\s+)([^\s&,;)}\]]+)`)
)

func redactKnownSecrets(text string, knownSecrets ...string) string {
	for _, secret := range knownSecrets {
		if secret == "" {
			continue
		}
		if len(secret) < 3 {
			text = regexp.MustCompile(`\b`+regexp.QuoteMeta(secret)+`\b`).ReplaceAllString(text, RedactedPassword)
		} else {
			text = strings.ReplaceAll(text, secret, RedactedPassword)
		}
		if escaped, err := json.Marshal(secret); err == nil && len(escaped) > 2 {
			if value := string(escaped[1 : len(escaped)-1]); value != secret {
				text = strings.ReplaceAll(text, value, RedactedPassword)
			}
		}
	}
	return text
}

// ScrubErrorDetail 清洗、截断错误文本，并擦除显式传入的已知凭据。
func ScrubErrorDetail(text string, knownSecrets ...string) string {
	text = redactKnownSecrets(text, knownSecrets...)
	text = credentialPairRe.ReplaceAllString(text, "${1}"+RedactedPassword)
	text = bearerRe.ReplaceAllString(text, "${1}"+RedactedPassword)
	return TrimDetail(Scrub(text))
}

// WithErrorDetail 把经过脱敏与截断的具体原因接到中文业务前缀后，供 UI 展示。
func WithErrorDetail(prefix string, err error, knownSecrets ...string) error {
	if detail := ScrubErrorDetail(err.Error(), knownSecrets...); detail != "" {
		return fmt.Errorf("%s：%s", prefix, detail)
	}
	return fmt.Errorf("%s", prefix)
}
