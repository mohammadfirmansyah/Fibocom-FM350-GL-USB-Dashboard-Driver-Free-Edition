package device

import (
	"errors"
	"fmt"
	"net"
	"regexp"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/i18n"
)

// Adapter is a network interface as seen by the IP Helper API.
type Adapter struct {
	IfIndex     uint32   `json:"ifIndex"`
	LUID        uint64   `json:"luid"`
	GUID        string   `json:"guid"`
	Alias       string   `json:"alias"`
	Description string   `json:"description"`
	MAC         string   `json:"mac"`
	Up          bool     `json:"up"`
	IPv4        []string `json:"ipv4"` // CIDR
	Gateways    []string `json:"gateways"`
	DNS         []string `json:"dns"`
	Metric      uint32   `json:"metric"` // IPv4 interface metric
	SpeedDown   uint64   `json:"speedDown"`
	SpeedUp     uint64   `json:"speedUp"`
	Type        uint32   `json:"type"`
}

// vpnName recognises VPN adapters that register as plain Ethernet (TAP).
var vpnName = regexp.MustCompile(`(?i)warp|cloudflare|wireguard|openvpn|tap-windows|tailscale|zerotier|hamachi|nordlynx|proton|wintun|fortinet|cisco anyconnect|globalprotect|pangp|surfshark|expressvpn|softether`)

// Tunnel reports whether the adapter belongs to a VPN: Wintun and WireGuard
// register as "proprietary virtual" (53), others as tunnel (131); the rest
// is known by name. PPP (23) is left out, because a PPPoE line is a real one.
func (a Adapter) Tunnel() bool {
	return a.Type == 53 || a.Type == windows.IF_TYPE_TUNNEL || vpnName.MatchString(a.Description+" "+a.Alias)
}

// VPNs names the VPN adapters in use.
func VPNs(ads []Adapter) []string {
	var out []string
	for _, a := range ads {
		if a.Up && len(a.IPv4) > 0 && a.Tunnel() {
			out = append(out, a.Alias)
		}
	}
	return out
}

func sockaddrIP(sa windows.SocketAddress) net.IP {
	if sa.Sockaddr == nil {
		return nil
	}
	ip := sa.IP()
	return ip
}

// Adapters returns all IPv4-capable interfaces.
func Adapters() ([]Adapter, error) {
	size := uint32(16 * 1024)
	var buf []byte
	for i := 0; i < 5; i++ {
		buf = make([]byte, size)
		err := windows.GetAdaptersAddresses(windows.AF_UNSPEC,
			windows.GAA_FLAG_INCLUDE_GATEWAYS|windows.GAA_FLAG_SKIP_ANYCAST|windows.GAA_FLAG_SKIP_MULTICAST,
			0, (*windows.IpAdapterAddresses)(unsafe.Pointer(&buf[0])), &size)
		if err == nil {
			break
		}
		if !errors.Is(err, windows.ERROR_BUFFER_OVERFLOW) {
			return nil, fmt.Errorf("GetAdaptersAddresses: %w", err)
		}
	}
	var out []Adapter
	for aa := (*windows.IpAdapterAddresses)(unsafe.Pointer(&buf[0])); aa != nil; aa = aa.Next {
		a := Adapter{
			IfIndex:     aa.IfIndex,
			LUID:        aa.Luid,
			GUID:        strings.ToUpper(windows.BytePtrToString(aa.AdapterName)),
			Alias:       windows.UTF16PtrToString(aa.FriendlyName),
			Description: windows.UTF16PtrToString(aa.Description),
			Up:          aa.OperStatus == windows.IfOperStatusUp,
			Metric:      aa.Ipv4Metric,
			SpeedDown:   aa.ReceiveLinkSpeed,
			SpeedUp:     aa.TransmitLinkSpeed,
			Type:        aa.IfType,
		}
		if aa.PhysicalAddressLength > 0 {
			mac := aa.PhysicalAddress[:aa.PhysicalAddressLength]
			parts := make([]string, len(mac))
			for i, b := range mac {
				parts[i] = fmt.Sprintf("%02X", b)
			}
			a.MAC = strings.Join(parts, "-")
		}
		for u := aa.FirstUnicastAddress; u != nil; u = u.Next {
			if ip := sockaddrIP(u.Address); ip != nil && ip.To4() != nil {
				a.IPv4 = append(a.IPv4, fmt.Sprintf("%s/%d", ip.To4(), u.OnLinkPrefixLength))
			}
		}
		for g := aa.FirstGatewayAddress; g != nil; g = g.Next {
			if ip := sockaddrIP(g.Address); ip != nil && ip.To4() != nil {
				a.Gateways = append(a.Gateways, ip.To4().String())
			}
		}
		for d := aa.FirstDnsServerAddress; d != nil; d = d.Next {
			if ip := sockaddrIP(d.Address); ip != nil && ip.To4() != nil {
				a.DNS = append(a.DNS, ip.To4().String())
			}
		}
		out = append(out, a)
	}
	return out, nil
}

// AdapterByGUID finds an adapter by its NetCfgInstanceId.
func AdapterByGUID(guid string) (Adapter, error) {
	list, err := Adapters()
	if err != nil {
		return Adapter{}, err
	}
	g := strings.ToUpper(guid)
	for _, a := range list {
		if a.GUID == g {
			return a, nil
		}
	}
	return Adapter{}, i18n.Err("the modem's network adapter was not found", "adapter jaringan modem tidak ditemukan")
}

// Counters are 64-bit interface statistics.
type Counters struct {
	RxBytes   uint64    `json:"rxBytes"`
	TxBytes   uint64    `json:"txBytes"`
	RxPackets uint64    `json:"rxPackets"`
	TxPackets uint64    `json:"txPackets"`
	RxErrors  uint64    `json:"rxErrors"`
	TxErrors  uint64    `json:"txErrors"`
	RxDrops   uint64    `json:"rxDrops"`
	TxDrops   uint64    `json:"txDrops"`
	Up        bool      `json:"up"`
	Time      time.Time `json:"time"`
}

// ReadCounters reads statistics of an interface (GetIfEntry2Ex).
func ReadCounters(ifIndex uint32) (Counters, error) {
	var row windows.MibIfRow2
	row.InterfaceIndex = ifIndex
	if err := windows.GetIfEntry2Ex(windows.MibIfEntryNormal, &row); err != nil {
		return Counters{}, err
	}
	return Counters{
		RxBytes:   row.InOctets,
		TxBytes:   row.OutOctets,
		RxPackets: row.InUcastPkts + row.InNUcastPkts,
		TxPackets: row.OutUcastPkts + row.OutNUcastPkts,
		RxErrors:  row.InErrors,
		TxErrors:  row.OutErrors,
		RxDrops:   row.InDiscards,
		TxDrops:   row.OutDiscards,
		Up:        row.OperStatus == windows.IfOperStatusUp,
		Time:      time.Now(),
	}, nil
}

// Route is an IPv4 default route.
type Route struct {
	IfIndex   uint32 `json:"ifIndex"`
	Alias     string `json:"alias"`
	NextHop   string `json:"nextHop"`
	Metric    uint32 `json:"metric"`           // route metric
	IfMetric  uint32 `json:"ifMetric"`         // interface metric
	Effective uint32 `json:"effective"`        // route + interface metric (lower wins)
	Tunnel    bool   `json:"tunnel,omitempty"` // through a VPN, which itself rides on another route
}

// DefaultRoutes lists IPv4 default routes ordered by effective metric.
func DefaultRoutes() ([]Route, error) {
	var table *windows.MibIpForwardTable2
	if err := windows.GetIpForwardTable2(windows.AF_INET, &table); err != nil {
		return nil, err
	}
	defer windows.FreeMibTable(unsafe.Pointer(table))
	ads, _ := Adapters()
	byIdx := map[uint32]Adapter{}
	for _, a := range ads {
		byIdx[a.IfIndex] = a
	}
	var out []Route
	for _, r := range table.Rows() {
		if r.DestinationPrefix.PrefixLength != 0 {
			continue
		}
		a, ok := byIdx[r.InterfaceIndex]
		if !ok || !a.Up {
			continue
		}
		nh := (*windows.RawSockaddrInet4)(unsafe.Pointer(&r.NextHop))
		rt := Route{
			IfIndex:  r.InterfaceIndex,
			Alias:    a.Alias,
			NextHop:  net.IP(nh.Addr[:]).String(),
			Metric:   r.Metric,
			IfMetric: a.Metric,
			Tunnel:   a.Tunnel(),
		}
		rt.Effective = rt.Metric + rt.IfMetric
		out = append(out, rt)
	}
	for i := 1; i < len(out); i++ { // insertion sort (few entries)
		for j := i; j > 0 && out[j].Effective < out[j-1].Effective; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out, nil
}
