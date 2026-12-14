// Package netcfg configures the modem's RNDIS adapter in Windows (static
// IPv4 from the PDP context, ARP entries, default route, DNS) exactly like
// the proven original PowerShell scripts, and checks connectivity through
// the modem path.
package netcfg

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"math/rand/v2"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/i18n"
)

// Params describes the IPv4 configuration to apply.
type Params struct {
	IfIndex  uint32
	MAC      string // AA-BB-CC-DD-EE-FF (adapter's own address)
	IP       string
	Prefix   int // 24 for the FM350 RNDIS network
	Gateway  string
	DNS      []string
	Priority string // auto | modem | other
	MTU      int    // 0 = leave
}

var macRe = regexp.MustCompile(`^[0-9A-Fa-f]{2}([-:][0-9A-Fa-f]{2}){5}$`)

func powershell() string {
	win := os.Getenv("SystemRoot")
	if win == "" {
		win = `C:\Windows`
	}
	for _, p := range []string{
		filepath.Join(win, "Sysnative", "WindowsPowerShell", "v1.0", "powershell.exe"),
		filepath.Join(win, "System32", "WindowsPowerShell", "v1.0", "powershell.exe"),
	} {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return "powershell.exe"
}

// RunPS runs a PowerShell script (hidden) and returns combined output.
func RunPS(ctx context.Context, script string) (string, error) {
	cmd := exec.CommandContext(ctx, powershell(), "-NoLogo", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "RemoteSigned", "-Command", "-")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	cmd.Stdin = strings.NewReader("$ErrorActionPreference='Stop'\n$ProgressPreference='SilentlyContinue'\n" + script + "\nexit 0\n")
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	text := strings.TrimSpace(out.String())
	if err != nil {
		if text != "" {
			return text, fmt.Errorf("%w: %s", err, lastLines(text, 6))
		}
		return text, err
	}
	return text, nil
}

func lastLines(s string, n int) string {
	lines := strings.Split(strings.ReplaceAll(s, "\r", ""), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, " | ")
}

func validIPv4(s string) bool {
	ip := net.ParseIP(strings.TrimSpace(s))
	return ip != nil && ip.To4() != nil
}

func (p Params) validate() error {
	if p.IfIndex == 0 {
		return i18n.Err("invalid adapter index", "indeks adapter tidak valid")
	}
	if !macRe.MatchString(p.MAC) {
		return i18n.Errorf("invalid adapter MAC address: %q", "alamat MAC adapter tidak valid: %q", p.MAC)
	}
	if !validIPv4(p.IP) || !validIPv4(p.Gateway) {
		return i18n.Err("invalid IP address / gateway", "alamat IP / gateway tidak valid")
	}
	if p.Prefix < 8 || p.Prefix > 30 {
		return i18n.Err("invalid prefix length", "panjang prefix tidak valid")
	}
	for _, d := range p.DNS {
		if !validIPv4(d) {
			return i18n.Errorf("invalid DNS: %q", "DNS tidak valid: %q", d)
		}
	}
	return nil
}

// GatewayFor derives the gateway like the original scripts: the .1 address of
// the modem's /24 network.
func GatewayFor(ip string) string {
	v4 := net.ParseIP(ip).To4()
	if v4 == nil {
		return ""
	}
	g := make(net.IP, 4)
	copy(g, v4)
	g[3] = 1
	if g.Equal(v4) {
		g[3] = 2
	}
	return g.String()
}

func metricScript(idx uint32, priority string) string {
	switch priority {
	case "modem":
		return fmt.Sprintf("Set-NetIPInterface -InterfaceIndex %d -AddressFamily IPv4 -AutomaticMetric Disabled -InterfaceMetric 5\n", idx)
	case "other":
		return fmt.Sprintf("Set-NetIPInterface -InterfaceIndex %d -AddressFamily IPv4 -AutomaticMetric Disabled -InterfaceMetric 500\n", idx)
	}
	return fmt.Sprintf("Set-NetIPInterface -InterfaceIndex %d -AddressFamily IPv4 -AutomaticMetric Enabled\n", idx)
}

// Apply configures the adapter (requires administrator / LocalSystem).
func Apply(ctx context.Context, p Params) error {
	if err := p.validate(); err != nil {
		return err
	}
	mac := strings.ToUpper(strings.ReplaceAll(p.MAC, ":", "-"))
	dns := make([]string, 0, len(p.DNS))
	for _, d := range p.DNS {
		dns = append(dns, "'"+d+"'")
	}
	dnsList := "@(" + strings.Join(dns, ",") + ")"
	var b strings.Builder
	fmt.Fprintf(&b, "$i=%d; $mac='%s'; $ip='%s'; $gw='%s'; $pl=%d; $dns=%s\n", p.IfIndex, mac, p.IP, p.Gateway, p.Prefix, dnsList)
	b.WriteString(`
$a = Get-NetAdapter -InterfaceIndex $i
if ($a.AdminStatus -ne 'Up') { $a | Enable-NetAdapter -Confirm:$false | Out-Null; Start-Sleep -Milliseconds 500 }
Get-NetAdapterBinding -Name $a.Name | Where-Object { $_.ComponentID -ne 'ms_tcpip' -and $_.Enabled } | ForEach-Object { try { Disable-NetAdapterBinding -Name $a.Name -ComponentID $_.ComponentID -Confirm:$false | Out-Null } catch {} }
Enable-NetAdapterBinding -Name $a.Name -ComponentID ms_tcpip | Out-Null
Start-Sleep -Milliseconds 100
Get-NetIPAddress -InterfaceIndex $i -AddressFamily IPv4 -ErrorAction SilentlyContinue | Remove-NetIPAddress -Confirm:$false -ErrorAction SilentlyContinue | Out-Null
Get-NetNeighbor -InterfaceIndex $i -AddressFamily IPv4 -ErrorAction SilentlyContinue | Where-Object { $_.State -eq 'Permanent' } | Remove-NetNeighbor -Confirm:$false -ErrorAction SilentlyContinue | Out-Null
Get-NetRoute -InterfaceIndex $i -AddressFamily IPv4 -ErrorAction SilentlyContinue | Remove-NetRoute -Confirm:$false -ErrorAction SilentlyContinue | Out-Null
Set-DnsClientServerAddress -InterfaceIndex $i -ResetServerAddresses -Confirm:$false | Out-Null
Start-Sleep -Milliseconds 100
Set-NetIPInterface -InterfaceIndex $i -AddressFamily IPv4 -Dhcp Disabled
New-NetIPAddress -InterfaceIndex $i -AddressFamily IPv4 -IPAddress $ip -PrefixLength $pl -PolicyStore ActiveStore | Out-Null
New-NetNeighbor -InterfaceIndex $i -AddressFamily IPv4 -IPAddress $ip -LinkLayerAddress $mac -PolicyStore ActiveStore -ErrorAction SilentlyContinue | Out-Null
New-NetNeighbor -InterfaceIndex $i -AddressFamily IPv4 -IPAddress $gw -LinkLayerAddress $mac -PolicyStore ActiveStore -ErrorAction SilentlyContinue | Out-Null
Start-Sleep -Milliseconds 100
New-NetRoute -InterfaceIndex $i -NextHop $gw -DestinationPrefix '0.0.0.0/0' -RouteMetric 0 -PolicyStore ActiveStore | Out-Null
Set-DnsClient -InterfaceIndex $i -RegisterThisConnectionsAddress $false | Out-Null
if ($dns.Count -gt 0) { Set-DnsClientServerAddress -InterfaceIndex $i -ServerAddresses $dns | Out-Null }
`)
	b.WriteString(metricScript(p.IfIndex, p.Priority))
	if p.MTU > 0 {
		fmt.Fprintf(&b, "Set-NetIPInterface -InterfaceIndex %d -AddressFamily IPv4 -NlMtuBytes %d\n", p.IfIndex, p.MTU)
	}
	b.WriteString("try { Clear-DnsClientCache } catch {}\n'OK'\n")
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	out, err := RunPS(ctx, b.String())
	if err != nil {
		return i18n.Errorf("configuring the Windows network failed: %w", "konfigurasi jaringan Windows gagal: %w", err)
	}
	if !strings.Contains(out, "OK") {
		return i18n.Errorf("the network configuration is incomplete: %s", "konfigurasi jaringan tidak lengkap: %s", lastLines(out, 4))
	}
	return nil
}

// Clear removes the IPv4 configuration from the adapter so Windows falls back
// to other connections (Wi-Fi/Ethernet).
func Clear(ctx context.Context, ifIndex uint32) error {
	if ifIndex == 0 {
		return nil
	}
	script := fmt.Sprintf(`$i=%d
Get-NetRoute -InterfaceIndex $i -AddressFamily IPv4 -ErrorAction SilentlyContinue | Remove-NetRoute -Confirm:$false -ErrorAction SilentlyContinue | Out-Null
Get-NetNeighbor -InterfaceIndex $i -AddressFamily IPv4 -ErrorAction SilentlyContinue | Where-Object { $_.State -eq 'Permanent' } | Remove-NetNeighbor -Confirm:$false -ErrorAction SilentlyContinue | Out-Null
Get-NetIPAddress -InterfaceIndex $i -AddressFamily IPv4 -ErrorAction SilentlyContinue | Remove-NetIPAddress -Confirm:$false -ErrorAction SilentlyContinue | Out-Null
Set-DnsClientServerAddress -InterfaceIndex $i -ResetServerAddresses -Confirm:$false -ErrorAction SilentlyContinue | Out-Null
try { Clear-DnsClientCache } catch {}
'OK'
`, ifIndex)
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	_, err := RunPS(ctx, script)
	return err
}

// SetPriority changes only the interface metric (route priority).
func SetPriority(ctx context.Context, ifIndex uint32, priority string) error {
	if ifIndex == 0 {
		return i18n.Err("the adapter is not known yet", "adapter belum diketahui")
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	_, err := RunPS(ctx, metricScript(ifIndex, priority))
	return err
}

// ----------------------------------------------------------------------------
// Connectivity checks bound to the modem address (strong host model routes
// packets sourced from the modem IP through the modem interface).

// Probe is the result of a connectivity test.
type Probe struct {
	OK        bool          `json:"ok"`
	Target    string        `json:"target"`
	Latency   time.Duration `json:"latencyNs"`
	LatencyMs float64       `json:"latencyMs"`
	Error     string        `json:"error,omitempty"`
	Blocked   bool          `json:"blocked,omitempty"` // local policy (VPN filter/firewall) forbade the socket
	NoAddress bool          `json:"-"`                 // Windows does not have the address to start from
}

// IsPolicyBlock tells a socket refused by local policy (WSAEACCES: a VPN
// such as Cloudflare WARP filtering traffic that bypasses its tunnel, or a
// firewall rule) apart from a network failure.
func IsPolicyBlock(err error) bool {
	return err != nil && (errors.Is(err, syscall.WSAEACCES) || strings.Contains(err.Error(), "forbidden by its access permissions"))
}

func isPolicyBlock(err error) bool { return IsPolicyBlock(err) }

// TCPProbe measures TCP connect time to target:443 from localIP.
func TCPProbe(ctx context.Context, localIP, target string, timeout time.Duration) Probe {
	host := target
	if !strings.Contains(host, ":") {
		host = net.JoinHostPort(target, "443")
	}
	d := net.Dialer{Timeout: timeout}
	if localIP != "" {
		d.LocalAddr = &net.TCPAddr{IP: net.ParseIP(localIP)}
	}
	start := time.Now()
	c, err := d.DialContext(ctx, "tcp4", host)
	p := Probe{Target: target}
	if err != nil {
		p.Error, p.Blocked = simplifyNetErr(err), isPolicyBlock(err)
		p.NoAddress = errors.Is(err, errNoAddress)
		return p
	}
	p.Latency = time.Since(start)
	p.LatencyMs = float64(p.Latency.Microseconds()) / 1000
	p.OK = true
	_ = c.Close()
	return p
}

// errNoAddress is WSAEADDRNOTAVAIL: the local address is not, or no longer,
// on any adapter.
const errNoAddress = syscall.Errno(10049)

func simplifyNetErr(err error) string {
	s := err.Error()
	switch {
	case strings.Contains(s, "timeout"), strings.Contains(s, "i/o timeout"):
		return i18n.S("timed out", "waktu habis")
	case strings.Contains(s, "refused"):
		return i18n.S("refused", "ditolak")
	case strings.Contains(s, "unreachable"):
		return i18n.S("network unreachable", "jaringan tidak terjangkau")
	case strings.Contains(s, "requested address is not valid"):
		return i18n.S("the modem address is not active yet", "alamat modem belum aktif")
	case isPolicyBlock(err):
		return i18n.S("blocked by a VPN/firewall", "diblokir VPN/firewall")
	case errors.Is(err, syscall.WSAECONNABORTED), strings.Contains(s, "aborted by the software"):
		return i18n.S("cut off by a program on this PC", "diputus oleh program di PC ini")
	}
	return s
}

// Connectivity probes several targets concurrently; ok when any succeeds.
func Connectivity(ctx context.Context, localIP string, targets []string, timeout time.Duration) (bool, []Probe) {
	res := make([]Probe, len(targets))
	done := make(chan struct{}, len(targets))
	for i, t := range targets {
		go func(i int, t string) {
			res[i] = TCPProbe(ctx, localIP, t, timeout)
			done <- struct{}{}
		}(i, t)
	}
	for range targets {
		<-done
	}
	ok := false
	for _, r := range res {
		if r.OK {
			ok = true
		}
	}
	return ok, res
}

// Check is the result of an internet check through the modem.
type Check struct {
	OK      bool    `json:"ok"`
	Via     string  `json:"via"`   // modem | dns | system
	Known   bool    `json:"known"` // false: the modem path itself could not be tested
	Latency float64 `json:"latencyMs"`
	Probes  []Probe `json:"probes"`
}

// Path says how this computer's own traffic relates to the modem. The
// functions are asked only when the direct test has failed.
type Path struct {
	ViaModem bool                  // Windows' preferred route is the modem, with or without a VPN on top
	VPN      func() bool           // a VPN is active
	Received func() (uint64, bool) // bytes the modem's adapter has received so far
}

// answerBytes is the smallest frame that brings back the answer to a TCP
// connect: the Ethernet, IPv4 and TCP headers.
const answerBytes = 54

// CheckInternet tests internet access through the modem. TCP probes bound
// to the modem's address come first and normally decide. But a program on
// this computer can get in their way while the modem works: Cloudflare WARP
// and strict firewalls refuse whatever bypasses the tunnel ("access
// forbidden"), other VPNs drop it silently, which looks exactly like a dead
// line. So before the modem gets the blame, a refused test asks the
// operator's DNS servers from the modem's address (their ranges are normally
// exempt from such filters), and then Windows' own way to the internet is
// tried. That one speaks for the modem when the answers came in through the
// modem's adapter.
func CheckInternet(ctx context.Context, localIP string, targets, operatorDNS []string, path Path, timeout time.Duration) Check {
	ok, direct := Connectivity(ctx, localIP, targets, timeout)
	ev := evidence{direct: direct}
	if ok || ev.addressGone() {
		return judge(ev, path)
	}
	if allBlocked(direct) {
		for i, server := range operatorDNS {
			if i == 2 || ctx.Err() != nil {
				break
			}
			p := DNSProbe(ctx, localIP, server, "www.google.com", timeout)
			ev.dns = append(ev.dns, p)
			if p.OK {
				return judge(ev, path)
			}
		}
	}
	received := func() (uint64, bool) { return 0, false }
	if path.Received != nil {
		received = path.Received
	}
	before, ok1 := received()
	_, ev.system = Connectivity(ctx, "", targets, timeout)
	after, ok2 := received()
	if ev.measured = ok1 && ok2 && after >= before; ev.measured {
		ev.received = after - before
	}
	return judge(ev, path)
}

// evidence is what the tests of one check found out.
type evidence struct {
	direct, dns, system []Probe
	received            uint64 // bytes that reached the modem's adapter during the system test
	measured            bool
}

// addressGone reports that Windows lost the modem's address. No VPN does
// that, and nothing can leave through the modem until it is back.
func (ev evidence) addressGone() bool {
	for _, p := range ev.direct {
		if p.NoAddress {
			return true
		}
	}
	return false
}

// judge decides what the evidence says about the modem.
func judge(ev evidence, path Path) Check {
	all := append(append(append([]Probe(nil), ev.direct...), ev.dns...), ev.system...)
	if lat, ok := BestLatency(ev.direct); ok {
		return Check{OK: true, Via: "modem", Known: true, Latency: lat, Probes: all}
	}
	if ev.addressGone() {
		return Check{OK: false, Via: "modem", Known: true, Probes: ev.direct}
	}
	if lat, ok := BestLatency(ev.dns); ok {
		return Check{OK: true, Via: "dns", Known: true, Latency: lat, Probes: all}
	}
	answers := uint64(0)
	for _, p := range ev.system {
		if p.OK {
			answers++
		}
	}
	lat, _ := BestLatency(ev.system)
	carried := answers > 0 && ev.received >= answers*answerBytes
	if !ev.measured { // only the route is left to ask
		carried = answers > 0 && path.ViaModem
	}
	refused := allBlocked(ev.direct)
	asked := false // the operator's DNS was really asked, not refused as well
	for _, p := range ev.dns {
		asked = asked || !p.Blocked
	}
	switch {
	case carried: // the answers came in through the modem: it works
		return Check{OK: true, Via: "system", Known: true, Latency: lat, Probes: all}
	case refused && path.ViaModem: // Windows' traffic (and the VPN tunnel) rides on the modem
		return Check{OK: answers > 0, Via: "system", Known: true, Latency: lat, Probes: all}
	case refused && asked: // the operator's DNS did not answer through the modem
		return Check{OK: false, Via: "dns", Known: true, Probes: all}
	case refused, answers > 0 && path.VPN != nil && path.VPN():
		// a program is in the way and Windows uses another network: nothing
		// speaks for or against the modem
		return Check{OK: answers > 0, Via: "system", Known: false, Latency: lat, Probes: all}
	}
	return Check{OK: false, Via: "modem", Known: true, Probes: ev.direct}
}

func allBlocked(ps []Probe) bool {
	for _, p := range ps {
		if !p.Blocked {
			return false
		}
	}
	return len(ps) > 0
}

// BestLatency returns the median latency of successful probes.
func BestLatency(ps []Probe) (float64, bool) {
	var v []float64
	for _, p := range ps {
		if p.OK {
			v = append(v, p.LatencyMs)
		}
	}
	if len(v) == 0 {
		return 0, false
	}
	sort.Float64s(v)
	return v[len(v)/2], true
}

// DNSProbe resolves name (A record) through server from localIP.
func DNSProbe(ctx context.Context, localIP, server, name string, timeout time.Duration) Probe {
	p := Probe{Target: server}
	d := net.Dialer{Timeout: timeout}
	if localIP != "" {
		d.LocalAddr = &net.UDPAddr{IP: net.ParseIP(localIP)}
	}
	c, err := d.DialContext(ctx, "udp4", net.JoinHostPort(server, "53"))
	if err != nil {
		p.Error, p.Blocked = simplifyNetErr(err), isPolicyBlock(err)
		return p
	}
	defer c.Close()
	id := uint16(rand.IntN(65535))
	q := buildDNSQuery(id, name)
	start := time.Now()
	_ = c.SetDeadline(time.Now().Add(timeout))
	if _, err := c.Write(q); err != nil {
		p.Error, p.Blocked = simplifyNetErr(err), isPolicyBlock(err)
		return p
	}
	buf := make([]byte, 1500)
	n, err := c.Read(buf)
	if err != nil {
		p.Error, p.Blocked = simplifyNetErr(err), isPolicyBlock(err)
		return p
	}
	if n < 12 || binary.BigEndian.Uint16(buf) != id {
		p.Error = i18n.S("invalid DNS answer", "jawaban DNS tidak valid")
		return p
	}
	rcode := buf[3] & 0x0F
	answers := binary.BigEndian.Uint16(buf[6:])
	if rcode != 0 || answers == 0 {
		p.Error = i18n.F("DNS failed (rcode %d)", "DNS gagal (rcode %d)", rcode)
		return p
	}
	p.Latency = time.Since(start)
	p.LatencyMs = float64(p.Latency.Microseconds()) / 1000
	p.OK = true
	return p
}

func buildDNSQuery(id uint16, name string) []byte {
	b := make([]byte, 12, 64)
	binary.BigEndian.PutUint16(b[0:], id)
	b[2] = 0x01 // RD
	binary.BigEndian.PutUint16(b[4:], 1)
	for _, label := range strings.Split(strings.TrimSuffix(name, "."), ".") {
		b = append(b, byte(len(label)))
		b = append(b, label...)
	}
	b = append(b, 0, 0, 1, 0, 1) // QTYPE A, QCLASS IN
	return b
}
