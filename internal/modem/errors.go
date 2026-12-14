package modem

import (
	"errors"
	"strings"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/at"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/i18n"
)

// ErrorHelp is a human explanation of a modem error with a suggested fix,
// rendered in the language active when the error is explained.
type ErrorHelp struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Hint    string `json:"hint"`
	Kind    string `json:"kind"` // sim, network, apn, sms, device, unknown
}

// errorText is a table entry kept in both languages.
type errorText struct {
	msg, hint i18n.Text
	kind      string
}

func (t errorText) help(lang string, code int) ErrorHelp {
	return ErrorHelp{Code: code, Message: t.msg.In(lang), Hint: t.hint.In(lang), Kind: t.kind}
}

func et(msgEN, msgID, hintEN, hintID, kind string) errorText {
	return errorText{i18n.T(msgEN, msgID), i18n.T(hintEN, hintID), kind}
}

var cmeByCode = map[int]errorText{
	3: et("Operation not allowed in the modem's current state", "Operasi tidak diizinkan pada kondisi modem saat ini",
		"Wait until the modem is ready or restart the modem's radio.", "Tunggu modem siap atau mulai ulang radio modem.", "device"),
	4: et("Command not supported by the modem firmware", "Perintah tidak didukung firmware modem",
		"This feature is not available in your modem's firmware.", "Fitur ini tidak tersedia pada firmware modem Anda.", "device"),
	10: et("No SIM card inserted", "SIM card tidak terpasang",
		"Make sure the SIM/eSIM is inserted and active, then unplug and replug the modem.", "Pastikan SIM/eSIM terpasang dan aktif, lalu cabut-pasang modem.", "sim"),
	11: et("The SIM needs its PIN", "SIM membutuhkan PIN",
		"Enter the SIM PIN on the SIM & eSIM page.", "Masukkan PIN SIM di halaman SIM & eSIM.", "sim"),
	12: et("The SIM is PUK-locked", "SIM terkunci PUK",
		"Enter the PUK code from your operator, then choose a new PIN.", "Masukkan kode PUK dari operator, lalu buat PIN baru.", "sim"),
	13: et("SIM failure / cannot be read", "SIM rusak / gagal dibaca",
		"Clean the SIM contacts or get a replacement SIM from your operator.", "Bersihkan kontak SIM atau ganti SIM baru di gerai operator.", "sim"),
	14: et("The SIM is busy", "SIM sedang sibuk",
		"Wait a few seconds; the app retries automatically.", "Tunggu beberapa detik, aplikasi akan mencoba lagi otomatis.", "sim"),
	15: et("Wrong SIM", "SIM tidak cocok",
		"Use a SIM that the modem's network supports.", "Gunakan SIM yang didukung jaringan modem.", "sim"),
	16: et("Incorrect PIN/password", "PIN/password salah",
		"Check the PIN again. Careful: 3 wrong attempts lock the SIM (PUK).", "Periksa kembali PIN. Hati-hati: 3 kali salah akan mengunci SIM (PUK).", "sim"),
	17: et("PIN2 required", "Membutuhkan PIN2", "", "", "sim"),
	18: et("PUK2 required", "Membutuhkan PUK2", "", "", "sim"),
	20: et("Memory full", "Memori penuh",
		"Delete some SMS to free up memory.", "Hapus beberapa SMS untuk mengosongkan memori.", "sms"),
	21: et("Invalid memory index", "Indeks memori tidak valid", "", "", "sms"),
	22: et("Not found", "Data tidak ditemukan", "", "", "sms"),
	30: et("No network service", "Tidak ada layanan jaringan",
		"Check the signal; move the modem near a window or restart the radio.", "Periksa sinyal, coba pindahkan modem ke dekat jendela atau mulai ulang radio.", "network"),
	31: et("Network timeout", "Waktu tunggu jaringan habis",
		"The network is slow to answer; the app will try again.", "Jaringan lambat merespons; aplikasi akan mencoba ulang.", "network"),
	32: et("The network allows emergency calls only", "Jaringan hanya mengizinkan panggilan darurat",
		"The SIM is not registered on the network. Check that the card is still active.", "SIM belum terdaftar di jaringan. Periksa masa aktif kartu.", "network"),
	100: et("Unknown error", "Kesalahan tidak diketahui",
		"Try again; if it keeps happening, restart the modem.", "Coba ulangi; bila berulang, mulai ulang modem.", "unknown"),
	103: et("SIM rejected by the network (Illegal MS)", "SIM ditolak jaringan (Illegal MS)",
		"The card is blocked or expired. Contact your operator.", "Kartu diblokir/kadaluarsa. Hubungi operator.", "network"),
	106: et("Device rejected by the network (Illegal ME)", "Perangkat ditolak jaringan (Illegal ME)",
		"The IMEI may be blocked. Contact your operator.", "IMEI mungkin diblokir. Hubungi operator.", "network"),
	107: et("Data service not allowed for this SIM", "Layanan data tidak diizinkan untuk SIM ini",
		"Activate the data service / internet package with your operator.", "Aktifkan layanan data/paket internet di operator.", "apn"),
	111: et("Network (PLMN) not allowed", "Jaringan (PLMN) tidak diizinkan",
		"Choose automatic operator selection in the network settings.", "Pilih operator otomatis di pengaturan jaringan.", "network"),
	112: et("Location area not allowed", "Area lokasi tidak diizinkan", "", "", "network"),
	113: et("Roaming not allowed in this area", "Roaming tidak diizinkan di area ini", "", "", "network"),
	132: et("Service option not supported", "Opsi layanan tidak didukung",
		"Check the APN and the PDP type (IPv4/IPv6).", "Periksa APN dan tipe PDP (IPv4/IPv6).", "apn"),
	133: et("Service not subscribed (wrong APN or the data package ran out)", "Layanan tidak berlangganan (APN salah atau paket data habis)",
		"Check the APN, then check your quota/package with the operator's service.", "Periksa APN, lalu cek kuota/paket melalui layanan operator.", "apn"),
	134: et("Service temporarily out of order", "Layanan sementara gangguan",
		"A problem on the operator's side; the app will try again.", "Gangguan di sisi operator; aplikasi akan mencoba ulang.", "network"),
	148: et("Unspecified data (GPRS) error", "Kesalahan data (GPRS) tidak spesifik",
		"Restart the modem's radio; if it keeps happening, check the APN.", "Mulai ulang radio modem; bila berulang periksa APN.", "apn"),
	149: et("APN authentication failed", "Otentikasi APN gagal",
		"Check the APN username/password in the network settings.", "Periksa username/password APN di pengaturan jaringan.", "apn"),
	150: et("Invalid mobile class", "Kelas perangkat tidak valid", "", "", "device"),
}

var cmsByCode = map[int]errorText{
	300: et("Modem failure during SMS", "Kegagalan modem saat SMS", "", "", "sms"),
	302: et("SMS operation not allowed", "Operasi SMS tidak diizinkan", "", "", "sms"),
	303: et("SMS operation not supported", "Operasi SMS tidak didukung", "", "", "sms"),
	304: et("Invalid PDU parameter", "Parameter PDU tidak valid", "", "", "sms"),
	310: et("No SIM inserted", "SIM tidak terpasang", "", "", "sim"),
	311: et("The SIM needs its PIN", "SIM membutuhkan PIN", "", "", "sim"),
	313: et("The SIM cannot be read", "SIM gagal dibaca", "", "", "sim"),
	314: et("The SIM is busy", "SIM sibuk", "", "", "sim"),
	320: et("SMS memory failure", "Kegagalan memori SMS", "", "", "sms"),
	321: et("Invalid SMS index", "Indeks SMS tidak valid", "", "", "sms"),
	322: et("SMS memory full", "Memori SMS penuh", "Delete some SMS.", "Hapus beberapa SMS.", "sms"),
	330: et("SMS centre (SMSC) number unknown", "Nomor pusat SMS (SMSC) tidak diketahui",
		"Set the operator's SMSC number.", "Atur nomor SMSC operator.", "sms"),
	331: et("No network service for SMS", "Tidak ada layanan jaringan untuk SMS", "", "", "network"),
	332: et("SMS network timeout", "Waktu tunggu jaringan SMS habis", "", "", "network"),
	500: et("Unknown SMS error", "Kesalahan SMS tidak diketahui", "", "", "sms"),
}

var cmeByText = []struct {
	match string
	code  int
}{
	{"sim not inserted", 10}, {"sim pin required", 11}, {"sim puk required", 12}, {"sim failure", 13},
	{"sim busy", 14}, {"sim wrong", 15}, {"incorrect password", 16}, {"memory full", 20}, {"invalid index", 21},
	{"not found", 22}, {"no network service", 30}, {"network timeout", 31}, {"emergency calls only", 32},
	{"illegal ms", 103}, {"illegal me", 106}, {"gprs services not allowed", 107}, {"plmn not allowed", 111},
	{"location area not allowed", 112}, {"roaming not allowed", 113}, {"service option not supported", 132},
	{"not subscribed", 133}, {"temporarily out of order", 134}, {"unspecified gprs error", 148},
	{"authentication failure", 149}, {"operation not allowed", 3}, {"operation not supported", 4},
}

// ExplainError converts an AT error into a human explanation in the active
// language.
func ExplainError(err error) ErrorHelp { return ExplainErrorIn(i18n.Lang(), err) }

// ExplainErrorIn converts an AT error into a human explanation in lang.
func ExplainErrorIn(lang string, err error) ErrorHelp {
	if err == nil {
		return ErrorHelp{}
	}
	if errors.Is(err, at.ErrTimeout) {
		return et("The modem is not responding", "Modem tidak merespons",
			"The app reopens the port; if it keeps happening, unplug and replug the modem.", "Aplikasi akan membuka ulang port; bila berulang, cabut-pasang modem.", "device").help(lang, -1)
	}
	if errors.Is(err, at.ErrClosed) {
		return et("The connection to the modem was lost", "Koneksi ke modem terputus",
			"The modem was unplugged or reset. Waiting for it to be detected again.", "Modem dicabut atau direset. Menunggu modem terdeteksi kembali.", "device").help(lang, -1)
	}
	var ae *at.Error
	if !errors.As(err, &ae) {
		return ErrorHelp{Code: -1, Message: i18n.ErrorIn(lang, err), Kind: "unknown"}
	}
	final := strings.ToUpper(ae.Final)
	code := ae.Code()
	if strings.HasPrefix(final, "+CMS ERROR") {
		if h, ok := cmsByCode[code]; ok {
			return h.help(lang, code)
		}
		return ErrorHelp{Code: code, Message: i18n.T("SMS error: ", "Kesalahan SMS: ").In(lang) + ae.Detail(), Kind: "sms"}
	}
	if code >= 0 {
		if h, ok := cmeByCode[code]; ok {
			return h.help(lang, code)
		}
	}
	low := strings.ToLower(ae.Detail())
	for _, m := range cmeByText {
		if strings.Contains(low, m.match) {
			return cmeByCode[m.code].help(lang, m.code)
		}
	}
	if final == "ERROR" {
		return et("The modem rejected the command (ERROR)", "Perintah ditolak modem (ERROR)",
			"Unsupported parameter, or the modem is not ready yet.", "Parameter tidak didukung atau modem belum siap.", "device").help(lang, -1)
	}
	return ErrorHelp{Code: code, Message: ae.Detail(), Kind: "unknown"}
}
