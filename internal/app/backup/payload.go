package backup

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/sbgayhub/vray/internal/app/policy"
	"github.com/sbgayhub/vray/internal/app/prefs"
	"github.com/sbgayhub/vray/internal/app/probe"
	"github.com/sbgayhub/vray/internal/core/configgen"
	"github.com/sbgayhub/vray/internal/store"
)

// Version 是当前配置备份格式版本。
const Version = 1

// Payload 是配置导出与恢复的 JSON 负载。
// 出于安全隔离，备份绝不包含任何明文凭据（节点密钥、订阅地址、局域网密码或 API 密钥）。
// Rules / Groups / Sources 不使用 omitempty，以便区分“未包含该字段（nil）”与“显式空数组（[]）”。
type Payload struct {
	Version         int                 `json:"version"`
	ExportedAt      time.Time           `json:"exportedAt"`
	IncludeProfiles bool                `json:"includeProfiles"`
	Settings        store.Settings      `json:"settings"`
	Rules           []store.Rule        `json:"rules"`
	Groups          []store.PolicyGroup `json:"groups"`
	Sources         []store.Source      `json:"sources"`
	Profiles        []store.Profile     `json:"profiles,omitempty"`
}

func Validate(p Payload) error {
	set := p.Settings
	if set.MixedPort != 0 && (set.MixedPort < 1 || set.MixedPort > 65535) {
		return fmt.Errorf("导入备份：本地端口 %d 超出 1–65535 范围", set.MixedPort)
	}
	if set.Mode != "" {
		switch set.Mode {
		case "system-proxy", "local-proxy", "tun":
		default:
			return fmt.Errorf("导入备份：不支持的模式 %q", set.Mode)
		}
	}
	if set.RoutingMode != "" {
		switch set.RoutingMode {
		case "rule", "global", "direct":
		default:
			return fmt.Errorf("导入备份：不支持的路由模式 %q", set.RoutingMode)
		}
	}
	if set.LogLevel != "" {
		switch set.LogLevel {
		case "debug", "info", "warning", "error", "none":
		default:
			return fmt.Errorf("导入备份：不支持的日志级别 %q", set.LogLevel)
		}
	}
	if set.ProbeURL != "" && !prefs.IsHTTPURL(set.ProbeURL) {
		return fmt.Errorf("导入备份：探测地址无效")
	}
	if set.Theme != "" {
		switch set.Theme {
		case "system", "light", "dark":
		default:
			return fmt.Errorf("导入备份：不支持的主题 %q", set.Theme)
		}
	}
	if set.Material != "" {
		switch set.Material {
		case "none", "mica", "micaAlt", "acrylic", "liquidGlass":
		default:
			return fmt.Errorf("导入备份：不支持的窗口材质 %q", set.Material)
		}
	}
	if set.LatencyConcurrency != 0 && (set.LatencyConcurrency < probe.ConcurrencyMin || set.LatencyConcurrency > probe.ConcurrencyMax) {
		return fmt.Errorf("导入备份：测速并行数 %d 超出 %d–%d 范围", set.LatencyConcurrency, probe.ConcurrencyMin, probe.ConcurrencyMax)
	}
	if set.LatencyTimeoutMS != 0 && (set.LatencyTimeoutMS < probe.TimeoutMSMin || set.LatencyTimeoutMS > probe.TimeoutMSMax) {
		return fmt.Errorf("导入备份：测速超时 %d 毫秒超出 %d–%d 范围", set.LatencyTimeoutMS, probe.TimeoutMSMin, probe.TimeoutMSMax)
	}
	if set.LatencyIntervalMinutes != 0 && (set.LatencyIntervalMinutes < probe.IntervalMinutesMin || set.LatencyIntervalMinutes > probe.IntervalMinutesMax) {
		return fmt.Errorf("导入备份：自动测速间隔 %d 分钟超出 %d–%d 范围", set.LatencyIntervalMinutes, probe.IntervalMinutesMin, probe.IntervalMinutesMax)
	}

	var tun store.TunSettings
	if set.Tun != nil {
		tun = *set.Tun
	}
	var st store.StealthConfig
	if set.Stealth != nil {
		st = *set.Stealth
	}
	var dnsCfg store.DNSKernelConfig
	if set.DNS != nil {
		dnsCfg = *set.DNS
	}
	if msg := prefs.ValidateExtended(tun, st, dnsCfg); msg != "" {
		return fmt.Errorf("导入备份：%s", msg)
	}

	for _, src := range p.Sources {
		switch strings.TrimSpace(src.FetchMode) {
		case "", "auto", "direct", "proxy":
		default:
			return fmt.Errorf("导入备份：订阅 %q 的拉取模式 %q 无效", src.Name, src.FetchMode)
		}
		if inc := strings.TrimSpace(src.IncludeRegex); inc != "" {
			if _, err := regexp.Compile(inc); err != nil {
				return fmt.Errorf("导入备份：订阅 %q 的包含过滤正则无效：%w", src.Name, err)
			}
		}
		if exc := strings.TrimSpace(src.ExcludeRegex); exc != "" {
			if _, err := regexp.Compile(exc); err != nil {
				return fmt.Errorf("导入备份：订阅 %q 的排除过滤正则无效：%w", src.Name, err)
			}
		}
	}

	for _, r := range p.Rules {
		if problems := configgen.ValidateRule(policy.ConfigRule(r)); len(problems) > 0 {
			return fmt.Errorf("导入备份：规则 %q 无效（%s：%s）", r.Name, problems[0].Value, problems[0].Message)
		}
	}
	return nil
}

func NormalizeSettings(imported, existing store.Settings) store.Settings {
	def := store.DefaultSettings()
	out := imported
	// 本地凭据引用与条款同意记录以本机状态为准。
	out.LANPassRef = existing.LANPassRef
	out.LookupKeyConfigured = existing.LookupKeyConfigured
	if out.TermsAcceptedVersion < existing.TermsAcceptedVersion {
		out.TermsAcceptedVersion = existing.TermsAcceptedVersion
		out.TermsAcceptedAt = existing.TermsAcceptedAt
	}
	if out.Mode == "" {
		out.Mode = def.Mode
	}
	if out.RoutingMode == "" {
		out.RoutingMode = def.RoutingMode
	}
	if out.MixedPort <= 0 || out.MixedPort > 65535 {
		out.MixedPort = def.MixedPort
	}
	if out.LogLevel == "" {
		out.LogLevel = def.LogLevel
	}
	if out.ProbeURL == "" {
		out.ProbeURL = def.ProbeURL
	}
	if out.Theme == "" {
		out.Theme = def.Theme
	}
	if out.Language == "" {
		out.Language = def.Language
	}
	if out.Accent == "" {
		out.Accent = def.Accent
	}
	if out.Material == "" {
		out.Material = def.Material
	}
	if out.MaterialOpacity == 0 {
		out.MaterialOpacity = store.DefaultMaterialOpacity
	} else if out.MaterialOpacity < store.MinMaterialOpacity {
		out.MaterialOpacity = store.MinMaterialOpacity
	} else if out.MaterialOpacity > store.MaxMaterialOpacity {
		out.MaterialOpacity = store.MaxMaterialOpacity
	}
	if out.LatencyIntervalMinutes <= 0 {
		out.LatencyIntervalMinutes = store.DefaultLatencyIntervalMinutes
	} else if out.LatencyIntervalMinutes > probe.IntervalMinutesMax {
		out.LatencyIntervalMinutes = probe.IntervalMinutesMax
	}
	if out.LatencyConcurrency <= 0 {
		out.LatencyConcurrency = def.LatencyConcurrency
	} else if out.LatencyConcurrency > probe.ConcurrencyMax {
		out.LatencyConcurrency = probe.ConcurrencyMax
	}
	if out.LatencyTimeoutMS <= 0 {
		out.LatencyTimeoutMS = def.LatencyTimeoutMS
	} else if out.LatencyTimeoutMS > probe.TimeoutMSMax {
		out.LatencyTimeoutMS = probe.TimeoutMSMax
	}
	out.LANUser = strings.TrimSpace(out.LANUser)
	return out
}
