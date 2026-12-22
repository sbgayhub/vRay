package ui

import (
	"slices"
	"strings"
	"sync"

	"github.com/egoist/mygo/ui"
	"github.com/xiyaowong/flagicons"

	"github.com/sbgayhub/vray/internal/app"
	"github.com/sbgayhub/vray/internal/app/policy"
)

type exitCountryOption struct {
	Code  string
	Name  string
	Count int
}

var exitCountryOptions = []exitCountryOption{
	{Code: "JP", Name: "日本"},
	{Code: "HK", Name: "香港"},
	{Code: "SG", Name: "新加坡"},
	{Code: "US", Name: "美国"},
	{Code: "KR", Name: "韩国"},
	{Code: "TW", Name: "台湾"},
	{Code: "GB", Name: "英国"},
	{Code: "DE", Name: "德国"},
	{Code: "FR", Name: "法国"},
	{Code: "NL", Name: "荷兰"},
	{Code: "CA", Name: "加拿大"},
	{Code: "AU", Name: "澳大利亚"},
	{Code: "RU", Name: "俄罗斯"},
	{Code: "IN", Name: "印度"},
	{Code: "CN", Name: "中国"},
	{Code: "MY", Name: "马来西亚"},
	{Code: "TH", Name: "泰国"},
	{Code: "VN", Name: "越南"},
	{Code: "TR", Name: "土耳其"},
	{Code: "BR", Name: "巴西"},
}

// availableExitCountries 仅返回当前已有节点实际所属的国家/地区列表（若当前策略组已锁定某国则一并保留以便用户查看或取消）。
func availableExitCountries(snap app.Snapshot, currentSelected string) []exitCountryOption {
	counts := make(map[string]int)
	for _, p := range snap.Profiles {
		code := strings.ToUpper(policy.EffectiveNodeCountry(p.Name, snap.NodeDetails[p.ID].Country))
		if len(code) == 2 && code != "XX" && code != "UN" {
			counts[code]++
		}
	}
	selectedCode := strings.ToUpper(policy.CanonicalCountryCode(currentSelected))
	if len(selectedCode) != 2 || selectedCode == "XX" || selectedCode == "UN" {
		selectedCode = ""
	}

	var out []exitCountryOption
	added := make(map[string]bool)
	for _, opt := range exitCountryOptions {
		cnt := counts[opt.Code]
		if cnt > 0 || opt.Code == selectedCode {
			out = append(out, exitCountryOption{Code: opt.Code, Name: opt.Name, Count: cnt})
			added[opt.Code] = true
		}
	}

	var extraCodes []string
	for code := range counts {
		if !added[code] {
			extraCodes = append(extraCodes, code)
		}
	}
	if selectedCode != "" && !added[selectedCode] && !slices.Contains(extraCodes, selectedCode) {
		extraCodes = append(extraCodes, selectedCode)
	}
	slices.Sort(extraCodes)
	for _, code := range extraCodes {
		out = append(out, exitCountryOption{Code: code, Name: code, Count: counts[code]})
	}
	return out
}

var flagAliases = []struct {
	code string
	keys []string
}{
	{"JP", []string{"jp", "jpn", "japan", "日本"}},
	{"HK", []string{"hk", "hkg", "hong kong", "hongkong", "香港", "中国香港"}},
	{"SG", []string{"sg", "sgp", "singapore", "新加坡"}},
	{"US", []string{"us", "usa", "united states", "united states of america", "america", "美国"}},
	{"KR", []string{"kr", "kor", "south korea", "korea", "韩国"}},
	{"TW", []string{"tw", "twn", "taiwan", "台湾", "中国台湾"}},
	{"GB", []string{"gb", "uk", "gbr", "united kingdom", "britain", "england", "英国"}},
	{"DE", []string{"de", "deu", "germany", "德国"}},
	{"FR", []string{"fr", "fra", "france", "法国"}},
	{"NL", []string{"nl", "nld", "netherlands", "荷兰"}},
	{"CA", []string{"ca", "can", "canada", "加拿大"}},
	{"AU", []string{"au", "aus", "australia", "澳大利亚", "澳洲"}},
	{"RU", []string{"ru", "rus", "russia", "俄罗斯"}},
	{"IN", []string{"in", "ind", "india", "印度"}},
	{"CN", []string{"cn", "chn", "china", "中国"}},
	{"MY", []string{"my", "mys", "malaysia", "马来西亚"}},
	{"TH", []string{"th", "tha", "thailand", "泰国"}},
	{"VN", []string{"vn", "vnm", "vietnam", "越南"}},
	{"TR", []string{"tr", "tur", "turkey", "turkiye", "土耳其"}},
	{"BR", []string{"br", "bra", "brazil", "巴西"}},
}

var countryFlagCache sync.Map

func resolveCountryCode(raw string) string {
	v := strings.ToLower(strings.TrimSpace(raw))
	if v == "" {
		return "xx"
	}
	for _, entry := range flagAliases {
		for _, key := range entry.keys {
			if v == key {
				return strings.ToLower(entry.code)
			}
		}
	}
	for _, entry := range flagAliases {
		for _, key := range entry.keys {
			if len(key) >= 3 && strings.Contains(v, key) {
				return strings.ToLower(entry.code)
			}
		}
	}
	if len(v) == 2 {
		return v
	}
	return "xx"
}

func countryDisplayName(c *ui.Context, raw string) string {
	code := strings.ToUpper(resolveCountryCode(raw))
	for _, option := range exitCountryOptions {
		if option.Code == code {
			return tr(c, option.Name)
		}
	}
	switch code {
	case "FR":
		return tr(c, "法国")
	case "NL":
		return tr(c, "荷兰")
	case "CA":
		return tr(c, "加拿大")
	case "AU":
		return tr(c, "澳大利亚")
	case "RU":
		return tr(c, "俄罗斯")
	case "IN":
		return tr(c, "印度")
	case "CN":
		return tr(c, "中国")
	case "MY":
		return tr(c, "马来西亚")
	case "TH":
		return tr(c, "泰国")
	case "VN":
		return tr(c, "越南")
	case "TR":
		return tr(c, "土耳其")
	case "BR":
		return tr(c, "巴西")
	}
	if strings.TrimSpace(raw) != "" {
		return raw
	}
	return tr(c, "未知地区")
}

func countryFlagSVG(code string) *flagicons.Flag {
	if value, ok := countryFlagCache.Load(code); ok {
		return value.(*flagicons.Flag)
	}
	flag, err := flagicons.Flags(code)
	if err != nil {
		flag = flagicons.MustFlag("xx")
	}
	actual, _ := countryFlagCache.LoadOrStore(code, flag)
	return actual.(*flagicons.Flag)
}

// countryFlag 使用 flagicons 的嵌入式 4:3 SVG 国旗，避免手绘标志与平台 Emoji 差异。
func countryFlag(c *ui.Context, country string, w, h float32) ui.Element {
	t := c.Theme()
	flag := countryFlagSVG(resolveCountryCode(country))
	radius := float32(3)
	if w >= 22 {
		radius = 4
	}
	return ui.Box(c).Size(w, h).Shrink(0).Radius(radius).Clip().
		Border(1, t.Border.Alpha(0.65)).Children(func() {
		ui.Image(c, flag).Fill().Fit(ui.Cover)
	})
}
