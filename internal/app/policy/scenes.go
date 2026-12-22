package policy

import (
	"net/netip"
	"strings"

	"github.com/sbgayhub/vray/internal/core/configgen"
)

// SceneSpec 描述一个内置的业务分流场景（灵感源自 Bowel 路由组，但复用 vRay 的策略组与单节点出站体系）。
type SceneSpec struct {
	ID        string
	Name      string
	ShortName string
	Subtitle  string
	Icon      string
	ColorHex  string
	Domains   []string
	IPs       []string
}

var builtinScenes = []SceneSpec{
	{
		ID:        "ai",
		Name:      "AI 服务",
		ShortName: "AI 服务",
		Subtitle:  "OpenAI · Claude · Gemini · Perplexity · Cursor · Copilot",
		Icon:      "bot",
		ColorHex:  "#e11d48",
		Domains: []string{
			"domain:openai.com", "domain:chatgpt.com", "domain:oaistatic.com", "domain:oaiusercontent.com", "domain:sora.com",
			"domain:anthropic.com", "domain:claude.ai", "domain:claudeusercontent.com",
			"domain:gemini.google.com", "domain:aistudio.google.com", "domain:generativelanguage.googleapis.com", "domain:makersuite.google.com",
			"domain:perplexity.ai", "domain:cursor.sh", "domain:cursor.com", "domain:githubcopilot.com",
			"domain:x.ai", "domain:grok.com", "domain:huggingface.co", "domain:cohere.com", "domain:mistral.ai", "domain:openrouter.ai",
		},
	},
	{
		ID:        "streaming",
		Name:      "流媒体",
		ShortName: "流媒体",
		Subtitle:  "YouTube · Netflix · Disney+ · Spotify · Twitch · TikTok",
		Icon:      "film",
		ColorHex:  "#8b5cf6",
		Domains: []string{
			"domain:youtube.com", "domain:youtu.be", "domain:googlevideo.com", "domain:ytimg.com", "domain:youtubei.googleapis.com",
			"domain:netflix.com", "domain:netflix.net", "domain:nflxvideo.net", "domain:nflximg.net", "domain:nflxso.net", "domain:nflxext.com",
			"domain:disneyplus.com", "domain:disney-plus.net", "domain:bamgrid.com", "domain:dssott.com",
			"domain:spotify.com", "domain:scdn.co", "domain:pscdn.co",
			"domain:twitch.tv", "domain:ttvnw.net", "domain:jtvnw.net",
			"domain:tiktok.com", "domain:tiktokv.com", "domain:tiktokcdn.com", "domain:byteoversea.com",
			"domain:primevideo.com", "domain:aiv-cdn.net", "domain:max.com", "domain:hbomax.com",
		},
	},
	{
		ID:        "dev",
		Name:      "开发服务",
		ShortName: "开发",
		Subtitle:  "GitHub · npm · Docker · Go · PyPI · Crates · K8s",
		Icon:      "terminal",
		ColorHex:  "#0f766e",
		Domains: []string{
			"domain:github.com", "domain:githubusercontent.com", "domain:githubassets.com", "domain:github.io", "domain:ghcr.io",
			"domain:npmjs.org", "domain:npmjs.com", "domain:yarnpkg.com",
			"domain:docker.io", "domain:docker.com", "domain:quay.io", "domain:gcr.io", "domain:k8s.io", "domain:registry.k8s.io",
			"domain:golang.org", "domain:pkg.go.dev", "domain:proxy.golang.org", "domain:sum.golang.org",
			"domain:pypi.org", "domain:pythonhosted.org", "domain:crates.io", "domain:static.crates.io", "domain:rustup.rs",
			"domain:vercel.com", "domain:vercel.app", "domain:stackoverflow.com",
		},
	},
	{
		ID:        "social",
		Name:      "通讯社交",
		ShortName: "社交",
		Subtitle:  "Telegram · Discord · X (Twitter) · Reddit · WhatsApp",
		Icon:      "globe",
		ColorHex:  "#0284c7",
		Domains: []string{
			"domain:telegram.org", "domain:t.me", "domain:telegra.ph", "domain:tdesktop.com",
			"domain:discord.com", "domain:discordapp.com", "domain:discordapp.net", "domain:discord.gg",
			"domain:x.com", "domain:twitter.com", "domain:twimg.com", "domain:t.co",
			"domain:reddit.com", "domain:redd.it", "domain:redditmedia.com",
			"domain:whatsapp.com", "domain:whatsapp.net",
		},
		IPs: []string{
			"91.108.4.0/22", "91.108.8.0/22", "91.108.12.0/22", "91.108.16.0/22", "91.108.56.0/22",
			"149.154.160.0/20", "2001:b28:f23d::/48", "2001:b28:f23f::/48", "2001:67c:4e8::/48",
		},
	},
}

// SceneCatalog 返回内置场景分流列表的只读副本。
func SceneCatalog() []SceneSpec {
	out := make([]SceneSpec, len(builtinScenes))
	for i, s := range builtinScenes {
		s.Domains = append([]string(nil), s.Domains...)
		s.IPs = append([]string(nil), s.IPs...)
		out[i] = s
	}
	return out
}

// SceneByID 按 ID 查找内置场景定义。
func SceneByID(id string) (SceneSpec, bool) {
	for _, s := range builtinScenes {
		if s.ID == id {
			s.Domains = append([]string(nil), s.Domains...)
			s.IPs = append([]string(nil), s.IPs...)
			return s, true
		}
	}
	return SceneSpec{}, false
}

// CompileSceneRules 将用户已单独指定出口的场景分流编译为 Xray 路由规则。
// 域名与 IP 拆分为独立规则，保持 OR 匹配语义且不依赖外部 geosite.dat 标签完整性。
func CompileSceneRules(routes map[string]string) []configgen.Rule {
	if len(routes) == 0 {
		return nil
	}
	var out []configgen.Rule
	for _, spec := range builtinScenes {
		target := strings.TrimSpace(routes[spec.ID])
		if target == "" || target == "follow" {
			continue
		}
		if len(spec.Domains) > 0 {
			out = append(out, configgen.Rule{
				ID:       "scene-" + spec.ID,
				Name:     spec.Name,
				Domains:  append([]string(nil), spec.Domains...),
				Outbound: target,
			})
		}
		if len(spec.IPs) > 0 {
			out = append(out, configgen.Rule{
				ID:       "scene-" + spec.ID + "-ip",
				Name:     spec.Name,
				IPs:      append([]string(nil), spec.IPs...),
				Outbound: target,
			})
		}
	}
	return out
}

// MatchSceneTarget 在本地路由模拟器中判断目标域名或 IP 命中的内置场景及其出口。
func MatchSceneTarget(routes map[string]string, lowerTarget string, parsedIP netip.Addr, hasIP bool) (SceneSpec, string, bool) {
	for _, spec := range builtinScenes {
		target := strings.TrimSpace(routes[spec.ID])
		if target == "" || target == "follow" {
			continue
		}
		if !hasIP {
			for _, pattern := range spec.Domains {
				base := strings.TrimPrefix(strings.ToLower(pattern), "domain:")
				if base != "" && (lowerTarget == base || strings.HasSuffix(lowerTarget, "."+base)) {
					return spec, target, true
				}
			}
		} else {
			for _, cidr := range spec.IPs {
				if prefix, err := netip.ParsePrefix(cidr); err == nil && prefix.Contains(parsedIP) {
					return spec, target, true
				}
			}
		}
	}
	return SceneSpec{}, "", false
}
