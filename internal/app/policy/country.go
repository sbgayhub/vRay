package policy

import (
	"slices"
	"strings"

	"github.com/sbgayhub/vray/internal/store"
)

var countryAliases = [][]string{
	{"JP", "日本", "japan", "jpn"},
	{"HK", "香港", "中国香港", "hong kong", "hongkong", "hkg"},
	{"SG", "新加坡", "狮城", "singapore", "sgp"},
	{"US", "美国", "united states", "united states of america", "america", "usa"},
	{"KR", "韩国", "south korea", "korea", "kor"},
	{"TW", "台湾", "中国台湾", "taiwan", "twn"},
	{"GB", "UK", "英国", "united kingdom", "britain", "england", "gbr"},
	{"DE", "德国", "germany", "deu"},
	{"FR", "法国", "france", "fra"},
	{"NL", "荷兰", "netherlands", "nld"},
	{"CA", "加拿大", "canada", "can"},
	{"AU", "澳大利亚", "澳洲", "australia", "aus"},
	{"RU", "俄罗斯", "russia", "rus"},
	{"IN", "印度", "india", "ind"},
	{"CN", "中国", "china", "chn"},
	{"MY", "马来西亚", "大马", "malaysia", "mys"},
	{"TH", "泰国", "thailand", "tha"},
	{"VN", "越南", "vietnam", "vnm"},
	{"TR", "土耳其", "turkey", "turkiye", "tur"},
	{"BR", "巴西", "brazil", "bra"},
}

// CanonicalCountryCode 将国家/地区名或代码标准化为大写 ISO 二字码（如 "JP"、"HK"、"US"）。
func CanonicalCountryCode(raw string) string {
	code := canonicalCountryCode(raw)
	if len(code) == 2 && code[0] >= 'a' && code[0] <= 'z' && code[1] >= 'a' && code[1] <= 'z' {
		return strings.ToUpper(code)
	}
	return code
}

func canonicalCountryCode(raw string) string {
	v := strings.ToLower(strings.TrimSpace(raw))
	if v == "" {
		return ""
	}
	for _, group := range countryAliases {
		for _, alias := range group {
			if v == strings.ToLower(alias) {
				return group[0]
			}
		}
	}
	return v
}

var nodeNameCountryKeywords = []struct {
	code     string
	keywords []string
	tokens   []string
}{
	{"HK", []string{"🇭🇰", "香港", "hong kong", "hongkong"}, []string{"hk", "hkg"}},
	{"JP", []string{"🇯🇵", "日本", "东京", "大阪", "名古屋", "福冈", "tokyo", "osaka", "nagoya", "japan"}, []string{"jp", "tyo", "osa", "nrt", "kix"}},
	{"SG", []string{"🇸🇬", "新加坡", "狮城", "singapore"}, []string{"sg", "sgp", "sin"}},
	{"US", []string{"🇺🇸", "美国", "洛杉矶", "圣何塞", "西雅图", "芝加哥", "纽约", "达拉斯", "硅谷", "凤凰城", "亚特兰大", "united states", "los angeles", "san jose", "seattle", "silicon valley"}, []string{"us", "usa", "lax", "sjc", "sea", "ord", "ewr", "dfw", "iad"}},
	{"KR", []string{"🇰🇷", "韩国", "首尔", "春川", "釜山", "korea", "seoul"}, []string{"kr", "kor", "icn"}},
	{"TW", []string{"🇹🇼", "台湾", "台北", "台中", "高雄", "彰化", "taiwan", "taipei"}, []string{"tw", "twn", "tpe"}},
	{"GB", []string{"🇬🇧", "英国", "伦敦", "曼彻斯特", "united kingdom", "britain", "england", "london"}, []string{"gb", "uk", "lon", "lhr"}},
	{"DE", []string{"🇩🇪", "德国", "法兰克福", "慕尼黑", "柏林", "germany", "frankfurt"}, []string{"de", "fra"}},
	{"FR", []string{"🇫🇷", "法国", "巴黎", "马赛", "france", "paris"}, []string{"fr", "cdg"}},
	{"NL", []string{"🇳🇱", "荷兰", "阿姆斯特丹", "netherlands", "amsterdam"}, []string{"nl", "ams"}},
	{"CA", []string{"🇨🇦", "加拿大", "多伦多", "温哥华", "蒙特利尔", "canada", "toronto", "vancouver"}, []string{"ca", "yyz", "yvr"}},
	{"AU", []string{"🇦🇺", "澳大利亚", "澳洲", "悉尼", "墨尔本", "australia", "sydney", "melbourne"}, []string{"au", "syd", "mel"}},
	{"RU", []string{"🇷🇺", "俄罗斯", "莫斯科", "圣彼得堡", "russia", "moscow"}, []string{"ru", "mow"}},
	{"IN", []string{"🇮🇳", "印度", "孟买", "新德里", "india", "mumbai"}, []string{"in", "bom"}},
	{"MY", []string{"🇲🇾", "马来西亚", "大马", "吉隆坡", "malaysia", "kuala lumpur"}, []string{"my", "kul"}},
	{"TH", []string{"🇹🇭", "泰国", "曼谷", "thailand", "bangkok"}, []string{"th", "bkk"}},
	{"VN", []string{"🇻🇳", "越南", "胡志明", "河内", "vietnam", "hanoi"}, []string{"vn", "sgn", "han"}},
	{"TR", []string{"🇹🇷", "土耳其", "伊斯坦布尔", "turkey", "turkiye", "istanbul"}, []string{"tr", "ist"}},
	{"BR", []string{"🇧🇷", "巴西", "圣保罗", "brazil", "sao paulo"}, []string{"br", "gru"}},
}

// InferCountryFromNodeName 从尚未查询出口 IP 的节点名称中提取国家/地区二字码。
func InferCountryFromNodeName(name string) string {
	lower := strings.ToLower(strings.TrimSpace(name))
	if lower == "" {
		return ""
	}
	for _, entry := range nodeNameCountryKeywords {
		for _, kw := range entry.keywords {
			if strings.Contains(lower, kw) {
				return entry.code
			}
		}
	}
	fields := strings.FieldsFunc(lower, func(r rune) bool {
		return !((r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'))
	})
	for _, entry := range nodeNameCountryKeywords {
		for _, tok := range entry.tokens {
			if slices.Contains(fields, tok) {
				return entry.code
			}
		}
	}
	return ""
}

// EffectiveNodeCountry 返回节点所属国家/地区二字码：若已有实测出口 IP 记录，严格以实测出口为准（防止漂移假节点混入）；
// 仅当该节点尚未测过出口 IP 时，回退从节点名称识别。
func EffectiveNodeCountry(nodeName, measuredCountry string) string {
	if strings.TrimSpace(measuredCountry) != "" {
		code := CanonicalCountryCode(measuredCountry)
		if len(code) == 2 && code != "XX" && code != "UN" {
			return code
		}
		return code
	}
	return InferCountryFromNodeName(nodeName)
}

// MatchExitCountry 判断节点实测出口国家（如 "Japan" / "日本" / "JP"）是否匹配目标锁定国家。
func MatchExitCountry(nodeCountry, target string) bool {
	a, b := canonicalCountryCode(nodeCountry), canonicalCountryCode(target)
	if a == "" || b == "" {
		return false
	}
	return a == b
}

// FilterByExitCountry 根据实测出口国家筛选策略组成员。
// 若分组未显式指定成员列表，则自动纳入全部实测出口为该国的节点；若指定了成员，则剔除出口不在该国的节点。
func FilterByExitCountry(g store.PolicyGroup, d store.Data) []string {
	target := strings.TrimSpace(g.ExitCountry)
	if target == "" {
		return g.Members
	}
	nameByID := make(map[string]string, len(d.Profiles))
	for _, p := range d.Profiles {
		nameByID[p.ID] = p.Name
	}
	var out []string
	if len(g.Members) == 0 {
		for _, p := range d.Profiles {
			effCountry := EffectiveNodeCountry(p.Name, d.NodeDetails[p.ID].Country)
			if MatchExitCountry(effCountry, target) {
				out = append(out, p.ID)
			}
		}
		return out
	}
	for _, id := range g.Members {
		effCountry := EffectiveNodeCountry(nameByID[id], d.NodeDetails[id].Country)
		if MatchExitCountry(effCountry, target) {
			out = append(out, id)
		}
	}
	return out
}
