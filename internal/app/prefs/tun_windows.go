//go:build windows

package prefs

import (
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

// TUNCheck 检查 Windows 上的 TUN 模式。
func TUNCheck() Check {
	exe, err := os.Executable()
	hasWintun := err == nil
	if hasWintun {
		_, statErr := os.Stat(filepath.Join(filepath.Dir(exe), "wintun.dll"))
		hasWintun = statErr == nil
	}
	elevated := windows.GetCurrentProcessToken().IsElevated()
	if elevated && hasWintun {
		return Check{
			Name:   "TUN 模式",
			State:  CheckOK,
			Detail: "当前已具备管理员权限且 wintun.dll 就绪",
		}
	}
	if !hasWintun {
		return Check{
			Name:   "TUN 模式",
			State:  CheckWarn,
			Detail: "程序旁缺少 wintun.dll，且启用 TUN 时需要管理员权限；系统代理模式仍可用",
		}
	}
	return Check{
		Name:   "TUN 模式",
		State:  CheckWarn,
		Detail: "TUN 需要管理员权限启动 vRay；系统代理模式无需提权",
	}
}
