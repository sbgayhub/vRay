package diag

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestPreviewConfigRedactsCredentials(t *testing.T) {
	raw := []byte(`{
  "outbounds": [{
    "protocol": "vless",
    "settings": {"vnext": [{"address": "node.example.test", "port": 443, "users": [{"id": "uuid-secret", "encryption": "none"}]}]},
    "streamSettings": {"wsSettings": {"headers": {"Host": "cdn.example.test", "Authorization": "Bearer Bearer auth-header-secret", "Cookie": "cookie-header-secret"}}},
    "transport": {"url": "https://user:passphrase-secret@proxy.example.test/path?token=query-secret&mode=fast"},
    "tlsSettings": {"publicKey": "public-key-kept", "fingerprint": "chrome", "serverName": "sni.example.test"},
    "tun": {"secret-key": "wireguard-secret", "address": "10.0.0.1/32"},
    "mixed": {"username": "mixed-user", "password": "mixed-password"},
    "name": "friendly proxy name",
    "domain": "routing.example.test"
  }],
  "routing": {"rules": [{"type": "field", "domain": ["domain:example.test"], "outboundTag": "proxy"}]},
  "large": 9007199254740993123456789
}`)
	original := bytes.Clone(raw)

	got, err := PreviewConfig(raw, true)
	if err != nil {
		t.Fatalf("PreviewConfig: %v", err)
	}
	if !bytes.Equal(raw, original) {
		t.Fatal("PreviewConfig modified its input")
	}
	if !json.Valid(got) {
		t.Fatalf("output is not valid JSON: %s", got)
	}

	text := string(got)
	for _, secret := range []string{
		"uuid-secret", "Bearer Bearer auth-header-secret", "cookie-header-secret", "passphrase-secret", "query-secret",
		"wireguard-secret", "mixed-user", "mixed-password", "mixed-" + redactedConfigValue,
	} {
		if strings.Contains(text, secret) {
			t.Errorf("output leaked %q: %s", secret, text)
		}
	}
	for _, preserved := range []string{
		"node.example.test", "443", "vless", "public-key-kept", "chrome", "sni.example.test",
		"friendly proxy name", "routing.example.test", "domain:example.test", "outboundTag", "9007199254740993123456789",
		"mode=fast",
	} {
		if !strings.Contains(text, preserved) {
			t.Errorf("output lost %q: %s", preserved, text)
		}
	}
}

func TestPreviewConfigWithoutRedactionPreservesValues(t *testing.T) {
	raw := []byte(`{"id":"keep-id","url":"https://user:pass@example.test/?token=keep-token","number":9007199254740993123456789,"unknown":{"name":"Keep This"}}`)
	got, err := PreviewConfig(raw, false)
	if err != nil {
		t.Fatalf("PreviewConfig: %v", err)
	}
	if !json.Valid(got) {
		t.Fatalf("output is not valid JSON: %s", got)
	}
	for _, want := range []string{"keep-id", "user:pass", "keep-token", "9007199254740993123456789", "Keep This"} {
		if !strings.Contains(string(got), want) {
			t.Errorf("output lost %q: %s", want, got)
		}
	}
}

func TestPreviewConfigRedactsSeparatedAndMixedCaseKeys(t *testing.T) {
	raw := []byte(`{"client_ID":"id-secret","access-token":"token-secret","Private_Key":"private-secret","pre_sharedKey":"psk-secret","safeName":"retain"}`)
	got, err := PreviewConfig(raw, true)
	if err != nil {
		t.Fatalf("PreviewConfig: %v", err)
	}
	text := string(got)
	for _, secret := range []string{"id-secret", "token-secret", "private-secret", "psk-secret"} {
		if strings.Contains(text, secret) {
			t.Errorf("output leaked %q: %s", secret, text)
		}
	}
	if !strings.Contains(text, "retain") {
		t.Fatalf("ordinary name was altered: %s", text)
	}
}

func TestPreviewConfigRejectsInvalidAndMultipleValues(t *testing.T) {
	for _, tt := range []struct {
		name string
		raw  []byte
	}{
		{name: "invalid", raw: []byte(`{"password":"secret"`)},
		{name: "multiple values", raw: []byte(`{"password":"secret"} {"ok":true}`)},
		{name: "trailing garbage", raw: []byte(`{"ok":true} garbage`)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := PreviewConfig(tt.raw, true)
			if err == nil {
				t.Fatalf("PreviewConfig returned no error and %q", got)
			}
			if got != nil {
				t.Fatalf("PreviewConfig returned bytes after error: %q", got)
			}
		})
	}
}
