package policy

import (
	"sort"

	"github.com/sbgayhub/vray/internal/core/configgen"
	"github.com/sbgayhub/vray/internal/store"
)

// ConfigRule 把已存储规则转换为生成器可编译的形式。
func ConfigRule(r store.Rule) configgen.Rule {
	return configgen.Rule{
		ID: r.ID, Name: r.Name,
		Domains:  append([]string(nil), r.Domains...),
		IPs:      append([]string(nil), r.IPs...),
		Sources:  append([]string(nil), r.Sources...),
		Ports:    r.Ports,
		Process:  append([]string(nil), r.Process...),
		Networks: append([]string(nil), r.Networks...),
		Outbound: r.Outbound,
	}
}

// ConfigRules 按顺序转换所有已启用的存储规则。
//
// 禁用的规则会被完全省略：把它放进配置并依赖路由器跳过，会让“已禁用”
// 成为配置文本并不支持的谎言。
func ConfigRules(rules []store.Rule) []configgen.Rule {
	sorted := append([]store.Rule(nil), rules...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Order < sorted[j].Order })

	out := make([]configgen.Rule, 0, len(sorted))
	for _, r := range sorted {
		if !r.Enabled {
			continue
		}
		out = append(out, ConfigRule(r))
	}
	return out
}
