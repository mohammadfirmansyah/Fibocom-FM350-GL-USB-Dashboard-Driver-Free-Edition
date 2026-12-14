package engine

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/at"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/config"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/device"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/i18n"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/logx"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/modem"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/netcfg"
)

// pollLoop polls the modem while the port is open.
func (e *Engine) pollLoop() {
	p := e.currentPort()
	if p == nil {
		return
	}
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	var lastSig, lastPDP, lastSIM, lastBand, lastReg, lastRRC time.Time
	rrcOK := true // stops polling +CSCON when the firmware rejects it
	for {
		select {
		case <-e.ctx.Done():
			return
		case <-p.Closed():
			return
		case <-e.pollPoke:
			lastPDP = time.Time{}
		case <-tick.C:
		}
		if e.maintenance.Load() {
			continue
		}
		m := e.modem()
		if m == nil {
			return
		}
		cfg := e.cfg.Get()
		now := time.Now()
		snap := e.Snapshot()

		if !snap.SIM.Ready {
			if now.Sub(lastSIM) > 5*time.Second {
				lastSIM = now
				e.refreshSIM(m)
				if e.Snapshot().SIM.Ready {
					e.updateOperatorInfo()
					go e.refreshESIMSummary()
				}
			}
			continue
		}
		if now.Sub(lastSig) >= time.Duration(cfg.PollSeconds)*time.Second {
			full := now.Sub(lastReg) > 15*time.Second
			if full {
				lastReg = now
			}
			lastSig = now
			sig, err := m.QuerySignal(full)
			if err == nil || sig.Operator != "" || len(sig.Cells) > 0 {
				if !full {
					sig.Registration = snap.Signal.Registration
				}
				e.applySignal(sig)
			} else if isPortFatal(err) {
				return
			}
		}
		if rrcOK && now.Sub(lastRRC) >= 5*time.Second {
			lastRRC = now
			if rrc, err := m.QueryRRC(); err == nil {
				e.updateSnap(func(s *Snapshot) { s.RRC = &rrc })
			} else if isPortFatal(err) {
				return
			} else {
				rrcOK = false
			}
		}
		if now.Sub(lastPDP) >= 10*time.Second && !e.busy.Load() {
			lastPDP = now
			e.checkPDP(m)
		}
		if now.Sub(lastSIM) > 2*time.Minute {
			lastSIM = now
			prev := e.Snapshot().SIM
			sim, err := m.QuerySIM()
			if err == nil {
				e.setSIM(sim)
				if sim.ICCID != prev.ICCID || sim.Status != prev.Status {
					// another card or profile: identify the slot again
					if sl, qerr := m.QuerySlots(); qerr == nil {
						e.storeSlots(sl)
					}
				}
				if !sim.Ready {
					e.refreshSIM(m)
				}
			}
		}
		if now.Sub(lastBand) > 5*time.Minute {
			lastBand = now
			if bc, err := m.BandConfiguration(); err == nil {
				e.updateSnap(func(s *Snapshot) { s.BandConfig = bc })
			}
			if on, err := m.RadioOn(); err == nil {
				e.updateSnap(func(s *Snapshot) { s.RadioOn = on })
			}
		}
	}
}

func isPortFatal(err error) bool {
	return err == at.ErrClosed
}

func (e *Engine) applySignal(sig modem.Signal) {
	prev := e.Snapshot().Signal
	e.updateSnap(func(s *Snapshot) { s.Signal = sig })
	e.stats.addSignal(sig)
	e.onSignalForAchievements(sig)
	if e.state() == StateConnected {
		e.usage.NoteNetwork(strings.TrimSpace(sig.Operator), sig.Tech)
	}
	cfg := e.cfg.Get()
	// temperature
	if sig.Temperature != nil && *sig.Temperature >= cfg.TempWarnCelsius && cfg.Notify.Temp {
		e.notify("temp", "temperature", "warn", i18n.T("Modem is hot", "Modem panas"),
			i18n.Tf("Modem temperature %s °C (limit %.0f °C). Give it some airflow; the modem may lower its speed by itself.",
				"Suhu modem %s °C (batas %.0f °C). Pastikan sirkulasi udara baik; kecepatan dapat diturunkan otomatis oleh modem.",
				i18n.Num(*sig.Temperature, 1), cfg.TempWarnCelsius), 30*time.Minute)
	}
	// weak signal
	if e.state() == StateConnected && sig.Score > 0 && sig.Score < cfg.SignalWarnScore {
		if e.lowSince.IsZero() {
			e.lowSince = time.Now()
		} else if time.Since(e.lowSince) > 2*time.Minute && cfg.Notify.Signal {
			e.notify("weak", "signal", "warn", i18n.T("Weak signal", "Sinyal lemah"),
				i18n.Tf("Signal quality %d/100 (%s). Try moving the modem near a window or use a USB extension cable.",
					"Kualitas sinyal %d/100 (%s). Coba pindahkan modem ke dekat jendela atau gunakan kabel USB ekstensi.", sig.Score, sig.Tech), time.Hour)
		}
	} else {
		e.lowSince = time.Time{}
	}
	// operator names follow network changes (another PLMN, roaming)
	plmn := func(s modem.Signal) string {
		if s.Serving != nil {
			return s.Serving.MCC + "-" + s.Serving.MNC
		}
		return ""
	}
	p1, p0 := plmn(sig), plmn(prev)
	if sig.Operator != "" && (e.Snapshot().Operator.Serving == "" || sig.Operator != prev.Operator ||
		(p1 != "" && p0 != "" && p1 != p0) || sig.Registration.Roaming != prev.Registration.Roaming) {
		e.updateOperatorInfo()
	}
}

func (e *Engine) checkPDP(m *modem.Modem) {
	pdp, err := m.QueryPDP(1)
	if err != nil {
		return
	}
	e.setPDP(pdp)
	switch e.state() {
	case StateConnected:
		if !pdp.Active || pdp.IP == "" {
			e.linkDown(i18n.T("the network deactivated the data context (PDP)", "konteks data (PDP) dinonaktifkan jaringan"))
			return
		}
		if s := e.Snapshot(); s.Net.IP != "" && pdp.IP != s.Net.IP {
			logx.Warnf("engine", "modem IP changed %s → %s, reconfiguring", s.Net.IP, pdp.IP)
			if e.opMu.TryLock() {
				e.busy.Store(true)
				if err := e.establishNetwork(m, pdp, false); err != nil {
					e.setError(err)
				}
				e.busy.Store(false)
				e.opMu.Unlock()
			}
		}
	case StateDisconnected, StateRecovering:
		if pdp.Active && pdp.IP != "" && !e.userDisconnected.Load() && e.opMu.TryLock() {
			e.busy.Store(true)
			e.setState(StateConnecting, i18n.T("Active data context detected, setting up the network", "Konteks data aktif terdeteksi, mengatur jaringan"))
			if err := e.establishNetwork(m, pdp, true); err != nil {
				e.setError(err)
				e.setState(StateDisconnected, i18n.Text{})
			}
			e.busy.Store(false)
			e.opMu.Unlock()
		}
	}
}

// onURC handles unsolicited result codes (called sequentially, must not block).
func (e *Engine) onURC(line string) {
	up := strings.ToUpper(line)
	switch {
	case strings.HasPrefix(up, "+CMTI:"), strings.HasPrefix(up, "+CDSI:"):
		f := at.Fields(strings.TrimSpace(line[6:]))
		idx := -1
		if len(f) >= 2 {
			idx = at.IntOr(f[1], -1)
		}
		select {
		case e.smsPoke <- idx:
		default:
		}
	case strings.HasPrefix(up, "+CMT:"), strings.HasPrefix(up, "+CDS:"):
		if _, pdu, ok := strings.Cut(line, "\n"); ok {
			go e.storeDirectPDU(strings.TrimSpace(pdu))
		}
	case strings.HasPrefix(up, "+CGEV:"):
		logx.Infof("urc", "%s", line)
		if strings.Contains(up, "DEACT") || strings.Contains(up, "DETACH") {
			e.poke(e.pollPoke)
		}
	case strings.HasPrefix(up, "+ESIMS:"):
		v := at.IntOr(strings.TrimSpace(line[7:]), -1)
		logx.Infof("urc", "status SIM: %s", line)
		if !e.maintenance.Load() {
			if v == 0 {
				e.notify("sim-removed", "sim", "warn", i18n.T("SIM removed", "SIM dilepas"),
					i18n.T("The modem no longer detects a SIM/eSIM.", "SIM/eSIM tidak terdeteksi oleh modem."), time.Minute)
			}
			e.updateSnap(func(s *Snapshot) { s.SIM.Ready = false; s.SIM.Status = "CHECKING" })
		}
	case strings.HasPrefix(up, "+CUSD:"):
		if !e.ussdActive.Load() {
			res := modem.ParseCUSD(line, "")
			if m := e.modem(); m != nil {
				res = modem.ParseCUSD(line, m.CharacterSet())
			}
			if res.Text != "" {
				e.emit(Event{Type: "ussd", Level: "info", title: i18n.T("USSD message from the network", "Pesan USSD dari jaringan"), msg: i18n.Same(res.Text), Notify: true, Data: res})
			}
		}
	case strings.HasPrefix(up, "RING"), strings.HasPrefix(up, "+CRING"):
		e.notify("ring", "info", "info", i18n.T("Incoming call", "Panggilan masuk"),
			i18n.T("The modem received a voice call (data modems cannot take calls).", "Modem menerima panggilan suara (tidak didukung oleh modem data)."), time.Minute)
	}
}

// trafficLoop samples interface counters every second.
func (e *Engine) trafficLoop() {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	var lastEval time.Time
	for {
		select {
		case <-e.ctx.Done():
			return
		case now := <-t.C:
			e.sampleTraffic(now)
			if now.Sub(lastEval) >= 5*time.Second {
				lastEval = now
				cfg := e.cfg.Get()
				st := e.usage.Evaluate(cfg.Plan)
				e.updateSnap(func(s *Snapshot) { s.Usage = st })
				e.handleAlerts(e.usage.CheckAlerts(cfg.Plan))
				if e.state() == StateConnected && e.usage.DailyBlocked(cfg.Plan) {
					go func() {
						e.opMu.Lock()
						defer e.opMu.Unlock()
						_ = e.disconnectLocked(i18n.T("daily limit reached", "batas harian tercapai"), StateBlocked)
					}()
				}
			}
		}
	}
}

func (e *Engine) sampleTraffic(now time.Time) {
	snap := e.Snapshot()
	idx := snap.Net.IfIndex
	if idx == 0 && snap.Device.AdapterGUID != "" {
		if ad, err := device.AdapterByGUID(snap.Device.AdapterGUID); err == nil {
			idx = ad.IfIndex
			e.updateSnap(func(s *Snapshot) { s.Net.IfIndex, s.Net.Alias, s.Net.MAC = ad.IfIndex, ad.Alias, ad.MAC })
		}
	}
	if idx == 0 {
		return
	}
	c, err := device.ReadCounters(idx)
	if err != nil {
		e.trafficMu.Lock()
		e.lastCounters.ok = false
		e.trafficMu.Unlock()
		return
	}
	e.trafficMu.Lock()
	lc := e.lastCounters
	e.lastCounters.ok, e.lastCounters.ifIdx, e.lastCounters.rx, e.lastCounters.tx, e.lastCounters.t = true, idx, c.RxBytes, c.TxBytes, now
	e.trafficMu.Unlock()
	if !lc.ok || lc.ifIdx != idx {
		return
	}
	var drx, dtx uint64
	if c.RxBytes >= lc.rx {
		drx = c.RxBytes - lc.rx
	} else if c.RxBytes < 64<<20 { // counter reset (adapter re-created)
		drx = c.RxBytes
	}
	if c.TxBytes >= lc.tx {
		dtx = c.TxBytes - lc.tx
	} else if c.TxBytes < 64<<20 {
		dtx = c.TxBytes
	}
	secs := now.Sub(lc.t).Seconds()
	if secs <= 0 || secs > 30 {
		return
	}
	e.usage.Add(drx, dtx, now)
	rx, tx := float64(drx)/secs, float64(dtx)/secs
	e.stats.addRate(rx, tx, now)
	e.updateSnap(func(s *Snapshot) {
		s.Rate.RxBps, s.Rate.TxBps = rx, tx
		if rx > s.Rate.PeakRx {
			s.Rate.PeakRx = rx
		}
		if tx > s.Rate.PeakTx {
			s.Rate.PeakTx = tx
		}
		s.Rate.RxBytes, s.Rate.TxBytes = c.RxBytes, c.TxBytes
	})
}

func (e *Engine) persistLoop() {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	e.backfillAchievements()
	n := 0
	for {
		select {
		case <-e.ctx.Done():
			return
		case <-t.C:
			if err := e.usage.Save(); err != nil {
				logx.Warnf("usage", "save: %v", err)
			}
			_ = e.stats.save()
			_ = e.sms.save()
			if n++; n%5 == 0 {
				e.checkUsageAchievements(true)
			}
		}
	}
}

// onConfigChange applies configuration changes to the modem / Windows.
func (e *Engine) onConfigChange(old, cur config.Config) {
	if old.Language != cur.Language {
		i18n.Set(cur.Language)
		// the usage message is kept rendered: follow the switch at once
		st := e.usage.Evaluate(cur.Plan)
		e.updateSnap(func(s *Snapshot) { s.Usage = st })
	}
	if fmt.Sprint(old.Plan) != fmt.Sprint(cur.Plan) || len(old.Schedules) != len(cur.Schedules) {
		go e.checkUsageAchievements(true)
	}
	netChanged := old.NetworkMode != cur.NetworkMode || !sameInts(old.BandsUMTS, cur.BandsUMTS) ||
		!sameInts(old.BandsLTE, cur.BandsLTE) || !sameInts(old.BandsNR, cur.BandsNR) || old.Operator != cur.Operator
	apnChanged := old.APN != cur.APN || old.APNUser != cur.APNUser || old.APNPassword != cur.APNPassword ||
		old.APNAuth != cur.APNAuth || old.PDPType != cur.PDPType
	dnsChanged := old.DNSMode != cur.DNSMode || strings.Join(old.CustomDNS, ",") != strings.Join(cur.CustomDNS, ",") || old.MTU != cur.MTU
	planChanged := fmt.Sprint(old.Plan) != fmt.Sprint(cur.Plan)

	if planChanged {
		e.usage.ResetCycleNotices(cur.Plan)
		st := e.usage.Evaluate(cur.Plan)
		e.updateSnap(func(s *Snapshot) { s.Usage = st })
		if e.state() == StateBlocked && !e.quotaBlocked() {
			e.setState(StateDisconnected, i18n.Text{})
		}
	}
	if apnChanged {
		e.updateOperatorInfo()
	}
	if old.RoutePriority != cur.RoutePriority && e.elevated {
		if idx := e.Snapshot().Net.IfIndex; idx != 0 && e.state() == StateConnected {
			go func() {
				ctx, cancel := context.WithTimeout(e.ctx, 30*time.Second)
				defer cancel()
				if err := netcfg.SetPriority(ctx, idx, cur.RoutePriority); err != nil {
					logx.Warnf("netcfg", "route priority: %v", err)
				}
			}()
		}
	}
	if (netChanged || apnChanged) && e.modem() != nil {
		go func() {
			if err := e.ApplyNetworkSettings(e.ctx); err != nil {
				logx.Warnf("engine", "applying network settings: %v", err)
			}
		}()
	} else if dnsChanged && e.state() == StateConnected {
		go func() {
			e.opMu.Lock()
			defer e.opMu.Unlock()
			if m := e.modem(); m != nil {
				e.busy.Store(true)
				_ = e.establishNetwork(m, e.Snapshot().PDP, false)
				e.busy.Store(false)
			}
		}()
	}
	if cur.AutoConnect && !old.AutoConnect {
		e.userDisconnected.Store(false)
		e.poke(e.pdpPoke)
	}
}

// ApplyNetworkSettings applies mode/bands/operator/APN from the configuration
// (re-registering and reconnecting when needed).
func (e *Engine) ApplyNetworkSettings(ctx context.Context) error {
	if e.maintenance.Load() {
		return ErrMaintenance
	}
	e.opMu.Lock()
	defer e.opMu.Unlock()
	m := e.modem()
	if m == nil {
		return ErrNoModem
	}
	wasConnected := e.state() == StateConnected
	cfg := e.cfg.Get()
	snap := e.Snapshot()
	mode, codes := desiredMode(cfg, snap.BandCaps)
	if !wasConnected {
		if !modeMatches(snap.BandConfig, mode, codes, snap.BandCaps) {
			e.setProgress(i18n.Tf("Applying the network mode: %s", "Menerapkan mode jaringan: %s", mode.Text()))
			if err := m.SetBands(mode.RAT, mode.Pref1, mode.Pref2, codes); err != nil {
				return err
			}
			if bc, err := m.BandConfiguration(); err == nil {
				e.updateSnap(func(s *Snapshot) { s.BandConfig = bc })
			}
			if cfg.Operator != "" {
				_ = m.SelectOperator(cfg.Operator, -1)
			} else {
				_ = m.SelectOperator("", -1)
			}
		}
		e.setProgress(i18n.Text{})
		return nil
	}
	_ = e.disconnectLocked(i18n.T("applying network settings", "menerapkan pengaturan jaringan"), StateDisconnected)
	return e.connectLocked(ctx, i18n.T("new network settings", "pengaturan jaringan baru"), true)
}
