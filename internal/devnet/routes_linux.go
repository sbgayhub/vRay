//go:build linux

package devnet

import (
	"bufio"
	"encoding/binary"
	"net"
	"net/netip"
	"os"
	"strconv"
	"strings"
)

func readInterfaceRoutes() (byIfIndex map[int][]netip.Prefix, hasDefault map[int]bool) {
	byIfIndex = map[int][]netip.Prefix{}
	hasDefault = map[int]bool{}

	ifaces, err := net.Interfaces()
	if err != nil {
		return byIfIndex, hasDefault
	}
	indexByName := make(map[string]int, len(ifaces))
	for _, iface := range ifaces {
		indexByName[iface.Name] = iface.Index
	}

	f, err := os.Open("/proc/net/route")
	if err != nil {
		return byIfIndex, hasDefault
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	first := true
	for scanner.Scan() {
		if first {
			first = false
			continue
		}
		fields := strings.Fields(scanner.Text())
		if len(fields) < 8 {
			continue
		}
		ifIndex, ok := indexByName[fields[0]]
		if !ok {
			continue
		}
		flags, err := strconv.ParseUint(fields[3], 16, 32)
		if err != nil || flags&0x1 == 0 { // RTF_UP
			continue
		}
		destU32, err1 := strconv.ParseUint(fields[1], 16, 32)
		maskU32, err2 := strconv.ParseUint(fields[7], 16, 32)
		if err1 != nil || err2 != nil {
			continue
		}
		var destBytes, maskBytes [4]byte
		binary.NativeEndian.PutUint32(destBytes[:], uint32(destU32))
		binary.NativeEndian.PutUint32(maskBytes[:], uint32(maskU32))

		ones, bits := net.IPv4Mask(maskBytes[0], maskBytes[1], maskBytes[2], maskBytes[3]).Size()
		if bits != 32 || ones < 0 {
			continue
		}
		if ones == 0 || ones == 1 {
			hasDefault[ifIndex] = true
			continue
		}
		dest := netip.AddrFrom4(destBytes)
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

func readInterfaceDescriptions() map[int]string {
	return nil
}
