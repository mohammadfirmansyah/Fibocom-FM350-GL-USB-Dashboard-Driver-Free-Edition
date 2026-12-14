package setup

import (
	"strings"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/appinfo"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/driverpkg"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/i18n"
)

// The setup assistant is a conversation driven by answer buttons: every
// button carries a fixed choice id, so what the user picks never depends on
// how its label is worded or on the language the screen shows.

// Choice is one answer button.
type Choice struct {
	ID      string `json:"id"`
	Label   string `json:"label"`
	Primary bool   `json:"primary,omitempty"` // the main action (install, start the service)
}

// Reply is the setup assistant's answer: its text, the follow-up choices
// that fit it, and the complete question menu.
type Reply struct {
	Text    string   `json:"text"`
	Choices []Choice `json:"choices"`
	Menu    []Choice `json:"menu"`
	Action  string   `json:"action,omitempty"` // install | start_service
}

// Choice ids.
const (
	ChoiceGreeting  = ""
	ChoiceInstall   = "install"
	ChoiceStart     = "start_service"
	ChoiceRecheck   = "recheck"
	ChoiceWhat      = "what"
	ChoiceService   = "service"
	ChoiceSafe      = "safe"
	ChoiceInternet  = "internet"
	ChoiceTime      = "time"
	ChoiceAdmin     = "admin"
	ChoiceModem     = "modem"
	ChoiceDriver    = "driver"
	ChoiceSIM       = "sim"
	ChoiceSmartAI   = "smart_ai"
	ChoiceScripts   = "scripts"
	ChoiceUninstall = "uninstall"
	ChoiceWhyNot    = "why_not"
)

// ErrUnknownChoice is returned for a choice id the assistant does not know.
var ErrUnknownChoice = i18n.Err("unknown question", "pertanyaan tidak dikenal")

// topic is one question of the menu.
type topic struct {
	id     string
	label  func(p PreflightReport) i18n.Text
	shown  func(p PreflightReport) bool // nil: always in the menu
	answer func(p PreflightReport) Reply
}

func fixed(t i18n.Text) func(PreflightReport) i18n.Text {
	return func(PreflightReport) i18n.Text { return t }
}

func installLabel(p PreflightReport) i18n.Text {
	switch p.Mode {
	case "upgrade":
		return i18n.T("Update now", "Perbarui sekarang")
	case "reinstall":
		return i18n.T("Reinstall", "Pasang ulang")
	case "downgrade":
		return i18n.T("Install this version", "Pasang versi ini")
	}
	return i18n.T("Install now", "Pasang sekarang")
}

func serviceStopped(p PreflightReport) bool { return p.State.Installed && !p.State.ServiceRunning }

var topics []topic

func init() {
	topics = []topic{
		{id: ChoiceWhat, label: fixed(i18n.T("What gets installed?", "Apa saja yang dipasang?")), answer: answerWhat},
		{id: ChoiceService, label: fixed(i18n.T("What does the service do?", "Apa fungsi layanannya?")), answer: answerService},
		{id: ChoiceSafe, label: fixed(i18n.T("Is it safe and private?", "Apakah aman dan privat?")), answer: answerSafe},
		{id: ChoiceInternet, label: fixed(i18n.T("Do I need the internet?", "Perlu internet?")), answer: answerInternet},
		{id: ChoiceTime, label: fixed(i18n.T("How long does it take?", "Berapa lama prosesnya?")), answer: answerTime},
		{id: ChoiceAdmin, label: fixed(i18n.T("Why are administrator rights needed?", "Kenapa perlu izin administrator?")), answer: answerAdmin},
		{id: ChoiceModem, label: func(p PreflightReport) i18n.Text {
			if p.Device.Present {
				return i18n.T("Is my modem detected?", "Apakah modem terdeteksi?")
			}
			return i18n.T("The modem is not detected", "Modem belum terdeteksi")
		}, answer: answerModem},
		{id: ChoiceDriver, label: fixed(i18n.T("About the modem driver", "Tentang driver modem")), answer: answerDriver},
		{id: ChoiceSIM, label: fixed(i18n.T("SIM & eSIM support", "Dukungan SIM & eSIM")), answer: answerSIM},
		{id: ChoiceSmartAI, label: fixed(i18n.T("Smart AI & Claude", "Smart AI & Claude")), answer: answerSmartAI},
		{id: ChoiceScripts, label: fixed(i18n.T("Old Fibocom Connect scripts", "Skrip Fibocom Connect lama")), answer: answerScripts},
		{id: ChoiceUninstall, label: fixed(i18n.T("How do I remove the app later?", "Bagaimana cara menghapus aplikasi?")), answer: answerUninstall},
		{id: ChoiceWhyNot, label: fixed(i18n.T("Why can't it be installed yet?", "Kenapa belum bisa dipasang?")),
			shown: func(p PreflightReport) bool { return !p.Ready }, answer: answerWhyNot},
		{id: ChoiceRecheck, label: fixed(i18n.T("Check my computer again", "Periksa ulang komputer")), answer: Greeting},
	}
}

// actions are the choices that do something rather than explain.
func installChoice(p PreflightReport) Choice {
	return Choice{ID: ChoiceInstall, Label: installLabel(p).String(), Primary: true}
}
func startChoice() Choice {
	return Choice{ID: ChoiceStart, Label: i18n.S("Start the installed service", "Jalankan layanan yang terpasang"), Primary: true}
}

func findTopic(id string) *topic {
	for i := range topics {
		if topics[i].id == id {
			return &topics[i]
		}
	}
	return nil
}

// choices renders the listed choices in the active language: the main
// action first (when it can run), then the questions that are shown.
func choices(p PreflightReport, withAction bool, ids ...string) []Choice {
	out := []Choice{}
	if withAction && serviceStopped(p) {
		out = append(out, startChoice())
	}
	if withAction && p.Ready {
		out = append(out, installChoice(p))
	}
	for _, id := range ids {
		if t := findTopic(id); t != nil && (t.shown == nil || t.shown(p)) {
			out = append(out, Choice{ID: t.id, Label: t.label(p).String()})
		}
	}
	return out
}

// Menu is the complete question list for the current state of the computer.
func Menu(p PreflightReport) []Choice {
	ids := make([]string, 0, len(topics))
	for _, t := range topics {
		ids = append(ids, t.id)
	}
	return choices(p, true, ids...)
}

// Answer replies to a choice. An empty choice opens the conversation.
func Answer(id string, p PreflightReport) (Reply, error) {
	var r Reply
	switch id = strings.TrimSpace(id); id {
	case ChoiceGreeting:
		r = Greeting(p)
	case ChoiceInstall:
		r = answerInstall(p)
	case ChoiceStart:
		r = answerStart(p)
	default:
		t := findTopic(id)
		if t == nil {
			return Reply{}, ErrUnknownChoice
		}
		r = t.answer(p)
	}
	if r.Choices == nil {
		r.Choices = []Choice{}
	}
	r.Menu = Menu(p)
	return r, nil
}

func answerInstall(p PreflightReport) Reply {
	if !p.Ready {
		return Reply{Text: i18n.F("The installation cannot continue yet: %s.", "Pemasangan belum bisa dilanjutkan: %s.", blockers(p)),
			Choices: choices(p, false, ChoiceWhyNot, ChoiceRecheck)}
	}
	return Reply{Text: i18n.S("Ready! Windows will show an administrator permission prompt (UAC) — choose **Yes**. After that everything runs automatically for about a minute, and I'll report every step here.",
		"Siap! Windows akan menampilkan permintaan izin administrator (UAC) — pilih **Ya**. Setelah itu semuanya berjalan otomatis sekitar satu menit, dan saya laporkan setiap langkahnya di sini."),
		Action: "install"}
}

func answerStart(p PreflightReport) Reply {
	if !serviceStopped(p) {
		if p.State.ServiceRunning {
			return Reply{Text: i18n.S("The service is already running.", "Layanan sudah berjalan."), Choices: choices(p, true, ChoiceService)}
		}
		return Reply{Text: i18n.S("The app is not installed yet, so there is no service to start. Install it first.",
			"Aplikasi belum terpasang, jadi belum ada layanan yang bisa dijalankan. Pasang lebih dulu."), Choices: choices(p, true, ChoiceWhat)}
	}
	return Reply{Text: i18n.S("The service is installed but stopped. I'm starting it now — no administrator rights needed.",
		"Layanan sudah terpasang tetapi berhenti. Saya jalankan sekarang — tidak perlu izin administrator."), Action: "start_service"}
}

func answerWhat(p PreflightReport) Reply {
	return Reply{Text: i18n.F("What will be installed:\n"+
		"1. **The app** in `%s` (a single file with every library built in).\n"+
		"2. **A Windows service** (SYSTEM account, starts automatically, recovers by itself if it fails) — it connects the modem from the moment Windows starts.\n"+
		"3. **The modem driver** MediaTek USB Port %s (included, nothing to download).\n"+
		"4. **A Start Menu shortcut**, the tray icon at sign-in, and a desktop shortcut (optional).\n"+
		"5. **An Apps & features entry** to remove everything cleanly at any time.\n\n"+
		"Data (settings, usage history, SMS) is kept in `%s`. No other programs are installed.",
		"Yang akan dipasang:\n"+
			"1. **Aplikasi** di `%s` (satu berkas, semua pustaka sudah tertanam).\n"+
			"2. **Layanan Windows** (akun SYSTEM, mulai otomatis, pulih sendiri bila gagal) — menyambungkan modem sejak Windows menyala.\n"+
			"3. **Driver modem** MediaTek USB Port %s (disertakan, tidak perlu unduh).\n"+
			"4. **Pintasan Start Menu**, ikon tray saat masuk Windows, dan pintasan desktop (opsional).\n"+
			"5. **Entri Apps & features** untuk menghapus dengan bersih kapan saja.\n\n"+
			"Data (pengaturan, riwayat pemakaian, SMS) disimpan di `%s`. Tidak ada program lain yang ikut terpasang.",
		appinfo.InstallDir(), driverpkg.Version, appinfo.DataDir()),
		Choices: choices(p, true, ChoiceSafe, ChoiceInternet)}
}

func answerService(p PreflightReport) Reply {
	t := i18n.F("The Windows service **%s** is the heart of the app: it runs from the moment Windows starts (before you sign in), connects the modem automatically, counts your data usage, watches the signal and restores the connection when it drops. The dashboard window and the tray icon only display it — closing them does not cut the internet.",
		"Layanan Windows **%s** adalah inti aplikasi: berjalan sejak Windows menyala (sebelum login), menyambungkan modem otomatis, menghitung pemakaian data, memantau sinyal dan memulihkan koneksi bila putus. Jendela dasbor dan ikon tray hanyalah tampilannya — menutupnya tidak memutus internet.",
		appinfo.ServiceDisplayName)
	if serviceStopped(p) {
		t += i18n.S("\n\nOn this computer the service is installed but stopped — choose **Start the installed service** to run it again.",
			"\n\nDi komputer ini layanan sudah terpasang tetapi berhenti — pilih **Jalankan layanan yang terpasang** untuk menyalakannya lagi.")
	}
	return Reply{Text: t, Choices: choices(p, true, ChoiceWhat, ChoiceSafe)}
}

func answerSafe(p PreflightReport) Reply {
	return Reply{Text: i18n.S("Safe:\n"+
		"• Everything runs **locally** on your computer; there is no telemetry or tracking.\n"+
		"• The dashboard can only be opened from this computer (127.0.0.1), with a random token.\n"+
		"• The APN password, SIM PIN and API key are encrypted by Windows (DPAPI); the settings folder is readable by administrators only.\n"+
		"• Identifiers (IMEI, IMSI, ICCID, EID, phone number) are masked before Smart AI uses them.\n"+
		"• Cloud Smart AI (Claude) is active only when you enter an API key yourself; without one, Smart AI works offline.\n"+
		"• Changing the IMEI is refused because it is against the law.",
		"Aman:\n"+
			"• Semua berjalan **lokal** di komputer Anda; tidak ada telemetri atau pelacakan.\n"+
			"• Dasbor hanya bisa diakses dari komputer ini (127.0.0.1) dengan token acak.\n"+
			"• Kata sandi APN, PIN SIM dan kunci API dienkripsi Windows (DPAPI); folder pengaturan hanya bisa dibaca administrator.\n"+
			"• Identitas (IMEI, IMSI, ICCID, EID, nomor telepon) disamarkan sebelum dipakai Smart AI.\n"+
			"• Smart AI cloud (Claude) hanya aktif bila Anda sendiri memasukkan kunci API; tanpa itu Smart AI bekerja offline.\n"+
			"• Mengubah IMEI ditolak karena melanggar hukum."),
		Choices: choices(p, true, ChoiceWhat, ChoiceSmartAI)}
}

func answerInternet(p PreflightReport) Reply {
	return Reply{Text: i18n.S("The installation **does not need the internet** — every component is already inside the app. When it finishes, the modem is connected automatically with the APN that matches your SIM's operator, and data usage starts being counted.",
		"Pemasangan **tidak memerlukan internet** — semua komponen sudah ada di dalam aplikasi. Setelah selesai, modem langsung disambungkan otomatis memakai APN yang sesuai operator SIM Anda, dan pemakaian data mulai dihitung."),
		Choices: choices(p, true, ChoiceTime, ChoiceWhat)}
}

func answerTime(p PreflightReport) Reply {
	return Reply{Text: i18n.S("About one minute. Installing the driver can take a little longer the first time.",
		"Sekitar satu menit. Pemasangan driver bisa sedikit lebih lama saat pertama kali."), Choices: choices(p, true, ChoiceAdmin)}
}

func answerAdmin(p PreflightReport) Reply {
	return Reply{Text: i18n.S("Administrator rights are needed **once** during installation to: set up the Windows service, install the driver, and allow the service to set the modem adapter's IP address. After that, the dashboard and the tray icon run without administrator rights.",
		"Izin administrator diperlukan **sekali** saat pemasangan untuk: mendaftarkan layanan Windows, memasang driver, dan mengizinkan layanan mengatur alamat IP adaptor modem. Setelah itu dasbor dan ikon tray berjalan tanpa hak administrator."),
		Choices: choices(p, true, ChoiceSafe)}
}

func answerModem(p PreflightReport) Reply {
	if p.Device.Present {
		port := ""
		if p.Device.ATPort != "" {
			port = i18n.F(" (AT port %s)", " (port AT %s)", p.Device.ATPort)
		}
		return Reply{Text: i18n.F("Your modem is already detected on USB%s. Go ahead with the installation.",
			"Modem Anda sudah terdeteksi di USB%s. Silakan lanjutkan pemasangan.", port), Choices: choices(p, true, ChoiceDriver)}
	}
	return Reply{Text: i18n.S("The modem is not visible yet. Try:\n"+
		"1. Plug it straight into a USB 3 (blue) port on the computer; avoid hubs without a power adapter.\n"+
		"2. Wait about 30 seconds — the modem needs time to power up.\n"+
		"3. Change the cable/port if you use an extension cable.\n"+
		"4. Make sure a SIM/eSIM is fitted (not required for detection).\n\n"+
		"You can still install now; the service recognises the modem automatically as soon as it is plugged in and installs its driver if needed.",
		"Modem belum terlihat. Coba:\n"+
			"1. Colokkan langsung ke port USB 3 (biru) komputer, hindari hub tanpa adaptor daya.\n"+
			"2. Tunggu ±30 detik — modem butuh waktu menyala.\n"+
			"3. Ganti kabel/port bila memakai kabel ekstensi.\n"+
			"4. Pastikan SIM/eSIM terpasang (tidak wajib untuk deteksi).\n\n"+
			"Pemasangan tetap bisa dilakukan sekarang; layanan akan mengenali modem otomatis begitu dicolokkan dan memasang drivernya bila perlu."),
		Choices: choices(p, true, ChoiceRecheck, ChoiceDriver)}
}

func answerDriver(p PreflightReport) Reply {
	t := i18n.F("The driver installed is the official MediaTek USB Port %s package for the FM350-GL (it creates the modem's COM ports). It is installed with Windows' own tool (pnputil) and stays installed even if the app is removed, because other apps can use it.",
		"Driver yang dipasang adalah paket resmi MediaTek USB Port %s untuk FM350-GL (membuat port COM milik modem). Driver dipasang dengan alat bawaan Windows (pnputil) dan tetap terpasang walau aplikasi dihapus, karena bisa dipakai aplikasi lain.",
		driverpkg.Version)
	if p.Device.Present && !p.Device.DriverOK {
		t += i18n.S("\n\nThe modem is detected right now but its driver is incomplete — the installation will fix it.",
			"\n\nSaat ini modem terdeteksi tetapi drivernya belum lengkap — pemasangan akan memperbaikinya.")
	}
	return Reply{Text: t, Choices: choices(p, true, ChoiceModem)}
}

func answerSIM(p PreflightReport) Reply {
	return Reply{Text: i18n.S("Once installed, the **SIM & eSIM** tab lets you choose the physical SIM/eSIM slot, unlock the PIN/PUK, and manage eSIM profiles (enable, disable, rename, delete, download a new profile from a QR code or an activation code). Every switch is verified and rolled back automatically if the target SIM cannot be used.",
		"Setelah terpasang, tab **SIM & eSIM** memungkinkan: memilih slot SIM fisik/eSIM, membuka PIN/PUK, serta mengelola profil eSIM (aktifkan, nonaktifkan, beri nama, hapus, unduh profil baru dari kode QR atau kode aktivasi). Setiap perpindahan diverifikasi dan dikembalikan otomatis bila SIM tujuan tidak bisa dipakai."),
		Choices: choices(p, true, ChoiceSmartAI)}
}

func answerSmartAI(p PreflightReport) Reply {
	return Reply{Text: i18n.S("Smart AI works in two modes:\n"+
		"• **Local (offline)** — active right away: you pick questions with buttons, it explains the status and the modem's terms, diagnoses problems and runs fixes with your confirmation. Every topic you discover earns XP.\n"+
		"• **Claude (cloud)** — optional, for deeper free-form answers. Turn it on in **Settings → Smart AI** with an API key from the Claude Console. Modem/SIM identifiers are masked before anything is sent.",
		"Smart AI bekerja dalam dua mode:\n"+
			"• **Lokal (offline)** — langsung aktif: Anda memilih pertanyaan dengan tombol, ia menjelaskan status dan istilah modem, mendiagnosis masalah, dan menjalankan perbaikan dengan konfirmasi Anda. Setiap topik yang dijelajahi menambah XP.\n"+
			"• **Claude (cloud)** — opsional, untuk jawaban bebas yang lebih dalam. Aktifkan di **Pengaturan → Smart AI** dengan kunci API dari Claude Console. Identitas modem/SIM disamarkan sebelum dikirim."),
		Choices: choices(p, true, ChoiceSafe)}
}

func answerScripts(p PreflightReport) Reply {
	t := i18n.S("This app replaces the Fibocom Connect PowerShell scripts. ", "Aplikasi ini menggantikan skrip PowerShell Fibocom Connect. ")
	if len(p.Legacy) > 0 {
		t += i18n.F("%d old scripts are running right now; the installer stops them automatically so they don't fight over the modem's port. ",
			"Saat ini %d skrip lama berjalan; pemasang akan menghentikannya otomatis agar tidak berebut port modem. ", len(p.Legacy))
	}
	t += i18n.S("Once it is installed, the old script folder can be deleted.", "Setelah terpasang, folder skrip lama boleh dihapus.")
	return Reply{Text: t, Choices: choices(p, true, ChoiceWhat)}
}

func answerUninstall(p PreflightReport) Reply {
	return Reply{Text: i18n.F("Remove it at any time via **Settings → Apps → %s → Uninstall**, or from the Settings tab in the dashboard. The service, shortcuts and tray icon are removed cleanly; you can choose to keep or delete the data (settings, usage history, SMS).",
		"Menghapus kapan saja lewat **Settings → Apps → %s → Uninstall**, atau dari tab Pengaturan di dasbor. Layanan, pintasan dan ikon tray dihapus bersih; Anda bisa memilih menyimpan atau menghapus data (pengaturan, riwayat pemakaian, SMS).",
		appinfo.ProductName), Choices: choices(p, true, ChoiceWhat)}
}

func answerWhyNot(p PreflightReport) Reply {
	if !p.Ready {
		return Reply{Text: i18n.F("What's blocking it: %s.", "Yang menghalangi: %s.", blockers(p)), Choices: choices(p, false, ChoiceRecheck)}
	}
	return Reply{Text: i18n.S("Nothing is blocking it — your computer is ready.", "Tidak ada yang menghalangi — komputer Anda siap."),
		Choices: choices(p, true)}
}

func blockers(p PreflightReport) string {
	var out []string
	for _, c := range p.Checks {
		if c.Status == "fail" {
			out = append(out, c.Title+": "+c.Detail)
		}
	}
	if len(out) == 0 {
		return i18n.S("nothing", "tidak ada")
	}
	return strings.Join(out, "; ")
}

// Greeting is the assistant's opening message: who it is, what happens,
// and only the check results that need attention (the full list is on
// screen next to the conversation).
func Greeting(p PreflightReport) Reply {
	var b strings.Builder
	switch p.Mode {
	case "upgrade":
		b.WriteString(i18n.F("Hi! I'm **Smart AI**. Version %s is installed on this computer; I'll update it to **%s**. Your settings, usage history and SMS stay safe.",
			"Halo! Saya **Smart AI**. Versi %s terpasang di komputer ini; saya akan memperbaruinya ke **%s**. Pengaturan, riwayat pemakaian dan SMS tetap aman.",
			p.State.InstalledVersion, appinfo.Version))
	case "reinstall":
		b.WriteString(i18n.S("Hi! I'm **Smart AI**. This app is already installed — I can reinstall it to repair the service, the driver and the shortcuts.",
			"Halo! Saya **Smart AI**. Aplikasi ini sudah terpasang — saya bisa memasang ulang untuk memperbaiki layanan, driver dan pintasan."))
	case "downgrade":
		b.WriteString(i18n.F("Hi! I'm **Smart AI**. A newer version (%s) is already installed; this file is version %s. Install it only if you really want to go back.",
			"Halo! Saya **Smart AI**. Versi yang lebih baru (%s) sudah terpasang; berkas ini versi %s. Pasang hanya bila Anda memang ingin kembali ke versi ini.",
			p.State.InstalledVersion, appinfo.Version))
	default:
		b.WriteString(i18n.S("Hi! I'm **Smart AI**, the guide for your Fibocom FM350-GL modem. I'll install everything: the service that connects the modem automatically from the moment Windows starts, the modem driver, the data usage counter, and this dashboard.",
			"Halo! Saya **Smart AI**, pemandu modem Fibocom FM350-GL Anda. Saya akan memasang semuanya: layanan yang menyambungkan modem otomatis sejak Windows menyala, driver modem, penghitung pemakaian data, dan dasbor ini."))
	}
	var notes []string
	for _, c := range p.Checks {
		if c.Status == "warn" || c.Status == "fail" {
			icon := map[string]string{"warn": "⚠️", "fail": "⛔"}[c.Status]
			notes = append(notes, icon+" **"+c.Title+"** — "+c.Detail)
		}
	}
	if len(notes) > 0 {
		b.WriteString(i18n.S("\n\nThe computer check found:\n", "\n\nPemeriksaan komputer menemukan:\n"))
		b.WriteString(strings.Join(notes, "\n"))
	}
	switch {
	case serviceStopped(p):
		b.WriteString(i18n.S("\n\nThe service is installed but stopped. Choose **Start the installed service**, or reinstall to repair it.",
			"\n\nLayanan sudah terpasang tetapi berhenti. Pilih **Jalankan layanan yang terpasang**, atau pasang ulang untuk memperbaikinya."))
	case p.Ready:
		b.WriteString(i18n.F("\n\nEverything is ready. Choose **%s** and approve the Windows permission prompt — or pick a question below first.",
			"\n\nSemuanya siap. Pilih **%s** lalu setujui permintaan izin Windows — atau pilih pertanyaan di bawah lebih dulu.", installLabel(p).String()))
	default:
		b.WriteString(i18n.F("\n\nThe installation cannot continue yet: %s.", "\n\nPemasangan belum bisa dilanjutkan: %s.", blockers(p)))
	}
	r := Reply{Text: b.String(), Choices: choices(p, true, ChoiceWhat, ChoiceSafe, ChoiceInternet)}
	if !p.Ready {
		r.Choices = choices(p, false, ChoiceWhyNot, ChoiceRecheck)
	}
	return r
}
