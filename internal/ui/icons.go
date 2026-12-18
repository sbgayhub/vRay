package ui

import (
	"github.com/Cyenoch/mygoicons/lucide"
	"github.com/egoist/mygo/ui"
)

// lucideSVG 将图标名称映射到 Cyenoch/mygoicons/lucide 的零开销懒加载 SVG。
func lucideSVG(name string) *ui.SVG {
	switch name {
	case "activity":
		return lucide.Activity()
	case "app-window":
		return lucide.AppWindow()
	case "archive", "file-archive":
		return lucide.FileArchive()
	case "arrow-down":
		return lucide.ArrowDown()
	case "arrow-down-up":
		return lucide.ArrowDownUp()
	case "arrow-left":
		return lucide.ArrowLeft()
	case "arrow-up":
		return lucide.ArrowUp()
	case "arrow-up-right":
		return lucide.ArrowUpRight()
	case "ban":
		return lucide.Ban()
	case "bot":
		return lucide.Bot()
	case "check":
		return lucide.Check()
	case "chevron-down":
		return lucide.ChevronDown()
	case "chevron-right":
		return lucide.ChevronRight()
	case "clipboard":
		return lucide.Clipboard()
	case "compass":
		return lucide.Compass()
	case "copy":
		return lucide.Copy()
	case "cpu":
		return lucide.CPU()
	case "download":
		return lucide.Download()
	case "eraser":
		return lucide.Eraser()
	case "external-link":
		return lucide.ExternalLink()
	case "file-text":
		return lucide.FileText()
	case "film":
		return lucide.Film()
	case "folder", "folder-open":
		return lucide.FolderOpen()
	case "gauge":
		return lucide.Gauge()
	case "git-branch":
		return lucide.GitBranch()
	case "github":
		return lucide.Github()
	case "globe":
		return lucide.Globe()
	case "house":
		return lucide.House()
	case "info":
		return lucide.Info()
	case "languages":
		return lucide.Languages()
	case "laptop":
		return lucide.Laptop()
	case "layers":
		return lucide.Layers()
	case "lock":
		return lucide.Lock()
	case "lock-open":
		return lucide.LockOpen()
	case "memory-stick":
		return lucide.MemoryStick()
	case "mouse-pointer-2":
		return lucide.MousePointer2()
	case "network":
		return lucide.Network()
	case "palette":
		return lucide.Palette()
	case "panel-left-close":
		return lucide.PanelLeftClose()
	case "panel-left-open":
		return lucide.PanelLeftOpen()
	case "pause":
		return lucide.Pause()
	case "pencil", "square-pen":
		return lucide.SquarePen()
	case "pin":
		return lucide.Pin()
	case "pin-off":
		return lucide.PinOff()
	case "play":
		return lucide.Play()
	case "plus":
		return lucide.Plus()
	case "power":
		return lucide.Power()
	case "refresh-cw":
		return lucide.RefreshCw()
	case "rotate-ccw":
		return lucide.RotateCcw()
	case "route":
		return lucide.Route()
	case "save":
		return lucide.Save()
	case "scale":
		return lucide.Scale()
	case "scroll-text":
		return lucide.ScrollText()
	case "search":
		return lucide.Search()
	case "server":
		return lucide.Server()
	case "settings":
		return lucide.Settings()
	case "share-2":
		return lucide.Share2()
	case "shield":
		return lucide.Shield()
	case "shield-ban":
		return lucide.ShieldBan()
	case "sliders-horizontal":
		return lucide.SlidersHorizontal()
	case "square":
		return lucide.Square()
	case "star":
		return lucide.Star()
	case "terminal":
		return lucide.Terminal()
	case "trash-2":
		return lucide.Trash2()
	case "wifi":
		return lucide.Wifi()
	case "x":
		return lucide.X()
	case "zap":
		return lucide.Zap()
	default:
		return lucide.Circle()
	}
}
