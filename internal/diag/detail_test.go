package diag

import (
	"strings"
	"testing"
)

func TestScrubErrorDetailRedactsShortCredentialsAndKeepsCause(t *testing.T) {
	cases := []struct {
		name   string
		text   string
		known  []string
		leaked []string
		keep   []string
	}{
		{
			name:   "authorization and bearer",
			text:   "dial tcp 203.0.113.1:443: connection refused; Authorization: Bearer b3ar; Bearer tok; Authorization: Basic ab12",
			leaked: []string{"b3ar", "tok", "ab12"},
		},
		{
			name:   "quoted authorization and json",
			text:   `dial tcp: connection refused; Authorization: "Bearer b3ar"; {"authorization":"Basic c2g="}`,
			leaked: []string{"b3ar", "c2g="},
		},
		{
			name:   "api key header and proxy authorization",
			text:   "dial tcp: connection refused; X-Api-Key: k123; Proxy-Authorization: Basic ab12",
			leaked: []string{"k123", "ab12"},
		},
		{
			name:   "short key url and json",
			text:   `dial tcp failed: connection refused; https://api.ipapi.is/?key=k123; {"key":"k123"}; key=k123; other=1`,
			known:  []string{"k123"},
			leaked: []string{"k123"},
		},
		{
			name:   "known short key bare and json",
			text:   `dial tcp failed: connection refused; raw=sk 12; json={"key":"sk 12"}`,
			known:  []string{"sk 12"},
			leaked: []string{"sk 12"},
		},
		{
			name:   "known short key json escaped",
			text:   `dial tcp failed: connection refused; note="s\\hort"; raw=s\hort`,
			known:  []string{`s\hort`},
			leaked: []string{`s\hort`, `s\\hort`},
		},
		{
			name:   "quoted key preserves following cause",
			text:   "dial failed: key='k123', connection refused",
			leaked: []string{"k123"},
		},
		{
			name:   "short bare secret boundary",
			text:   "dial tcp failed for cp: connection refused",
			known:  []string{"cp"},
			leaked: []string{"failed for cp"},
			keep:   []string{"dial tcp"},
		},
		{
			name: "hyphenated word keeps following cause",
			text: "dial tcp: private-test-secret: connection refused",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := ScrubErrorDetail(tc.text, tc.known...)
			if !strings.Contains(got, "connection refused") {
				t.Fatalf("normal cause lost: %q", got)
			}
			for _, kept := range tc.keep {
				if !strings.Contains(got, kept) {
					t.Fatalf("normal cause %q lost in %q", kept, got)
				}
			}
			for _, leaked := range tc.leaked {
				if strings.Contains(got, leaked) {
					t.Fatalf("secret %q leaked in %q", leaked, got)
				}
			}
		})
	}
}
