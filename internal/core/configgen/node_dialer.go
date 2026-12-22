package configgen

import "encoding/json"

// BuildNodeDialer 复用节点完整的协议/传输设置，但不打开本地监听，
// 也不添加路由规则或直连回退。
func BuildNodeDialer(node Outbound) ([]byte, error) {
	return BuildNodeDialerWithSettings(node, Settings{})
}

// BuildNodeDialerWithSettings 在单节点直拨配置中同时继承全局抗审查设置（uTLS 指纹、
// 传输伪装头、TLS Fragment、ECH、UDP Noise 等），避免测速与出口 IP 探测退化为无指纹握手。
func BuildNodeDialerWithSettings(node Outbound, set Settings) ([]byte, error) {
	in := Input{Active: node, Mode: ModeSystemProxy, Settings: Settings{MixedPort: 1}}
	for _, diagnostic := range validate(in) {
		if diagnostic.blocks() {
			return nil, ErrInvalid
		}
	}
	return json.Marshal(struct {
		Outbounds []outbound `json:"outbounds"`
	}{Outbounds: []outbound{buildProxy("", node, set)}})
}
