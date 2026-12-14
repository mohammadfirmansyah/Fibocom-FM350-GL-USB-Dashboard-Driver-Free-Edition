package engine

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/device"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/i18n"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/modem"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/netcfg"
)

// Check statuses.
const (
	CheckOK   = "ok"
	CheckInfo = "info"
	CheckWarn = "warn"
	CheckFail = "fail"
	CheckSkip = "skip"
)

// Check is one diagnostic result.
type Check struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Status string `json:"status"`
	Detail string `json:"detail"`
	Fix    string `json:"fix,omitempty"`
	Action string `json:"action,omitempty"` // suggested one-click action
}

// Diagnosis is a complete health report.
type Diagnosis struct {
	Lang    string    `json:"lang"` // language of the texts (the page runs it again after a switch)
	Time    time.Time `json:"time"`
	Status  string    `json:"status"` // ok | warn | fail
	Summary string    `json:"summary"`
	Checks  []Check   `json:"checks"`
}

// Diagnose runs all checks (takes a few seconds: network probes included).
// Every text follows the active language.
func (e *Engine) Diagnose(ctx context.Context) Diagnosis {
	S, F := i18n.S, i18n.F
	s := e.Snapshot()
	cfg := e.cfg.Get()
	var cs []Check
	add := func(c Check) { cs = append(cs, c) }
	num := func(v float64, digits int) string { return i18n.Num(v, digits).String() }

	// service rights
	svcTitle := S("App service", "Layanan aplikasi")
	if e.elevated {
		add(Check{ID: "service", Title: svcTitle, Status: CheckOK,
			Detail: S("Running as a Windows service with administrator rights.", "Berjalan sebagai layanan Windows dengan hak administrator.")})
	} else {
		add(Check{ID: "service", Title: svcTitle, Status: CheckWarn,
			Detail: S("Running without administrator rights: Windows network settings and the driver cannot be changed.",
				"Berjalan tanpa hak administrator: pengaturan jaringan Windows dan driver tidak dapat diubah."),
			Fix: S("Install the app (Smart AI → Install) so it runs as a Windows service.",
				"Pasang aplikasi (Smart AI → Pasang) agar berjalan sebagai layanan Windows."), Action: "install"})
	}

	// USB device & driver
	usbTitle, drvTitle := S("USB modem", "Modem USB"), S("Serial driver", "Driver serial")
	switch {
	case !s.Device.Present:
		add(Check{ID: "device", Title: usbTitle, Status: CheckFail,
			Detail: S("Windows does not detect the FM350 modem.", "Modem FM350 tidak terdeteksi oleh Windows."),
			Fix: S("Plug the modem straight into a USB port (preferably USB 3.x, not a hub). With an enclosure/adapter, make sure it has enough power.",
				"Colokkan modem langsung ke port USB (sebaiknya USB 3.x, bukan hub). Jika memakai casing/adapter, pastikan daya cukup.")})
	default:
		add(Check{ID: "device", Title: usbTitle, Status: CheckOK,
			Detail: F("Detected (%s, %s mode).", "Terdeteksi (%s, mode %s).", s.Device.USBID, nz(s.Device.NetMode, "?"))})
		if s.Device.NeedsDriver() {
			add(Check{ID: "driver", Title: drvTitle, Status: CheckFail,
				Detail: S("The modem's AT port has no working driver yet.", "Port AT modem belum memiliki driver yang berfungsi."),
				Fix:    S("Install the driver that comes with the app (MediaTek USB serial).", "Pasang driver bawaan aplikasi (MediaTek USB serial)."), Action: "install_driver"})
		} else {
			d := S("The driver works", "Driver berfungsi")
			if s.Device.DriverVersion != "" {
				d += F(" (version %s)", " (versi %s)", s.Device.DriverVersion)
			}
			add(Check{ID: "driver", Title: drvTitle, Status: CheckOK, Detail: d + "."})
		}
		if len(s.Device.Problems) > 0 {
			var ps []string
			for _, n := range s.Device.Problems {
				ps = append(ps, nz(n.Name, n.InstanceID)+": "+nz(n.ProblemText, F("problem %d", "masalah %d", n.Problem)))
			}
			add(Check{ID: "device-problems", Title: S("Modem devices", "Perangkat modem"), Status: CheckWarn, Detail: strings.Join(ps, "; "),
				Fix: S("Restart the modem's USB device.", "Mulai ulang perangkat USB milik modem."), Action: "reset_usb"})
		}
	}

	// AT port / legacy scripts
	legacy := FindLegacy()
	portTitle := S("Modem communication", "Komunikasi modem")
	switch {
	case s.Port != "":
		add(Check{ID: "port", Title: portTitle, Status: CheckOK, Detail: F("Port %s is open and responding.", "Port %s terbuka dan merespons.", s.Port)})
	case s.State == StatePortBusy:
		f := Check{ID: "port", Title: portTitle, Status: CheckFail, Detail: S("The AT port is in use by another application.", "Port AT dipakai aplikasi lain.")}
		if len(legacy) > 0 {
			f.Fix, f.Action = S("Stop the old Fibocom Connect scripts that are still running.", "Hentikan skrip Fibocom Connect lama yang masih berjalan."), "stop_legacy"
		} else {
			f.Fix = S("Close other programs that use the modem port, for example another modem app.",
				"Tutup program lain yang memakai port modem, misalnya aplikasi modem lain.")
		}
		add(f)
	case s.Device.Present:
		add(Check{ID: "port", Title: portTitle, Status: CheckFail, Detail: S("The AT port cannot be opened yet.", "Port AT belum dapat dibuka."),
			Fix: S("Wait a few seconds; if it continues, restart the modem's USB device.", "Tunggu beberapa detik; jika berlanjut, mulai ulang perangkat USB milik modem."), Action: "reset_usb"})
	}
	if len(legacy) > 0 && s.State != StatePortBusy {
		add(Check{ID: "legacy", Title: S("Old scripts", "Skrip lama"), Status: CheckWarn,
			Detail: F("%d old Fibocom Connect script processes are running and may interfere.", "%d proses skrip Fibocom Connect lama berjalan dan dapat mengganggu.", len(legacy)),
			Fix:    S("Stop the old scripts.", "Hentikan skrip lama."), Action: "stop_legacy"})
	}

	if s.Port != "" {
		// module
		if s.Modem.Model != "" {
			d := fmt.Sprintf("%s %s, firmware %s", s.Modem.Manufacturer, s.Modem.Model, s.Modem.Firmware)
			add(Check{ID: "modem", Title: S("Module", "Modul"), Status: CheckOK, Detail: d})
		}
		if t := s.Signal.Temperature; t != nil {
			st := CheckOK
			fix := ""
			if *t >= cfg.TempWarnCelsius {
				st, fix = CheckWarn, S("Give it airflow/cooling; 5G modems slow down when hot.", "Beri sirkulasi udara/pendingin; modem 5G menurunkan kecepatan saat panas.")
			}
			add(Check{ID: "temperature", Title: S("Modem temperature", "Suhu modem"), Status: st, Detail: num(*t, 1) + " °C", Fix: fix})
		}

		// SIM
		sim := s.SIM
		switch {
		case sim.Ready:
			d := S("SIM ready", "SIM siap")
			if sim.Type != "" {
				d += " (" + modem.FormLabel(sim.Type) + ")"
			}
			if s.Operator.Home != "" {
				d += " — " + s.Operator.Home
			}
			add(Check{ID: "sim", Title: "SIM", Status: CheckOK, Detail: d + "."})
		case sim.Status == "SIM PIN":
			add(Check{ID: "sim", Title: "SIM", Status: CheckFail, Detail: S("The SIM is PIN-locked.", "SIM terkunci PIN."),
				Fix: S("Enter the SIM PIN.", "Masukkan PIN SIM."), Action: "unlock_pin"})
		case sim.Status == "SIM PUK":
			add(Check{ID: "sim", Title: "SIM", Status: CheckFail, Detail: S("The SIM is blocked (PUK).", "SIM terblokir (PUK)."),
				Fix: S("Enter the PUK code from your operator.", "Masukkan kode PUK dari operator."), Action: "enter_puk"})
		default:
			fix := S("Insert the SIM properly, move it to the other slot, or enable an eSIM profile.",
				"Pasang SIM dengan benar, pindah ke slot lain, atau aktifkan profil eSIM.")
			add(Check{ID: "sim", Title: "SIM", Status: CheckFail, Detail: describeSIM(sim.Status) + ".", Fix: fix, Action: "sim_menu"})
		}
		if sl := s.Slots; sl != nil {
			var parts []string
			for _, in := range sl.List {
				p := sl.SlotLabel(in.Index)
				if in.Active {
					p += S(" (active)", " (aktif)")
				}
				parts = append(parts, p)
			}
			if len(parts) > 0 {
				add(Check{ID: "slot", Title: S("SIM slots", "Slot SIM"), Status: CheckInfo, Detail: strings.Join(parts, "; ") + "."})
			}
		}
		if es := s.ESIM; es != nil && es.Available {
			c := Check{ID: "esim", Title: "eSIM", Status: CheckOK,
				Detail: F("%d profiles, enabled: %s.", "%d profil, aktif: %s.", es.Profiles, nz(es.Active, S("none", "tidak ada")))}
			if es.Notifications > 0 {
				c.Status, c.Detail = CheckInfo, c.Detail+F(" %d operator notifications pending.", " %d notifikasi operator tertunda.", es.Notifications)
				c.Fix, c.Action = S("Send the eSIM notifications to the operator.", "Kirim notifikasi eSIM ke operator."), "esim_notifications"
			}
			add(c)
		}

		// network registration & signal
		reg := s.Signal.Registration
		netTitle := S("Network", "Jaringan")
		switch {
		case !sim.Ready:
			add(Check{ID: "registration", Title: netTitle, Status: CheckSkip, Detail: S("Waiting for the SIM.", "Menunggu SIM.")})
		case reg.State == "denied":
			add(Check{ID: "registration", Title: netTitle, Status: CheckFail, Detail: S("The network denied the registration.", "Pendaftaran ditolak jaringan."),
				Fix: S("Ask your operator whether the card is active/blocked, or choose automatic operator selection.",
					"Periksa masa aktif/blokir kartu ke operator, atau pilih operator otomatis.")})
		case reg.Registered:
			d := S("Registered on ", "Terdaftar di ") + nz(s.Operator.Serving, s.Signal.Operator)
			if s.Signal.Tech != "" {
				d += " (" + s.Signal.Tech + ")"
			}
			st := CheckOK
			fix := ""
			if reg.Roaming {
				d += ", roaming"
				if !cfg.Roaming {
					st, fix = CheckWarn, S("Data roaming is turned off in the settings.", "Data roaming dinonaktifkan di pengaturan.")
				}
			}
			add(Check{ID: "registration", Title: netTitle, Status: st, Detail: d + ".", Fix: fix})
		default:
			add(Check{ID: "registration", Title: netTitle, Status: CheckWarn,
				Detail: S("Not registered yet (", "Belum terdaftar (") + nz(reg.State, S("searching", "mencari")) + ").",
				Fix: S("Wait a moment; if it takes long, move the modem to a spot with better signal or restart the radio.",
					"Tunggu sebentar; bila lama, pindahkan modem ke tempat bersinyal lebih baik atau restart radio."), Action: "restart_radio"})
		}
		if sim.Ready && s.Signal.Score > 0 {
			st := CheckOK
			fix := ""
			if s.Signal.Score < cfg.SignalWarnScore {
				st, fix = CheckWarn, S("Move the modem near a window/open area, use a USB extension cable, or try another mode/band.",
					"Dekatkan modem ke jendela/area terbuka, gunakan kabel USB ekstensi, atau coba mode/band lain.")
			}
			d := F("Score %d/100 (%s)", "Skor %d/100 (%s)", s.Signal.Score, modem.QualityText(s.Signal.Quality))
			if c := s.Signal.Serving; c != nil {
				if c.RSRP != nil {
					d += ", RSRP " + num(*c.RSRP, 0) + " dBm"
				}
				if c.SINR != nil {
					d += ", SINR " + num(*c.SINR, 1) + " dB"
				}
				if c.Band != "" {
					d += ", " + c.Band
				}
			}
			add(Check{ID: "signal", Title: S("Signal", "Sinyal"), Status: st, Detail: d + ".", Fix: fix})
		}

		// data context
		pdpTitle := S("Modem data connection", "Koneksi data modem")
		switch {
		case s.PDP.Active && s.PDP.IP != "":
			add(Check{ID: "pdp", Title: pdpTitle, Status: CheckOK,
				Detail: F("Active, IP %s (APN %s).", "Aktif, IP %s (APN %s).", s.PDP.IP, nz(s.PDP.APN, s.Operator.APN))})
		case sim.Ready && reg.Registered:
			c := Check{ID: "pdp", Title: pdpTitle, Status: CheckWarn, Detail: S("No data connection yet.", "Belum ada koneksi data."),
				Action: "connect", Fix: S("Connect.", "Sambungkan.")}
			if e.userDisconnected.Load() {
				c.Status, c.Detail = CheckInfo, S("Disconnected by the user.", "Diputus oleh pengguna.")
			}
			if s.Usage.Blocked {
				c.Detail, c.Fix, c.Action = S("Blocked because the data limit was reached.", "Diblokir karena batas kuota tercapai."),
					S("Raise the limit or choose Continue.", "Naikkan batas atau pilih Lanjutkan."), "usage_override"
			}
			add(c)
		}
	}

	// Windows networking
	ads, _ := device.Adapters()
	vpns := device.VPNs(ads)
	for _, a := range ads {
		for _, d := range a.DNS {
			if strings.HasPrefix(d, "127.0.2.") && len(vpns) == 0 {
				vpns = append(vpns, "Cloudflare WARP")
			}
		}
	}
	if s.PDP.Active && s.PDP.IP != "" {
		var mine *device.Adapter
		for i := range ads {
			if strings.EqualFold(ads[i].GUID, s.Device.AdapterGUID) {
				mine = &ads[i]
			}
		}
		adTitle := S("Windows network adapter", "Adapter jaringan Windows")
		switch {
		case mine == nil:
			add(Check{ID: "adapter", Title: adTitle, Status: CheckFail, Detail: S("The modem's RNDIS adapter was not found.", "Adapter RNDIS modem tidak ditemukan."),
				Fix: S("Restart the modem's USB device.", "Mulai ulang perangkat USB milik modem."), Action: "reset_usb"})
		default:
			has := false
			for _, a := range mine.IPv4 {
				has = has || strings.HasPrefix(a, s.PDP.IP+"/")
			}
			if has {
				add(Check{ID: "adapter", Title: adTitle, Status: CheckOK, Detail: F("%s uses IP %s.", "%s memakai IP %s.", mine.Alias, s.PDP.IP)})
			} else {
				add(Check{ID: "adapter", Title: adTitle, Status: CheckFail,
					Detail: F("The adapter's IP does not match the modem's IP (%s).", "IP adapter tidak sama dengan IP modem (%s).", strings.Join(mine.IPv4, ", ")),
					Fix:    S("Reconnect to set up the adapter again.", "Sambung ulang untuk mengatur ulang adapter."), Action: "reconnect"})
			}
		}
		if routes, err := device.DefaultRoutes(); err == nil && len(routes) > 0 {
			idx := uint32(0)
			if mine != nil {
				idx = mine.IfIndex
			}
			via, first, _ := pickRoute(routes, idx)
			routeTitle := S("Windows internet route", "Rute internet Windows")
			viaModem, onlyVPN := false, true
			for _, r := range routes {
				viaModem = viaModem || (mine != nil && r.IfIndex == mine.IfIndex)
				onlyVPN = onlyVPN && r.Tunnel
			}
			switch {
			case first:
				d := S("Windows reaches the internet through the modem.", "Internet Windows lewat modem.")
				if routes[0].Tunnel {
					d = F("Windows reaches the internet through the VPN %s, which runs over the modem.", "Internet Windows lewat VPN %s, yang berjalan di atas modem.", routes[0].Alias)
				}
				add(Check{ID: "route", Title: routeTitle, Status: CheckOK, Detail: d})
			case onlyVPN: // it removed the other default routes while it is on
				add(Check{ID: "route", Title: routeTitle, Status: CheckInfo,
					Detail: F("Windows reaches the internet through the VPN %s, which hides the network below it.", "Internet Windows lewat VPN %s, yang menutupi jaringan di bawahnya.", routes[0].Alias)})
			default:
				d := F("Windows currently reaches the internet through %s; the modem stands by as a backup.",
					"Internet Windows saat ini lewat %s; modem siap sebagai cadangan.", via)
				st := CheckInfo
				fix, act := "", ""
				if !viaModem {
					st, d, fix, act = CheckWarn, S("There is no default route through the modem.", "Tidak ada rute default lewat modem."), S("Reconnect.", "Sambung ulang."), "reconnect"
				} else if cfg.RoutePriority == "modem" {
					st, fix = CheckWarn, S("The modem is set as the priority but another route is preferred — reconnect to apply it.",
						"Prioritas modem diatur tetapi rute lain lebih diutamakan — sambung ulang untuk menerapkan.")
					act = "reconnect"
				}
				add(Check{ID: "route", Title: routeTitle, Status: st, Detail: d, Fix: fix, Action: act})
			}
		}
		// DNS & internet through the modem only
		dns := s.Net.DNS
		if len(dns) == 0 {
			dns = s.PDP.DNS
		}
		if len(dns) > 0 {
			ctx2, cancel := context.WithTimeout(ctx, 6*time.Second)
			p := netcfg.DNSProbe(ctx2, s.PDP.IP, dns[0], "www.google.com", 4*time.Second)
			cancel()
			dnsTitle := S("DNS through the modem", "DNS lewat modem")
			switch {
			case p.OK:
				add(Check{ID: "dns", Title: dnsTitle, Status: CheckOK, Detail: F("%s answered in %.0f ms.", "%s menjawab dalam %.0f ms.", dns[0], p.LatencyMs)})
			case p.Blocked:
				add(Check{ID: "dns", Title: dnsTitle, Status: CheckInfo,
					Detail: dns[0] + S(": blocked by a VPN/firewall on this computer (not a modem problem).", ": diblokir VPN/firewall di komputer ini (bukan masalah modem).")})
			case len(vpns) > 0:
				add(Check{ID: "dns", Title: dnsTitle, Status: CheckInfo,
					Detail: F("%s gave no direct answer while the VPN %s is active. That is usually the VPN's doing, not a modem problem.",
						"%s tidak menjawab langsung selama VPN %s aktif. Itu biasanya ulah VPN, bukan masalah modem.", dns[0], strings.Join(vpns, ", "))})
			default:
				add(Check{ID: "dns", Title: dnsTitle, Status: CheckWarn, Detail: dns[0] + ": " + p.Error,
					Fix: S("Use a custom DNS (e.g. 1.1.1.1) in Settings → Network.", "Gunakan DNS kustom (mis. 1.1.1.1) di Pengaturan → Jaringan.")})
			}
		}
		ctx3, cancel := context.WithTimeout(ctx, 20*time.Second)
		via, viaModem, _ := routeInfo(s.Net.IfIndex)
		chk := netcfg.CheckInternet(ctx3, s.PDP.IP, cfg.PingTargets, s.PDP.DNS, modemPath(s.Net.IfIndex, viaModem), 5*time.Second)
		cancel()
		blockedNote := S(" A direct test through the modem is blocked by a VPN/firewall on this computer (e.g. Cloudflare WARP) — that is normal and not a modem problem.",
			" Uji langsung lewat modem diblokir VPN/firewall di komputer ini (mis. Cloudflare WARP) — itu normal dan bukan masalah modem.")
		netTitle := S("Internet through the modem", "Internet lewat modem")
		switch {
		case chk.OK && chk.Via == "modem":
			add(Check{ID: "internet", Title: netTitle, Status: CheckOK, Detail: F("Connected, latency %.0f ms.", "Terhubung, latensi %.0f ms.", chk.Latency)})
		case chk.OK && chk.Via == "dns":
			add(Check{ID: "internet", Title: netTitle, Status: CheckOK,
				Detail: F("The modem passes data: the operator's DNS answered in %.0f ms.", "Modem meneruskan data: DNS operator menjawab dalam %.0f ms.", chk.Latency) + blockedNote})
		case chk.OK && chk.Known:
			add(Check{ID: "internet", Title: netTitle, Status: CheckOK,
				Detail: F("Windows internet runs through the modem, latency %.0f ms.", "Internet Windows berjalan lewat modem, latensi %.0f ms.", chk.Latency) + blockedNote})
		case !chk.Known:
			d := S("The modem path cannot be tested because a VPN/firewall blocks it", "Jalur modem tidak dapat diuji karena VPN/firewall memblokirnya")
			if chk.OK && via != "" {
				d += S("; Windows internet runs through ", "; internet Windows berjalan lewat ") + via
			}
			add(Check{ID: "internet", Title: netTitle, Status: CheckInfo, Detail: d + "."})
		default:
			var errs []string
			for _, p := range chk.Probes {
				errs = append(errs, p.Target+": "+p.Error)
			}
			add(Check{ID: "internet", Title: netTitle, Status: CheckFail,
				Detail: S("No answer (", "Tidak ada jawaban (") + strings.Join(errs, "; ") + ").",
				Fix:    S("Check your data quota with the operator (for example by USSD), then reconnect.", "Periksa kuota data Anda di operator (misalnya lewat USSD), lalu sambung ulang."), Action: "reconnect"})
		}
	}

	// VPN / WARP
	if len(vpns) > 0 {
		add(Check{ID: "vpn", Title: "VPN", Status: CheckInfo,
			Detail: F("VPN active: %s. Windows traffic and DNS go through the VPN; speed and latency can differ.",
				"VPN aktif: %s. Lalu lintas dan DNS Windows melewati VPN; kecepatan & latensi dapat berbeda.", strings.Join(vpns, ", "))})
	}

	// quota
	if cfg.Plan.Enabled {
		u := s.Usage
		c := Check{ID: "quota", Title: S("Data quota", "Kuota data"), Status: CheckOK, Detail: nz(u.Message, S("Usage is within the limit.", "Pemakaian dalam batas."))}
		switch u.Level {
		case "warn", "critical":
			c.Status = CheckWarn
		case "exceeded":
			c.Status = CheckWarn
			if u.Blocked {
				c.Status, c.Fix, c.Action = CheckFail, S("Raise the plan limit or choose Continue for this cycle.", "Naikkan batas paket atau pilih Lanjutkan untuk siklus ini."), "usage_override"
			}
		}
		add(c)
	}

	d := Diagnosis{Lang: i18n.Lang(), Time: time.Now(), Status: CheckOK, Checks: cs}
	for _, c := range cs {
		if c.Status == CheckFail {
			d.Status = CheckFail
			if d.Summary == "" {
				d.Summary = c.Title + ": " + c.Detail
				if c.Fix != "" {
					d.Summary += " " + c.Fix
				}
			}
		}
	}
	if d.Status != CheckFail {
		for _, c := range cs {
			if c.Status == CheckWarn {
				d.Status = CheckWarn
				if d.Summary == "" {
					d.Summary = c.Title + ": " + c.Detail
				}
			}
		}
	}
	if d.Summary == "" {
		d.Summary = S("All checks are normal.", "Semua pemeriksaan normal.")
		if d.Status == CheckOK {
			e.unlockAch("diag_clean", time.Time{}, true)
		}
	}
	return d
}

// StopLegacyScripts terminates running copies of the original scripts.
func (e *Engine) StopLegacyScripts() (int, error) {
	l := FindLegacy()
	if len(l) == 0 {
		return 0, nil
	}
	err := StopLegacy(l)
	e.poke(e.wake)
	return len(l), err
}
