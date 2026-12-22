package prefs

import (
	"net"
	"strconv"
)

// CheckState 表示单项环境检查的结果。
type CheckState string

// 检查结果。warn 表示应用没有它也能工作，页面只提示、不阻塞任何操作。
const (
	CheckOK   CheckState = "ok"
	CheckWarn CheckState = "warn"
	CheckFail CheckState = "fail"
)

// Check 是环境自检中的一行。
type Check struct {
	Name   string     `json:"name"`
	State  CheckState `json:"state"`
	Detail string     `json:"detail,omitempty"`
}

// PortInUse 报告端口是否已被监听。
//
// 它尝试绑定而不是拨号：在防火墙下，拨号到关闭端口与无人监听表现相同，
// 而绑定失败才回答真正的问题——入站能否使用这个端口？
func PortInUse(port int) bool {
	if port <= 0 || port > 65535 {
		return false
	}
	l, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		return true
	}
	l.Close()
	return false
}
