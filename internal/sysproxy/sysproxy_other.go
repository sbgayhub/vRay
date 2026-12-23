//go:build !windows && !darwin && !linux

package sysproxy

import "errors"

// New 返回当前平台的后端。
//
// macOS 与 Linux 已在各自平台文件中实现；其余非 Windows 平台没有统一的系统代理
// 存储，继续明确报告不支持。
func New() Backend { return unsupported{} }

// unsupported 是 vRay 不设置代理的平台后端。
type unsupported struct{}

var errUnsupported = errors.New("系统代理：当前平台暂不支持设置系统代理")

// Enable 实现 Backend。
func (unsupported) Enable(Settings) (Previous, error) { return Previous{}, errUnsupported }

// Restore 实现 Backend。在未做任何修改的平台上无需恢复，因此来自另一台机器的
// 日志条目会被忽略，而不是让整个恢复过程失败。
func (unsupported) Restore(Previous) error { return nil }

// Current 实现 Backend。
func (unsupported) Current() (Previous, error) { return Previous{}, errUnsupported }
