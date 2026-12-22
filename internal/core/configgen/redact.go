package configgen

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

// RedactJSON 将生成的 Xray config.json 中的敏感凭据（UUID、密码、私钥、REALITY 公钥/shortId、
// 局域网认证密码等）替换为可读占位符，同时完整保留 dns、inbounds、outbounds 拓扑、routing
// 与 observatory 结构，便于截图、排障或发 Issue 时防止凭据泄漏。
func RedactJSON(raw []byte) ([]byte, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	var root map[string]any
	if err := json.Unmarshal(raw, &root); err != nil {
		return nil, fmt.Errorf("脱敏配置：解析 JSON 失败：%w", err)
	}
	redactMap(root, "")
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(root); err != nil {
		return nil, fmt.Errorf("脱敏配置：编码 JSON 失败：%w", err)
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n")), nil
}

// ExtractSectionJSON 从生成的 Xray config.json 中提取指定顶级模块（all / dns / inbounds /
// outbounds / routing / observatory）。当 section 为 "" 或 "all" 时返回格式化后的完整 JSON。
func ExtractSectionJSON(raw []byte, section string) ([]byte, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	section = strings.TrimSpace(strings.ToLower(section))
	if section == "" || section == "all" {
		return raw, nil
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(raw, &root); err != nil {
		return nil, err
	}
	val, ok := root[section]
	key := section
	if !ok && section == "observatory" {
		if burstVal, hasBurst := root["burstObservatory"]; hasBurst {
			val, ok, key = burstVal, true, "burstObservatory"
		}
	}
	if !ok {
		return []byte("null"), nil
	}
	var parsed any
	if err := json.Unmarshal(val, &parsed); err != nil {
		return val, nil
	}
	return json.MarshalIndent(map[string]any{key: parsed}, "", "  ")
}

func redactMap(m map[string]any, parentKey string) {
	if m == nil {
		return
	}
	for k, v := range m {
		lower := strings.ToLower(k)
		switch val := v.(type) {
		case string:
			if val == "" {
				continue
			}
			if lower == "encryption" && parentKey == "settings" && !strings.EqualFold(val, "none") {
				m[k] = "<REDACTED:VLESS_ENC>"
				continue
			}
			if mask, ok := sensitivePlaceholder(lower, parentKey); ok {
				m[k] = mask
			}
		case map[string]any:
			redactMap(val, lower)
		case []any:
			for _, elem := range val {
				if sub, ok := elem.(map[string]any); ok {
					redactMap(sub, lower)
				}
			}
		}
	}
}

func sensitivePlaceholder(key, parent string) (string, bool) {
	switch key {
	case "id":
		if parent == "settings" || parent == "users" || parent == "clients" {
			return "<REDACTED:UUID>", true
		}
	case "password":
		return "<REDACTED:PASS>", true
	case "pass":
		if parent == "accounts" {
			return "<REDACTED:LAN_AUTH>", true
		}
		return "<REDACTED:PASS>", true
	case "auth":
		if parent == "hysteriasettings" {
			return "<REDACTED:HY2_AUTH>", true
		}
	case "secretkey":
		return "<REDACTED:WG_PRIVKEY>", true
	case "privatekey":
		return "<REDACTED:PRIVKEY>", true
	case "presharedkey":
		return "<REDACTED:PSK>", true
	case "publickey":
		if parent == "realitysettings" {
			return "<REDACTED:REALITY_PBK>", true
		}
		if parent == "warp" || parent == "peers" {
			return "<REDACTED:PEER_PUBKEY>", true
		}
	case "shortid":
		if parent == "realitysettings" {
			return "<REDACTED:REALITY_SID>", true
		}
	case "mldsa65verify":
		return "<REDACTED:MLDSA65>", true
	}
	return "", false
}
