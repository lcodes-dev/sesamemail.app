package oauth

import (
	"errors"
	"net"
	"net/http"
	"net/netip"
	"syscall"
	"time"
)

// publicOnly refuses to connect to anything but public addresses: an AI app names its own metadata URL, so it must
// not reach the server's own network. Checking the dialed address, not the resolved name, also stops DNS rebinding.
var publicOnly = &http.Transport{
	DialContext: (&net.Dialer{
		Timeout: 10 * time.Second,
		Control: func(_, address string, _ syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return err
			}
			if ip, err := netip.ParseAddr(host); err != nil || !IsPublic(ip) {
				return errors.New(host + " isn't a public address")
			}
			return nil
		},
	}).DialContext,
	TLSHandshakeTimeout: 10 * time.Second,
}

var carrierGradeNAT = netip.MustParsePrefix("100.64.0.0/10")

func IsPublic(ip netip.Addr) bool {
	ip = ip.Unmap()

	return !(ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsUnspecified() || ip.IsMulticast() || ip == netip.AddrFrom4([4]byte{255, 255, 255, 255}) || carrierGradeNAT.Contains(ip))
}
