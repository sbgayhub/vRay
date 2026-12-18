//go:build windows

package sysproxy

import (
	"encoding/json"
	"errors"
	"fmt"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// registryPath 是 WinINET（以及 Windows 自带的代理界面）保存当前用户设置的位置。
//
// 特意使用每用户注册表配置单元：它无需管理员权限，也是“设置”应用编辑且恢复
// 时必须写回的位置。
const registryPath = `Software\Microsoft\Windows\CurrentVersion\Internet Settings`

// 注册表值名称。
const (
	valProxyEnable   = "ProxyEnable"
	valProxyServer   = "ProxyServer"
	valProxyBypass   = "ProxyOverride"
	valAutoConfigURL = "AutoConfigURL"
)

type wininetExtra struct {
	AutoConfigURL string `json:"autoConfigUrl,omitempty"`
}

// wininet 是 Windows 平台的实现。
type wininet struct {
	// Key 是注册表键路径；可注入以便测试使用临时键，而不是真实键。
	Key string
}

// New 返回当前平台的后端。
func New() Backend { return &wininet{Key: registryPath} }

// Current 实现 Backend。
func (w *wininet) Current() (Previous, error) {
	key, err := registry.OpenKey(registry.CURRENT_USER, w.Key, registry.QUERY_VALUE)
	if err != nil {
		if errors.Is(err, registry.ErrNotExist) {
			return Previous{}, nil
		}
		return Previous{}, fmt.Errorf("系统代理：打开注册表项 %s 失败：%w", w.Key, err)
	}
	defer key.Close()

	enabled, err := readDWORD(key, valProxyEnable)
	if err != nil {
		return Previous{}, err
	}
	server, err := readString(key, valProxyServer)
	if err != nil {
		return Previous{}, err
	}
	bypass, err := readString(key, valProxyBypass)
	if err != nil {
		return Previous{}, err
	}
	autoConfig, err := readString(key, valAutoConfigURL)
	if err != nil {
		return Previous{}, err
	}
	var extra string
	if autoConfig != "" {
		if raw, err := json.Marshal(wininetExtra{AutoConfigURL: autoConfig}); err == nil {
			extra = string(raw)
		}
	}
	return Previous{
		Enabled: enabled == 1,
		Address: server,
		Bypass:  bypass,
		Extra:   extra,
	}, nil
}

// Enable 实现 Backend。
func (w *wininet) Enable(s Settings) (Previous, error) {
	prev, err := w.Current()
	if err != nil {
		return Previous{}, err
	}

	bypass := s.Bypass
	if bypass == "" {
		bypass = BypassDefault
	}
	server := fmt.Sprintf("%s:%d", s.Host, s.Port)

	if err := w.writeString(valProxyServer, server); err != nil {
		return prev, err
	}
	if err := w.writeString(valProxyBypass, bypass); err != nil {
		return prev, err
	}
	// AutoConfigURL (PAC) 优先级高于 ProxyServer；启用前先清除并由 Extra 记录还原点。
	if err := w.deleteValue(valAutoConfigURL); err != nil {
		return prev, err
	}
	if err := w.writeDWORD(valProxyEnable, 1); err != nil {
		return prev, err
	}
	refresh()
	return prev, nil
}

// Restore 实现 Backend。
func (w *wininet) Restore(p Previous) error {
	if p.Address != "" {
		if err := w.writeString(valProxyServer, p.Address); err != nil {
			return err
		}
	} else if err := w.deleteValue(valProxyServer); err != nil {
		return err
	}
	if p.Bypass != "" {
		if err := w.writeString(valProxyBypass, p.Bypass); err != nil {
			return err
		}
	} else if err := w.deleteValue(valProxyBypass); err != nil {
		return err
	}
	var extra wininetExtra
	if p.Extra != "" {
		_ = json.Unmarshal([]byte(p.Extra), &extra)
	}
	if extra.AutoConfigURL != "" {
		if err := w.writeString(valAutoConfigURL, extra.AutoConfigURL); err != nil {
			return err
		}
	} else if err := w.deleteValue(valAutoConfigURL); err != nil {
		return err
	}
	on := uint32(0)
	if p.Enabled {
		on = 1
	}
	if err := w.writeDWORD(valProxyEnable, on); err != nil {
		return err
	}
	refresh()
	return nil
}

func readString(key registry.Key, name string) (string, error) {
	val, _, err := key.GetStringValue(name)
	if errors.Is(err, registry.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("系统代理：读取注册表值 %s 失败：%w", name, err)
	}
	return val, nil
}

func readDWORD(key registry.Key, name string) (uint64, error) {
	val, _, err := key.GetIntegerValue(name)
	if errors.Is(err, registry.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("系统代理：读取注册表值 %s 失败：%w", name, err)
	}
	return val, nil
}

func (w *wininet) writeString(name, value string) error {
	key, _, err := registry.CreateKey(registry.CURRENT_USER, w.Key, registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("系统代理：打开注册表项 %s 失败：%w", w.Key, err)
	}
	defer key.Close()
	if err := key.SetStringValue(name, value); err != nil {
		return fmt.Errorf("系统代理：设置注册表值 %s 失败：%w", name, err)
	}
	return nil
}

func (w *wininet) writeDWORD(name string, value uint32) error {
	key, _, err := registry.CreateKey(registry.CURRENT_USER, w.Key, registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("系统代理：打开注册表项 %s 失败：%w", w.Key, err)
	}
	defer key.Close()
	if err := key.SetDWordValue(name, value); err != nil {
		return fmt.Errorf("系统代理：设置注册表值 %s 失败：%w", name, err)
	}
	return nil
}

func (w *wininet) deleteValue(name string) error {
	key, err := registry.OpenKey(registry.CURRENT_USER, w.Key, registry.SET_VALUE)
	if err != nil {
		if errors.Is(err, registry.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("系统代理：打开注册表项 %s 失败：%w", w.Key, err)
	}
	defer key.Close()
	if err := key.DeleteValue(name); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return fmt.Errorf("系统代理：删除注册表值 %s 失败：%w", name, err)
	}
	return nil
}

var (
	wininet32     = windows.NewLazySystemDLL("wininet.dll")
	procSetOption = wininet32.NewProc("InternetSetOptionW")
)

const (
	// InternetSetOption 标志会让 Windows 重新读取设置，从而使修改对已运行的程序也生效。
	optionSettingsChanged = 39
	optionRefresh         = 37
)

// refresh 通知正在运行的程序代理设置已更改。
func refresh() {
	procSetOption.Call(0, optionSettingsChanged, 0, 0)
	procSetOption.Call(0, optionRefresh, 0, 0)
}
