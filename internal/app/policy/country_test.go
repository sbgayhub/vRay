package policy

import "testing"

func TestEffectiveNodeCountryPrefersMeasuredAndInfersUnprobed(t *testing.T) {
	// 已测出口优先：防止名称写东京、实际出口在美国的漂移节点混入日本组
	if got := EffectiveNodeCountry("东京欺骗节点", "United States"); got != "US" {
		t.Fatalf("measured country overridden by name: got %q, want US", got)
	}
	// 未测出口回退按节点名称识别
	for name, want := range map[string]string{
		"【亚洲】香港 01 | IEPL": "HK",
		"🇯🇵 日本东京 VLESS":    "JP",
		"US-LAX-02 Native": "US",
		"Relay Unknown":    "",
	} {
		if got := EffectiveNodeCountry(name, ""); got != want {
			t.Fatalf("EffectiveNodeCountry(%q, empty) = %q, want %q", name, got, want)
		}
	}
}
