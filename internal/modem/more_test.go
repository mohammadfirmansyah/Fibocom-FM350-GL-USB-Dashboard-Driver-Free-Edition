package modem

import (
	"testing"
	"time"
)

func TestParseCNUM(t *testing.T) {
	got := ParseCNUM([]string{`+CNUM: "","6281100000001",145`, `+CNUM: "Data","",129`}, false)
	if len(got) != 1 || got[0].Number != "+6281100000001" || got[0].Type != 145 {
		t.Fatalf("plain = %+v", got)
	}
	// UCS2 character set: name and number arrive hex-encoded
	line := `+CNUM: "` + EncodeUCS2Hex("Saya") + `","` + EncodeUCS2Hex("088100000001") + `",129`
	got = ParseCNUM([]string{line}, true)
	if len(got) != 1 || got[0].Name != "Saya" || got[0].Number != "088100000001" {
		t.Fatalf("ucs2 = %+v", got)
	}
	// a plain number that happens to be valid hex stays as it is
	got = ParseCNUM([]string{`+CNUM: "","088123456789",129`}, true)
	if len(got) != 1 || got[0].Number != "088123456789" {
		t.Fatalf("hex-looking digits = %+v", got)
	}
	if got := ParseCNUM([]string{"OK"}, false); len(got) != 0 {
		t.Fatalf("empty SIM = %+v", got)
	}
}

func TestParsePINCounters(t *testing.T) {
	pc, ok := ParseEPINC([]string{"+EPINC: 3,3,10,10"})
	if !ok || pc != (PINCounters{PIN1: 3, PIN2: 3, PUK1: 10, PUK2: 10}) {
		t.Fatalf("EPINC = %+v %v", pc, ok)
	}
	if _, ok := ParseEPINC([]string{"+EPINC: 3"}); ok {
		t.Fatal("short EPINC accepted")
	}
	pc, ok = ParseCPINR([]string{`+CPINR: "SIM PIN",2,3`, `+CPINR: "SIM PUK",10,10`})
	if !ok || pc.PIN1 != 2 || pc.PUK1 != 10 || pc.PIN2 != -1 || pc.PUK2 != -1 {
		t.Fatalf("CPINR = %+v %v", pc, ok)
	}
}

func TestParseCGEQOSRDP(t *testing.T) {
	// as the FM350 answers on Smartfren: QCI 6, AMBR 240 Mbps both ways
	q := ParseCGEQOSRDP([]string{"+CGEQOSRDP: 1,6,,,,,240000,240000"})
	if len(q) != 1 || q[0].CID != 1 || q[0].QCI != 6 || q[0].DLAMBR != 240000 || q[0].ULAMBR != 240000 || q[0].DLGBRKbps != 0 {
		t.Fatalf("QoS = %+v", q)
	}
	if got := KbpsText(240000); got != "240 Mbps" {
		t.Errorf("KbpsText = %q", got)
	}
	if got := KbpsText(1500); got != "1.5 Mbps" {
		t.Errorf("KbpsText = %q", got)
	}
	if got := KbpsText(512); got != "512 kbps" {
		t.Errorf("KbpsText = %q", got)
	}
	if QCIText(6) == "" || QCIText(42) == "" {
		t.Error("QCI without a name")
	}
}

func TestMaskLines(t *testing.T) {
	got := maskLines([]string{`+CIMI: 510090000001234`, `+CPIN: READY`})
	if got[0] != "+CIMI: ••••1234" || got[1] != "+CPIN: READY" {
		t.Fatalf("maskLines = %q", got)
	}
}

// The FM350-GL answers "26/12/14,12:30:33+28" at 19:30:36 in Jakarta: UTC with
// the zone added. A clock set by the app answers in local time.
func TestClockMeant(t *testing.T) {
	zone := time.FixedZone("", 7*3600)
	now := time.Date(2026, 12, 14, 19, 30, 36, 0, zone)
	for reply, want := range map[string]time.Duration{
		`"26/12/14,12:30:33+28"`: -3 * time.Second,
		`"26/12/14,19:30:33+28"`: -3 * time.Second,
		`"26/12/14,12:30:33+00"`: -3 * time.Second,
		`"26/12/14,19:20:36+28"`: -10 * time.Minute,
	} {
		c, err := ParseCCLK(reply)
		if err != nil {
			t.Fatal(reply, err)
		}
		if got := clockMeant(c, now).Sub(now); got != want {
			t.Errorf("%s: %v off, want %v", reply, got, want)
		}
	}
	if !clockMeant(time.Time{}, now).IsZero() {
		t.Error("no time became a time")
	}
}
