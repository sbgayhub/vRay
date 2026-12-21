package diag

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"strings"
)

const redactedConfigValue = "[REDACTED]"

// PreviewConfig parses raw local configuration and returns formatted JSON.
// When redact is true, recognized credential fields and URL/header credentials
// are replaced before encoding. Unknown fields are retained in either mode.
// The input is never modified; invalid JSON or trailing values return an error
// and no output bytes.
func PreviewConfig(raw []byte, redact bool) ([]byte, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()

	var value any
	if err := decoder.Decode(&value); err != nil {
		return nil, fmt.Errorf("parse config JSON: %w", err)
	}

	var trailing any
	if err := decoder.Decode(&trailing); err == nil {
		return nil, fmt.Errorf("parse config JSON: multiple values")
	} else if err != io.EOF {
		return nil, fmt.Errorf("parse config JSON: trailing data: %w", err)
	}

	if redact {
		value = redactConfigValue(value)
	}

	formatted, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("format config JSON: %w", err)
	}
	return formatted, nil
}

func redactConfigValue(value any) any {
	switch value := value.(type) {
	case map[string]any:
		result := make(map[string]any, len(value))
		for key, child := range value {
			if isSensitiveConfigKey(key) {
				result[key] = redactedConfigValue
				continue
			}
			if isHeadersKey(key) {
				result[key] = redactHeaderValues(child)
				continue
			}
			result[key] = redactConfigValue(child)
		}
		return result
	case []any:
		result := make([]any, len(value))
		for i, child := range value {
			result[i] = redactConfigValue(child)
		}
		return result
	case string:
		return redactConfigURL(value)
	default:
		return value
	}
}

func redactHeaderValues(value any) any {
	switch value := value.(type) {
	case map[string]any:
		result := make(map[string]any, len(value))
		for key, child := range value {
			if isCredentialHeader(key) {
				result[key] = redactedConfigValue
				continue
			}
			result[key] = redactConfigValue(child)
		}
		return result
	case []any:
		result := make([]any, len(value))
		for i, child := range value {
			result[i] = redactHeaderValues(child)
		}
		return result
	default:
		return value
	}
}

func normalizeConfigKey(key string) string {
	var normalized strings.Builder
	for _, r := range key {
		if r >= 'A' && r <= 'Z' {
			normalized.WriteRune(r + ('a' - 'A'))
			continue
		}
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			normalized.WriteRune(r)
		}
	}
	return normalized.String()
}

func isSensitiveConfigKey(key string) bool {
	normalized := normalizeConfigKey(key)
	switch normalized {
	case "uuid", "id", "clientid", "userid", "secret", "passwd", "pass", "password", "passphrase",
		"auth", "authorization", "username", "user", "token", "accesstoken", "refreshtoken",
		"privatekey", "secretkey", "presharedkey", "psk", "credential", "credentials":
		return true
	default:
		return strings.HasSuffix(normalized, "password") ||
			strings.HasSuffix(normalized, "token") ||
			strings.HasSuffix(normalized, "secret") ||
			strings.HasSuffix(normalized, "privatekey") ||
			strings.HasSuffix(normalized, "presharedkey")
	}
}

func isCredentialHeader(key string) bool {
	switch normalizeConfigKey(key) {
	case "authorization", "proxyauthorization", "cookie", "setcookie":
		return true
	default:
		return false
	}
}

func isHeadersKey(key string) bool {
	return normalizeConfigKey(key) == "headers"
}

func redactConfigURL(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme == "" {
		return raw
	}

	if parsed.User != nil {
		parsed.User = url.User(redactedConfigValue)
	}

	query := parsed.Query()
	changed := false
	for key := range query {
		if isSensitiveConfigKey(key) || isCredentialHeader(key) {
			query[key] = []string{redactedConfigValue}
			changed = true
		}
	}
	if changed {
		parsed.RawQuery = query.Encode()
	}
	return parsed.String()
}
