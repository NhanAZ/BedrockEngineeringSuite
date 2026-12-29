package analysis

import (
	"net"
	"net/netip"
	"strconv"
	"strings"

	"github.com/NhanAZ/BedrockEngineeringSuite/internal/capture"
)

// matchEndpoint uses only the address recorded on this event. An address
// without a parseable IP or port cannot satisfy that component's predicate.
func (f *DisplayFilter) matchEndpoint(endpoint *capture.Endpoint) bool {
	if endpoint == nil || endpoint.Address == "" {
		return false
	}
	if strings.HasSuffix(f.field, ".address") {
		return f.matchText(endpoint.Address)
	}
	host, port, err := net.SplitHostPort(endpoint.Address)
	if err != nil {
		host = endpoint.Address
	}
	if strings.HasSuffix(f.field, ".port") {
		if err != nil {
			return false
		}
		number, err := strconv.ParseUint(port, 10, 16)
		return err == nil && f.matchNumber(number)
	}
	ip, err := netip.ParseAddr(host)
	return err == nil && f.matchText(ip.String())
}
