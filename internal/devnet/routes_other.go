//go:build !windows && !linux

package devnet

import "net/netip"

func readInterfaceRoutes() (byIfIndex map[int][]netip.Prefix, hasDefault map[int]bool) {
	return map[int][]netip.Prefix{}, map[int]bool{}
}

func readInterfaceDescriptions() map[int]string {
	return nil
}
