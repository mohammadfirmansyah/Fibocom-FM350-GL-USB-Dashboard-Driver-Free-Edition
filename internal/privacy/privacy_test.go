package privacy

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestText(t *testing.T) {
	for in, want := range map[string]string{
		// what points to a person, a line or a place
		"adapter Ethernet 13 (if 39) configured: 10.23.4.5 gw 10.23.4.1 dns [112.2.3.4 112.2.3.5]": "adapter Ethernet 13 (if 39) configured: 10.•.•.• gw 10.•.•.• dns [112.•.•.• 112.•.•.•]",
		"IP 100.64.9.8/24":            "IP 100.•.•.•/24",
		"2001:db8:1:2::7 and fe80::1": "2001:• and fe80:•",
		"+CGPADDR: 1,\"10.23.4.5\",\"32.1.13.184.0.0.0.0.0.0.0.0.0.0.0.2\"": "+CGPADDR: 1,\"10.•.•.•\",\"32.•\"",
		"MAC 00-11-22-33-44-55, 00:11:22:33:44:55":                          "MAC ••••, ••••",
		"New SMS from +6281234567890":                                       "New SMS from ••••••••••7890",
		"IMEI 350000000000006":                                              "IMEI •••••••••••0006",
		`C:\Users\Somebody\AppData\x.log`:                                   `C:\Users\•\AppData\x.log`,
		// what support needs
		"81600.0000.00.29.24.02_F30":                                    "81600.0000.00.29.24.02_F30",
		"driver 3.22.43.1 ok=yes":                                       "driver 3.22.43.1 ok=yes",
		"Windows driver 10.0.26100.1":                                   "Windows driver 10.0.26100.1",
		"Target:1.1.1.1, 8.8.8.8, 0.0.0.0":                              "Target:1.1.1.1, 8.8.8.8, 0.0.0.0",
		"2026-12-14 15:18:00 since 05:49:55, 2026-12-14T15:18:00+07:00": "2026-12-14 15:18:00 since 05:49:55, 2026-12-14T15:18:00+07:00",
		"cycle m20261201, 995, *123#, COM80, RSRP -98 dBm, 240 Mbps":    "cycle m20261201, 995, *123#, COM80, RSRP -98 dBm, 240 Mbps",
		"std::string a:b:c":                                             "std::string a:b:c",
	} {
		if got := Text(in, "3.22.43.1"); got != want {
			t.Errorf("%q\n got %q\nwant %q", in, got, want)
		}
	}
}

func TestDataHidesThePlace(t *testing.T) {
	type cell struct {
		Band string `json:"band"`
		PCI  int    `json:"pci"`
		TAC  int64  `json:"tac"`
		Cell int64  `json:"cellId"`
		ENB  int64  `json:"enb"`
		Sec  int64  `json:"sector"`
	}
	in := map[string]any{"cells": []cell{{"B3", 300, 4660, 180150785, 703710, 1}}, "ip": "10.23.4.5", "id": int64(1797236280410)}
	b, err := json.Marshal(Data(in))
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"cells":[{"band":"B3","pci":300}],"id":1797236280410,"ip":"10.•.•.•"}`; string(b) != want {
		t.Fatalf("got  %s\nwant %s", b, want)
	}
	if in["ip"] != "10.23.4.5" || !strings.HasPrefix(in["cells"].([]cell)[0].Band, "B") {
		t.Fatal("the original was changed")
	}
	if Data(func() {}) != nil {
		t.Fatal("data that is not JSON")
	}
}
