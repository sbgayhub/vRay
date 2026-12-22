package app

import (
	"context"
	"fmt"
	"net/http"
	"sort"
	"strings"

	"github.com/sbgayhub/vray/internal/core/configgen"
	"github.com/sbgayhub/vray/internal/stealth"
	"github.com/sbgayhub/vray/internal/store"
)

func applyStealthToConfiggen(st store.StealthConfig, dst *configgen.Settings) {
	dst.DefaultFingerprint = stealth.ResolveUTLS(st)
	dst.TransportHeaders = stealth.TransportHeadersFor(st, "ws")
	dst.XHTTPHeaders = stealth.TransportHeadersFor(st, "xhttp")
	dst.TLSFragment = st.TLSFragment
	dst.FragMode = st.FragMode
	dst.FragLen = st.FragLen
	dst.FragInterval = st.FragInterval
	if st.ECHEnabled {
		dst.DefaultECHConfigList = strings.TrimSpace(st.ECHDoH)
	}
	dst.UDPNoise = st.UDPNoise
	dst.NoiseType = st.NoiseType
	dst.NoisePacket = st.NoisePacket
}

// clientForNode 总是把请求固定到选中节点，包括其私有凭据与完整传输配置。
func (s *Service) clientForNode(ctx context.Context, selected ProfileView) (*http.Client, func(), error) {
	profile, err := s.store.GetProfile(selected.ID)
	if err != nil {
		return nil, nil, fmt.Errorf("无法读取节点配置")
	}
	if !profile.UpdatedAt.Equal(selected.revision) {
		return nil, nil, fmt.Errorf("节点配置已变化，请重试")
	}
	secret, err := s.secretOfForOutbound(profile)
	if err != nil {
		return nil, nil, fmt.Errorf("无法读取节点凭据，请重新配置节点")
	}
	node := outboundOf(profile, secret)
	knownSecrets := nodeErrorSecrets(node)
	if s.nodeClient != nil {
		client, cleanup, err := s.nodeClient(ctx, node)
		if err != nil {
			return nil, nil, fmt.Errorf("无法建立节点测试通道：%s", scrubErrorDetail(err.Error(), knownSecrets...))
		}
		return client, cleanup, nil
	}

	var dialSet configgen.Settings
	allowStdTLSProbe := true
	if d, loadErr := s.store.Load(); loadErr == nil {
		if d.Settings.Stealth != nil {
			st := d.Settings.EffectiveStealth()
			applyStealthToConfiggen(st, &dialSet)
			allowStdTLSProbe = !st.NoStdTLSProbe
		}
		dnsCfg := d.Settings.EffectiveDNS()
		dialSet.TCPFastOpen = dnsCfg.TCPFastOpen
		dialSet.TCPMPTCP = dnsCfg.TCPMPTCP
		dialSet.HappyEyeballs = dnsCfg.HappyEyeballs
	}

	var client *http.Client
	var cleanup func()
	if provider, ok := s.engine.(interface {
		NodeHTTPClientWithSettings(context.Context, configgen.Outbound, configgen.Settings, bool) (*http.Client, func(), error)
	}); ok {
		client, cleanup, err = provider.NodeHTTPClientWithSettings(ctx, node, dialSet, allowStdTLSProbe)
	} else if provider, ok := s.engine.(interface {
		NodeHTTPClient(context.Context, configgen.Outbound) (*http.Client, func(), error)
	}); ok {
		client, cleanup, err = provider.NodeHTTPClient(ctx, node)
	} else {
		return nil, nil, fmt.Errorf("当前内核不支持节点网络测试")
	}
	if err != nil {
		return nil, nil, fmt.Errorf("无法建立节点测试通道：%s", scrubErrorDetail(err.Error(), knownSecrets...))
	}
	return client, cleanup, nil
}

func nodeErrorSecrets(node configgen.Outbound) []string {
	values := []string{node.Secret, node.FinalMaskParam, node.PreSharedKey}
	for key, value := range node.Headers {
		switch strings.ToLower(strings.TrimSpace(key)) {
		case "authorization", "proxy-authorization", "cookie", "set-cookie",
			"x-api-key", "x-auth-token", "api-key", "access-token", "token":
			values = append(values, value)
		}
	}
	sort.Slice(values, func(i, j int) bool { return len(values[i]) > len(values[j]) })
	return values
}
