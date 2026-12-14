package engine

import (
	"errors"
	"strings"
	"time"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/appinfo"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/at"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/device"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/driverpkg"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/i18n"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/logx"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/modem"
)

// deviceLoop detects the modem, opens the AT port and runs the poll loop
// while the port is open.
func (e *Engine) deviceLoop() {
	if e.noModem {
		// preview mode (--console --no-modem): the UI and API run, the modem
		// port is never opened, so the installed service keeps owning it
		e.setState(StateNoDevice, i18n.T("Preview mode: modem access is disabled (--no-modem)", "Mode pratinjau: akses modem dimatikan (--no-modem)"))
		<-e.ctx.Done()
		return
	}
	for e.ctx.Err() == nil {
		if e.currentPort() == nil {
			if e.detectAndOpen() {
				continue
			}
			select {
			case <-e.ctx.Done():
				return
			case <-e.wake:
			case <-time.After(3 * time.Second):
			}
			continue
		}
		e.pollLoop()
		e.onPortLost()
	}
}

func (e *Engine) setPort(p *at.Port, m *modem.Modem) {
	e.portMu.Lock()
	e.port, e.mdm = p, m
	e.portMu.Unlock()
}

func (e *Engine) closePort() {
	e.portMu.Lock()
	p := e.port
	e.port, e.mdm = nil, nil
	e.portMu.Unlock()
	if p != nil {
		_ = p.Close()
	}
}

// detectAndOpen returns true when the port was opened and initialized.
func (e *Engine) detectAndOpen() bool {
	cfg := e.cfg.Get()
	info, err := device.Detect(cfg.PortPattern)
	if err != nil {
		logx.Warnf("device", "detection failed: %v", err)
	}
	e.updateSnap(func(s *Snapshot) { s.Device = info })
	if !info.Present {
		if e.state() != StateMaintenance || !e.maintenance.Load() {
			e.setState(StateNoDevice, i18n.T("Plug the FM350 modem into a USB port", "Hubungkan modem FM350 ke port USB"))
		}
		return false
	}
	if info.NeedsDriver() {
		e.setState(StateDriver, i18n.T("The modem's serial driver is not ready", "Driver serial modem belum siap"))
		e.tryDriverInstall(info)
		return false
	}
	portName := cfg.PortOverride
	if portName == "" {
		portName = info.ATPort
	}
	if portName == "" {
		e.setState(StateDriver, i18n.T("The modem's AT port was not found", "Port AT modem tidak ditemukan"))
		return false
	}
	p, err := at.OpenSerial(portName, nil)
	if err != nil {
		switch {
		case errors.Is(err, at.ErrPortBusy):
			e.handlePortBusy(portName)
		case errors.Is(err, at.ErrNotFound):
			// the port vanished between detection and open (re-enumeration)
			e.setState(StateNoDevice, i18n.Tf("Waiting for %s to come back", "Menunggu %s muncul kembali", portName))
		default:
			if msg := err.Error(); msg != e.lastOpenErr {
				logx.Warnf("device", "opening %s failed: %v", portName, err)
				e.lastOpenErr = msg
			}
			e.setError(err)
			e.setState(StatePortError, i18n.Tf("Cannot open %s: %v", "Tidak dapat membuka %s: %v", portName, err))
		}
		return false
	}
	e.lastOpenErr, e.lastBusyLog = "", ""
	p.SetLogger(func(dir, text string) { logx.Debugf("at", "%s %s", dir, text) })
	m := modem.New(p)
	p.OnURC(e.onURC)
	e.setPort(p, m)
	e.updateSnap(func(s *Snapshot) { s.Port = portName; s.Legacy = nil })
	if err := e.initModem(m); err != nil {
		logx.Warnf("engine", "modem initialisation failed: %v", err)
		e.setError(err)
		e.closePort()
		e.setState(StateNoDevice, i18n.T("The modem is not responding, retrying", "Modem tidak merespons, mencoba lagi"))
		return false
	}
	return true
}

func (e *Engine) tryDriverInstall(info device.Info) {
	if !e.elevated {
		return
	}
	key := info.ContainerID + info.USBID
	if t, ok := e.driverTry[key]; ok && time.Since(t) < 15*time.Minute {
		return
	}
	e.driverTry[key] = time.Now()
	e.notify("driver", "driver", "info", i18n.T("Installing the modem driver", "Memasang driver modem"),
		i18n.Tf("MediaTek serial driver %s is being installed automatically.", "Driver serial MediaTek %s sedang dipasang otomatis.", driverpkg.Version), 0)
	out, err := driverpkg.Install(appinfo.DriverDir())
	if err != nil {
		logx.Errorf("driver", "driver installation failed: %v\n%s", err, out)
		e.notify("driver-fail", "driver", "error", i18n.T("Could not install the driver", "Gagal memasang driver"), i18n.ErrText(err), 0)
		return
	}
	logx.Infof("driver", "driver installed: %s", strings.TrimSpace(out))
	_ = driverpkg.ScanDevices()
	e.notify("driver-ok", "driver", "success", i18n.T("Modem driver installed", "Driver modem terpasang"),
		i18n.T("The modem's serial driver was installed.", "Driver serial modem berhasil dipasang."), 0)
	e.sleep(4 * time.Second)
}

// InstallDriver installs the embedded driver on demand.
func (e *Engine) InstallDriver() (string, error) {
	if !e.elevated {
		return "", i18n.Err("installing the driver needs administrator rights", "memasang driver memerlukan hak administrator")
	}
	out, err := driverpkg.Install(appinfo.DriverDir())
	if err == nil {
		_ = driverpkg.ScanDevices()
		e.poke(e.wake)
	}
	return out, err
}

// handlePortBusy finds out who holds the AT port. The original PowerShell
// scripts are always stopped (when elevated); console-mode copies of this
// app are stopped only by the service, the canonical owner of the port.
// Other programs are named so the user can close them.
func (e *Engine) handlePortBusy(port string) {
	holders := FindPortHolders(true)
	e.updateSnap(func(s *Snapshot) { s.Legacy = holders })
	var stop []LegacyProcess
	for _, h := range holders {
		if h.Kind == "legacy" || (h.Kind == "console" && e.service) {
			stop = append(stop, h)
		}
	}
	if sum := port + "|" + holderSummary(holders); sum != e.lastBusyLog {
		logx.Warnf("engine", "%s is busy; holders: %s", port, holderSummary(holders))
		e.lastBusyLog = sum
	}
	if len(stop) > 0 && e.elevated {
		if err := StopLegacy(stop); err == nil {
			e.notify("legacy", "info", "info", i18n.T("Port released", "Port dibebaskan"),
				i18n.Tf("%s was holding the modem port and has been stopped; the dashboard took over.",
					"%s memakai port modem dan telah dihentikan; dashboard mengambil alih.", holderSummary(stop)), 0)
			e.sleep(time.Second)
			return
		} else {
			logx.Warnf("engine", "stopping port holders failed: %v", err)
		}
	}
	msg := i18n.Tf("%s is in use by another program", "%s sedang dipakai program lain", port)
	if len(holders) > 0 {
		msg = i18n.Tf("%s is in use by %s", "%s sedang dipakai %s", port, holderSummary(holders))
	}
	e.setState(StatePortBusy, msg)
}

// initModem configures the modem and decides the initial connection state.
func (e *Engine) initModem(m *modem.Modem) error {
	e.setState(StateInitializing, i18n.T("Opening communication with the modem", "Membuka komunikasi dengan modem"))
	if err := m.Init(); err != nil {
		return err
	}
	info, err := m.QueryInfo()
	if err != nil {
		return err
	}
	e.updateSnap(func(s *Snapshot) { s.Modem = info })
	logx.Infof("engine", "modem: %s %s fw=%s", info.Manufacturer, info.Model, info.Firmware)

	if caps, err := m.BandCapabilities(); err == nil {
		e.updateSnap(func(s *Snapshot) { s.BandCaps = caps })
	}
	if bc, err := m.BandConfiguration(); err == nil {
		e.updateSnap(func(s *Snapshot) { s.BandConfig = bc })
	}
	if on, err := m.RadioOn(); err == nil {
		e.updateSnap(func(s *Snapshot) { s.RadioOn = on })
	}
	if fg, err := m.Query5GOption(); err == nil {
		e.updateSnap(func(s *Snapshot) { s.FiveG = &fg })
	}
	if defs, err := m.PDPDefinitions(); err == nil {
		e.updateSnap(func(s *Snapshot) { s.PDPDefs = defs })
	}
	if sl, err := m.QuerySlots(); err == nil {
		e.storeSlots(sl)
	}
	if !e.maintenance.Load() {
		e.ensurePreferredSlot()
	}
	e.refreshSIM(m)
	e.updateOperatorInfo()
	if sig, err := m.QuerySignal(true); err == nil || sig.Operator != "" {
		e.applySignal(sig)
	}
	select {
	case e.smsPoke <- -1:
	default:
	}
	go e.refreshESIMSummary()

	snap := e.Snapshot()
	if !snap.SIM.Ready {
		return nil // state already SimError
	}
	pdp, err := m.QueryPDP(1)
	if err == nil {
		e.setPDP(pdp)
	}
	if e.maintenance.Load() {
		return nil // the maintenance operation decides what happens next
	}
	if err == nil && pdp.Active && pdp.IP != "" {
		e.opMu.Lock()
		e.busy.Store(true)
		e.setState(StateConnecting, i18n.T("Taking over the connection that is already active", "Mengambil alih koneksi yang sudah aktif"))
		aerr := e.establishNetwork(m, pdp, true)
		e.busy.Store(false)
		e.opMu.Unlock()
		if aerr != nil {
			logx.Warnf("engine", "taking over the connection failed: %v", aerr)
			e.setError(aerr)
			e.setState(StateDisconnected, i18n.Text{})
		}
		return nil
	}
	e.setState(StateDisconnected, i18n.Text{})
	e.poke(e.pdpPoke) // let the watchdog decide about auto-connect
	return nil
}

// refreshSIM reads the SIM state and handles PIN auto-unlock.
func (e *Engine) refreshSIM(m *modem.Modem) {
	sim, _ := m.QuerySIM()
	cfg := e.cfg.Get()
	tryPIN := false
	if sim.Status == "SIM PIN" && cfg.AutoUnlockPIN && cfg.SimPIN != "" {
		key := e.Snapshot().Modem.IMEI + "|" + sim.ICCID
		e.recMu.Lock()
		if !e.pinTried[key] {
			e.pinTried[key] = true // only one automatic attempt per service start
			tryPIN = true
		}
		e.recMu.Unlock()
	}
	if tryPIN {
		if err := m.UnlockPIN(string(cfg.SimPIN)); err == nil {
			logx.Infof("sim", "SIM PIN unlocked automatically")
			if st := m.WaitSIMReady(20 * time.Second); st == "READY" {
				sim, _ = m.QuerySIM()
			}
		} else {
			logx.Warnf("sim", "automatic PIN unlock failed: %v", err)
			e.notify("pin-fail", "sim", "error", i18n.T("Wrong SIM PIN", "PIN SIM salah"),
				i18n.T("The saved PIN was rejected. Enter the PIN by hand (attempts are limited).", "PIN tersimpan ditolak. Masukkan PIN secara manual (sisa percobaan terbatas)."), 0)
		}
	}
	e.setSIM(sim)
	if e.maintenance.Load() {
		return // the maintenance operation owns the state
	}
	switch {
	case sim.Ready:
		e.onSIMIdentity(sim.ICCID)
		if e.state() == StateSimError {
			e.setState(StateDisconnected, i18n.Text{})
		}
	case sim.Status == "SIM PIN":
		e.setState(StateSimError, i18n.T("The SIM is PIN-locked — enter the PIN on the SIM page", "SIM terkunci PIN — masukkan PIN di menu SIM"))
		e.notify("sim-pin", "sim", "warn", i18n.T("The SIM needs its PIN", "SIM memerlukan PIN"),
			i18n.T("Open the SIM page to enter the PIN.", "Buka menu SIM untuk memasukkan PIN."), time.Hour)
	case sim.Status == "SIM PUK":
		e.setState(StateSimError, i18n.T("The SIM is PUK-locked — enter the PUK from your operator", "SIM terkunci PUK — masukkan PUK dari operator"))
		e.notify("sim-puk", "sim", "error", i18n.T("The SIM is PUK-locked", "SIM terkunci PUK"),
			i18n.T("Enter the PUK code from your operator to unlock the SIM.", "Masukkan kode PUK dari operator untuk membuka SIM."), time.Hour)
	case sim.Status == "NOT INSERTED":
		e.setState(StateSimError, i18n.T("No SIM/eSIM detected", "SIM/eSIM tidak terdeteksi"))
	default:
		e.setState(StateSimError, i18n.Tf("The SIM is not ready (%s)", "SIM belum siap (%s)", sim.Status))
	}
}

func (e *Engine) updateOperatorInfo() {
	s := e.Snapshot()
	cfg := e.cfg.Get()
	oi := OperatorInfo{Roaming: s.Signal.Registration.Roaming}
	if _, _, op, ok := modem.LookupOperator(s.SIM.IMSI); ok {
		oi.Home = op.Name
		oi.Country = modem.CountryName(op.Country)
		oi.USSD = op.USSD
		oi.SMSServices = op.SMS
	}
	if s.SIM.HomeName != "" {
		oi.Home = s.SIM.HomeName
	}
	// the name the network broadcasts (+COPS) is what phones show (e.g. a
	// Smartfren SIM on XLSmart's shared 510-11 network shows "Smartfren");
	// the PLMN database name only replaces a numeric/empty report
	oi.Serving = strings.TrimSpace(s.Signal.Operator)
	if strings.Trim(oi.Serving, "0123456789 -") == "" && s.Signal.Serving != nil {
		if n := modem.NetworkName(s.Signal.Serving.MCC, s.Signal.Serving.MNC); n != "" {
			oi.Serving = n
		}
	}
	if cfg.APN != "" {
		oi.APN = cfg.APN
	} else {
		ap, _ := modem.SuggestAPN(s.SIM.IMSI)
		oi.APN, oi.APNAuto = ap.APN, true
	}
	e.updateSnap(func(sn *Snapshot) { sn.Operator = oi })
}

func (e *Engine) onPortLost() {
	p := e.currentPort()
	reason := i18n.S("port closed", "port tertutup")
	if p != nil && p.Err() != nil {
		reason = p.Err().Error()
	}
	e.closePort()
	wasConnected := e.state() == StateConnected
	e.usage.EndSession(i18n.T("modem disconnected", "modem terputus"))
	e.updateSnap(func(s *Snapshot) {
		s.Signal = modemSignalEmpty()
		s.PDP = modem.PDPInfo{}
		s.Net.Internet = false
		s.Net.Configured = false
		s.Port = ""
	})
	if e.maintenance.Load() {
		logx.Infof("engine", "modem port closed during maintenance (%s); waiting for the modem to come back", reason)
		return
	}
	logx.Warnf("engine", "modem port lost: %s", reason)
	if wasConnected {
		e.notify("modem-lost", "disconnect", "warn", i18n.T("Modem disconnected", "Modem terputus"),
			i18n.T("The modem was unplugged or reset. Waiting for it to be detected again.", "Modem dicabut atau direset. Menunggu modem terdeteksi kembali."), 0)
	}
	e.setState(StateNoDevice, i18n.T("Waiting for the modem", "Menunggu modem"))
}

func modemSignalEmpty() modem.Signal { return modem.Signal{CSQ: 99, Quality: modem.QNone} }
