package app

import (
	"fmt"
	"net/netip"
	"slices"
	"strings"

	"github.com/sbgayhub/vray/internal/core/configgen"
	"github.com/sbgayhub/vray/internal/store"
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

func validOutboundTargetInData(target string, d store.Data) bool {
	switch target {
	case configgen.TagDirect, configgen.TagProxy, configgen.TagBlock:
		return true
	}
	if gid, ok := strings.CutPrefix(target, configgen.PolicyTargetPrefix); ok && gid != "" {
		for _, g := range d.Groups {
			if g.ID == gid {
				return true
			}
		}
		return false
	}
	if nid, ok := strings.CutPrefix(target, configgen.NodeTargetPrefix); ok && nid != "" {
		for _, p := range d.Profiles {
			if p.ID == nid {
				return true
			}
		}
		return false
	}
	return false
}

// SetSceneOutbound 设置某个场景（ai / streaming / dev / social / default）的出口目标，并在已连接时平滑重连生效。
func (s *Service) SetSceneOutbound(sceneID, target string) <-chan struct{} {
	target = strings.TrimSpace(target)
	if sceneID == "default" {
		if gid, ok := strings.CutPrefix(target, configgen.PolicyTargetPrefix); ok && gid != "" {
			return s.SetPolicy(gid, "", true)
		}
		if nid, ok := strings.CutPrefix(target, configgen.NodeTargetPrefix); ok && nid != "" {
			return s.runAsync(func() {
				if s.state.Snapshot().Settings.ActiveGroup != "" {
					<-s.SetPolicy("", "", true)
				}
				s.UseProfile(nid)
			})
		}
		if target == "" || target == configgen.TagProxy {
			return s.SetPolicy("", "", true)
		}
	}
	return s.runAsync(func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if _, ok := SceneByID(sceneID); !ok {
			s.setProblem("SCENE_INVALID", "未知的分流场景", nil)
			return
		}
		d, err := s.store.Load()
		if err != nil {
			s.setProblem("STORE_ERROR", "读取配置失败", err)
			return
		}
		if target != "" && target != "follow" && !validOutboundTargetInData(target, d) {
			s.setProblem("SCENE_INVALID", "所选场景出口不存在", nil)
			return
		}
		prev := ""
		if d.Settings.SceneRoutes != nil {
			prev = d.Settings.SceneRoutes[sceneID]
		}
		normalized := target
		if normalized == "follow" {
			normalized = ""
		}
		if prev == normalized {
			return
		}
		if d.Settings.SceneRoutes == nil {
			d.Settings.SceneRoutes = map[string]string{}
		}
		if normalized == "" {
			delete(d.Settings.SceneRoutes, sceneID)
		} else {
			d.Settings.SceneRoutes[sceneID] = normalized
		}
		if err := s.store.SetSettings(d.Settings); err != nil {
			s.setProblem("STORE_ERROR", "保存场景分流失败", err)
			return
		}
		wasConnected := s.state.Snapshot().Phase == PhaseConnected
		if err := s.Load(); err != nil {
			s.setProblem("STORE_ERROR", "读取配置失败", err)
			return
		}
		if wasConnected && d.Settings.RoutingMode == "rule" {
			if err := s.reconnectAfterPolicyChange(true, d.Settings.RoutingMode); err != nil {
				s.setProblem("CORE_START_FAILED", "应用分流出口失败", err)
			}
		}
	})
}

// CreateAndBindScenePolicy 一键创建常用策略组（如「最低延迟」「手动选择」或「美国固定出口」）并立即绑定到指定场景或默认出口。
func (s *Service) CreateAndBindScenePolicy(sceneID, baseName, kind, exitCountry string) <-chan struct{} {
	return s.runAsync(func() {
		s.mu.Lock()
		d, err := s.store.Load()
		if err != nil {
			s.mu.Unlock()
			s.setProblem("STORE_ERROR", "读取配置失败", err)
			return
		}
		if !validPolicyGroupType(kind) {
			s.mu.Unlock()
			s.setProblem("POLICY_INVALID", "无效的策略类型", nil)
			return
		}
		name := strings.TrimSpace(baseName)
		if name == "" {
			name = "新建策略"
		}
		candidate := name
		for seq := 2; slices.ContainsFunc(d.Groups, func(g store.PolicyGroup) bool { return g.Name == candidate }); seq++ {
			candidate = fmt.Sprintf("%s %d", name, seq)
		}
		var members []string
		if strings.TrimSpace(exitCountry) == "" {
			for _, p := range d.Profiles {
				members = append(members, p.ID)
			}
		}
		if strings.TrimSpace(exitCountry) == "" && len(members) == 0 {
			s.mu.Unlock()
			s.setProblem("NO_PROFILE", "请先导入节点后再创建策略", nil)
			return
		}
		token := newID()
		groupID := "custom:" + token
		selected := ""
		if (kind == "select" || kind == "fixed") && len(members) > 0 {
			selected = members[0]
		}
		interval := 0
		probeURL := ""
		if kind == "url-test" || kind == "fallback" || kind == "load-balance" {
			interval = 180
			probeURL = d.Settings.ProbeURL
			if probeURL == "" {
				probeURL = "https://www.gstatic.com/generate_204"
			}
		}
		d.Groups = append(d.Groups, store.PolicyGroup{
			ID:          groupID,
			SourceID:    groupID,
			Name:        candidate,
			Type:        kind,
			ExitCountry: strings.TrimSpace(exitCountry),
			Members:     members,
			Selected:    selected,
			URL:         probeURL,
			Interval:    interval,
		})
		if err := s.store.Save(d); err != nil {
			s.mu.Unlock()
			s.setProblem("STORE_ERROR", "创建策略组失败", err)
			return
		}
		_ = s.Load()
		s.mu.Unlock()

		<-s.SetSceneOutbound(sceneID, configgen.PolicyTargetPrefix+groupID)
	})
}
