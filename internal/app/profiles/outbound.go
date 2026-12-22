package profiles

import (
	"encoding/json"

	"github.com/sbgayhub/vray/internal/core/configgen"
	"github.com/sbgayhub/vray/internal/store"
)

// Outbound 把存储的节点转换为 configgen 需要的出站配置。凭据单独传入，
// 因为它保存在凭据保管器中而不是普通存储里。
//
// 先合并 RawOutbound，再覆盖身份字段，这样在 UI 中编辑过的节点（新名称、
// 地址或端口）仍保留分享链接带来的传输与安全配置。只根据持久化列构建
// 出站会把 REALITY/WS 节点悄悄降级成普通 TCP；那正是导入修复要避免的
// 故障模式，在这里重做等于晚一层把修复又撤销。
func Outbound(p store.Profile, secret string) configgen.Outbound {
	o := configgen.Outbound{}
	if len(p.RawOutbound) > 0 {
		// 畸形负载不能阻止连接，因此吞掉错误，下面的列仍然描述一个可用节点。
		_ = json.Unmarshal(p.RawOutbound, &o)
	}
	o.Name = p.Name
	o.Protocol = string(p.Protocol)
	o.Address = p.Address
	o.Port = p.Port
	o.Secret = secret
	// hysteria2 节点没有自己的网络层：其传输就是 hysteria，生成器据此
	// 启用 QUIC/TLS。留空会让本已正确导入的节点报“不支持的协议”。
	if o.Protocol == "hysteria2" || o.Protocol == "hysteria" {
		o.Network = "hysteria"
	}
	return o
}
