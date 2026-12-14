package engine

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/config"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/device"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/driverpkg"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/i18n"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/logx"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/modem"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/netcfg"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/usage"
)

// Errors returned by connection operations.
var (
	ErrNoModem      = i18n.NewError("the modem is not ready / not detected", "modem belum siap / tidak terdeteksi")
	ErrBusy         = i18n.NewError("another operation is running, try again in a moment", "operasi lain sedang berjalan, coba lagi sebentar")
	ErrQuotaBlocked = i18n.NewError("the connection is blocked because the data limit was reached (use 'Continue' to override)", "koneksi diblokir karena batas kuota tercapai (gunakan 'Lanjutkan' untuk mengabaikan)")
	ErrMaintenance  = i18n.NewError("the modem is busy with SIM maintenance", "modem sedang dalam pemeliharaan SIM")
)

// resolveAPN picks the APN profile: configuration, else from the SIM's operator.
func resolveAPN(cfg config.Config, sim modem.SimInfo) (apn, user, pass, auth string) {
	if cfg.APN != "" {
		return cfg.APN, cfg.APNUser, string(cfg.APNPassword), cfg.APNAuth
	}
	p, _ := modem.SuggestAPN(sim.IMSI)
	auth = p.Auth
	if auth == "" {
		auth = "none"
	}
	return p.APN, p.User, p.Password, auth
}

// desiredMode returns the configured network mode, restricted to what the
// modem supports, plus the GTACT band codes (nil = all bands).
func desiredMode(cfg config.Config, caps modem.BandCaps) (modem.NetworkMode, []int) {
	mode, ok := modem.ModeByID(cfg.NetworkMode)
	if !ok {
		mode = modem.NetworkModes[0]
	}
	if caps.Valid {
		supported := false
		for _, r := range caps.RATs {
			if r == mode.RAT {
				supported = true
			}
		}
		if !supported {
			mode = modem.NetworkModes[0]
		}
	}
	return mode, modem.BuildBandCodes(mode, caps, cfg.BandsUMTS, cfg.BandsLTE, cfg.BandsNR)
}

func sameInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	m := map[int]int{}
	for _, v := range a {
		m[v]++
	}
	for _, v := range b {
		m[v]--
	}
	for _, c := range m {
		if c != 0 {
			return false
		}
	}
	return true
}

// modeMatches compares the modem's +GTACT state with the desired one.
func modeMatches(cur modem.BandConfig, mode modem.NetworkMode, codes []int, caps modem.BandCaps) bool {
	if cur.RAT != mode.RAT {
		return false
	}
	if codes == nil {
		return cur.All
	}
	var curCodes []int
	for _, n := range cur.UMTS {
		curCodes = append(curCodes, modem.EncodeBand(modem.KindUMTS, n))
	}
	for _, n := range cur.LTE {
		curCodes = append(curCodes, modem.EncodeBand(modem.KindLTE, n))
	}
	for _, n := range cur.NR {
		curCodes = append(curCodes, modem.EncodeBand(modem.KindNR, n))
	}
	return sameInts(curCodes, codes)
}

func (e *Engine) quotaBlocked() bool {
	cfg := e.cfg.Get()
	st := e.usage.Evaluate(cfg.Plan)
	return st.Blocked || e.usage.DailyBlocked(cfg.Plan)
}

// Connect brings the data connection up (user request).
func (e *Engine) Connect(ctx context.Context) error {
	if e.maintenance.Load() {
		return ErrMaintenance
	}
	e.userDisconnected.Store(false)
	e.opMu.Lock()
	defer e.opMu.Unlock()
	if e.state() == StateConnected {
		return nil
	}
	e.resetRecovery() // a user request starts a fresh recovery history
	return e.connectLocked(ctx, i18n.T("user request", "permintaan pengguna"), false)
}

// connectLocked performs the connection; opMu must be held.
func (e *Engine) connectLocked(ctx context.Context, reason i18n.Text, forceFull bool) error {
	m := e.modem()
	if m == nil {
		return ErrNoModem
	}
	if e.quotaBlocked() {
		e.setState(StateBlocked, i18n.T("Data limit reached", "Batas kuota tercapai"))
		return ErrQuotaBlocked
	}
	e.busy.Store(true)
	defer e.busy.Store(false)
	e.setState(StateConnecting, i18n.T("Preparing the connection", "Mempersiapkan koneksi"))
	logx.Infof("engine", "connecting (%s)", reason)

	snap := e.Snapshot()
	if !snap.SIM.Ready {
		e.refreshSIM(m)
		snap = e.Snapshot()
		if !snap.SIM.Ready {
			return &modem.SimError{Status: snap.SIM.Status}
		}
	}
	cfg := e.cfg.Get()
	apn, user, pass, auth := resolveAPN(cfg, snap.SIM)
	mode, codes := desiredMode(cfg, snap.BandCaps)
	var modePtr *modem.NetworkMode
	if !modeMatches(snap.BandConfig, mode, codes, snap.BandCaps) {
		modePtr = &mode
	}
	pdp, err := m.Connect(modem.ConnectOptions{
		APN: apn, User: user, Password: pass, Auth: auth, PDPType: cfg.PDPType,
		Mode: modePtr, BandCodes: codes, Operator: cfg.Operator, ForceFull: forceFull,
	}, e.setProgress)
	if modePtr != nil {
		if bc, err := m.BandConfiguration(); err == nil {
			e.updateSnap(func(s *Snapshot) { s.BandConfig = bc })
		}
	}
	if err != nil {
		e.setError(err)
		var se *modem.SimError
		if errors.As(err, &se) {
			e.refreshSIM(m)
		} else {
			e.setState(StateDisconnected, i18n.Text{})
		}
		e.notify("connect-fail", "disconnect", "error", i18n.T("Could not connect", "Gagal terhubung"), explainText(err), 2*time.Minute)
		logx.Warnf("engine", "connection failed: %v", err)
		return err
	}
	e.setPDP(pdp)
	// the service always (re)applies the Windows configuration; without
	// administrator rights a configuration that is already correct is kept
	if err := e.establishNetwork(m, pdp, !e.elevated); err != nil {
		e.setError(err)
		e.setState(StateDisconnected, i18n.Text{})
		return err
	}
	return nil
}

// establishNetwork configures Windows for an active PDP context and marks
// the connection up. adopt=true keeps an already correct configuration.
func (e *Engine) establishNetwork(m *modem.Modem, pdp modem.PDPInfo, adopt bool) error {
	cfg := e.cfg.Get()
	snap := e.Snapshot()
	guid := snap.Device.AdapterGUID
	ad, err := device.AdapterByGUID(guid)
	if err != nil || guid == "" {
		info, derr := device.Detect(cfg.PortPattern)
		if derr == nil {
			e.updateSnap(func(s *Snapshot) { s.Device = info })
			ad, err = device.AdapterByGUID(info.AdapterGUID)
		}
		if err != nil {
			return i18n.Errorf("the modem's network adapter (RNDIS) was not found: %w", "adapter jaringan modem (RNDIS) tidak ditemukan: %w", err)
		}
	}
	gw := netcfg.GatewayFor(pdp.IP)
	dns := pdp.DNS
	if cfg.DNSMode == "custom" && len(cfg.CustomDNS) > 0 {
		dns = cfg.CustomDNS
	}
	if len(dns) == 0 {
		dns = []string{"1.1.1.1", "8.8.8.8"}
	}
	configured := false
	for _, c := range ad.IPv4 {
		if strings.HasPrefix(c, pdp.IP+"/") {
			configured = true
		}
	}
	hasRoute := false
	if routes, err := device.DefaultRoutes(); err == nil {
		for _, r := range routes {
			if r.IfIndex == ad.IfIndex && r.NextHop == gw {
				hasRoute = true
			}
		}
	}
	if !(adopt && configured && hasRoute) {
		if !e.elevated {
			return i18n.Err("configuring the Windows network needs administrator rights — run it through the app's service", "mengatur jaringan Windows memerlukan hak administrator — jalankan melalui layanan aplikasi")
		}
		e.setProgress(i18n.Tf("Configuring the Windows network (IP %s)", "Mengatur jaringan Windows (IP %s)", pdp.IP))
		ctx, cancel := context.WithTimeout(e.ctx, 90*time.Second)
		err := netcfg.Apply(ctx, netcfg.Params{
			IfIndex: ad.IfIndex, MAC: ad.MAC, IP: pdp.IP, Prefix: 24, Gateway: gw, DNS: dns,
			Priority: cfg.RoutePriority, MTU: cfg.MTU,
		})
		cancel()
		if err != nil {
			return err
		}
		logx.Infof("netcfg", "adapter %s (if %d) configured: %s gw %s dns %v", ad.Alias, ad.IfIndex, pdp.IP, gw, dns)
	} else {
		logx.Infof("engine", "active connection taken over without reconfiguring (%s)", pdp.IP)
	}

	e.setProgress(i18n.T("Checking internet access", "Memeriksa akses internet"))
	var chk netcfg.Check
	for start, i := time.Now(), 0; i < 4; i++ {
		ctx, cancel := context.WithTimeout(e.ctx, 20*time.Second)
		chk = netcfg.CheckInternet(ctx, pdp.IP, cfg.PingTargets, pdp.DNS, modemPath(ad.IfIndex, routesViaModem(ad.IfIndex)), 5*time.Second)
		cancel()
		if chk.OK || time.Since(start) > 20*time.Second || !e.sleep(2*time.Second) {
			break
		}
	}
	ok := chk.OK
	e.updateNet(ad, pdp, gw, dns, ok, chk.Latency)
	e.updateSnap(func(s *Snapshot) { s.Net.CheckVia = chk.Via })
	sig := snap.Signal
	e.usage.StartSession(snap.Operator.Serving, sig.Tech, pdp.IP)
	e.setError(nil)
	e.setState(StateConnected, i18n.Text{})
	// The watchdog counts afresh, but the escalation level and back-off stay
	// until the internet has worked for a while (see checkConnection): a link
	// that comes up without internet must not restart recovery at level 0.
	e.recMu.Lock()
	e.rec.Failures = 0
	if ok {
		e.okSince = time.Now()
	} else {
		e.okSince = time.Time{}
	}
	e.recMu.Unlock()
	title := i18n.T("Connected", "Terhubung")
	if adopt {
		title = i18n.T("Active connection taken over", "Koneksi aktif diambil alih")
	}
	tech := i18n.Same(sig.Tech)
	if strings.TrimSpace(sig.Tech) == "" {
		tech = i18n.T("cellular", "seluler")
	}
	msg := i18n.Tf("%s • %s • IP %s", "%s • %s • IP %s", nz(snap.Operator.Serving, sig.Operator), tech, pdp.IP)
	if !ok {
		msg = i18n.Tf("%s — the internet is not answering yet, the watchdog keeps watching", "%s — internet belum merespons, watchdog akan memantau", msg)
	}
	e.notify("connected", "connect", "success", title, msg, 0)
	return nil
}

// setPDP publishes the data context together with the list of defined
// contexts that was read with it: connecting may have rewritten the list.
func (e *Engine) setPDP(pdp modem.PDPInfo) {
	e.updateSnap(func(s *Snapshot) {
		s.PDP = pdp
		if len(pdp.Defs) > 0 {
			s.PDPDefs = pdp.Defs
		}
	})
}

func nz(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}

// routeInfo describes Windows' default routes relative to the modem
// adapter: the preferred interface, whether it is the modem, and the first
// other interface able to take over (Wi-Fi/Ethernet).
func routeInfo(ifIndex uint32) (via string, viaModem bool, fallback string) {
	routes, _ := device.DefaultRoutes()
	return pickRoute(routes, ifIndex)
}

// pickRoute looks below a VPN: its tunnel may take over the default route,
// but what counts here is the network that carries the tunnel.
func pickRoute(routes []device.Route, ifIndex uint32) (via string, viaModem bool, fallback string) {
	var carriers []device.Route
	for _, r := range routes {
		if !r.Tunnel {
			carriers = append(carriers, r)
		}
	}
	if len(carriers) == 0 {
		carriers = routes
	}
	if len(carriers) == 0 {
		return "", false, ""
	}
	via, viaModem = carriers[0].Alias, ifIndex != 0 && carriers[0].IfIndex == ifIndex
	for _, r := range carriers {
		if r.IfIndex != ifIndex {
			fallback = r.Alias
			break
		}
	}
	return via, viaModem, fallback
}

// vpnActive reports whether a VPN is up on this computer.
func vpnActive() bool {
	ads, _ := device.Adapters()
	return len(device.VPNs(ads)) > 0
}

// modemPath tells the internet check how Windows' own traffic relates to
// the modem, so that a VPN in the way is not mistaken for a dead line.
func modemPath(ifIndex uint32, viaModem bool) netcfg.Path {
	return netcfg.Path{ViaModem: viaModem, VPN: vpnActive, Received: func() (uint64, bool) {
		c, err := device.ReadCounters(ifIndex)
		return c.RxBytes, err == nil
	}}
}

func routesViaModem(ifIndex uint32) bool {
	_, v, _ := routeInfo(ifIndex)
	return v
}

func (e *Engine) updateNet(ad device.Adapter, pdp modem.PDPInfo, gw string, dns []string, internet bool, lat float64) {
	ns := NetStatus{IfIndex: ad.IfIndex, Alias: ad.Alias, IP: pdp.IP, Gateway: gw, DNS: dns, Configured: true,
		Internet: internet, LatencyMs: lat, LastCheck: time.Now(), MAC: ad.MAC, LinkSpeedMb: float64(ad.SpeedDown) / 1e6}
	ns.DefaultVia, ns.ViaModem, ns.Fallback = routeInfo(ad.IfIndex)
	e.updateSnap(func(s *Snapshot) { s.Net = ns })
}

// Disconnect brings the data connection down (user request).
func (e *Engine) Disconnect(ctx context.Context) error {
	e.userDisconnected.Store(true)
	e.opMu.Lock()
	defer e.opMu.Unlock()
	return e.disconnectLocked(i18n.T("disconnected by the user", "diputus pengguna"), StateDisconnected)
}

func (e *Engine) disconnectLocked(reason i18n.Text, final State) error {
	e.busy.Store(true)
	defer e.busy.Store(false)
	e.setState(StateDisconnecting, i18n.Text{})
	var err error
	if m := e.modem(); m != nil {
		err = m.Disconnect()
		if err != nil {
			logx.Warnf("engine", "CGACT=0 failed: %v", err)
		}
	}
	snap := e.Snapshot()
	if e.elevated && snap.Net.IfIndex != 0 {
		ctx, cancel := context.WithTimeout(e.ctx, 60*time.Second)
		if cerr := netcfg.Clear(ctx, snap.Net.IfIndex); cerr != nil {
			logx.Warnf("netcfg", "adapter cleanup failed: %v", cerr)
		}
		cancel()
	}
	e.usage.EndSession(reason)
	e.updateSnap(func(s *Snapshot) {
		s.PDP.Active, s.PDP.IP = false, ""
		s.Net.Internet, s.Net.Configured, s.Net.IP = false, false, ""
	})
	e.setState(final, i18n.Text{})
	e.notify("disconnected", "disconnect", "info", i18n.T("Disconnected", "Koneksi diputus"), reason, 0)
	if e.modem() == nil {
		return nil
	}
	return err
}

// Reconnect drops and re-establishes the connection with a full re-registration.
func (e *Engine) Reconnect(ctx context.Context) error {
	if e.maintenance.Load() {
		return ErrMaintenance
	}
	e.userDisconnected.Store(false)
	e.opMu.Lock()
	defer e.opMu.Unlock()
	e.resetRecovery()
	_ = e.disconnectLocked(i18n.T("reconnect", "sambung ulang"), StateDisconnected)
	return e.connectLocked(ctx, i18n.T("reconnect", "sambung ulang"), true)
}

// ----------------------------------------------------------------------------
// Watchdog & recovery

func (e *Engine) shouldAutoConnect() bool {
	cfg := e.cfg.Get()
	if !cfg.AutoConnect || e.userDisconnected.Load() || e.maintenance.Load() || e.busy.Load() {
		return false
	}
	if e.modem() == nil {
		return false
	}
	s := e.Snapshot()
	if !s.SIM.Ready {
		return false
	}
	if s.Signal.Registration.Roaming && !cfg.Roaming {
		return false
	}
	switch s.State {
	case StateDisconnected, StateRecovering, StateBlocked:
	default:
		return false
	}
	return !e.quotaBlocked()
}

func (e *Engine) watchdogLoop() {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	var lastCheck time.Time
	for {
		select {
		case <-e.ctx.Done():
			return
		case <-t.C:
		case <-e.pdpPoke:
			lastCheck = time.Time{}
		}
		cfg := e.cfg.Get()
		st := e.state()
		switch st {
		case StateConnected:
			if time.Since(lastCheck) < time.Duration(cfg.WatchdogSeconds)*time.Second || e.busy.Load() || e.maintenance.Load() {
				continue
			}
			lastCheck = time.Now()
			e.checkConnection(cfg)
		case StateDisconnected, StateRecovering, StateBlocked:
			if st == StateBlocked && !e.quotaBlocked() {
				e.setState(StateDisconnected, i18n.Text{})
			}
			if !e.shouldAutoConnect() {
				continue
			}
			e.recMu.Lock()
			next := e.rec.NextAt
			e.recMu.Unlock()
			if time.Now().Before(next) {
				continue
			}
			e.autoConnect()
		}
	}
}

func (e *Engine) checkConnection(cfg config.Config) {
	s := e.Snapshot()
	m := e.modem()
	if m == nil {
		return
	}
	ctx, cancel := context.WithTimeout(e.ctx, 20*time.Second)
	via, viaModem, fallback := routeInfo(s.Net.IfIndex)
	chk := netcfg.CheckInternet(ctx, s.Net.IP, cfg.PingTargets, s.PDP.DNS, modemPath(s.Net.IfIndex, viaModem), 5*time.Second)
	cancel()
	ok, lat, probes := chk.OK, chk.Latency, chk.Probes
	setNet := func(sn *Snapshot, internet bool, lat float64) {
		sn.Net.Internet, sn.Net.LastCheck, sn.Net.CheckVia = internet, time.Now(), chk.Via
		if lat > 0 {
			sn.Net.LatencyMs = lat
		}
		sn.Net.DefaultVia, sn.Net.ViaModem, sn.Net.Fallback = via, viaModem, fallback
	}
	if !chk.Known {
		// a VPN/firewall blocks every test of the modem path and Windows
		// uses another network: nothing to recover, nothing to count
		e.updateSnap(func(sn *Snapshot) { setNet(sn, ok, lat) })
		e.recMu.Lock()
		e.rec.Failures = 0 // only failures in a row count
		e.recMu.Unlock()
		logx.Debugf("watchdog", "the modem path cannot be tested (blocked by a VPN/firewall); Windows internet: %v", ok)
		return
	}
	e.stats.addLatency(lat, ok)
	if ok {
		if chk.Via != "modem" && s.Net.CheckVia != chk.Via {
			logx.Infof("watchdog", "direct test through the modem is blocked by a VPN/firewall; internet verified via %s", map[string]string{"dns": "the operator's DNS", "system": "the Windows route"}[chk.Via])
		}
		e.updateSnap(func(sn *Snapshot) { setNet(sn, true, lat) })
		e.recMu.Lock()
		e.rec.Failures = 0
		if e.okSince.IsZero() {
			e.okSince = time.Now()
		}
		if time.Since(e.okSince) > 3*time.Minute && (e.rec.Level > 0 || e.rec.Attempts > 0) {
			// stable again: the next problem starts at the gentlest step
			e.rec.Level, e.rec.Attempts, e.rec.NextAt = 0, 0, time.Time{}
		}
		e.recMu.Unlock()
		return
	}
	e.updateSnap(func(sn *Snapshot) { setNet(sn, false, 0) })
	e.recMu.Lock()
	e.rec.Failures++
	e.okSince = time.Time{}
	fails, next := e.rec.Failures, e.rec.NextAt
	e.recMu.Unlock()
	// a long outage (e.g. operator quota exhausted) must not flood the log
	if fails <= 3 || fails%15 == 0 {
		logx.Warnf("watchdog", "internet via the modem is not answering (%d×): %+v", fails, probes)
	} else {
		logx.Debugf("watchdog", "internet via the modem is not answering (%d×)", fails)
	}
	if fails < 2 || !cfg.RecoveryEnabled || !cfg.AutoReconnect {
		return
	}
	if time.Now().Before(next) {
		logx.Debugf("watchdog", "next recovery scheduled at %s", next.Format("15:04:05"))
		return
	}
	e.recover(i18n.T("the internet is not answering", "internet tidak merespons"))
}

// linkDown is called when the PDP context dropped.
func (e *Engine) linkDown(reason i18n.Text) {
	if e.state() != StateConnected || e.busy.Load() || e.maintenance.Load() {
		return
	}
	logx.Warnf("engine", "data connection dropped: %s", reason)
	e.usage.EndSession(reason)
	cfg := e.cfg.Get()
	if !cfg.AutoReconnect || e.userDisconnected.Load() {
		e.updateSnap(func(s *Snapshot) { s.Net.Internet, s.Net.Configured = false, false })
		e.setState(StateDisconnected, i18n.Text{})
		e.notify("dropped", "disconnect", "warn", i18n.T("Connection dropped", "Koneksi terputus"), reason, time.Minute)
		return
	}
	e.recover(reason)
}

func (e *Engine) autoConnect() {
	if !e.opMu.TryLock() {
		return
	}
	defer e.opMu.Unlock()
	if !e.shouldAutoConnect() {
		return
	}
	e.recMu.Lock()
	level := e.rec.Level
	e.recMu.Unlock()
	err := e.connectLocked(e.ctx, i18n.T("automatic reconnect", "sambung otomatis"), level >= 2)
	if err != nil {
		e.scheduleRetry()
	}
}

var recoveryNames = []i18n.Text{
	i18n.T("Reactivating the data context", "Mengaktifkan ulang konteks data"),
	i18n.T("Re-registering on the network", "Pendaftaran ulang ke jaringan"),
	i18n.T("Restarting the modem's radio", "Memulai ulang radio modem"),
	i18n.T("Restarting the modem's USB device", "Memulai ulang perangkat USB milik modem"),
}

// recover escalates through recovery steps until the connection works.
func (e *Engine) recover(reason i18n.Text) {
	if !e.opMu.TryLock() {
		return
	}
	defer e.opMu.Unlock()
	m := e.modem()
	if m == nil {
		return
	}
	cfg := e.cfg.Get()
	e.busy.Store(true)
	e.recMu.Lock()
	level := e.rec.Level
	e.rec.Attempts++
	e.recMu.Unlock()
	if level >= len(recoveryNames) {
		level = len(recoveryNames) - 1
	}
	if level == 3 && (!cfg.USBResetAllowed || !e.elevated || e.Snapshot().Device.CompositeID == "") {
		level = 2
	}
	name := recoveryNames[level]
	e.recMu.Lock()
	e.rec.last = name
	e.recMu.Unlock()
	e.setState(StateRecovering, recoveryNames[level])
	e.notify("recovery", "recovery", "warn", i18n.T("Recovering the connection", "Memulihkan koneksi"), i18n.Tf("%s (%s)", "%s (%s)", name, reason), 30*time.Second)
	logx.Warnf("recovery", "level %d: %s — cause: %s", level, name, reason)
	e.usage.EndSession(reason)
	e.busy.Store(false)

	var err error
	switch level {
	case 0:
		// really re-activate PDP context 1 (CGACT 0 → 1): a context that is
		// "active" but passes no data is the most common stall
		if pdp, perr := m.QueryPDP(1); perr == nil && pdp.Active {
			e.busy.Store(true)
			if derr := m.Disconnect(); derr != nil {
				logx.Warnf("recovery", "CGACT=0 failed: %v", derr)
			}
			e.busy.Store(false)
			e.sleep(2 * time.Second)
		}
		err = e.connectLocked(e.ctx, i18n.T("recovery", "pemulihan"), false)
	case 1:
		err = e.connectLocked(e.ctx, i18n.T("recovery (re-register)", "pemulihan (daftar ulang)"), true)
	case 2:
		if rerr := m.RadioRestart(); rerr != nil {
			logx.Warnf("recovery", "restart radio: %v", rerr)
		}
		e.sleep(5 * time.Second)
		err = e.connectLocked(e.ctx, i18n.T("recovery (radio restart)", "pemulihan (restart radio)"), true)
	case 3:
		id := e.Snapshot().Device.CompositeID
		logx.Warnf("recovery", "restarting USB device %s", id)
		e.maintenance.Store(false)
		err = driverpkg.RestartDevice(id)
		if err == nil {
			e.recMu.Lock()
			e.rec.Level++
			e.recMu.Unlock()
			e.closePort() // device loop re-detects and auto-connects
			return
		}
	}
	if err == nil && e.state() == StateConnected && e.Snapshot().Net.Internet {
		e.recMu.Lock()
		e.rec.Total++
		e.rec.Failures = 0
		e.recMu.Unlock()
		e.notify("recovered", "recovery", "success", i18n.T("Connection recovered", "Koneksi pulih"), i18n.Tf("%s worked", "%s berhasil", name), 0)
		e.stats.addRecovery(name, true)
		e.achieveCount("recoveries", 1)
		return
	}
	e.stats.addRecovery(name, false)
	e.recMu.Lock()
	e.rec.Level++
	e.recMu.Unlock()
	if e.state() != StateConnected {
		e.setState(StateRecovering, i18n.T("Next recovery scheduled", "Pemulihan berikutnya dijadwalkan"))
	}
	e.scheduleRetry()
}

func (e *Engine) scheduleRetry() {
	e.recMu.Lock()
	defer e.recMu.Unlock()
	delay := 10 * time.Second
	if e.rec.Attempts > 4 {
		delay = time.Duration(30<<min(e.rec.Attempts-5, 4)) * time.Second
		if delay > 5*time.Minute {
			delay = 5 * time.Minute
		}
	}
	e.rec.NextAt = time.Now().Add(delay)
}

func (e *Engine) resetRecovery() {
	e.recMu.Lock()
	e.rec.Failures, e.rec.Level, e.rec.Attempts = 0, 0, 0
	e.rec.NextAt = time.Time{}
	e.recMu.Unlock()
}

func (e *Engine) recoveryInfo() RecoveryInfo {
	e.recMu.Lock()
	defer e.recMu.Unlock()
	r := e.rec
	r.LastLevel = r.last.String()
	return r
}

// ----------------------------------------------------------------------------
// Usage limits

// UsageOverride lets data continue past the configured limit for this cycle.
func (e *Engine) UsageOverride() {
	cfg := e.cfg.Get()
	e.usage.Override(cfg.Plan)
	if e.state() == StateBlocked {
		e.setState(StateDisconnected, i18n.Text{})
	}
	e.userDisconnected.Store(false)
	e.poke(e.pdpPoke)
}

func (e *Engine) handleAlerts(alerts []usage.Alert) {
	for _, a := range alerts {
		cfg := e.cfg.Get()
		if cfg.Notify.Quota || a.Action == "disconnect" {
			lvl := "warn"
			if a.Kind != "warn" {
				lvl = "error"
			}
			e.emit(Event{Type: "quota", Level: lvl, title: i18n.T("Data quota", "Kuota data"), msg: a.Text, Notify: true, Data: a})
		}
		logx.Infof("usage", "%s", a.Message)
		if a.Action == "disconnect" && e.state() == StateConnected {
			go func() {
				e.opMu.Lock()
				defer e.opMu.Unlock()
				_ = e.disconnectLocked(i18n.T("data limit reached", "batas kuota tercapai"), StateBlocked)
			}()
		}
	}
}
