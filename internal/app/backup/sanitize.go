package backup

import (
	"bytes"
	"encoding/json"
	"strings"
)

// SanitizeOutbound 递归移除出站 JSON 中的明文凭据与敏感认证头；
// 若输入 JSON 畸形无法解析则按 fail-closed 返回 nil，防止明文泄漏。
func SanitizeOutbound(raw json.RawMessage) json.RawMessage {
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil
	}
	var parsed any
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil
	}
	stripSensitiveBackupValue(parsed)
	cleaned, err := json.Marshal(parsed)
	if err != nil {
		return nil
	}
	return cleaned
}

func stripSensitiveBackupValue(v any) {
	switch node := v.(type) {
	case map[string]any:
		for k, val := range node {
			lower := strings.ToLower(strings.TrimSpace(k))
			if isSensitiveBackupKey(lower) {
				delete(node, k)
				continue
			}
			stripSensitiveBackupValue(val)
			if lower == "headers" {
				if hdrMap, ok := val.(map[string]any); ok && len(hdrMap) == 0 {
					delete(node, k)
				}
			}
		}
	case []any:
		for _, elem := range node {
			stripSensitiveBackupValue(elem)
		}
	}
}

func isSensitiveBackupKey(lowerKey string) bool {
	switch lowerKey {
	case "secret",
		"presharedkey",
		"finalmaskparam",
		"password",
		"pass",
		"privatekey",
		"secretkey",
		"secretref",
		"urlref",
		"lanpassref",
		"authorization",
		"proxy-authorization",
		"cookie",
		"set-cookie":
		return true
	default:
		return false
	}
}
