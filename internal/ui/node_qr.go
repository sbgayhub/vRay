package ui

import (
	"time"

	"github.com/Cyenoch/mygoicons/lucide"
	"github.com/egoist/mygo/ui"
)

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
				opts := []buttonOption{primary(), withIcon(copyIcon)}
				if q.link == "" {
					opts = append(opts, disabled())
				}
				if textButton(c, copyLabel, opts...).Height(30).Clicked() {
					c.WriteClipboard(q.link)
					q.copiedUntil = c.Now().Add(2 * time.Second)
				}
				ui.Spacer(c)
				if textButton(c, "关闭").Height(30).Clicked() {
					q.open = false
				}
			})
		})
	})
}
