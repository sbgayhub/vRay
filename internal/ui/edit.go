package ui

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/Cyenoch/mygoicons/lucide"
	"github.com/ELY-Open-Source/CrychicUI/form"
	"github.com/egoist/mygo/ui"

	"github.com/sbgayhub/vray/internal/app/profiles"
	"github.com/sbgayhub/vray/internal/core/configgen"
	"github.com/sbgayhub/vray/internal/store"
	"github.com/sbgayhub/vray/internal/ui/widget"
)

// editForm 是节点编辑对话框自身的状态，由根视图持有。
//
// 它有意设为视图本地状态：输入时不得访问服务，且只有该对话框读取这些字段。
// 离开此结构体的唯一内容，是保存时经过完整校验的 ProfileEdit。
type editForm struct {
	open bool

	id       string
	name     string
	address  string
	port     string // 文本类型，避免输入到一半的端口变成 0
	favorite bool

	// v3 抗审查与链式代理高级参数
	dialerProxy          string
	finalMask            string
	finalMaskParam       string
	fragmentMode         string
	mldsa65Verify        string
	pinnedPeerCertSHA256 string
	echConfigList        string

	// stored 是存储中的节点，用于校验：其中包含协议和出站 JSON，
	// 二者均不可编辑。
	stored store.Profile
	// problems 是本帧的 EditProblems 快照，用于渲染。
	problems []profiles.EditProblem
}

// load 从已存储的节点填充表单。
func (f *editForm) load(p store.Profile) {
	f.id = p.ID
	f.name = p.Name
	f.address = p.Address
	f.port = strconv.Itoa(p.Port)
	f.favorite = p.Favorite
	var ob configgen.Outbound
	if len(p.RawOutbound) > 0 {
		_ = json.Unmarshal(p.RawOutbound, &ob)
	}
	f.dialerProxy = ob.DialerProxy
	f.finalMask = ob.FinalMask
	if f.finalMask == "" {
		f.finalMask = "none"
	}
	f.finalMaskParam = ob.FinalMaskParam
	f.fragmentMode = ob.FragmentMode
	if f.fragmentMode == "" {
		f.fragmentMode = "global"
	}
	f.mldsa65Verify = ob.Mldsa65Verify
	f.pinnedPeerCertSHA256 = ob.PinnedPeerCertSHA256
	f.echConfigList = ob.ECHConfigList
	f.stored = p
	f.open = true
}

// edit 返回对话框的当前值。
func (f *editForm) edit() profiles.Edit {
	port, _ := strconv.Atoi(strings.TrimSpace(f.port))
	mask := strings.TrimSpace(f.finalMask)
	if mask == "none" {
		mask = ""
	}
	frag := strings.TrimSpace(f.fragmentMode)
	if frag == "global" {
		frag = ""
	}
	return profiles.Edit{
		ID:                   f.id,
		Name:                 f.name,
		Address:              f.address,
		Port:                 port,
		Favorite:             f.favorite,
		UpdateAdvanced:       true,
		DialerProxy:          strings.TrimSpace(f.dialerProxy),
		FinalMask:            mask,
		FinalMaskParam:       strings.TrimSpace(f.finalMaskParam),
		FragmentMode:         frag,
		Mldsa65Verify:        strings.TrimSpace(f.mldsa65Verify),
		PinnedPeerCertSHA256: strings.TrimSpace(f.pinnedPeerCertSHA256),
		ECHConfigList:        strings.TrimSpace(f.echConfigList),
	}
}

// problemFor 返回某个字段的错误消息，没有则返回 ""。
func (f *editForm) problemFor(field string) string {
	for _, p := range f.problems {
		if p.Field == field {
			return p.Message
		}
	}
	return ""
}

// openEdit 开始编辑指定 ID 的节点。
//
// 存储读取在点击时发生，而不是在每帧中进行：Profile() 属于 IO，
// 视图不得每帧执行 IO。
func (r *Root) openEdit(id string) {
	p, ok := r.svc.Profile(id)
	if !ok {
		return
	}
	r.editF.load(p)
}

// editDialog 在页面上方绘制节点编辑器。
//
// 任一字段无效时禁用保存，每条消息显示在其对应控件下方。缺少公钥的 REALITY
// 是值得单独说明的情况：节点无法连接，而公钥又不是用户能在这里输入的内容，
// 因此对话框会说明原因，而不是允许保存。
func (r *Root) editDialog(c *ui.Context) {
	f := &r.editF
	if !f.open {
		return
	}
	t := c.Theme()

	// 每帧根据当前输入重新计算，因此字段修正后错误会立即消失。
	f.problems = profiles.EditProblems(f.edit(), f.stored)

	r.modal(c, "编辑节点", &f.open, func() {
		_, height := c.Size()
		fieldH := min(float32(340), max(float32(180), height-200))
		if r.renderingPopup {
			fieldH = max(float32(180), r.popupLayoutHeight-180)
		}
		ui.Column(c).FillWidth().Gap(t.Space(3)).Children(func() {
			ui.Text(c, fmt.Sprintf("%s · %s", f.stored.Protocol, f.stored.Name)).
				TextColor(t.TextMuted).FontSize(t.Rem(0.85))

			r.scroll.Scroll(c).FillWidth().MaxHeight(fieldH).Children(func() {
				ui.Column(c).FillWidth().Gap(t.Space(3)).Children(func() {
					form.FieldGroup(c, widget.Tr(c, "名称"), form.FieldGroupOptions{Error: f.problemFor("name")}, func() {
						ui.TextInput(c, &f.name).FillWidth()
					})
					form.FieldGroup(c, widget.Tr(c, "地址"), form.FieldGroupOptions{Error: f.problemFor("address")}, func() {
						ui.TextInput(c, &f.address).FillWidth()
					})
					form.FieldGroup(c, widget.Tr(c, "端口"), form.FieldGroupOptions{Error: f.problemFor("port")}, func() {
						ui.TextInput(c, &f.port).FillWidth()
					})
					ui.Checkbox(c, &f.favorite, widget.Tr(c, "收藏"))

					ui.Divider(c)
					ui.Text(c, widget.Tr(c, "抗审查与链式跳板（可选）")).Bold().FontSize(12).TextColor(t.TextMuted)
					form.FieldGroup(c, widget.Tr(c, "前置跳板 (dialerProxy)"), form.FieldGroupOptions{Help: widget.Tr(c, "填写前置节点 ID 或留空直连")}, func() {
						ui.TextInput(c, &f.dialerProxy).Label("前置跳板").FillWidth().Placeholder("node-id")
					})
					ui.Column(c).FillWidth().Gap(5).Children(func() {
						ui.Text(c, widget.Tr(c, "TLS 分片覆写")).FontSize(11.5).TextColor(t.TextMuted)
						ui.Row(c).Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
							for _, item := range []struct{ id, label string }{
								{"global", "跟随全局"},
								{"on", "强制开启"},
								{"off", "强制关闭"},
							} {
								opts := []widget.ButtonOption{}
								if f.fragmentMode == item.id {
									opts = append(opts, widget.Tinted())
								}
								if widget.Button(c, item.label, opts...).Label("节点分片 " + item.id).Height(26).FontSize(11).Clicked() {
									f.fragmentMode = item.id
								}
							}
						})
					})
					ui.Column(c).FillWidth().Gap(5).Children(func() {
						ui.Text(c, widget.Tr(c, "传输层混淆 (finalmask)")).FontSize(11.5).TextColor(t.TextMuted)
						ui.Row(c).Gap(5).AlignItems(ui.Center).Wrap().Children(func() {
							for _, m := range []string{"none", "noise", "udphop", "salamander", "sudoku", "header-wechat", "header-dtls"} {
								opts := []widget.ButtonOption{}
								if f.finalMask == m {
									opts = append(opts, widget.Tinted())
								}
								if widget.Button(c, m, opts...).Label("节点混淆 "+m).Height(24).Padding(0, 7).FontSize(10.5).Clicked() {
									f.finalMask = m
								}
							}
						})
						if f.finalMask != "none" && f.finalMask != "" {
							ui.TextInput(c, &f.finalMaskParam).Label("混淆参数").FillWidth().Height(30).
								Placeholder(widget.Tr(c, "密码、范围或跳频间隔（如 10-30）"))
						}
					})
					form.FieldGroup(c, widget.Tr(c, "证书 SHA-256 钉扎 (pcs)"), form.FieldGroupOptions{}, func() {
						ui.TextInput(c, &f.pinnedPeerCertSHA256).Label("证书钉扎").FillWidth()
					})
					form.FieldGroup(c, widget.Tr(c, "REALITY ML-DSA-65 公钥 (pqv)"), form.FieldGroupOptions{}, func() {
						ui.TextInput(c, &f.mldsa65Verify).Label("ML-DSA-65 校验公钥").FillWidth()
					})
					form.FieldGroup(c, widget.Tr(c, "ECH 配置列表"), form.FieldGroupOptions{}, func() {
						ui.TextInput(c, &f.echConfigList).Label("ECH 配置").FillWidth()
					})
				})
			})

			// 在此处无法修复的那个字段也会显示，使保存按钮被禁用的原因
			// 始终可见。
			if msg := f.problemFor("publicKey"); msg != "" {
				ui.Text(c, msg).TextColor(t.Danger).FontSize(t.Rem(0.85))
			}

			ui.Row(c).Gap(t.Space(2)).AlignItems(ui.Center).Children(func() {
				if len(f.problems) > 0 {
					// 禁用的按钮仍会显示其原本用途；原因见上方红字。
					widget.Button(c, "保存", widget.Disabled(), widget.WithIcon(lucide.Save()))
				} else if widget.Button(c, "保存", widget.Primary(), widget.WithIcon(lucide.Save())).Clicked() {
					r.svc.SaveProfile(f.edit())
					f.open = false
				}
				if widget.Button(c, "取消").Clicked() {
					f.open = false
				}
			})
		})
	})
}

// nodeQRState 保存节点二维码分享弹窗的本地状态。
type nodeQRState struct {
	open        bool
	nodeID      string
	nodeName    string
	link        string
	matrix      [][]bool
	errMsg      string
	copiedUntil time.Time
}

func (r *Root) openNodeQR(nodeID, nodeName string) {
	link, err := r.svc.ShareLink(nodeID)
	if err != nil {
		r.nodeQR = nodeQRState{open: true, nodeID: nodeID, nodeName: nodeName, errMsg: err.Error()}
		return
	}
	matrix, err := r.svc.ShareQRMatrix(nodeID)
	if err != nil {
		r.nodeQR = nodeQRState{open: true, nodeID: nodeID, nodeName: nodeName, link: link, errMsg: err.Error()}
		return
	}
	r.nodeQR = nodeQRState{
		open:     true,
		nodeID:   nodeID,
		nodeName: nodeName,
		link:     link,
		matrix:   matrix,
	}
}

func (r *Root) nodeQRDialog(c *ui.Context) {
	q := &r.nodeQR
	if !q.open {
		return
	}
	t := c.Theme()

	r.modal(c, "节点二维码", &q.open, func() {
		ui.Column(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
			if q.nodeName != "" {
				ui.Text(c, q.nodeName).Bold().FontSize(14).SingleLine().Tooltip(q.nodeName)
			}
			if q.errMsg != "" {
				ui.Text(c, q.errMsg).FontSize(12).TextColor(t.Danger).MaxLines(3)
			} else if len(q.matrix) > 0 {
				// 始终在浅底黑块上绘制，确保深色主题下手机扫码摄像头也能高对比度识别。
				matrix := q.matrix
				ui.Box(c).Size(244, 244).Radius(14).Background(ui.RGB(255, 255, 255)).
					Border(1, t.Border).Padding(12).Center().Children(func() {
					ui.Box(c).Label("节点二维码矩阵").Size(220, 220).Draw(func(p *ui.Painter, rect ui.Rect) {
						n := len(matrix)
						if n == 0 {
							return
						}
						cell := min(rect.W, rect.H) / float32(n)
						offsetX := rect.X + (rect.W-cell*float32(n))/2
						offsetY := rect.Y + (rect.H-cell*float32(n))/2
						p.Fill(rect, ui.RGB(255, 255, 255), 0)
						dark := ui.RGB(15, 23, 42)
						for row := 0; row < n; row++ {
							for col := 0; col < len(matrix[row]); col++ {
								if !matrix[row][col] {
									continue
								}
								p.Fill(ui.Rect{
									X: offsetX + float32(col)*cell,
									Y: offsetY + float32(row)*cell,
									W: cell + 0.35,
									H: cell + 0.35,
								}, dark, 0)
							}
						}
					})
				})
			}

			if q.link != "" {
				ui.Box(c).FillWidth().Padding(8, 10).Radius(8).Background(t.Background.Alpha(0.65)).Border(1, t.Border).Children(func() {
					ui.Text(c, q.link).FontSize(10.5).FontFeatures("tnum").MaxLines(3).TextColor(t.TextMuted)
				})
			}

			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				copied := c.Now().Before(q.copiedUntil)
				copyLabel := "复制分享链接"
				copyIcon := lucide.Copy()
				if copied {
					copyLabel = "已复制"
					copyIcon = lucide.Check()
				}
				opts := []widget.ButtonOption{widget.Primary(), widget.WithIcon(copyIcon)}
				if q.link == "" {
					opts = append(opts, widget.Disabled())
				}
				if widget.Button(c, copyLabel, opts...).Height(30).Clicked() {
					c.WriteClipboard(q.link)
					q.copiedUntil = c.Now().Add(2 * time.Second)
				}
				ui.Spacer(c)
				if widget.Button(c, "关闭").Height(30).Clicked() {
					q.open = false
				}
			})
		})
	})
}
