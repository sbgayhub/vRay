package suburl

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/sbgayhub/vray/internal/core/configgen"
	"github.com/sbgayhub/vray/internal/store"
	"go.yaml.in/yaml/v4"
)

type clashProxy struct {
	Name           string   `yaml:"name"`
	Type           string   `yaml:"type"`
	Server         string   `yaml:"server"`
	Port           int      `yaml:"port"`
	UUID           string   `yaml:"uuid"`
	Password       string   `yaml:"password"`
	Obfs           string   `yaml:"obfs"`
	ObfsPassword   string   `yaml:"obfs-password"`
	FinalMask      string   `yaml:"finalmask"`
	FinalMaskParam string   `yaml:"finalmaskParam"`
	Cipher         string   `yaml:"cipher"`
	TLS            bool     `yaml:"tls"`
	SkipCert       bool     `yaml:"skip-cert-verify"`
	ServerName     string   `yaml:"servername"`
	SNI            string   `yaml:"sni"`
	Fingerprint    string   `yaml:"client-fingerprint"`
	Flow           string   `yaml:"flow"`
	Network        string   `yaml:"network"`
	ALPN           []string `yaml:"alpn"`
	WS             struct {
		Path    string            `yaml:"path"`
		Headers map[string]string `yaml:"headers"`
	} `yaml:"ws-opts"`
	GRPC struct {
		Service string `yaml:"grpc-service-name"`
	} `yaml:"grpc-opts"`
	Reality struct {
		PublicKey string `yaml:"public-key"`
		ShortID   string `yaml:"short-id"`
	} `yaml:"reality-opts"`
}

func parseClash(text string) Result {
	result := Result{Profiles: []store.Profile{}, Groups: []store.PolicyGroup{}, Diagnostics: []Diagnostic{}}
	var document struct {
		Proxies []clashProxy `yaml:"proxies"`
		Groups  []struct {
			Name     string   `yaml:"name"`
			Type     string   `yaml:"type"`
			Members  []string `yaml:"proxies"`
			URL      string   `yaml:"url"`
			Interval int      `yaml:"interval"`
		} `yaml:"proxy-groups"`
	}
	if err := yaml.Load([]byte(text), &document, yaml.WithV2Defaults()); err != nil {
		result.Diagnostics = append(result.Diagnostics, Diagnostic{Field: "format", Message: "Clash 订阅格式无效"})
		return result
	}
	for i, p := range document.Proxies {
		protocol := strings.ToLower(p.Type)
		if protocol == "ss" {
			protocol = "shadowsocks"
		}
		if protocol == "hy2" {
			protocol = "hysteria2"
		}
		switch protocol {
		case "vless", "vmess", "trojan", "shadowsocks", "hysteria2":
		default:
			result.Diagnostics = append(result.Diagnostics, Diagnostic{Line: i + 1, Field: "protocol", Message: fmt.Sprintf("不支持的协议 %q", protocol)})
			continue
		}
		secret := p.Password
		if protocol == "vless" || protocol == "vmess" {
			secret = p.UUID
		}
		if p.Name == "" || p.Server == "" || p.Port < 1 || p.Port > 65535 || secret == "" {
			result.Diagnostics = append(result.Diagnostics, Diagnostic{Line: i + 1, Field: "node", Message: "节点缺少名称、服务器、端口或凭据"})
			continue
		}
		network := p.Network
		if network == "splithttp" {
			network = "xhttp"
		}
		wsHost := ""
		for k, v := range p.WS.Headers {
			if strings.EqualFold(k, "Host") {
				wsHost = v
				break
			}
		}
		o := configgen.Outbound{Name: p.Name, Protocol: protocol, Address: p.Server, Port: p.Port, Secret: secret,
			Method: p.Cipher, Network: network, SNI: p.SNI, Fingerprint: p.Fingerprint, Flow: p.Flow,
			ALPN: strings.Join(p.ALPN, ","), AllowInsecure: p.SkipCert, Path: p.WS.Path, Host: wsHost, Service: p.GRPC.Service,
			FinalMask: p.FinalMask, FinalMaskParam: p.FinalMaskParam}
		if o.SNI == "" {
			o.SNI = p.ServerName
		}
		if p.TLS || protocol == "trojan" || protocol == "hysteria2" {
			o.Security = "tls"
		}
		if p.Reality.PublicKey != "" {
			o.Security = "reality"
			o.PublicKey = p.Reality.PublicKey
			o.ShortID = p.Reality.ShortID
		}
		if protocol == "hysteria2" {
			finalMask, finalMaskParam, diag := resolveHysteria2Obfs(p.Obfs, p.ObfsPassword, o.FinalMask, o.FinalMaskParam)
			if diag != nil {
				diag.Line = i + 1
				result.Diagnostics = append(result.Diagnostics, *diag)
				continue
			}
			o.FinalMask, o.FinalMaskParam = finalMask, finalMaskParam
		}
		raw, _ := json.Marshal(o)
		result.Profiles = append(result.Profiles, store.Profile{Name: p.Name, Protocol: store.Protocol(protocol), Address: p.Server, Port: p.Port, SecretRef: secret, RawOutbound: raw})
	}
	for _, g := range document.Groups {
		switch g.Type {
		case "select", "url-test", "fallback", "load-balance":
			if g.Name != "" && len(g.Members) > 0 {
				result.Groups = append(result.Groups, store.PolicyGroup{Name: g.Name, Type: g.Type, Members: g.Members, URL: g.URL, Interval: g.Interval})
			}
		default:
			result.Diagnostics = append(result.Diagnostics, Diagnostic{Field: "group", Message: "不支持的策略组类型：" + g.Type})
		}
	}
	return result
}
