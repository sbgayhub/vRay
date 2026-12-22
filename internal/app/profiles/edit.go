package profiles

import (
	"encoding/json"
	"strings"

	"github.com/sbgayhub/vray/internal/core/configgen"
	"github.com/sbgayhub/vray/internal/store"
)

// Edit 是节点可编辑的部分，由编辑对话框收集。
type Edit struct {
	ID       string
	Name     string
	Address  string
	Port     int
	Favorite bool

	// UpdateAdvanced 为 true 时将下方抗审查与链式跳板字段无损更新到 RawOutbound。
	UpdateAdvanced       bool
	DialerProxy          string
	FinalMask            string
	FinalMaskParam       string
	FragmentMode         string
	Mldsa65Verify        string
	PinnedPeerCertSHA256 string
	ECHConfigList        string
}

// EditProblem 是一个无法保存的字段，以用户需要修复的控件为键。对话框把
// 消息渲染在该控件下方并禁用保存，从而在进入存储前拦截坏节点。
type EditProblem struct {
	Field   string // 字段：name | address | port | publicKey
	Message string
}

// EditProblems 返回编辑内容相对已存储节点的全部问题。空结果表示可以保存。
//
// 公钥不可编辑：它来自分享链接并保存在出站配置中。缺少公钥的 REALITY
// 节点根本无法连接，因此对话框没有有用的补救办法；诚实的做法是拒绝
// 保存并说明原因，而不是存下一个稍后以 TLS 错误失败的节点。
func EditProblems(e Edit, stored store.Profile) []EditProblem {
	var out []EditProblem
	if strings.TrimSpace(e.Name) == "" {
		out = append(out, EditProblem{"name", "名称不能为空"})
	}
	if strings.TrimSpace(e.Address) == "" {
		out = append(out, EditProblem{"address", "地址不能为空"})
	}
	if e.Port <= 0 || e.Port > 65535 {
		out = append(out, EditProblem{"port", "端口需在 1–65535 之间"})
	}
	if strings.EqualFold(string(stored.Protocol), "vless") {
		var o configgen.Outbound
		if len(stored.RawOutbound) > 0 {
			_ = json.Unmarshal(stored.RawOutbound, &o)
		}
		if o.Security == "reality" && strings.TrimSpace(o.PublicKey) == "" {
			out = append(out, EditProblem{"publicKey", "REALITY 节点缺少公钥（pbk），无法连接"})
		}
	}
	return out
}
