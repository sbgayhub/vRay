package profiles

import (
	"encoding/json"

	"github.com/sbgayhub/vray/internal/core/configgen"
	"github.com/sbgayhub/vray/internal/store"
)

func Summarize(p store.Profile) (detail, security string) {
	protoUpper := encodeProtoBadge(string(p.Protocol))
	var o configgen.Outbound
	if len(p.RawOutbound) > 0 {
		_ = json.Unmarshal(p.RawOutbound, &o)
	}
	var detailParts []string
	detailParts = append(detailParts, protoUpper)
	switch {
	case o.Security == "reality":
		detailParts = append(detailParts, "REALITY")
	case p.Protocol == store.ProtoHysteria2 || o.Protocol == "hysteria" || o.Network == "hysteria":
		detailParts = append(detailParts, "QUIC")
	case o.Network != "" && o.Network != "tcp":
		detailParts = append(detailParts, encodeTransportLabel(o.Network))
	case o.Method != "":
		detailParts = append(detailParts, encodeCipherShort(o.Method))
	case o.Security == "tls":
		detailParts = append(detailParts, "TLS")
	}

	var secParts []string
	switch {
	case o.Flow != "":
		secParts = append(secParts, o.Flow)
	case o.Security == "reality":
		secParts = append(secParts, "REALITY")
	case p.Protocol == store.ProtoHysteria2 || o.Protocol == "hysteria":
		secParts = append(secParts, "QUIC TLS 1.3 (UDP)")
	case o.Security == "tls":
		secParts = append(secParts, "TLS 1.3")
	case o.Method != "":
		secParts = append(secParts, o.Method)
	}
	if o.Network != "" && o.Network != "tcp" && o.Network != "hysteria" {
		secParts = append(secParts, encodeTransportLabel(o.Network))
	}
	if o.Fingerprint != "" {
		secParts = append(secParts, o.Fingerprint)
	} else if o.SNI != "" && len(secParts) < 2 {
		secParts = append(secParts, o.SNI)
	}
	if len(secParts) == 0 {
		secParts = append(secParts, "TCP")
	}
	return joinNonEmpty(detailParts, " · "), joinNonEmpty(secParts, " / ")
}

func encodeProtoBadge(proto string) string {
	switch proto {
	case "shadowsocks":
		return "SS"
	case "hysteria2", "hysteria":
		return "HYSTERIA2"
	case "vless":
		return "VLESS"
	case "vmess":
		return "VMESS"
	case "trojan":
		return "TROJAN"
	default:
		return proto
	}
}

func encodeTransportLabel(netName string) string {
	switch netName {
	case "ws":
		return "WS"
	case "grpc":
		return "gRPC"
	case "xhttp", "splithttp":
		return "XHTTP"
	case "httpupgrade":
		return "HTTPUpgrade"
	case "kcp":
		return "mKCP"
	default:
		return netName
	}
}

func encodeCipherShort(method string) string {
	if len(method) > 16 && method[:5] == "2022-" {
		return "2022-BLAKE3"
	}
	return method
}

func joinNonEmpty(items []string, sep string) string {
	out := ""
	for _, item := range items {
		if item == "" {
			continue
		}
		if out != "" {
			out += sep
		}
		out += item
	}
	return out
}
