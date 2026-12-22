package prefs

import (
	"github.com/sbgayhub/vray/internal/devnet"
	"github.com/sbgayhub/vray/internal/store"
)

// View 是设置页的模型。
//
// 每次 Load 都从存储构建，页面自己从不读文件：视图不做 IO。
type View struct {
	ActiveGroup            string                `json:"activeGroup,omitempty"`
	Language               string                `json:"language"`
	LookupKeyConfigured    bool                  `json:"ipLookupConfigured,omitempty"`
	Accent                 string                `json:"accent"`
	Theme                  string                `json:"theme"`
	Material               string                `json:"material"`
	MaterialOpacity        int                   `json:"materialOpacity"`
	SceneRoutes            map[string]string     `json:"sceneRoutes,omitempty"`
	Mode                   string                `json:"mode"`
	RoutingMode            string                `json:"routingMode"`
	MixedPort              int                   `json:"mixedPort"`
	AllowLAN               bool                  `json:"allowLan,omitempty"`
	LANAuth                bool                  `json:"lanAuth,omitempty"`
	LANUser                string                `json:"lanUser,omitempty"`
	LANPassConfigured      bool                  `json:"lanPassConfigured,omitempty"`
	LogLevel               string                `json:"logLevel"`
	ProbeURL               string                `json:"probeUrl"`
	AutoLatencyTest        bool                  `json:"autoLatencyTest"`
	LatencyIntervalMinutes int                   `json:"latencyIntervalMinutes"`
	LatencyConcurrency     int                   `json:"latencyConcurrency"`
	LatencyTimeoutMS       int                   `json:"latencyTimeoutMs"`
	CloseToTray            bool                  `json:"closeToTray"`
	OpenAtLogin            bool                  `json:"openAtLogin"`
	AutoReconnect          bool                  `json:"autoReconnect"`
	AutoUpdateChecks       bool                  `json:"autoUpdateChecks"`
	TrackProcesses         bool                  `json:"trackProcesses"`
	DevNet                 devnet.Config         `json:"devNet"`
	Tun                    store.TunSettings     `json:"tun"`
	Stealth                store.StealthConfig   `json:"stealth"`
	DNS                    store.DNSKernelConfig `json:"dns"`
}

// FromStore 把已存储设置转换为页面模型。
func FromStore(s store.Settings) View {
	dn := devnet.DefaultConfig()
	if s.DevNet != nil {
		dn = *s.DevNet
	}
	opacity := s.MaterialOpacity
	if opacity <= 0 {
		opacity = store.DefaultMaterialOpacity
	}
	var scenes map[string]string
	if len(s.SceneRoutes) > 0 {
		scenes = make(map[string]string, len(s.SceneRoutes))
		for k, v := range s.SceneRoutes {
			if v != "" && v != "follow" {
				scenes[k] = v
			}
		}
	}
	intervalMins := s.LatencyIntervalMinutes
	if intervalMins <= 0 {
		intervalMins = store.DefaultLatencyIntervalMinutes
	}
	return View{
		ActiveGroup:            s.ActiveGroup,
		Language:               s.Language,
		LookupKeyConfigured:    s.LookupKeyConfigured,
		Accent:                 s.Accent,
		Theme:                  s.Theme,
		Material:               s.Material,
		MaterialOpacity:        opacity,
		SceneRoutes:            scenes,
		Mode:                   s.Mode,
		RoutingMode:            s.RoutingMode,
		MixedPort:              s.MixedPort,
		AllowLAN:               s.AllowLAN,
		LANAuth:                s.LANAuth,
		LANUser:                s.LANUser,
		LANPassConfigured:      s.LANPassRef != "",
		LogLevel:               s.LogLevel,
		ProbeURL:               s.ProbeURL,
		AutoLatencyTest:        !s.AutoLatencyOff,
		LatencyIntervalMinutes: intervalMins,
		LatencyConcurrency:     s.LatencyConcurrency,
		LatencyTimeoutMS:       s.LatencyTimeoutMS,
		CloseToTray:            s.CloseToTray,
		OpenAtLogin:            s.OpenAtLogin,
		AutoReconnect:          s.AutoReconnect,
		AutoUpdateChecks:       s.AutoUpdateChecks,
		TrackProcesses:         s.TrackProcesses,
		DevNet:                 dn,
		Tun:                    s.EffectiveTun(),
		Stealth:                s.EffectiveStealth(),
		DNS:                    s.EffectiveDNS(),
	}
}

func Clone(v View) View {
	if v.SceneRoutes != nil {
		cloned := make(map[string]string, len(v.SceneRoutes))
		for k, val := range v.SceneRoutes {
			cloned[k] = val
		}
		v.SceneRoutes = cloned
	}
	if v.DevNet.Extras != nil {
		v.DevNet.Extras = append([]string(nil), v.DevNet.Extras...)
	}
	v.Stealth = CloneStealth(v.Stealth)
	v.DNS = CloneDNS(v.DNS)
	return v
}

func CloneStealth(c store.StealthConfig) store.StealthConfig {
	if c.Scopes != nil {
		cloned := make(map[string]bool, len(c.Scopes))
		for k, val := range c.Scopes {
			cloned[k] = val
		}
		c.Scopes = cloned
	}
	return c
}

func CloneDNS(c store.DNSKernelConfig) store.DNSKernelConfig {
	if c.SniffExcluded != nil {
		c.SniffExcluded = append([]string(nil), c.SniffExcluded...)
	}
	if c.Hosts != nil {
		c.Hosts = append([]store.StaticHost(nil), c.Hosts...)
	}
	return c
}
