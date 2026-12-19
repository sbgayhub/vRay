package ui

import (
	"github.com/Cyenoch/mygoicons/lucide"
	"github.com/egoist/mygo/ui"
)

const (
	brandSquirclePath = "M 425.00 28.67 L 599.00 28.67 C 762.36 28.67, 867.95 31.27, 930.34 93.66 C 992.73 156.05, 995.33 261.64, 995.33 425.00 L 995.33 599.00 C 995.33 762.36, 992.73 867.95, 930.34 930.34 C 867.95 992.73, 762.36 995.33, 599.00 995.33 L 425.00 995.33 C 261.64 995.33, 156.05 992.73, 93.66 930.34 C 31.27 867.95, 28.67 762.36, 28.67 599.00 L 28.67 425.00 C 28.67 261.64, 31.27 156.05, 93.66 93.66 C 156.05 31.27, 261.64 28.67, 425.00 28.67 Z"
	brandFacetPath    = "M 474.79 550.81 L 814.76 202.65 A 14.80 14.80 0 0 1 838.88 218.97 L 653.54 638.81 A 14.80 14.80 0 0 1 650.70 643.05 L 500.18 800.74 A 14.80 14.80 0 0 1 474.68 790.79 L 470.58 561.42 A 14.80 14.80 0 0 1 474.79 550.81 Z"
	brandWingPath     = "M 212.99 320.51 L 360.45 320.51 A 17.41 17.41 0 0 1 375.64 329.42 L 486.74 527.95 L 681.88 238.09 A 17.41 17.41 0 0 1 691.78 231.00 L 820.81 196.19 A 17.41 17.41 0 0 1 840.39 221.74 L 504.52 799.28 A 17.41 17.41 0 0 1 474.62 799.60 L 198.14 346.99 A 17.41 17.41 0 0 1 212.99 320.51 Z"

	brandAppIconSVG = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="28 28 968 968" width="968" height="968" fill="none">` +
		`<defs>` +
		`<clipPath id="sq"><path d="` + brandSquirclePath + `"/></clipPath>` +
		`<clipPath id="fc"><path d="` + brandFacetPath + `"/></clipPath>` +
		`<linearGradient id="bg" x1="88" y1="72" x2="928" y2="956" gradientUnits="userSpaceOnUse">` +
		`<stop offset="0%" stop-color="#388AFF"/><stop offset="26%" stop-color="#2B72F3"/><stop offset="50%" stop-color="#225CE8"/><stop offset="76%" stop-color="#16399A"/><stop offset="100%" stop-color="#0F1F54"/>` +
		`</linearGradient>` +
		`<radialGradient id="gl" cx="778" cy="225" r="390" gradientUnits="userSpaceOnUse">` +
		`<stop offset="0%" stop-color="#5CE1FF" stop-opacity="0.46"/><stop offset="48%" stop-color="#38BDF8" stop-opacity="0.16"/><stop offset="100%" stop-color="#38BDF8" stop-opacity="0"/>` +
		`</radialGradient>` +
		`<linearGradient id="rm" x1="120" y1="64" x2="904" y2="960" gradientUnits="userSpaceOnUse">` +
		`<stop offset="0%" stop-color="#FFFFFF" stop-opacity="0.55"/><stop offset="38%" stop-color="#FFFFFF" stop-opacity="0.10"/><stop offset="68%" stop-color="#7DD3FC" stop-opacity="0.06"/><stop offset="100%" stop-color="#7DD3FC" stop-opacity="0.32"/>` +
		`</linearGradient>` +
		`<linearGradient id="fg" x1="490" y1="790" x2="825" y2="213" gradientUnits="userSpaceOnUse">` +
		`<stop offset="0%" stop-color="#38BDF8"/><stop offset="55%" stop-color="#67E8F9"/><stop offset="100%" stop-color="#CFFAFE"/>` +
		`</linearGradient>` +
		`<linearGradient id="cr" x1="595" y1="455" x2="675" y2="510" gradientUnits="userSpaceOnUse">` +
		`<stop offset="0%" stop-color="#0B5CA8" stop-opacity="0.62"/><stop offset="100%" stop-color="#0B5CA8" stop-opacity="0"/>` +
		`</linearGradient>` +
		`<linearGradient id="wg" x1="488" y1="795" x2="620" y2="215" gradientUnits="userSpaceOnUse">` +
		`<stop offset="0%" stop-color="#E6F0FF"/><stop offset="42%" stop-color="#F6FAFF"/><stop offset="100%" stop-color="#FFFFFF"/>` +
		`</linearGradient>` +
		`</defs>` +
		`<g clip-path="url(#sq)">` +
		`<path d="` + brandSquirclePath + `" fill="url(#bg)"/>` +
		`<circle cx="778" cy="225" r="390" fill="url(#gl)"/>` +
		`<g transform="translate(5 22)" opacity="0.24"><path d="` + brandFacetPath + `" fill="#060F30"/><path d="` + brandWingPath + `" fill="#060F30"/></g>` +
		`<g clip-path="url(#fc)" opacity="0.80"><path d="` + brandFacetPath + `" fill="url(#fg)"/><path d="` + brandFacetPath + `" fill="url(#cr)"/></g>` +
		`<path d="` + brandWingPath + `" fill="url(#wg)" stroke="#FFFFFF" stroke-width="1.2" stroke-opacity="0.65"/>` +
		`<path d="` + brandSquirclePath + `" stroke="url(#rm)" stroke-width="4.2"/>` +
		`</g></svg>`
)

var brandAppIcon = ui.MustParseSVG([]byte(brandAppIconSVG))

func brandIcon(ctx *ui.Context, size float32) ui.Element {
	return ui.Image(ctx, brandAppIcon).Size(size, size).Shrink(0)
}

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
