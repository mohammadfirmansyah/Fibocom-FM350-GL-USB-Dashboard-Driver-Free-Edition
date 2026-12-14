package netcfg

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"syscall"
	"testing"
	"time"
)

func TestIsPolicyBlock(t *testing.T) {
	// the shape Go returns for a WSAEACCES connect (WARP/firewall filter),
	// also when wrapped by net/http
	op := &net.OpError{Op: "dial", Net: "tcp4", Err: os.NewSyscallError("connectex", syscall.WSAEACCES)}
	cases := []struct {
		err  error
		want bool
	}{
		{op, true},
		{&url.Error{Op: "Get", URL: "https://speed.cloudflare.com", Err: op}, true},
		{fmt.Errorf("ping: %v", op), true},                                                                         // chain lost, message kept
		{&net.OpError{Op: "dial", Net: "tcp4", Err: os.NewSyscallError("connectex", syscall.Errno(10061))}, false}, // WSAECONNREFUSED
		{errors.New("i/o timeout"), false},
		{nil, false},
	}
	for i, c := range cases {
		if got := IsPolicyBlock(c.err); got != c.want {
			t.Errorf("case %d: IsPolicyBlock(%v) = %v, want %v", i, c.err, got, c.want)
		}
	}
	if s := simplifyNetErr(op); s != "blocked by a VPN/firewall" {
		t.Errorf("simplifyNetErr = %q", s)
	}
}

func TestAllBlocked(t *testing.T) {
	if allBlocked(nil) {
		t.Error("no probes must not count as blocked")
	}
	if !allBlocked([]Probe{{Blocked: true}, {Blocked: true}}) {
		t.Error("all blocked")
	}
	if allBlocked([]Probe{{Blocked: true}, {Error: "waktu habis"}}) {
		t.Error("a timeout is a real failure")
	}
}

// A VPN in the way must not be mistaken for a dead line, and a dead line
// must not hide behind Wi-Fi: both happened to look the same to a test bound
// to the modem's address.
func TestJudgeTellsAVPNFromADeadLine(t *testing.T) {
	ok := func(ms float64) Probe { return Probe{OK: true, LatencyMs: ms} }
	late, refused := Probe{Error: "timed out"}, Probe{Error: "blocked by a VPN/firewall", Blocked: true}
	gone := Probe{Error: "the modem address is not active yet", NoAddress: true}
	three := func(p Probe) []Probe { return []Probe{p, p, p} }
	on, off := func() bool { return true }, func() bool { return false }
	cases := []struct {
		name      string
		ev        evidence
		path      Path
		ok, known bool
		via       string
	}{
		{"the direct test answers", evidence{direct: []Probe{late, ok(30), late}}, Path{VPN: off}, true, true, "modem"},
		{"dead line, nothing else", evidence{direct: three(late), system: three(late), measured: true}, Path{ViaModem: true, VPN: off}, false, true, "modem"},
		{"dead line, Wi-Fi works", evidence{direct: three(late), system: three(ok(12)), measured: true}, Path{VPN: off}, false, true, "modem"},
		{"dead line, Wi-Fi works, stray bytes", evidence{direct: three(late), system: three(ok(12)), received: 110, measured: true}, Path{VPN: off}, false, true, "modem"},
		{"a VPN over the modem drops the test", evidence{direct: three(late), system: three(ok(40)), received: 560, measured: true}, Path{VPN: on}, true, true, "system"},
		{"the same, the modem is still the main route", evidence{direct: three(late), system: three(ok(40)), received: 198, measured: true}, Path{ViaModem: true, VPN: on}, true, true, "system"},
		{"a VPN over Wi-Fi drops the test", evidence{direct: three(late), system: three(ok(12)), measured: true}, Path{VPN: on}, true, false, "system"},
		{"a VPN is up but the line is dead", evidence{direct: three(late), system: three(late), measured: true}, Path{ViaModem: true, VPN: on}, false, true, "modem"},
		{"refused, the operator's DNS answers", evidence{direct: three(refused), dns: []Probe{late, ok(19)}}, Path{VPN: on}, true, true, "dns"},
		{"refused, Windows goes through the modem", evidence{direct: three(refused), dns: []Probe{refused}, system: three(ok(33)), measured: true}, Path{ViaModem: true, VPN: on}, true, true, "system"},
		{"refused, the line is dead", evidence{direct: three(refused), dns: []Probe{refused}, system: three(late), measured: true}, Path{ViaModem: true, VPN: on}, false, true, "system"},
		{"refused, the operator's DNS is silent", evidence{direct: three(refused), dns: []Probe{late, late}, system: three(ok(12)), measured: true}, Path{VPN: on}, false, true, "dns"},
		{"all refused, Windows uses Wi-Fi", evidence{direct: three(refused), dns: []Probe{refused}, system: three(ok(12)), measured: true}, Path{VPN: on}, true, false, "system"},
		{"Windows lost the modem's address, a VPN runs over Wi-Fi", evidence{direct: three(gone), system: three(ok(12)), received: 900, measured: true}, Path{VPN: on}, false, true, "modem"},
		{"counters unknown, the route decides", evidence{direct: three(late), system: three(ok(40))}, Path{ViaModem: true, VPN: on}, true, true, "system"},
		{"no helpers at all", evidence{direct: three(late), system: three(ok(40))}, Path{}, false, true, "modem"},
	}
	for _, c := range cases {
		got := judge(c.ev, c.path)
		if got.OK != c.ok || got.Known != c.known || got.Via != c.via {
			t.Errorf("%s: ok=%v known=%v via=%s, want ok=%v known=%v via=%s", c.name, got.OK, got.Known, got.Via, c.ok, c.known, c.via)
		}
		if got.OK != (got.Latency > 0) {
			t.Errorf("%s: latency %v does not fit ok=%v", c.name, got.Latency, got.OK)
		}
	}
	if s := simplifyNetErr(&net.OpError{Op: "dial", Net: "tcp4", Err: os.NewSyscallError("connectex", syscall.WSAECONNABORTED)}); s != "cut off by a program on this PC" {
		t.Errorf("an aborted connect reads %q", s)
	}
}

// 192.0.2.7 is a documentation address that no adapter has, so this connect
// never leaves the PC.
func TestAMissingAddressIsRecognised(t *testing.T) {
	asked := false
	path := Path{VPN: func() bool { asked = true; return true }, Received: func() (uint64, bool) { asked = true; return 0, true }}
	start := time.Now()
	c := CheckInternet(t.Context(), "192.0.2.7", []string{"127.0.0.1"}, nil, path, 5*time.Second)
	if c.OK || !c.Known || c.Via != "modem" || asked || len(c.Probes) != 1 || !c.Probes[0].NoAddress {
		t.Errorf("check = %+v, looked further: %v", c, asked)
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Errorf("took %v", d)
	}
}
