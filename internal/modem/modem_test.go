package modem

import (
	"strings"
	"testing"
	"time"
)

func TestDecodeDeliverPDU(t *testing.T) {
	// classic reference PDU: SMSC +31624000000, from +31641600986, "How are you?"
	p, err := DecodePDU("07911326040000F0040B911346610089F60000208062917314080CC8F71D14969741F977FD07")
	if err != nil {
		t.Fatal(err)
	}
	if p.Kind != PDUDeliver || p.SMSC != "+31624000000" || p.Address != "+31641600986" || p.Text != "How are you?" {
		t.Fatalf("unexpected %+v", p)
	}
	// TZ octet 0x08 is "-0 quarters" per 3GPP TS 23.040 (sign bit in the
	// first semi-octet), i.e. UTC.
	want := time.Date(2002, 8, 26, 19, 37, 41, 0, time.UTC)
	if !p.Time.Equal(want) {
		t.Fatalf("time %v want %v", p.Time, want)
	}
}

func TestSCTSIndonesia(t *testing.T) {
	// 26-12-04 10:20:30, TZ +7h (WIB) = 28 quarters → semi-octets "82"
	ts := decodeSCTS([]byte{0x62, 0x21, 0x40, 0x01, 0x02, 0x03, 0x82})
	if _, off := ts.Zone(); off != 7*3600 || ts.Hour() != 10 || ts.Year() != 2026 || ts.Month() != 12 || ts.Day() != 4 {
		t.Fatalf("%v", ts)
	}
}

func roundTrip(t *testing.T, text string) {
	t.Helper()
	parts, err := EncodeSubmit("+6281234567890", text, SubmitOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var got strings.Builder
	for i, part := range parts {
		p, err := DecodePDU(part.Hex)
		if err != nil {
			t.Fatalf("part %d: %v", i, err)
		}
		if p.Kind != PDUSubmit || p.Address != "+6281234567890" {
			t.Fatalf("part %d header %+v", i, p)
		}
		if len(parts) > 1 && (p.ConcatMax != len(parts) || p.ConcatSeq != i+1) {
			t.Fatalf("part %d concat %d/%d", i, p.ConcatSeq, p.ConcatMax)
		}
		if part.TPDULen*2+2 != len(part.Hex) {
			t.Fatalf("part %d length mismatch", i)
		}
		got.WriteString(p.Text)
	}
	if got.String() != text {
		t.Fatalf("round trip mismatch:\n got %q\nwant %q", got.String(), text)
	}
}

func TestSubmitRoundTrip(t *testing.T) {
	roundTrip(t, "Halo! Tes SMS dari Dashboard FM350 @ 100% [ok] €5 {x} ~^|\\")
	roundTrip(t, strings.Repeat("Pesan panjang GSM7 ", 30))
	roundTrip(t, "Selamat pagi 😀 — pesan Unicode ünïcödé 日本語")
	roundTrip(t, strings.Repeat("Emoji 😀 panjang ", 12))
	roundTrip(t, strings.Repeat("€", 80)+"x") // escape sequences across a part boundary
}

func TestAnalyzeSMS(t *testing.T) {
	if a := AnalyzeSMS(strings.Repeat("a", 160)); a.Parts != 1 || a.Encoding != "GSM7" {
		t.Fatalf("%+v", a)
	}
	if a := AnalyzeSMS(strings.Repeat("a", 161)); a.Parts != 2 {
		t.Fatalf("%+v", a)
	}
	if a := AnalyzeSMS("日本"); a.Encoding != "UCS2" || a.Parts != 1 {
		t.Fatalf("%+v", a)
	}
}

func TestParseCCInfoReal(t *testing.T) {
	lines := []string{
		"+GTCCINFO:",
		"1,4,001,01,1234,00ABCDE01,1325,300,103,100,8,54,54,21",
		"2,4,,,,,132590,301,0,0,50,20",
	}
	cells := parseCCInfo(lines)
	if len(cells) != 2 {
		t.Fatalf("cells=%d", len(cells))
	}
	c := cells[0]
	if !c.Serving || c.RAT != "LTE" || c.Band != "B3" || c.PCI != 300 || c.ARFCN != 1325 || c.Bandwidth != 20 {
		t.Fatalf("serving %+v", c)
	}
	if c.RSRP == nil || *c.RSRP != -87 || c.TAC != 0x1234 || c.ENB != 0xABCDE || c.Sector != 1 {
		t.Fatalf("serving values %+v rsrp=%v", c, c.RSRP)
	}
	if cells[1].Band != "B3" {
		t.Fatalf("neighbour band %q", cells[1].Band)
	}
}

func TestParseCAInfoReal(t *testing.T) {
	ca := parseCAInfo([]string{"+GTCAINFO:", "PCC:103,300,1325,100,100,2,1,3,3,-86", "SCC 1:2,1,101,301,325,75,100,2,0,3,0,-86"})
	if len(ca) != 2 {
		t.Fatalf("len %d", len(ca))
	}
	if ca[0].Band != "B3" || ca[0].DLBandwidth != 20 || !ca[0].Upload || ca[0].DLModulation != "64QAM" {
		t.Fatalf("pcc %+v", ca[0])
	}
	if ca[1].Band != "B1" || ca[1].DLBandwidth != 15 || ca[1].Upload || ca[1].PCI != 301 {
		t.Fatalf("scc %+v", ca[1])
	}
}

// Right after the radio restarts the modem answers placeholders: SINR 8192,
// RSRP and RSRQ 255, and the technology GSM, which it has no radio for.
func TestPlaceholdersAreNotReadings(t *testing.T) {
	cells := parseCCInfo([]string{"+GTCCINFO:", "1,4,001,01,1234,00ABCDE01,2450,300,105,50,8192,255,255,255"})
	if len(cells) != 1 || cells[0].Band != "B5" {
		t.Fatalf("%+v", cells)
	}
	c := cells[0]
	if c.SINR != nil || c.RSRP != nil || c.RSRQ != nil {
		t.Fatalf("placeholders read as values: sinr=%v rsrp=%v rsrq=%v", c.SINR, c.RSRP, c.RSRQ)
	}
	if got := SignalScore(c.RSRP, c.SINR, c.RSRQ, 99); got != 0 {
		t.Fatalf("score %d from nothing measured", got)
	}
	ca := []CACell{{RAT: "LTE", Band: "B5"}, {RAT: "LTE", Band: "B1"}}
	for _, x := range []struct {
		act  int
		ca   []CACell
		want string
	}{{0, nil, "4G"}, {0, ca, "4G+"}, {3, nil, "4G"}, {7, ca, "4G+"}, {13, ca, "5G NSA"}, {2, nil, "3G"}} {
		act, tech := technology(ParseAcT(x.act), &c, x.ca)
		if tech != x.want || act.Gen == 2 {
			t.Errorf("act %d: %q (%+v), want %q", x.act, tech, act, x.want)
		}
	}
	if _, tech := technology(ParseAcT(0), nil, nil); tech != "" {
		t.Errorf("no cell yet: %q, want nothing", tech)
	}
	for raw, want := range map[int]bool{-46: true, 0: true, 60: true, 80: true, 81: false, 255: false, 8192: false, -47: false} {
		if (LteSinr(raw, true) != nil) != want {
			t.Errorf("LTE SINR raw %d: accepted=%v", raw, !want)
		}
	}
	q := ParseCESQ([]string{"99", "99", "255", "255", "21", "43", "255", "255", "255"})
	if q.LteRsrp == nil || *q.LteRsrp != -98 || q.LteRsrq == nil || *q.LteRsrq != -9.5 || q.NrSsRsrp != nil || q.NrSsSinr != nil {
		t.Fatalf("CESQ %+v", q)
	}
}

func TestBandCodes(t *testing.T) {
	caps := ParseBandCaps("(1,2,4,10,14,16,17,20),(2,3,6),(2,3,6),(),(1,2,4,5,8),(101,103,105,107,108,120,128,138,140,141),(),(),(501,503,5028,5041,5078,5079)")
	if !caps.Valid || len(caps.UMTS) != 5 || len(caps.LTE) != 10 || len(caps.NR) != 6 {
		t.Fatalf("%+v", caps)
	}
	if caps.NR[len(caps.NR)-1] != 79 || caps.LTE[0] != 1 {
		t.Fatalf("%+v", caps)
	}
	if EncodeBand(KindNR, 78) != 5078 || EncodeBand(KindNR, 1) != 501 || EncodeBand(KindLTE, 3) != 103 {
		t.Fatal("encode")
	}
	cfg := ParseBandConfig("2,3,3,103,101")
	if cfg.RAT != 2 || len(cfg.LTE) != 2 || cfg.All {
		t.Fatalf("%+v", cfg)
	}
	if !ParseBandConfig("20,6,3,0").All {
		t.Fatal("all")
	}
	mode, _ := ModeByID("lte")
	codes := BuildBandCodes(mode, caps, nil, []int{3}, nil)
	if len(codes) != 1 || codes[0] != 103 {
		t.Fatalf("codes %v", codes)
	}
}

func TestParseCUSD(t *testing.T) {
	r := ParseCUSD(`+CUSD: 1,"`+EncodeUCS2Hex("Sisa kuota: 12 GB\n1. Beli paket")+`",72`, "UCS2")
	if !r.Session || r.Text != "Sisa kuota: 12 GB\n1. Beli paket" {
		t.Fatalf("%+v", r)
	}
	r = ParseCUSD("+CUSD: 0,\"Pulsa Anda Rp10.000\r\nAktif s/d 01-01\",15", "GSM")
	if r.Session || !strings.Contains(r.Text, "Rp10.000\nAktif") {
		t.Fatalf("%+v", r)
	}
	if r := ParseCUSD("+CUSD: 2", "UCS2"); r.Status != 2 || r.Text != "" {
		t.Fatalf("%+v", r)
	}
}

func TestGSM7Packed(t *testing.T) {
	sept, _ := gsm7Septets("*123#")
	h := strings.ToUpper(hexString(packSeptets(sept, 0)))
	if txt, ok := DecodeGSM7PackedHex(h); !ok || txt != "*123#" {
		t.Fatalf("%q %v", txt, ok)
	}
}

func hexString(b []byte) string {
	const d = "0123456789abcdef"
	out := make([]byte, 0, len(b)*2)
	for _, x := range b {
		out = append(out, d[x>>4], d[x&15])
	}
	return string(out)
}

func TestDecodeNumber(t *testing.T) {
	if got := decodeNumber(EncodeUCS2Hex("+62811000000")); got != "+62811000000" {
		t.Fatal(got)
	}
	if got := decodeNumber("+62811000000"); got != "+62811000000" {
		t.Fatal(got)
	}
}

func TestParseCCHO(t *testing.T) {
	if ParseCCHO([]string{"2"}) != 2 || ParseCCHO([]string{"+CCHO: 3"}) != 3 || ParseCCHO(nil) != -1 {
		t.Fatal("ccho")
	}
}
