//go:build windows

package devnet

import (
	"encoding/binary"
	"net"
	"net/netip"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	iphlpapiDLL           = windows.NewLazySystemDLL("iphlpapi.dll")
	procGetIpForwardTable = iphlpapiDLL.NewProc("GetIpForwardTable")
)

const mibIPRouteTypeInvalid = 2

// readInterfaceRoutes 读取 Windows IPv4 路由表（MIB_IPFORWARDTABLE），返回每张网卡绑定的子网路由，
// 以及哪些网卡占用了默认路由（0.0.0.0/0 或 0.0.0.0/1 + 128.0.0.0/1，即全局代理 TUN 或 Exit Node）。
// 这样 EasyTier 的 --proxy-networks 子网代理与 ZeroTier 的 Managed Routes 自定义网段无需手动填写即可自动推导。
func readInterfaceRoutes() (byIfIndex map[int][]netip.Prefix, hasDefault map[int]bool) {
	byIfIndex = map[int][]netip.Prefix{}
	hasDefault = map[int]bool{}

	var size uint32
	r, _, _ := procGetIpForwardTable.Call(0, uintptr(unsafe.Pointer(&size)), 0)
	if syscallErr := windows.Errno(r); syscallErr != windows.ERROR_INSUFFICIENT_BUFFER || size < 4 || size > 64<<20 {
		return byIfIndex, hasDefault
	}

	buf := make([]byte, size)
	r, _, _ = procGetIpForwardTable.Call(
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(unsafe.Pointer(&size)),
		0,
	)
	runtime.KeepAlive(buf)
	if r != 0 || len(buf) < 4 {
		return byIfIndex, hasDefault
	}

	count := int(binary.LittleEndian.Uint32(buf[:4]))
	const rowSize = 56 // sizeof(MIB_IPFORWARDROW) == 14 * uint32
	offset := 4
	for i := 0; i < count && offset+rowSize <= len(buf); i, offset = i+1, offset+rowSize {
		row := buf[offset : offset+rowSize]
		routeType := binary.LittleEndian.Uint32(row[20:24])
		if routeType == mibIPRouteTypeInvalid {
			continue
		}
		ifIndex := int(binary.LittleEndian.Uint32(row[16:20]))
		dest := netip.AddrFrom4([4]byte{row[0], row[1], row[2], row[3]})
		mask := net.IPv4Mask(row[4], row[5], row[6], row[7])
		ones, bits := mask.Size()
		if bits != 32 || ones < 0 {
			continue
		}
		if ones == 0 || ones == 1 {
			hasDefault[ifIndex] = true
			continue
		}
		// 忽略 /32 单机广播、回环、链路本地与组播路由，保留真实子网路由（如 /8 ~ /30）。
		if ones >= 31 || dest.IsLoopback() || dest.IsMulticast() || dest.IsLinkLocalUnicast() || dest.IsUnspecified() {
			continue
		}
		prefix := netip.PrefixFrom(dest, ones).Masked()
		if vrayTunV4.Overlaps(prefix) {
			continue
		}
		byIfIndex[ifIndex] = append(byIfIndex[ifIndex], prefix)
	}
	return byIfIndex, hasDefault
}

// readInterfaceDescriptions 读取 Windows 网卡的硬件/驱动描述（如 "astral Tunnel" / "Wintun Userspace Tunnel"），
// 即使网卡别名被重命名（如 "以太网 3"）也能准确识别组网类型。
func readInterfaceDescriptions() map[int]string {
	out := map[int]string{}
	flags := uint32(windows.GAA_FLAG_SKIP_ANYCAST | windows.GAA_FLAG_SKIP_MULTICAST | windows.GAA_FLAG_SKIP_DNS_SERVER)
	size := uint32(16 * 1024)
	var buf []byte
	for range 3 {
		buf = make([]byte, size)
		first := (*windows.IpAdapterAddresses)(unsafe.Pointer(&buf[0]))
		err := windows.GetAdaptersAddresses(windows.AF_UNSPEC, flags, 0, first, &size)
		if err == nil {
			for cur := first; cur != nil; cur = cur.Next {
				desc := windows.UTF16PtrToString(cur.Description)
				if desc != "" {
					out[int(cur.IfIndex)] = desc
				}
			}
			return out
		}
		if err != windows.ERROR_BUFFER_OVERFLOW {
			return out
		}
	}
	return out
}
