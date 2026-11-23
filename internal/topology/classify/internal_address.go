package classify

import "net/netip"

func Internal(address string, known map[string]string) bool {
	if _, ok := known[address]; ok {
		return true
	}

	ip, err := netip.ParseAddr(address)

	return err == nil && (ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast())
}
