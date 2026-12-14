package device

import "testing"

func TestVPNAdaptersAreRecognised(t *testing.T) {
	ads := []Adapter{
		{Alias: "Ethernet 13", Description: "Remote NDIS based Internet Sharing Device", Type: 6, Up: true, IPv4: []string{"10.0.0.2/24"}},
		{Alias: "Wi-Fi", Description: "Intel(R) Wi-Fi 6E AX210", Type: 71, Up: true, IPv4: []string{"192.168.1.10/24"}},
		{Alias: "vEthernet (Default Switch)", Description: "Hyper-V Virtual Ethernet Adapter", Type: 6, Up: true, IPv4: []string{"172.20.0.1/20"}},
		{Alias: "Office", Description: "PPPoE line", Type: 23, Up: true, IPv4: []string{"100.64.0.7/32"}},
		{Alias: "MNL", Description: "MNL Tunnel", Type: 53, Up: true, IPv4: []string{"10.8.0.2/32"}}, // any Wintun tunnel, whatever its name
		{Alias: "CloudflareWARP", Description: "Cloudflare WARP Interface Tunnel", Type: 53, Up: false, IPv4: []string{"172.16.0.2/32"}},
		{Alias: "Ethernet 5", Description: "TAP-Windows Adapter V9", Type: 6, Up: true, IPv4: []string{"10.9.0.6/30"}},
		{Alias: "Teredo", Description: "Teredo Tunneling Pseudo-Interface", Type: 131, Up: true}, // IPv6 only
	}
	got := VPNs(ads)
	if len(got) != 2 || got[0] != "MNL" || got[1] != "Ethernet 5" {
		t.Errorf("VPNs = %v, want MNL and Ethernet 5", got)
	}
	for _, a := range ads[:4] {
		if a.Tunnel() {
			t.Errorf("%s is not a VPN", a.Alias)
		}
	}
}
