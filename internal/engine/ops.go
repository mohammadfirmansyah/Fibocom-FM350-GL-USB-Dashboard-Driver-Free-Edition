package engine

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/config"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/driverpkg"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/esim"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/i18n"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/logx"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/modem"
)

// ----------------------------------------------------------------------------
// SIM helpers

func simReadyLike(st string) bool { return st == "READY" || st == "SIM PIN" || st == "SIM PUK" }

func describeSIM(st string) string {
	switch st {
	case "NOT INSERTED", "", "ERROR":
		return i18n.S("SIM not detected", "SIM tidak terdeteksi")
	case "SIM FAILURE":
		return i18n.S("SIM damaged or unreadable", "SIM rusak atau tidak terbaca")
	case "SIM BUSY":
		return i18n.S("SIM still busy", "SIM masih sibuk")
	case "CLOSED":
		return i18n.S("the modem is resetting", "modem sedang direset")
	}
	return i18n.S("SIM not ready (", "SIM belum siap (") + st + ")"
}

// waitSIM polls the SIM state on whatever port is current (the module may
// re-enumerate during SIM changes) until it is usable or the timeout passes.
func (e *Engine) waitSIM(timeout time.Duration) string {
	deadline := time.Now().Add(timeout)
	last := ""
	for time.Now().Before(deadline) {
		if m := e.modem(); m != nil {
			if st, err := m.SimStatus(); err == nil {
				last = st
				if simReadyLike(st) {
					return st
				}
			}
		}
		if !e.sleep(time.Second) {
			break
		}
	}
	return last
}

func normICCID(s string) string {
	return strings.ToUpper(strings.TrimRight(strings.TrimSpace(s), "Ff"))
}

func sameICCID(a, b string) bool {
	a, b = normICCID(a), normICCID(b)
	if a == "" || b == "" {
		return false
	}
	if a == b {
		return true
	}
	if len(a) >= 18 && len(b) >= 18 { // with / without the Luhn check digit
		return strings.HasPrefix(a, b) || strings.HasPrefix(b, a)
	}
	return false
}

// waitICCID waits until the SIM is ready with the given ICCID.
func (e *Engine) waitICCID(iccid string, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if m := e.modem(); m != nil {
			if st, err := m.SimStatus(); err == nil && simReadyLike(st) {
				if sameICCID(m.QuickICCID(), iccid) {
					return true
				}
			}
		}
		if !e.sleep(time.Second) {
			return false
		}
	}
	return false
}

// maintenanceOp runs fn with the data connection down and the watchdog and
// polling paused, then refreshes the SIM state and lets auto-connect resume.
func (e *Engine) maintenanceOp(title i18n.Text, fn func(m *modem.Modem) error) error {
	if !e.maintenance.CompareAndSwap(false, true) {
		return ErrMaintenance
	}
	e.opMu.Lock()
	m := e.modem()
	if m == nil {
		e.maintenance.Store(false)
		e.opMu.Unlock()
		return ErrNoModem
	}
	wasConnected := e.state() == StateConnected
	if wasConnected {
		_ = e.disconnectLocked(title, StateMaintenance)
	}
	e.setState(StateMaintenance, title)
	logx.Infof("sim", "maintenance: %s", title.EN)

	err := func() (err error) {
		defer func() {
			if r := recover(); r != nil {
				err = i18n.Errorf("internal error: %v", "kesalahan internal: %v", r)
			}
		}()
		return fn(m)
	}()

	e.maintenance.Store(false)
	if m2 := e.modem(); m2 != nil {
		if sl, qerr := m2.QuerySlots(); qerr == nil {
			e.storeSlots(sl)
		}
		e.refreshSIM(m2)
		e.updateOperatorInfo()
	}
	if e.state() == StateMaintenance || e.state() == StateInitializing {
		if e.Snapshot().SIM.Ready {
			e.setState(StateDisconnected, i18n.Text{})
		} else if e.modem() == nil {
			e.setState(StateNoDevice, i18n.T("Waiting for the modem", "Menunggu modem"))
		}
	}
	e.setProgress(i18n.Text{})
	e.opMu.Unlock()

	go e.refreshESIMSummary()
	select {
	case e.smsPoke <- -1:
	default:
	}
	if wasConnected {
		e.userDisconnected.Store(false)
	}
	e.resetRecovery()
	e.poke(e.pollPoke)
	e.poke(e.pdpPoke)
	if err != nil {
		logx.Warnf("sim", "%s failed: %v", title.EN, err)
	} else {
		logx.Infof("sim", "%s done", title.EN)
	}
	return err
}

// ----------------------------------------------------------------------------
// SIM slots

func (e *Engine) refreshSlots() (modem.SlotState, error) {
	m := e.modem()
	if m == nil {
		return modem.SlotState{}, ErrNoModem
	}
	sl, err := m.QuerySlots()
	if err != nil {
		return sl, err
	}
	return e.storeSlots(sl), nil
}

// SimSlots returns the slot configuration.
func (e *Engine) SimSlots() (modem.SlotState, error) {
	if e.maintenance.Load() {
		if s := e.Snapshot().Slots; s != nil {
			return *s, nil
		}
		return modem.SlotState{}, ErrMaintenance
	}
	return e.refreshSlots()
}

var esimCfgRe = regexp.MustCompile(`^\d,\d,\d$`)

func cleanCfg(v string) string { return strings.ReplaceAll(strings.TrimSpace(v), " ", "") }

func (e *Engine) currentESIMCfg() string {
	m := e.modem()
	if m == nil {
		return ""
	}
	r, err := m.Raw("AT+GTESIMCFG?", 5*time.Second)
	if err != nil || r.Err() != nil {
		return ""
	}
	for _, l := range r.Lines {
		if strings.HasPrefix(strings.ToUpper(l), "+GTESIMCFG:") {
			return cleanCfg(l[len("+GTESIMCFG:"):])
		}
	}
	return ""
}

func (e *Engine) setESIMCfg(v string) error {
	v = cleanCfg(v)
	if !esimCfgRe.MatchString(v) {
		return i18n.Errorf("invalid GTESIMCFG value: %q", "nilai GTESIMCFG tidak valid: %q", v)
	}
	m := e.modem()
	if m == nil {
		return ErrNoModem
	}
	r, err := m.Raw("AT+GTESIMCFG="+v, 15*time.Second)
	if err != nil {
		return err
	}
	return r.Err()
}

// SwitchSlot moves the modem to another SIM slot (physical SIM ↔ eSIM). The
// connection is taken down, the switch verified and, when the new slot has
// no usable SIM, the previous slot is restored automatically.
func (e *Engine) SwitchSlot(ctx context.Context, slot int) error {
	sl, err := e.SimSlots()
	if err != nil {
		return err
	}
	if !slices.Contains(sl.Slots, slot) {
		return i18n.Errorf("slot %d is not available on this modem", "slot %d tidak tersedia pada modem ini", slot+1)
	}
	persist := func() {
		_, _ = e.cfg.Update(func(c *config.Config) error { v := slot; c.SimSlot = &v; return nil })
	}
	if sl.Current == slot {
		persist()
		return nil
	}
	prev := sl.Current
	prevCfg := cleanCfg(sl.ESIMCfg)
	title := i18n.Tf("Moving the SIM to slot %d", "Memindahkan SIM ke slot %d", slot+1)
	err = e.maintenanceOp(title, func(m *modem.Modem) error {
		e.setProgress(title)
		serr := m.SwitchSlot(slot)
		if cur := e.currentESIMCfg(); prevCfg != "" && cur != "" && cur != prevCfg {
			cfg := e.cfg.Get()
			if cfg.SlotCfgBackup == "" {
				_, _ = e.cfg.Update(func(c *config.Config) error { c.SlotCfgBackup = prevCfg; return nil })
			}
		}
		if serr != nil {
			if prevCfg != "" && e.currentESIMCfg() != prevCfg {
				_ = e.setESIMCfg(prevCfg)
			}
			return serr
		}
		e.setProgress(i18n.Tf("Waiting for the SIM in slot %d", "Menunggu SIM di slot %d", slot+1))
		st := e.waitSIM(60 * time.Second)
		now, _ := e.refreshSlots()
		if now.Current == slot && simReadyLike(st) {
			return nil
		}
		if now.Current == slot && !simReadyLike(st) {
			// the eSIM may need the original eSIM configuration back
			if bk := e.cfg.Get().SlotCfgBackup; bk != "" && e.currentESIMCfg() != bk {
				e.setProgress(i18n.T("Restoring the modem's eSIM configuration", "Memulihkan konfigurasi eSIM modem"))
				if e.setESIMCfg(bk) == nil {
					if st2 := e.waitSIM(30 * time.Second); simReadyLike(st2) {
						return nil
					}
				}
			}
		}
		reason := describeSIM(st)
		e.setProgress(i18n.Tf("Slot %d: %s — going back to slot %d", "Slot %d: %s — kembali ke slot %d", slot+1, reason, prev+1))
		if m2 := e.modem(); m2 != nil {
			if rerr := m2.SwitchSlot(prev); rerr != nil {
				logx.Warnf("sim", "going back to slot %d: %v", prev+1, rerr)
			}
		}
		st2 := e.waitSIM(60 * time.Second)
		if !simReadyLike(st2) && prevCfg != "" && e.currentESIMCfg() != prevCfg {
			_ = e.setESIMCfg(prevCfg)
			e.waitSIM(30 * time.Second)
		}
		return i18n.Errorf("slot %d: %s — the modem went back to slot %d", "slot %d: %s — modem dikembalikan ke slot %d", slot+1, reason, prev+1)
	})
	if err == nil {
		persist()
		e.notify("slot", "sim", "success", i18n.T("SIM slot switched", "Slot SIM dipindahkan"),
			i18n.Tf("The modem now uses slot %d.", "Modem sekarang memakai slot %d.", slot+1), 0)
		e.achieveCount("slot_switch", 1)
	} else {
		e.notify("slot-fail", "sim", "warn", i18n.T("Switching the SIM slot failed", "Pindah slot SIM gagal"), i18n.ErrText(err), 0)
	}
	return err
}

// ensurePreferredSlot re-applies the user's slot choice once per service
// start (some firmware forgets it after a power cycle).
func (e *Engine) ensurePreferredSlot() {
	if e.slotApplied {
		return
	}
	cfg := e.cfg.Get()
	snap := e.Snapshot()
	if cfg.SimSlot == nil || snap.Slots == nil {
		return
	}
	e.slotApplied = true
	want := *cfg.SimSlot
	if !snap.Slots.Switchable || snap.Slots.Current == want || !slices.Contains(snap.Slots.Slots, want) {
		return
	}
	logx.Infof("sim", "preferred slot %d, the modem uses slot %d; switching", want+1, snap.Slots.Current+1)
	go func() {
		if err := e.SwitchSlot(e.ctx, want); err != nil {
			logx.Warnf("sim", "applying the preferred slot: %v", err)
		}
	}()
}

// onSIMIdentity swaps the remembered manual APN when the active SIM changes.
func (e *Engine) onSIMIdentity(iccid string) {
	if iccid == "" {
		return
	}
	if cfg := e.cfg.Get(); cfg.APNICCID == iccid {
		return
	}
	changed := false
	_, err := e.cfg.Update(func(c *config.Config) error {
		changed = c.SwapAPNForSIM(iccid)
		return nil
	})
	if err != nil {
		logx.Warnf("config", "saving the per-SIM APN: %v", err)
	} else if changed {
		cfg := e.cfg.Get()
		if cfg.APN != "" {
			logx.Infof("engine", "SIM changed; using the APN saved for this SIM (%s)", cfg.APN)
		} else {
			logx.Infof("engine", "SIM changed; automatic APN from the SIM's operator")
		}
	}
}

// ----------------------------------------------------------------------------
// PIN

// UnlockPIN enters the SIM PIN (optionally remembering it for auto-unlock).
func (e *Engine) UnlockPIN(pin string, remember bool) error {
	m := e.modem()
	if m == nil {
		return ErrNoModem
	}
	pin = strings.TrimSpace(pin)
	if err := m.UnlockPIN(pin); err != nil {
		e.refreshSIM(m)
		return err
	}
	if remember {
		_, _ = e.cfg.Update(func(c *config.Config) error { c.SimPIN, c.AutoUnlockPIN = config.Secret(pin), true; return nil })
	}
	m.WaitSIMReady(20 * time.Second)
	e.refreshSIM(m)
	e.updateOperatorInfo()
	go e.refreshESIMSummary()
	e.poke(e.pdpPoke)
	return nil
}

// EnterPUK unblocks the SIM with the PUK code and sets a new PIN.
func (e *Engine) EnterPUK(puk, newPIN string) error {
	m := e.modem()
	if m == nil {
		return ErrNoModem
	}
	if err := m.EnterPUK(strings.TrimSpace(puk), strings.TrimSpace(newPIN)); err != nil {
		e.refreshSIM(m)
		return err
	}
	if cfg := e.cfg.Get(); cfg.SimPIN != "" {
		_, _ = e.cfg.Update(func(c *config.Config) error { c.SimPIN = config.Secret(strings.TrimSpace(newPIN)); return nil })
	}
	m.WaitSIMReady(20 * time.Second)
	e.refreshSIM(m)
	e.updateOperatorInfo()
	e.poke(e.pdpPoke)
	return nil
}

// SetPINLock enables or disables the PIN request at power-on.
func (e *Engine) SetPINLock(enable bool, pin string) error {
	m := e.modem()
	if m == nil {
		return ErrNoModem
	}
	if err := m.SetPINLock(enable, strings.TrimSpace(pin)); err != nil {
		return err
	}
	if sim, err := m.QuerySIM(); err == nil {
		e.setSIM(sim)
	}
	return nil
}

// ChangePIN changes the SIM PIN.
func (e *Engine) ChangePIN(oldPIN, newPIN string) error {
	m := e.modem()
	if m == nil {
		return ErrNoModem
	}
	if err := m.ChangePIN(strings.TrimSpace(oldPIN), strings.TrimSpace(newPIN)); err != nil {
		return err
	}
	if cfg := e.cfg.Get(); cfg.SimPIN != "" {
		_, _ = e.cfg.Update(func(c *config.Config) error { c.SimPIN = config.Secret(strings.TrimSpace(newPIN)); return nil })
	}
	return nil
}

// ----------------------------------------------------------------------------
// eSIM

func (e *Engine) setESIMSummary(info *esim.Info, available bool) {
	sum := &ESIMSummary{Available: available, Updated: time.Now()}
	if info != nil {
		sum.EID = info.EID
		sum.Profiles = len(info.Profiles)
		sum.Notifications = len(info.Notifications)
		if p, ok := info.EnabledProfile(); ok {
			sum.Active, sum.ActiveICCID = p.DisplayName(), p.ICCID
		}
	}
	e.updateSnap(func(s *Snapshot) { s.ESIM = sum })
}

// refreshESIMSummary re-reads the eUICC in the background.
func (e *Engine) refreshESIMSummary() {
	if e.modem() == nil || e.maintenance.Load() {
		return
	}
	_, _ = e.ESIMInfo(true)
}

// ESIMInfo returns the eUICC details (cached for a few minutes unless refresh).
func (e *Engine) ESIMInfo(refresh bool) (esim.Info, error) {
	e.esimMu.Lock()
	if !refresh && e.esimCache != nil && time.Since(e.esimCache.Updated) < 5*time.Minute {
		c := *e.esimCache
		e.esimMu.Unlock()
		return c, nil
	}
	e.esimMu.Unlock()
	if e.modem() == nil {
		return esim.Info{}, ErrNoModem
	}
	info, err := e.esim.Info()
	if err != nil {
		if errors.Is(err, esim.ErrNotEUICC) {
			e.esimMu.Lock()
			e.esimCache = nil
			e.esimMu.Unlock()
			e.setESIMSummary(nil, false)
		}
		return info, err
	}
	e.esimMu.Lock()
	c := info
	e.esimCache = &c
	e.esimMu.Unlock()
	e.setESIMSummary(&info, true)
	return info, nil
}

func (e *Engine) findProfile(iccid string) (esim.Info, esim.Profile, error) {
	info, err := e.ESIMInfo(true)
	if err != nil {
		return info, esim.Profile{}, err
	}
	for _, p := range info.Profiles {
		if sameICCID(p.ICCID, iccid) {
			return info, p, nil
		}
	}
	return info, esim.Profile{}, i18n.Err("eSIM profile not found", "profil eSIM tidak ditemukan")
}

// ESIMEnable switches the eSIM to another profile. The modem reloads the
// SIM; when the new profile does not come up, the previous one is restored.
func (e *Engine) ESIMEnable(ctx context.Context, iccid string) error {
	info, p, err := e.findProfile(iccid)
	if err != nil {
		return err
	}
	if p.Enabled {
		return nil
	}
	prev, hadPrev := info.EnabledProfile()
	if hadPrev && prev.DisableNotAllowed {
		return i18n.Err("the currently enabled profile may not be disabled (operator rule)", "profil aktif saat ini tidak boleh dinonaktifkan (aturan operator)")
	}
	title := i18n.Tf("Enabling eSIM profile %s", "Mengaktifkan profil eSIM %s", p.DisplayName())
	err = e.maintenanceOp(title, func(m *modem.Modem) error {
		e.setProgress(title)
		if err := e.esim.Enable(p.ICCID); err != nil {
			return err
		}
		e.setProgress(i18n.T("Waiting for the modem to load the new profile", "Menunggu modem memuat profil baru"))
		if !e.waitICCID(p.ICCID, 20*time.Second) {
			e.setProgress(i18n.T("Reloading the SIM", "Memuat ulang SIM"))
			if m2 := e.modem(); m2 != nil {
				if rerr := m2.SIMRefresh(); rerr != nil {
					logx.Warnf("esim", "reloading the SIM: %v", rerr)
				}
			}
			if !e.waitICCID(p.ICCID, 45*time.Second) {
				st := e.waitSIM(5 * time.Second)
				if hadPrev {
					e.setProgress(i18n.T("The new profile cannot be loaded — restoring the previous profile", "Profil baru tidak dapat dimuat — mengembalikan profil sebelumnya"))
					if rerr := e.esim.Enable(prev.ICCID); rerr == nil {
						if !e.waitICCID(prev.ICCID, 20*time.Second) {
							if m2 := e.modem(); m2 != nil {
								_ = m2.SIMRefresh()
							}
							e.waitICCID(prev.ICCID, 45*time.Second)
						}
					}
					return i18n.Errorf("the modem cannot load profile %s (%s) — profile %s was enabled again", "profil %s tidak dapat dimuat modem (%s) — profil %s diaktifkan kembali", p.DisplayName(), describeSIM(st), prev.DisplayName())
				}
				return i18n.Errorf("the modem cannot load profile %s (%s)", "profil %s tidak dapat dimuat modem (%s)", p.DisplayName(), describeSIM(st))
			}
		}
		e.esim.AfterChange()
		return nil
	})
	if err == nil {
		e.notify("esim-enable", "esim", "success", i18n.T("eSIM profile enabled", "Profil eSIM aktif"), i18n.Tf("%s is now in use.", "%s sekarang digunakan.", p.DisplayName()), 0)
	}
	return err
}

// ESIMDisable disables a profile (the modem then has no active subscription
// on this eSIM until another profile is enabled).
func (e *Engine) ESIMDisable(ctx context.Context, iccid string) error {
	_, p, err := e.findProfile(iccid)
	if err != nil {
		return err
	}
	if !p.Enabled {
		return nil
	}
	if p.DisableNotAllowed {
		return i18n.Err("this profile may not be disabled (operator rule)", "profil ini tidak boleh dinonaktifkan (aturan operator)")
	}
	return e.maintenanceOp(i18n.Tf("Disabling eSIM profile %s", "Menonaktifkan profil eSIM %s", p.DisplayName()), func(m *modem.Modem) error {
		if err := e.esim.Disable(p.ICCID); err != nil {
			return err
		}
		e.sleep(3 * time.Second)
		if m2 := e.modem(); m2 != nil {
			if st, _ := m2.SimStatus(); st == "READY" && sameICCID(m2.QuickICCID(), p.ICCID) {
				_ = m2.SIMRefresh()
			}
		}
		e.esim.AfterChange()
		return nil
	})
}

// ESIMDelete deletes a disabled profile permanently.
func (e *Engine) ESIMDelete(ctx context.Context, iccid string) error {
	_, p, err := e.findProfile(iccid)
	if err != nil {
		return err
	}
	if p.Enabled {
		return i18n.Err("the profile is still enabled — enable another profile or disable it before deleting", "profil masih aktif — aktifkan profil lain atau nonaktifkan dulu sebelum menghapus")
	}
	if p.DeleteNotAllowed {
		return i18n.Err("this profile may not be deleted (operator rule)", "profil ini tidak boleh dihapus (aturan operator)")
	}
	if err := e.esim.Delete(p.ICCID); err != nil {
		return err
	}
	_, _ = e.cfg.Update(func(c *config.Config) error {
		if c.APNBySIM != nil {
			for k := range c.APNBySIM {
				if sameICCID(k, p.ICCID) {
					delete(c.APNBySIM, k)
				}
			}
		}
		return nil
	})
	e.esim.AfterChange()
	_, _ = e.ESIMInfo(true)
	e.notify("esim-delete", "esim", "info", i18n.T("eSIM profile deleted", "Profil eSIM dihapus"), i18n.Tf("%s was deleted from the eSIM.", "%s telah dihapus dari eSIM.", p.DisplayName()), 0)
	return nil
}

// ESIMNickname renames a profile.
func (e *Engine) ESIMNickname(iccid, name string) error {
	if err := e.esim.SetNickname(iccid, name); err != nil {
		return err
	}
	_, _ = e.ESIMInfo(true)
	return nil
}

// ESIMSetDefaultSMDP sets the default SM-DP+ address ("" clears it).
func (e *Engine) ESIMSetDefaultSMDP(addr string) error {
	if err := e.esim.SetDefaultSMDP(addr); err != nil {
		return err
	}
	_, _ = e.ESIMInfo(true)
	return nil
}

// ESIMDownload installs a new profile from an activation code (QR) and
// optionally switches to it.
func (e *Engine) ESIMDownload(ctx context.Context, req esim.DownloadRequest, enable bool) (esim.DownloadResult, error) {
	if e.maintenance.Load() {
		return esim.DownloadResult{}, ErrMaintenance
	}
	if e.modem() == nil {
		return esim.DownloadResult{}, ErrNoModem
	}
	req.IMEI = e.Snapshot().Modem.IMEI
	progress := func(s string) {
		e.setProgress(i18n.Same(s))
		e.emit(Event{Type: "esim_progress", Level: "info", title: i18n.Same(s)})
	}
	progress(i18n.S("Contacting the operator's server to download the eSIM profile", "Menghubungi server operator untuk mengunduh profil eSIM"))
	res, err := e.esim.Download(ctx, req, progress)
	e.setProgress(i18n.Text{})
	_, _ = e.ESIMInfo(true)
	if err != nil {
		e.notify("esim-dl-fail", "esim", "error", i18n.T("eSIM profile download failed", "Unduh profil eSIM gagal"), i18n.ErrText(err), 0)
		return res, err
	}
	e.notify("esim-dl", "esim", "success", i18n.T("eSIM profile installed", "Profil eSIM terpasang"), i18n.Same(strings.TrimSpace(res.Provider+" "+res.Name)), 0)
	if enable && res.ICCID != "" {
		if err := e.ESIMEnable(ctx, res.ICCID); err != nil {
			return res, i18n.Errorf("the profile was installed but could not be enabled: %w", "profil terpasang, tetapi gagal diaktifkan: %w", err)
		}
	}
	return res, nil
}

// ESIMDiscover asks the SM-DS for profiles waiting for this eSIM.
func (e *Engine) ESIMDiscover(address string) ([]string, error) {
	imei := e.Snapshot().Modem.IMEI
	if imei == "" {
		return nil, i18n.Err("the modem's IMEI has not been read yet", "IMEI modem belum terbaca")
	}
	return e.esim.Discover(address, imei)
}

// ESIMProcessNotifications sends pending eSIM notifications to operators.
func (e *Engine) ESIMProcessNotifications() (sent, failed int, err error) {
	sent, failed, err = e.esim.ProcessNotifications()
	_, _ = e.ESIMInfo(true)
	return
}

// ESIMRemoveNotification deletes a pending notification without sending it.
func (e *Engine) ESIMRemoveNotification(seq int64) error {
	if err := e.esim.RemoveNotification(seq); err != nil {
		return err
	}
	_, _ = e.ESIMInfo(true)
	return nil
}

// ----------------------------------------------------------------------------
// Radio / device

// SetAirplane switches the radio off (true) or on (false).
func (e *Engine) SetAirplane(on bool) error {
	if e.maintenance.Load() {
		return ErrMaintenance
	}
	e.opMu.Lock()
	defer e.opMu.Unlock()
	m := e.modem()
	if m == nil {
		return ErrNoModem
	}
	if on {
		e.userDisconnected.Store(true)
		if e.state() == StateConnected {
			_ = e.disconnectLocked(i18n.T("airplane mode", "mode pesawat"), StateDisconnected)
		}
	}
	if err := m.SetAirplane(on); err != nil {
		return err
	}
	if r, err := m.RadioOn(); err == nil {
		e.updateSnap(func(s *Snapshot) { s.RadioOn = r })
	}
	if !on {
		e.userDisconnected.Store(false)
		e.resetRecovery()
		e.poke(e.pdpPoke)
	}
	return nil
}

// RestartRadio power-cycles the radio and reconnects.
func (e *Engine) RestartRadio(ctx context.Context) error {
	if e.maintenance.Load() {
		return ErrMaintenance
	}
	e.opMu.Lock()
	defer e.opMu.Unlock()
	m := e.modem()
	if m == nil {
		return ErrNoModem
	}
	was := e.state() == StateConnected
	if was {
		_ = e.disconnectLocked(i18n.T("radio restart", "restart radio"), StateDisconnected)
	}
	e.setProgress(i18n.T("Restarting the modem's radio", "Memulai ulang radio modem"))
	if err := m.RadioRestart(); err != nil {
		e.setProgress(i18n.Text{})
		return err
	}
	e.sleep(3 * time.Second)
	e.setProgress(i18n.Text{})
	if was || (e.cfg.Get().AutoConnect && !e.userDisconnected.Load()) {
		return e.connectLocked(ctx, i18n.T("radio restart", "restart radio"), true)
	}
	return nil
}

// RebootModem restarts the module (the USB device re-enumerates).
func (e *Engine) RebootModem() error {
	if e.maintenance.Load() {
		return ErrMaintenance
	}
	e.opMu.Lock()
	defer e.opMu.Unlock()
	m := e.modem()
	if m == nil {
		return ErrNoModem
	}
	if e.state() == StateConnected {
		_ = e.disconnectLocked(i18n.T("modem restarted", "modem dimulai ulang"), StateDisconnected)
	}
	e.resetRecovery()
	if err := m.Reboot(); err != nil {
		return err
	}
	e.notify("reboot", "info", "info", i18n.T("Modem restarted", "Modem dimulai ulang"),
		i18n.T("The modem will be detected again in about 30 seconds.", "Modem akan terdeteksi kembali dalam ±30 detik."), 0)
	return nil
}

// ResetUSB restarts the modem's USB device through Windows.
func (e *Engine) ResetUSB() error {
	if !e.elevated {
		return i18n.Err("administrator rights required", "memerlukan hak administrator")
	}
	id := e.Snapshot().Device.CompositeID
	if id == "" {
		return i18n.Err("the modem's USB device was not found", "perangkat USB milik modem tidak ditemukan")
	}
	e.opMu.Lock()
	defer e.opMu.Unlock()
	if e.state() == StateConnected {
		_ = e.disconnectLocked(i18n.T("modem USB reset", "reset USB modem"), StateDisconnected)
	}
	e.closePort()
	if err := driverpkg.RestartDevice(id); err != nil {
		return err
	}
	e.poke(e.wake)
	return nil
}

// ----------------------------------------------------------------------------
// Network selection

// ScanOperators searches the available networks (takes 1–3 minutes).
func (e *Engine) ScanOperators(ctx context.Context) ([]modem.Operator, error) {
	if e.maintenance.Load() {
		return nil, ErrMaintenance
	}
	m := e.modem()
	if m == nil {
		return nil, ErrNoModem
	}
	e.setProgress(i18n.T("Scanning for operator networks (1–3 minutes)", "Memindai jaringan operator (1–3 menit)"))
	defer e.setProgress(i18n.Text{})
	return m.ScanOperators()
}

// SetOperator selects a network (PLMN) or "" for automatic selection.
func (e *Engine) SetOperator(plmn string) error {
	plmn = strings.TrimSpace(plmn)
	if plmn != "" {
		if len(plmn) < 5 || len(plmn) > 6 || strings.Trim(plmn, "0123456789") != "" {
			return i18n.Err("the operator code (PLMN) must be 5–6 digits, e.g. 51010", "kode operator (PLMN) harus 5–6 digit, mis. 51010")
		}
	}
	_, err := e.cfg.Update(func(c *config.Config) error { c.Operator = plmn; return nil })
	return err
}

// SetNetworkMode stores the network mode and band selection (applied at once).
func (e *Engine) SetNetworkMode(id string, umts, lte, nr []int) error {
	mode, ok := modem.ModeByID(id)
	if !ok {
		return i18n.Errorf("unknown network mode: %s", "mode jaringan tidak dikenal: %s", id)
	}
	caps := e.Snapshot().BandCaps
	if caps.Valid && !slices.Contains(caps.RATs, mode.RAT) {
		return i18n.Errorf("this modem does not support the mode %s", "mode %s tidak didukung modem ini", mode.Name())
	}
	check := func(list, supported []int, kind string) error {
		for _, b := range list {
			if caps.Valid && !slices.Contains(supported, b) {
				return i18n.Errorf("the modem does not support %s band %d", "band %s %d tidak didukung modem", kind, b)
			}
		}
		return nil
	}
	if err := check(umts, caps.UMTS, "3G"); err != nil {
		return err
	}
	if err := check(lte, caps.LTE, "4G"); err != nil {
		return err
	}
	if err := check(nr, caps.NR, "5G"); err != nil {
		return err
	}
	_, err := e.cfg.Update(func(c *config.Config) error {
		c.NetworkMode = id
		c.BandsUMTS, c.BandsLTE, c.BandsNR = slices.Clone(umts), slices.Clone(lte), slices.Clone(nr)
		return nil
	})
	return err
}

// ----------------------------------------------------------------------------
// AT console

// ATResult is the outcome of a console command.
type ATResult struct {
	Command    string   `json:"command"`
	Lines      []string `json:"lines"`
	Final      string   `json:"final"`
	OK         bool     `json:"ok"`
	DurationMs int64    `json:"durationMs"`
	Error      string   `json:"error,omitempty"`
}

var (
	// changing the IMEI is illegal in most countries (incl. Indonesia)
	forbiddenAT = regexp.MustCompile(`(?i)^\+(EGMR\s*=\s*1|GTIMEI\s*=|SPIMEI\s*=|WRIMEI|CGSN\s*=)`)
	// commands that can cut the connection, reset the module or lock the SIM,
	// and those that can cost credit (an SMS, an operator code)
	riskyAT = regexp.MustCompile(`(?i)^\+(CFUN\s*=|GTUSBMODE\s*=|GTRNDIS\s*=|GTDUALSIM\s*=|GTESIMCFG\s*=|CGDCONT\s*=|CGACT\s*=|CGATT\s*=|COPS\s*=|GTACT\s*=|CPIN\s*=|CLCK\s*=|CPWD\s*=|CMGD\s*=|CSCA\s*=|GTFMODE|GTSET\s*=|CRSM|CSIM|CGLA|CCHO|CCHC|CMGS|CMSS|CUSD\s*=\s*1)`)
	// questions among them: the permitted values ("=?", but not AT+COPS=?,
	// which scans every network) and the state of a lock
	harmlessAT = regexp.MustCompile(`(?i)^\+([A-Z0-9]+\s*=\s*\?|CLCK\s*=\s*"?[A-Z0-9]{2}"?\s*,\s*2)$`)
	scanAT     = regexp.MustCompile(`(?i)^\+COPS\s*=`)
	// the short commands without a plus: factory defaults, reset, dialling
	riskyBasicAT = regexp.MustCompile(`(?i)(&F|Z|(^|[^&])D)`)
)

// ErrNeedsConfirm is returned for risky console commands without confirmation.
var ErrNeedsConfirm = i18n.NewError("this command can drop the connection, restart the modem, lock the SIM or cost credit — confirmation required", "perintah ini dapat memutus koneksi, memulai ulang modem, mengunci SIM, atau memakan pulsa — konfirmasi diperlukan")

// atParts takes a command line apart, because one line may hold several
// commands: "AT+CSQ;+CFUN=0", "ATE0+CFUN=0". It returns the commands with a
// plus and, separately, the short ones without. Quoted text stays whole;
// blanks elsewhere are dropped, for a modem ignores them too.
func atParts(line string) (plus, basic []string) {
	inText := false
	line = strings.Map(func(r rune) rune {
		if r == '"' {
			inText = !inText
		}
		if !inText && (r == ' ' || r == '\t') {
			return -1
		}
		return r
	}, line)
	if len(line) >= 2 && strings.EqualFold(line[:2], "AT") {
		line = line[2:]
	}
	add := func(part string) {
		k := strings.IndexByte(part, '+')
		if q := strings.IndexByte(part, '"'); q >= 0 && q < k {
			k = -1 // a plus inside quotes belongs to the text
		}
		switch {
		case k < 0:
			basic = append(basic, part)
		default:
			basic, plus = append(basic, part[:k]), append(plus, part[k:])
		}
	}
	quoted, from := false, 0
	for i := 0; i < len(line); i++ {
		switch line[i] {
		case '"':
			quoted = !quoted
		case ';':
			if !quoted {
				add(line[from:i])
				from = i + 1
			}
		}
	}
	add(line[from:])
	return plus, basic
}

// isForbiddenAT reports whether a command line would change the IMEI.
func isForbiddenAT(cmd string) bool {
	plus, _ := atParts(cmd)
	return slices.ContainsFunc(plus, forbiddenAT.MatchString)
}

// IsRiskyAT reports whether a console command needs confirmation.
func IsRiskyAT(cmd string) bool {
	plus, basic := atParts(cmd)
	return slices.ContainsFunc(basic, riskyBasicAT.MatchString) || slices.ContainsFunc(plus, func(c string) bool {
		return riskyAT.MatchString(c) && (scanAT.MatchString(c) || !harmlessAT.MatchString(c))
	})
}

// RawAT runs a console command.
func (e *Engine) RawAT(cmd string, confirmed bool) (ATResult, error) {
	cmd = strings.TrimSpace(cmd)
	res := ATResult{Command: cmd}
	if !strings.HasPrefix(strings.ToUpper(cmd), "AT") || strings.ContainsAny(cmd, "\r\n\x1a\x1b") || len(cmd) > 512 {
		return res, i18n.Err("the command must start with AT, be one line and at most 512 characters", "perintah harus diawali AT, satu baris, maksimal 512 karakter")
	}
	if isForbiddenAT(cmd) {
		return res, i18n.Err("changing the IMEI is not allowed (it is illegal in Indonesia and many other countries)", "mengubah IMEI tidak diizinkan (melanggar hukum di Indonesia dan banyak negara)")
	}
	if IsRiskyAT(cmd) && !confirmed {
		return res, ErrNeedsConfirm
	}
	m := e.modem()
	if m == nil {
		return res, ErrNoModem
	}
	timeout := 30 * time.Second
	if u := strings.ToUpper(cmd); strings.HasPrefix(u, "AT+COPS=?") {
		timeout = 190 * time.Second
	}
	r, err := m.Raw(cmd, timeout)
	if r != nil {
		res.Lines, res.Final, res.DurationMs = r.Lines, r.Final, r.Duration.Milliseconds()
		res.OK = r.Err() == nil
		if !res.OK {
			res.Error = r.Final
		}
	}
	if res.Lines == nil {
		res.Lines = []string{}
	}
	if err != nil {
		res.Error = err.Error()
		return res, err
	}
	logx.Infof("console", "%s → %s", cmd, res.Final)
	return res, nil
}
