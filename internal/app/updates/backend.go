package updates

import (
	"context"
	"errors"
	"time"
)

// ErrUnavailable 表示当前构建或安装位置无法安全地自我替换。
var ErrUnavailable = errors.New("应用更新不可用")

// Release 是一个已签名版本在应用层的视图。handle 属于后端，
// 永远不会进入 Snapshot。
type Release struct {
	Version string
	Notes   string
	Date    time.Time
	handle  any
}

// Backend 由 MyGO 的签名更新器实现。保持接口精简，测试无需联网
// 即可验证调度、错误与进度。
type Backend interface {
	Enabled() bool
	Check(context.Context) (*Release, error)
	Install(context.Context, *Release, func(downloaded, total int64)) error
	Relaunch()
}
