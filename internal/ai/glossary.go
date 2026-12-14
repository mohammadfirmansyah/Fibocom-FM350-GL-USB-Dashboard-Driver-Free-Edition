package ai

// The glossary: every technical or foreign term the app shows, explained in
// plain words. Each term is a question of the Smart AI ("Glossary" branch,
// with the live value of this PC where there is one), and the interface links
// each place a term appears to it (web/static/terms.js): a beginner learns
// any word right where they meet it.

import (
	"fmt"
	"slices"
	"strings"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/engine"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/i18n"
)

type termCat struct {
	ID    string
	Icon  string
	Label i18n.Text
	Intro i18n.Text
}

type gTerm struct {
	ID     string
	Cat    string
	Name   string    // as written, e.g. "RSRP"
	NameID string    // the Indonesian name when it differs
	Full   i18n.Text // the full name or a short gloss
	Core   i18n.Text // its essence in one sentence, different from every other term (glossary_meanings.go)
	More   i18n.Text // what is worth knowing next: a value, an example
	Long   i18n.Text // the lesson of Smart AI goes on with this
	Match  []string  // words in the interface that link to it ("~" = any letter case)
	// words that mean this term on certain pages only, whatever they mean
	// elsewhere: on the SIM page a "notification" is an eSIM receipt
	MatchOn map[string][]string
	Lesson  string // a longer lesson to offer next
	Live    func(s engine.Snapshot) string
	Use     string // an AT command: what it does when it is sent (glossary_at.go) …
	Try     string // … and a form that only reads
}

// glossCats are the chapters; the AT dictionary has a few of its own.
var glossCats = slices.Insert([]termCat{
	{"sig", "📶", T("Signal & radio terms", "Istilah sinyal & radio"),
		T("The words for how the modem hears the network: strength, quality, bands and cells. Pick a term.",
			"Kata-kata tentang cara modem menangkap jaringan: kekuatan, kualitas, band dan sel. Pilih istilahnya.")},
	{"net", "🌐", T("Network & internet terms", "Istilah jaringan & internet"),
		T("The words for the data connection: APN, IP address, DNS, speed and the operator's services. Pick a term.",
			"Kata-kata tentang koneksi data: APN, alamat IP, DNS, kecepatan dan layanan operator. Pilih istilahnya.")},
	{"sim", "💳", T("SIM & identity terms", "Istilah SIM & identitas"),
		T("The words for SIM cards, eSIM and the numbers that identify them. Pick a term.",
			"Kata-kata tentang kartu SIM, eSIM dan nomor-nomor pengenalnya. Pilih istilahnya.")},
	{"app", "🧩", T("Modem & app terms", "Istilah modem & aplikasi"),
		T("The words for the modem itself, Windows and this app. Pick a term.",
			"Kata-kata tentang modem itu sendiri, Windows dan aplikasi ini. Pilih istilahnya.")},
	{"game", "🎮", T("Game & learning terms", "Istilah game & belajar"),
		T("The words of the game that teaches you the modem: zones, missions, medals, levels and more. Pick a term.",
			"Kata-kata permainan yang mengajarkan modem kepada Anda: zona, misi, medali, level dan lainnya. Pilih istilahnya.")},
}, 4, atChapters...)

// live value helpers
func liveLine(v string) string {
	if v == "" {
		return ""
	}
	return S("On this PC now: ", "Di PC ini sekarang: ") + v + "."
}

func servingCell(s engine.Snapshot) *servingView {
	if c := s.Signal.Serving; c != nil {
		return &servingView{band: c.Band, pci: c.PCI, arfcn: c.ARFCN, rsrp: c.RSRP, rsrq: c.RSRQ, sinr: c.SINR}
	}
	return nil
}

type servingView struct {
	band             string
	pci, arfcn       int
	rsrp, rsrq, sinr *float64
}

func liveMetric(pick func(v *servingView) *float64, unit string) func(engine.Snapshot) string {
	return func(s engine.Snapshot) string {
		if v := servingCell(s); v != nil {
			if p := pick(v); p != nil {
				return fmt.Sprintf("%.0f %s", *p, unit)
			}
		}
		return ""
	}
}

// glossary is every term: the AT dictionary, the core list here, glossaryMore
// and glossaryBasics, the words with their definitions from the table of
// meanings.
var glossary = func() []gTerm {
	words := slices.Concat(glossaryCore, glossaryMore, glossaryBasics)
	for i := range words {
		m := meanings[words[i].ID]
		words[i].Core, words[i].More = m.Core, m.More
	}
	return append(atTerms(), words...)
}()

var glossaryCore = []gTerm{
	// ------------------------------------------------------------ signal & radio
	{ID: "rsrp", Cat: "sig", Name: "RSRP", Full: T("Reference Signal Received Power", "Reference Signal Received Power (daya sinyal referensi)"),
		Long: T("RSRP measures the power of the cell's reference signal — think of it as how loud the tower sounds at your modem. It is negative because it is a tiny fraction of a milliwatt. Above −80 dBm is excellent, −80…−90 good, −90…−100 fair, below −100 weak. Moving the modem higher or near a window usually raises it.",
			"RSRP mengukur daya sinyal referensi sel — bayangkan seberapa keras suara menara terdengar di modem Anda. Nilainya negatif karena hanya sepersekian kecil miliwatt. Di atas −80 dBm sangat baik, −80…−90 baik, −90…−100 cukup, di bawah −100 lemah. Meletakkan modem lebih tinggi atau dekat jendela biasanya menaikkannya."),
		Match: []string{"RSRP", "RSCP"}, Lesson: "learn.rsrp", Live: liveMetric(func(v *servingView) *float64 { return v.rsrp }, "dBm")},
	{ID: "rsrq", Cat: "sig", Name: "RSRQ", Full: T("Reference Signal Received Quality", "Reference Signal Received Quality (kualitas sinyal referensi)"),
		Long: T("RSRQ compares the reference signal with everything else received, so it drops when the cell is crowded or neighbouring cells interfere. A strong RSRP with a poor RSRQ means a loud but busy tower — another band or cell can be faster.",
			"RSRQ membandingkan sinyal referensi dengan semua yang diterima, sehingga turun saat sel ramai atau sel tetangga mengganggu. RSRP kuat dengan RSRQ buruk berarti menara terdengar keras tetapi sibuk — band atau sel lain bisa lebih cepat."),
		Match: []string{"RSRQ"}, Lesson: "learn.rsrq", Live: liveMetric(func(v *servingView) *float64 { return v.rsrq }, "dB")},
	{ID: "sinr", Cat: "sig", Name: "SINR", Full: T("Signal to Interference plus Noise Ratio", "Signal to Interference plus Noise Ratio (rasio sinyal terhadap gangguan dan derau)"),
		Long: T("SINR is like hearing a friend in a noisy room: the louder they are compared with the noise, the faster you can talk. The modem picks faster modulation when SINR is high, so this number tracks your speed better than RSRP.",
			"SINR seperti mendengar teman di ruangan bising: makin keras suaranya dibanding kebisingan, makin cepat Anda bisa bicara. Modem memakai modulasi lebih cepat saat SINR tinggi, jadi angka ini lebih mencerminkan kecepatan daripada RSRP."),
		Match: []string{"SINR", "SNR"}, Lesson: "learn.sinr", Live: liveMetric(func(v *servingView) *float64 { return v.sinr }, "dB")},
	{ID: "rssi", Cat: "sig", Name: "RSSI", Full: T("Received Signal Strength Indicator", "Received Signal Strength Indicator (indikator kekuatan sinyal)"),
		Long: T("RSSI adds up everything on the channel, wanted or not, so a high RSSI does not guarantee a good link. The app uses RSRP, RSRQ and SINR for its signal score and shows RSSI for reference.",
			"RSSI menjumlahkan semua yang ada di kanal, diinginkan atau tidak, sehingga RSSI tinggi tidak menjamin koneksi bagus. Aplikasi memakai RSRP, RSRQ dan SINR untuk skor sinyal dan menampilkan RSSI sebagai pembanding."),
		Match: []string{"RSSI"}, Live: func(s engine.Snapshot) string {
			if s.Signal.RSSI != nil {
				return fmt.Sprintf("%.0f dBm", *s.Signal.RSSI)
			}
			return ""
		}},
	{ID: "dbm", Cat: "sig", Name: "dBm", Full: T("decibel-milliwatt", "desibel-miliwatt"),
		Long: T("0 dBm is one milliwatt. Mobile signals are far weaker, so their values are negative: −60 is very strong, −110 is barely usable. Because the scale is logarithmic, a few dB make a real difference.",
			"0 dBm sama dengan satu miliwatt. Sinyal seluler jauh lebih lemah, jadi nilainya negatif: −60 sangat kuat, −110 nyaris tidak terpakai. Karena skalanya logaritmik, selisih beberapa dB sudah berarti besar."),
		Match: []string{"dBm"}},
	{ID: "db", Cat: "sig", Name: "dB", Full: T("decibel", "desibel"),
		Long: T("A decibel compares two powers rather than measuring one. For SINR it says how many times stronger the signal is than the noise: 20 dB means 100 times.",
			"Desibel membandingkan dua daya, bukan mengukur satu daya. Untuk SINR, ia menyatakan berapa kali sinyal lebih kuat daripada derau: 20 dB berarti 100 kali."),
		Match: []string{"dB"}},
	{ID: "lte", Cat: "sig", Name: "LTE / 4G", Full: T("Long Term Evolution", "Long Term Evolution (jaringan 4G)"),
		Long: T("LTE is the fourth generation of mobile networks; engineers call its radio E-UTRA. It carries data only; calls use VoLTE on top of it. 5G NSA still uses an LTE link as its anchor.",
			"LTE adalah generasi keempat jaringan seluler; para insinyur menyebut radionya E-UTRA. Ia hanya membawa data; panggilan memakai VoLTE di atasnya. 5G NSA tetap memakai koneksi LTE sebagai jangkar."),
		Match: []string{"LTE", "4G", "E-UTRA"}, Live: func(s engine.Snapshot) string { return s.Signal.Tech }},
	{ID: "nr", Cat: "sig", Name: "5G NR", Full: T("New Radio", "New Radio (radio 5G)"),
		Long: T("NR is the radio part of 5G. It can use wider channels than LTE, so it reaches higher speeds where coverage is good. Whether you get it depends on the operator, the area and the SIM plan.",
			"NR adalah bagian radio dari 5G. Ia bisa memakai kanal lebih lebar daripada LTE, sehingga lebih cepat di area dengan cakupan bagus. Bisa tidaknya Anda mendapatkannya tergantung operator, lokasi dan paket SIM."),
		Match: []string{"5G NR", "NR", "5G"}},
	{ID: "nsa", Cat: "sig", Name: "5G NSA", Full: T("Non-Standalone 5G", "5G Non-Standalone (5G tidak mandiri)"),
		Long: T("In NSA mode the modem keeps an LTE anchor and adds a 5G NR leg for extra speed. It is the most common 5G in many countries. If the 5G leg drops, the connection simply continues on 4G.",
			"Pada mode NSA modem mempertahankan jangkar LTE dan menambahkan jalur 5G NR untuk kecepatan tambahan. Ini 5G yang paling umum di banyak negara. Jika jalur 5G hilang, koneksi tetap berjalan di 4G."),
		Match: []string{"5G NSA", "NSA", "~non-standalone"}, Lesson: "learn.nsa"},
	{ID: "sa", Cat: "sig", Name: "5G SA", Full: T("Standalone 5G", "5G Standalone (5G mandiri)"),
		Long: T("SA uses a 5G core (5GC) end to end. It can lower latency and enables newer features, but only works where the operator offers it for your SIM.",
			"SA memakai inti 5G (5GC) dari ujung ke ujung. Ia bisa menurunkan latensi dan membuka fitur baru, tetapi hanya berfungsi bila operator menyediakannya untuk SIM Anda."),
		Match: []string{"5G SA", "SA", "~standalone"}, Lesson: "learn.nsa"},
	{ID: "band", Cat: "sig", Name: "Band", Full: T("frequency band", "pita frekuensi"),
		Long: T("Bands are like lanes on different roads: B5/B8 (850/900 MHz) travel far and through walls, B1/B3 (2100/1800 MHz) are the middle way, B40 (2300 MHz) and n78 (3500 MHz) are fast but short-range. Band lock forces the modem to chosen bands.",
			"Band ibarat lajur di jalan yang berbeda: B5/B8 (850/900 MHz) menjangkau jauh dan menembus dinding, B1/B3 (2100/1800 MHz) seimbang antara jangkauan dan kecepatan, B40 (2300 MHz) dan n78 (3500 MHz) cepat tetapi jangkauannya pendek. Kunci band memaksa modem memakai band pilihan."),
		Match: []string{"~band", "~bands", "/(?:B|n)[1-9][0-9]{0,2}"}, Lesson: "learn.band", Live: func(s engine.Snapshot) string {
			if v := servingCell(s); v != nil && v.band != "" {
				return v.band
			}
			return ""
		}},
	{ID: "ca", Cat: "sig", Name: "Carrier aggregation (4G+)", Full: T("CA — several carriers combined", "CA — gabungan beberapa carrier"),
		Long: T("With carrier aggregation the modem downloads over two or more carriers at the same time, adding their widths together. It needs the operator to enable it and a decent signal on each band.",
			"Dengan carrier aggregation modem mengunduh lewat dua carrier atau lebih sekaligus, menjumlahkan lebarnya. Fitur ini perlu diaktifkan operator dan sinyal yang cukup di setiap band."),
		Match: []string{"~carrier aggregation", "~agregasi carrier", "4G+", "CA"}, Lesson: "learn.ca", Live: func(s engine.Snapshot) string { return s.Signal.CABands }},
	{ID: "bandwidth", Cat: "sig", Name: "Bandwidth (MHz)", NameID: "Bandwidth (MHz)", Full: T("channel width", "lebar kanal"),
		Long: T("The more of it, the more data passes at once, so speed grows with it. With carrier aggregation the widths add up, which is why 4G+ can be much faster.",
			"Makin besar, makin banyak data lewat sekaligus, sehingga kecepatannya ikut naik. Dengan carrier aggregation lebarnya dijumlahkan, karena itu 4G+ bisa jauh lebih cepat."),
		Match: []string{"~bandwidth", "MHz"}, Live: func(s engine.Snapshot) string {
			if s.Signal.TotalBWMHz > 0 {
				return fmt.Sprintf("%.0f MHz", s.Signal.TotalBWMHz)
			}
			return ""
		}},
	{ID: "pci", Cat: "sig", Name: "PCI", Full: T("Physical Cell Identity", "Physical Cell Identity (identitas fisik sel)"),
		Long: T("PCI is how the modem recognises one sector of a tower among its neighbours. Watching the PCI change shows when the modem moves to another cell.",
			"PCI adalah cara modem mengenali satu sektor menara di antara tetangganya. Melihat PCI berubah menunjukkan saat modem pindah ke sel lain."),
		Match: []string{"PCI"}, Lesson: "learn.pci", Live: func(s engine.Snapshot) string {
			if v := servingCell(s); v != nil && v.pci > 0 {
				return fmt.Sprint(v.pci)
			}
			return ""
		}},
	{ID: "arfcn", Cat: "sig", Name: "EARFCN / ARFCN", Full: T("(E-UTRA) Absolute Radio Frequency Channel Number", "(E-UTRA) Absolute Radio Frequency Channel Number (nomor kanal frekuensi)"),
		Long: T("A band is a range; the EARFCN (LTE) or NR-ARFCN (5G) says exactly where in that range the carrier sits. Two cells with the same EARFCN share a frequency.",
			"Band adalah rentang; EARFCN (LTE) atau NR-ARFCN (5G) menyatakan tepatnya di mana carrier berada dalam rentang itu. Dua sel dengan EARFCN sama berbagi frekuensi."),
		Match: []string{"EARFCN", "NR-ARFCN", "ARFCN"}, Lesson: "learn.pci", Live: func(s engine.Snapshot) string {
			if v := servingCell(s); v != nil && v.arfcn > 0 {
				return fmt.Sprint(v.arfcn)
			}
			return ""
		}},
	{ID: "cell", Cat: "sig", Name: "Cell / BTS", NameID: "Sel / BTS", Full: T("one sector of an operator's base station", "satu sektor stasiun pemancar operator"),
		Long: T("Each tower usually has three sectors pointing in different directions, each a separate cell. The serving cell is the one carrying your data; neighbour cells are candidates for a handover.",
			"Setiap menara biasanya punya tiga sektor yang menghadap arah berbeda, masing-masing sel tersendiri. Sel pelayan adalah yang membawa data Anda; sel tetangga adalah calon tujuan perpindahan (handover)."),
		Match: []string{"~serving cell", "~sel pelayan", "~cell", "~cells", "~sel", "~tower", "~towers", "~cell tower", "~cell towers", "~menara", "~sector", "~sektor", "~neighbour cell", "~neighbour cells", "~neighbouring cells", "~sel tetangga", "BTS", "eNodeB", "gNodeB"}},
	{ID: "rrc", Cat: "sig", Name: "RRC", Full: T("Radio Resource Control", "Radio Resource Control (kendali sumber daya radio)"),
		Long: T("After a few seconds without traffic the network moves the modem to RRC idle to save resources; the data connection stays up and wakes instantly when needed. Idle is normal, not a fault.",
			"Setelah beberapa detik tanpa lalu lintas, jaringan memindahkan modem ke RRC siaga untuk menghemat sumber daya; koneksi data tetap ada dan langsung aktif saat dibutuhkan. Siaga itu normal, bukan kerusakan."),
		Match: []string{"RRC", "CSCON", "~RRC idle", "~RRC siaga", "~radio link", "~link radio", "~tautan radio"}, Lesson: "learn.rrc", Live: func(s engine.Snapshot) string {
			if s.RRC == nil {
				return ""
			}
			if s.RRC.Connected {
				return S("connected", "terhubung")
			}
			return S("idle", "siaga")
		}},
	{ID: "score", Cat: "sig", Name: "Signal score", NameID: "Skor sinyal", Full: T("the app's 0–100 summary", "ringkasan 0–100 dari aplikasi"),
		Long: T("The score weighs power (RSRP), quality (RSRQ) and clarity (SINR). Use it to find the best spot for the modem: move it, wait a few seconds, compare.",
			"Skor menimbang daya (RSRP), kualitas (RSRQ) dan kejernihan (SINR). Pakai untuk mencari posisi terbaik modem: pindahkan, tunggu beberapa detik, bandingkan."),
		Match: []string{"~signal score", "~skor sinyal", "~score", "~skor"}, Live: func(s engine.Snapshot) string {
			if s.Signal.Score > 0 {
				return fmt.Sprintf("%d/100", s.Signal.Score)
			}
			return ""
		}},

	// ------------------------------------------------------------ network & internet
	{ID: "apn", Cat: "net", Name: "APN", Full: T("Access Point Name", "Access Point Name (nama titik akses)"),
		Long: T("The APN tells the operator which network to connect you to. The app picks it from the SIM automatically; you only set it by hand for special plans.",
			"APN memberi tahu operator jaringan mana yang dituju. Aplikasi memilihnya otomatis dari SIM; Anda hanya perlu mengisinya manual untuk paket khusus."),
		Match: []string{"APN", "~APN profile", "~profil APN"}, Lesson: "learn.apn", Live: func(s engine.Snapshot) string { return nzs(s.PDP.APN, s.Operator.APN) }},
	{ID: "pdp", Cat: "net", Name: "PDP context", NameID: "Konteks PDP", Full: T("Packet Data Protocol context", "Packet Data Protocol context (sesi data paket)"),
		Long: T("Activating a PDP context is the moment the modem gets online. Context 0 is the LTE attach context the network sets up when the modem registers.",
			"Mengaktifkan konteks PDP adalah saat modem mulai online. Konteks 0 adalah konteks attach LTE yang disiapkan jaringan saat modem mendaftar."),
		Match: []string{"PDP", "CID", "~data session", "~data sessions", "~sesi data"}},
	{ID: "ip", Cat: "net", Name: "IP address", NameID: "Alamat IP", Full: T("Internet Protocol address", "alamat Internet Protocol"),
		Long: T("IPv4 addresses look like 10.23.4.5, IPv6 like 2001:db8::1. The operator assigns them when the data session starts; they can change after a reconnect.",
			"Alamat IPv4 berbentuk seperti 10.23.4.5, IPv6 seperti 2001:db8::1. Operator memberikannya saat sesi data dimulai; bisa berubah setelah sambung ulang."),
		Match: []string{"~IP address", "~IP addresses", "~alamat IP", "IP", "IPv4", "IPv6", "IPv4v6"}, Live: func(s engine.Snapshot) string {
			if s.PDP.IP != "" {
				return s.PDP.IP
			}
			return ""
		}},
	{ID: "dns", Cat: "net", Name: "DNS", Full: T("Domain Name System", "Domain Name System (sistem nama domain)"),
		Long: T("If DNS is slow or blocked, websites fail to open even though the connection works. You can keep the operator's DNS or choose public ones (such as 1.1.1.1) in Settings.",
			"Jika DNS lambat atau diblokir, situs gagal dibuka meski koneksi berjalan. Anda bisa memakai DNS operator atau memilih DNS publik (seperti 1.1.1.1) di Pengaturan."),
		Match: []string{"DNS"}, Live: func(s engine.Snapshot) string { return strings.Join(s.PDP.DNS, ", ") }},
	{ID: "mtu", Cat: "net", Name: "MTU", Full: T("Maximum Transmission Unit", "Maximum Transmission Unit (ukuran paket maksimum)"),
		Long: T("Data travels in packets. If they are bigger than a link along the way accepts, they get split or dropped. The operator's default usually fits; lower it only when advised.",
			"Data berjalan dalam paket. Jika lebih besar dari yang diterima suatu jalur, paket dipecah atau dibuang. Nilai bawaan operator biasanya pas; turunkan hanya bila disarankan."),
		Match: []string{"MTU"}},
	{ID: "gateway", Cat: "net", Name: "Gateway", Full: T("the next hop to the internet", "lompatan berikutnya menuju internet"),
		Long: T("Every connection (Wi-Fi, Ethernet, modem) has its own gateway. Windows picks which one to use by the route priority.",
			"Setiap koneksi (Wi-Fi, Ethernet, modem) punya gateway sendiri. Windows memilih yang dipakai berdasarkan prioritas rute."),
		Match: []string{"~gateway", "~gerbang"}},
	{ID: "metric", Cat: "net", Name: "Route priority (metric)", NameID: "Prioritas rute (metrik)", Full: T("how Windows chooses a connection", "cara Windows memilih koneksi"),
		Long: T("A route is the way traffic leaves the PC, and the metric is its price tag: Windows takes the cheapest. With Wi-Fi preferred, the modem stays connected but quiet and takes over when Wi-Fi drops.",
			"Rute adalah jalan yang dilalui data untuk keluar dari PC, dan metrik adalah label harganya: Windows memilih yang termurah. Bila Wi-Fi diutamakan, modem tetap tersambung tetapi diam dan mengambil alih saat Wi-Fi putus."),
		Match: []string{"~route priority", "~prioritas rute", "~metric", "~metrics", "~metrik", "~route", "~routes", "~routing", "~rute", "~default route", "~rute default"}},
	{ID: "ping", Cat: "net", Name: "Ping / latency", NameID: "Ping / latensi", Full: T("round-trip time", "waktu pulang-pergi"),
		Long: T("Latency matters for games, calls and browsing snappiness more than raw speed. On mobile networks 20–60 ms is typical; above 100 ms feels slow.",
			"Latensi lebih penting untuk game, panggilan dan kelincahan menjelajah daripada kecepatan mentah. Di jaringan seluler 20–60 ms wajar; di atas 100 ms terasa lambat."),
		Match: []string{"~ping", "~latency", "~latensi", "ms"}, Live: func(s engine.Snapshot) string {
			if s.Net.LatencyMs > 0 {
				return fmt.Sprintf("%.0f ms", s.Net.LatencyMs)
			}
			return ""
		}},
	{ID: "jitter", Cat: "net", Name: "Jitter", Full: T("variation of the ping", "variasi ping"),
		Long: T("A steady 40 ms is better than a ping jumping between 20 and 200 ms. Busy cells and weak SINR raise jitter.",
			"Ping stabil 40 ms lebih baik daripada ping yang melonjak antara 20 dan 200 ms. Sel yang sibuk dan SINR lemah menaikkan jitter."),
		Match: []string{"~jitter"}},
	{ID: "mbps", Cat: "net", Name: "Mbps", Full: T("megabits per second", "megabit per detik"),
		Long: T("Speeds are counted in bits, file sizes in bytes (8 bits). A 100 Mbps connection downloads roughly 12 MB every second.",
			"Kecepatan dihitung dalam bit, ukuran berkas dalam byte (8 bit). Koneksi 100 Mbps mengunduh kira-kira 12 MB setiap detik."),
		Match: []string{"Mbps", "Gbps", "kbps"}},
	{ID: "qci", Cat: "net", Name: "QCI / 5QI", Full: T("QoS Class Identifier", "QoS Class Identifier (kelas kualitas layanan)"),
		Long: T("The network marks each data session with a class and a maximum bitrate (AMBR). If your plan caps speed, it shows up here, not as a weak signal.",
			"Jaringan menandai setiap sesi data dengan kelas dan laju maksimum (AMBR). Jika paket Anda membatasi kecepatan, itu tampak di sini, bukan sebagai sinyal lemah."),
		Match: []string{"QCI", "5QI", "AMBR", "QoS"}},
	{ID: "roaming", Cat: "net", Name: "Roaming", Full: T("using another operator's network", "memakai jaringan operator lain"),
		Long: T("While roaming, your home operator pays the visited network and bills you. Check roaming prices before using data abroad.",
			"Saat roaming, operator asal membayar jaringan yang dikunjungi lalu menagih Anda. Periksa tarif roaming sebelum memakai data di luar negeri."),
		Match: []string{"~roaming", "~roam"}, Live: func(s engine.Snapshot) string {
			if s.Operator.Roaming {
				return S("roaming", "sedang roaming")
			}
			return ""
		}},
	{ID: "plmn", Cat: "net", Name: "PLMN (MCC/MNC)", Full: T("Public Land Mobile Network code", "kode Public Land Mobile Network"),
		Long: T("Every mobile network has a PLMN code such as 510-10. The modem shows it when scanning for operators and uses it for automatic or manual selection.",
			"Setiap jaringan seluler punya kode PLMN seperti 510-10. Modem menampilkannya saat memindai operator dan memakainya untuk pemilihan otomatis maupun manual."),
		Match: []string{"PLMN", "MCC", "MNC"}, Live: func(s engine.Snapshot) string { return s.Signal.PLMN }},
	{ID: "ims", Cat: "net", Name: "IMS", Full: T("IP Multimedia Subsystem", "IP Multimedia Subsystem (subsistem multimedia IP)"),
		Long: T("On 4G/5G-only networks, services that once used the old voice network travel through IMS. If the network does not register this modem on IMS, the app uses the operator's SMS services instead of USSD.",
			"Di jaringan khusus 4G/5G, layanan yang dulu memakai jaringan suara lama berjalan lewat IMS. Jika jaringan tidak mendaftarkan modem ini di IMS, aplikasi memakai layanan SMS operator sebagai ganti USSD."),
		Match: []string{"IMS", "~register IMS", "~register to IMS", "~IMS registration", "~mendaftar IMS", "~pendaftaran IMS", "~registrasi IMS"}, Lesson: "learn.ims"},
	{ID: "volte", Cat: "net", Name: "VoLTE / VoNR", Full: T("Voice over LTE / over New Radio", "Voice over LTE / over New Radio (suara lewat 4G / 5G)"),
		Long: T("VoLTE needs IMS registration and a phone dialler. The FM350-GL is used here as a data modem only.",
			"VoLTE memerlukan registrasi IMS dan aplikasi telepon. FM350-GL dipakai di sini sebagai modem data saja."),
		Match: []string{"VoLTE", "VoNR"}, Lesson: "learn.ims"},
	{ID: "ussd", Cat: "net", Name: "USSD", Full: T("Unstructured Supplementary Service Data", "Unstructured Supplementary Service Data (kode layanan operator)"),
		Long: T("A USSD session is a live text conversation with the operator. It needs voice-network or IMS service; where that is missing the operator's free SMS services do the same job.",
			"Sesi USSD adalah percakapan teks langsung dengan operator. Ia memerlukan layanan jaringan suara atau IMS; bila tidak ada, layanan SMS gratis operator melakukan hal yang sama."),
		Match: []string{"USSD"}, Lesson: "learn.ussd"},
	{ID: "smsc", Cat: "net", Name: "SMS centre (SMSC)", NameID: "Pusat SMS (SMSC)", Full: T("Short Message Service Centre", "Short Message Service Centre (pusat layanan SMS)"),
		Long: T("When you send an SMS it goes to the SMSC first, which delivers it. A wrong SMSC number stops sending (receiving still works).",
			"Saat Anda mengirim SMS, pesan masuk ke SMSC dulu, lalu diteruskan. Nomor SMSC yang salah membuat pengiriman gagal (menerima tetap bisa)."),
		Match: []string{"SMSC", "~SMS centre", "~pusat SMS"}},
	{ID: "fup", Cat: "net", Name: "FUP", Full: T("Fair Usage Policy", "Fair Usage Policy (kebijakan pemakaian wajar)"),
		Long: T("If speed suddenly drops while the signal is fine, the FUP may be the cause. The data page shows how much you have used this cycle.",
			"Jika kecepatan tiba-tiba turun padahal sinyal bagus, FUP bisa jadi penyebabnya. Halaman data menunjukkan pemakaian Anda pada siklus ini."),
		Match: []string{"FUP", "~fair usage", "~throttle", "~throttled", "~throttling"}, Lesson: "learn.fup"},
	{ID: "cgnat", Cat: "net", Name: "CGNAT", Full: T("Carrier-Grade NAT", "Carrier-Grade NAT (berbagi IP publik di tingkat operator)"),
		Long: T("Most mobile operators use CGNAT. Browsing, streaming and video calls work normally; only hosting a server at home needs a public IP or a tunnel service.",
			"Sebagian besar operator seluler memakai CGNAT. Menjelajah, streaming dan video call berjalan normal; hanya menjalankan server di rumah yang perlu IP publik atau layanan tunnel."),
		Match: []string{"CGNAT", "NAT", "~public IP", "~IP publik", "~port forwarding"}},

	// ------------------------------------------------------------ SIM & identity
	{ID: "sim", Cat: "sim", Name: "SIM", Full: T("Subscriber Identity Module", "Subscriber Identity Module (modul identitas pelanggan)"),
		Long: T("The operator ties your plan to it. The FM350-GL has two slots; one is active at a time. USIM is the program on the card that 3G, 4G and 5G use.",
			"Operator mengaitkan paket Anda dengannya. FM350-GL punya dua slot; satu aktif dalam satu waktu. USIM adalah program di kartu yang dipakai 3G, 4G dan 5G."),
		Match: []string{"SIM", "USIM", "UICC"}},
	{ID: "esim", Cat: "sim", Name: "eSIM", Full: T("embedded SIM", "SIM tertanam"),
		Long: T("An eSIM chip (eUICC) holds several operator profiles; one is active. You add one with the activation code (QR) from the operator.",
			"Chip eSIM (eUICC) menyimpan beberapa profil operator; satu yang aktif. Anda menambahkannya dengan kode aktivasi (QR) dari operator."),
		Match: []string{"eSIM"}, Lesson: "learn.esim", Live: func(s engine.Snapshot) string {
			if s.ESIM != nil {
				return S("eSIM chip detected", "chip eSIM terdeteksi")
			}
			return ""
		}},
	{ID: "euicc", Cat: "sim", Name: "eUICC", Full: T("embedded Universal Integrated Circuit Card", "embedded Universal Integrated Circuit Card (chip eSIM)"),
		Long: T("The modem cannot tell a removable eSIM card from a built-in chip, so the app lets you mark the slot yourself.",
			"Modem tidak bisa membedakan kartu eSIM yang bisa dilepas dengan chip bawaan, jadi aplikasi membiarkan Anda menandai slotnya sendiri."),
		Match: []string{"eUICC"}, Lesson: "learn.esim"},
	{ID: "eid", Cat: "sim", Name: "EID", Full: T("eUICC Identifier", "eUICC Identifier (nomor chip eSIM)"),
		Long: T("Share the EID only with your operator when ordering an eSIM. Smart AI and support reports never contain it in full.",
			"Bagikan EID hanya kepada operator saat memesan eSIM. Smart AI dan laporan dukungan tidak pernah memuatnya secara utuh."),
		Match: []string{"EID"}},
	{ID: "iccid", Cat: "sim", Name: "ICCID", Full: T("Integrated Circuit Card Identifier", "Integrated Circuit Card Identifier (nomor seri kartu SIM)"),
		Long: T("The ICCID identifies the card itself, not your phone number. The app uses it to remember a manual APN per SIM.",
			"ICCID mengenali kartunya, bukan nomor HP Anda. Aplikasi memakainya untuk mengingat APN manual per SIM."),
		Match: []string{"ICCID"}, Live: func(s engine.Snapshot) string {
			if s.SIM.ICCID != "" {
				return MaskID(s.SIM.ICCID)
			}
			return ""
		}},
	{ID: "imsi", Cat: "sim", Name: "IMSI", Full: T("International Mobile Subscriber Identity", "International Mobile Subscriber Identity (identitas pelanggan)"),
		Long: T("The IMSI starts with the operator's MCC and MNC. It is private: never share it.",
			"IMSI diawali MCC dan MNC operator. Nomor ini bersifat pribadi: jangan dibagikan."),
		Match: []string{"IMSI"}},
	{ID: "imei", Cat: "sim", Name: "IMEI", Full: T("International Mobile Equipment Identity", "International Mobile Equipment Identity (identitas perangkat)"),
		Long: T("The IMEI identifies the device to the network (in Indonesia it has to be on the official IMEI list). The app shows it masked and blocks any attempt to change it.",
			"IMEI mengenali perangkat di jaringan (di Indonesia wajib masuk daftar IMEI resmi). Aplikasi menampilkannya tersamar dan memblokir setiap upaya mengubahnya."),
		Match: []string{"IMEI"}, Live: func(s engine.Snapshot) string {
			if s.Modem.IMEI != "" {
				return MaskID(s.Modem.IMEI)
			}
			return ""
		}},
	{ID: "msisdn", Cat: "sim", Name: "Phone number (MSISDN)", NameID: "Nomor HP (MSISDN)", Full: T("Mobile Station ISDN number", "Mobile Station ISDN number (nomor telepon SIM)"),
		Long: T("The network knows your number, but the SIM card often does not. The app reads it when it can, otherwise from an operator reply, and always shows it masked.",
			"Jaringan tahu nomor Anda, tetapi kartu SIM sering tidak. Aplikasi membacanya bila bisa, jika tidak dari balasan operator, dan selalu menampilkannya tersamar."),
		Match: []string{"MSISDN", "~phone number", "~phone numbers", "~nomor HP", "~nomor telepon"}},
	{ID: "pin", Cat: "sim", Name: "PIN", Full: T("Personal Identification Number", "Personal Identification Number (nomor identifikasi pribadi)"),
		Long: T("With the PIN lock on, the SIM needs the PIN after every power-up. The app can enter a saved PIN for you (once per power-up, so it can never lock the SIM).",
			"Dengan kunci PIN aktif, SIM meminta PIN setiap kali menyala. Aplikasi bisa memasukkan PIN tersimpan untuk Anda (sekali per penyalaan, jadi tidak akan pernah mengunci SIM)."),
		Match: []string{"PIN"}},
	{ID: "puk", Cat: "sim", Name: "PUK", Full: T("PIN Unblocking Key", "PIN Unblocking Key (kunci pembuka blokir PIN)"),
		Long: T("The PUK is printed on the card holder or available from the operator's customer service. Enter it carefully — the remaining attempts are shown.",
			"PUK tercetak pada pemegang kartu atau tersedia dari layanan pelanggan operator. Masukkan dengan teliti — sisa percobaan ditampilkan."),
		Match: []string{"PUK", "PUK2"}},
	{ID: "profile", Cat: "sim", Name: "eSIM profile", NameID: "Profil eSIM", Full: T("one subscription on the eSIM chip", "satu langganan di chip eSIM"),
		Long: T("Switching profiles is like swapping SIM cards without touching the modem. The app checks the new profile and switches back if it fails.",
			"Mengganti profil seperti menukar kartu SIM tanpa menyentuh modem. Aplikasi memeriksa profil baru dan kembali bila gagal."),
		Match: []string{"~eSIM profile", "~eSIM profiles", "~profil eSIM", "~profile", "~profiles", "~profil"}, Lesson: "learn.esim"},
	{ID: "actcode", Cat: "sim", Name: "Activation code", NameID: "Kode aktivasi", Full: T("the QR code / LPA:1$… text from the operator", "kode QR / teks LPA:1$… dari operator"),
		Long: T("It names the operator's SM-DP+ server and a secret token. Once used it is worthless, and the profile lives on the chip.",
			"Di dalamnya ada alamat server SM-DP+ operator dan token rahasia. Setelah dipakai kodenya tidak berlaku lagi, dan profilnya tersimpan di chip."),
		Match: []string{"~activation code", "~kode aktivasi"}, Lesson: "learn.esim"},
	{ID: "smdp", Cat: "sim", Name: "SM-DP+", Full: T("Subscription Manager Data Preparation", "Subscription Manager Data Preparation (server profil eSIM)"),
		Long: T("When you enter an activation code, the app connects to this server, which hands the profile to the eSIM chip over an encrypted link.",
			"Saat Anda memasukkan kode aktivasi, aplikasi terhubung ke server ini, yang menyerahkan profil ke chip eSIM lewat jalur terenkripsi."),
		Match: []string{"SM-DP+", "SM-DP"}},
	{ID: "smds", Cat: "sim", Name: "SM-DS", Full: T("Subscription Manager Discovery Server", "Subscription Manager Discovery Server (server penemuan profil)"),
		Long: T("Some operators push a profile to your EID instead of giving a code; checking SM-DS finds it.",
			"Sebagian operator mengirim profil ke EID Anda alih-alih memberi kode; memeriksa SM-DS akan menemukannya."),
		Match: []string{"SM-DS"}},
	{ID: "lpa", Cat: "sim", Name: "LPA", Full: T("Local Profile Assistant", "Local Profile Assistant (asisten profil lokal)"),
		Long: T("Phones have an LPA in their settings. For the FM350-GL the app plays that role, talking to the eSIM chip through the modem.",
			"Ponsel punya LPA di pengaturannya. Untuk FM350-GL aplikasi ini yang berperan, berbicara dengan chip eSIM melalui modem."),
		Match: []string{"LPA"}},
	{ID: "slot", Cat: "sim", Name: "SIM slot", NameID: "Slot SIM", Full: T("where the modem reads a SIM from", "tempat modem membaca SIM"),
		Long: T("Switching slots restarts the radio. The app verifies the new slot and switches back if it does not work.",
			"Mengganti slot memulai ulang radio. Aplikasi memverifikasi slot baru dan kembali bila tidak berfungsi."),
		Match: []string{"~SIM slot", "~SIM slots", "~slot SIM", "~slot", "~slots"}, Lesson: "sim.slot.kinds"},

	// ------------------------------------------------------------ modem & app
	{ID: "at", Cat: "app", Name: "AT commands", NameID: "Perintah AT", Full: T("the modem's text commands", "perintah teks untuk modem"),
		Long: T("\"AT\" stands for attention; alone it only asks whether the modem is there. A `?` at the end reads a value, `=?` lists what is allowed and `=` sets something new. The dictionary explains each command, and the terminal on the Diagnostics page sends them (risky ones ask first, IMEI changes are refused).",
			"\"AT\" singkatan dari attention; sendirian ia hanya bertanya apakah modem ada. Tanda `?` di akhir membaca nilai, `=?` menyebut yang diizinkan dan `=` menetapkan yang baru. Kamusnya menjelaskan setiap perintah, dan terminal di halaman Diagnostik mengirimkannya (yang berisiko meminta izin dulu, perubahan IMEI ditolak)."),
		Match: []string{"AT", "~AT command", "~AT commands", "~perintah AT", "~terminal AT", "~AT terminal", "~terminal", "/(?:AT)?\\+[A-Z][A-Z0-9]{2,}"}},
	{ID: "comport", Cat: "app", Name: "COM port", NameID: "Port COM", Full: T("serial port", "port serial"),
		Long: T("The driver creates several ports for the modem; the app finds the AT port by its name. Only one program can use it at a time.",
			"Driver membuat beberapa port untuk modem; aplikasi menemukan port AT dari namanya. Hanya satu program yang bisa memakainya dalam satu waktu."),
		Match: []string{"~COM port", "~COM ports", "~port COM", "~AT port", "~port AT", "~serial port", "~port serial", "~modem port", "~modem's port", "~port modem", "~control port", "~port kendali", "~port kontrol", "COM", "/COM(?:[0-9]{1,3}|n)"}, Live: func(s engine.Snapshot) string { return s.Port }},
	{ID: "driver", Cat: "app", Name: "Driver", Full: T("device software for Windows", "perangkat lunak perangkat untuk Windows"),
		Long: T("Without the driver, Windows sees the modem but cannot open its AT port. The driver is signed by MediaTek and included in the app.",
			"Tanpa driver, Windows melihat modem tetapi tidak bisa membuka port AT-nya. Driver ditandatangani MediaTek dan disertakan dalam aplikasi."),
		Match: []string{"~driver", "~drivers", "pnputil"}},
	{ID: "service", Cat: "app", Name: "Windows service", NameID: "Layanan Windows", Full: T("a background program", "program latar belakang"),
		Long: T("The service owns the modem port, connects at startup and repairs the connection; it runs under Windows' SYSTEM account. The window and the tray icon only show what it does.",
			"Layanan memegang port modem, menyambung saat PC menyala dan memperbaiki koneksi; ia berjalan dengan akun SYSTEM milik Windows. Jendela dan ikon tray hanya menampilkan apa yang dikerjakannya."),
		Match: []string{"~Windows service", "~layanan Windows", "~background service", "~layanan latar belakang", "~layanan latar", "SYSTEM"}, Lesson: "app.service"},
	{ID: "tray", Cat: "app", Name: "Tray icon", NameID: "Ikon tray", Full: T("the icon near the clock", "ikon di dekat jam"),
		Long: T("It changes colour with the connection and shows notifications. Right-click for the menu; it can start automatically when you sign in.",
			"Warnanya berubah mengikuti koneksi dan menampilkan notifikasi. Klik kanan untuk menu; ia bisa berjalan otomatis saat Anda masuk."),
		Match: []string{"~tray", "~tray icon", "~ikon tray", "~notification area", "~area notifikasi"}},
	{ID: "watchdog", Cat: "app", Name: "Watchdog", Full: T("the connection guard", "penjaga koneksi"),
		Long: T("It escalates step by step: reactivate the data session, register again, restart the radio, and only then reset the USB link. A VPN that swallows its test packets does not fool it.",
			"Ia bertindak bertahap: mengaktifkan ulang sesi data, mendaftar ulang, memulai ulang radio, dan baru kemudian mereset tautan USB. VPN yang menelan paket ujinya tidak mengecohnya."),
		Match: []string{"~watchdog", "~self-healing", "~self-repair", "~perbaikan mandiri", "~automatic recovery", "~automatic recoveries", "~pemulihan otomatis", "~pemulihan koneksi otomatis", "~pemantau", "~pengawas koneksi"}, MatchOn: map[string][]string{"achievements": {"~pulih sendiri"}}, Lesson: "fix.drops"},
	{ID: "airplane", Cat: "app", Name: "Airplane mode", NameID: "Mode pesawat", Full: T("radio off", "radio mati"),
		Long: T("Switching it on and off again often finds a better cell after moving the modem or when the connection is stuck.",
			"Menyalakannya sebentar lalu mematikannya lagi sering menemukan sel lebih baik setelah modem dipindah atau saat koneksi macet."),
		Match: []string{"~airplane mode", "~mode pesawat"}},
	{ID: "usbreset", Cat: "app", Name: "USB reset", NameID: "Reset USB", Full: T("a software replug", "cabut-pasang lewat perangkat lunak"),
		Long: T("It is the last step of the repair ladder, for a modem that stopped answering completely.",
			"Ini langkah terakhir tangga perbaikan, untuk modem yang benar-benar berhenti merespons."),
		Match: []string{"~USB reset", "~reset USB", "~reset USB device", "~reset the USB device", "~reset perangkat USB"}},
	{ID: "webview2", Cat: "app", Name: "WebView2", Full: T("Microsoft Edge's engine for app windows", "mesin Microsoft Edge untuk jendela aplikasi"),
		Long: T("WebView2 lets the app use modern graphics and animations while staying a small Windows program. It draws on the fastest graphics card by default.",
			"WebView2 membuat aplikasi bisa memakai grafis dan animasi modern sambil tetap menjadi program Windows yang kecil. Ia menggambar di kartu grafis tercepat secara bawaan."),
		Match: []string{"WebView2", "Microsoft Edge", "Microsoft Edge WebView2", "WebView2 Runtime"}, Lesson: "app.gpu"},
	{ID: "gpu", Cat: "app", Name: "GPU", Full: T("graphics processing unit", "unit pemrosesan grafis"),
		Long: T("Laptops often have two: a power-saving one built into the processor and a faster separate one. Settings → Language & theme → Graphics lets you choose.",
			"Laptop sering punya dua: yang hemat daya di dalam prosesor dan yang lebih cepat terpisah. Pengaturan → Bahasa & tema → Grafis memungkinkan Anda memilih."),
		Match: []string{"GPU", "~graphics card", "~graphics adapter", "~kartu grafis", "~adaptor grafis"}, Lesson: "app.gpu"},
	{ID: "apikey", Cat: "app", Name: "API key", NameID: "Kunci API", Full: T("a secret key for a cloud service", "kunci rahasia untuk layanan cloud"),
		Long: T("Treat it like a password: usage is billed to its account. You can remove it any time in Settings → Smart AI.",
			"Perlakukan seperti kata sandi: pemakaian ditagihkan ke akun pemiliknya. Anda bisa menghapusnya kapan saja di Pengaturan → Smart AI."),
		Match: []string{"~API key", "~API keys", "~kunci API", "Claude Console"}, Lesson: "app.claude"},
	{ID: "claude", Cat: "app", Name: "Claude", Full: T("Anthropic's AI model", "model AI dari Anthropic"),
		Long: T("The model list follows what your API key can use, including an always-the-newest choice. Claude only sees masked data and every action still needs your approval.",
			"Daftar model mengikuti apa yang bisa dipakai kunci API Anda, termasuk pilihan selalu yang terbaru. Claude hanya melihat data tersamar dan setiap tindakan tetap memerlukan persetujuan Anda."),
		Match: []string{"Claude", "Anthropic"}, Lesson: "app.claude"},
	{ID: "tokens", Cat: "app", Name: "Tokens", NameID: "Token", Full: T("pieces of text an AI counts", "potongan teks yang dihitung AI"),
		Long: T("The context window says how many tokens a model can read at once; the output limit how many it can write in one answer.",
			"Jendela konteks menyatakan berapa token yang bisa dibaca model sekaligus; batas keluaran berapa yang bisa ditulis dalam satu jawaban."),
		Match: []string{"~tokens", "~context window", "~jendela konteks"}, MatchOn: map[string][]string{"settings.ai": {"~token"}}},
	{ID: "effort", Cat: "app", Name: "Reasoning effort", NameID: "Tingkat penalaran", Full: T("how thoroughly Claude thinks", "seberapa teliti Claude berpikir"),
		Long: T("Medium suits everyday questions; high and above help with tricky diagnoses. Models that do not offer a level use the nearest one.",
			"Sedang cocok untuk pertanyaan sehari-hari; tinggi ke atas membantu diagnosis yang rumit. Model yang tidak menyediakan suatu tingkat memakai tingkat terdekat."),
		Match: []string{"~reasoning effort", "~tingkat penalaran", "~effort", "~effort level", "~effort levels", "~thinking effort", "~upaya berpikir", "~adaptive thinking", "~penalaran adaptif", "~berpikir adaptif", "~thinking budget", "~anggaran berpikir"}},
	{ID: "dpapi", Cat: "app", Name: "DPAPI", Full: T("Windows Data Protection API", "Windows Data Protection API (enkripsi Windows)"),
		Long: T("Secrets encrypted with DPAPI can only be read on this computer, so copying the settings file elsewhere does not reveal them.",
			"Rahasia yang dienkripsi DPAPI hanya bisa dibaca di komputer ini, jadi menyalin berkas pengaturan ke tempat lain tidak membukanya."),
		Match: []string{"DPAPI"}, Lesson: "app.privacy"},
}

func glossaryNodes() []*Node {
	nodes := []*Node{{ID: "gloss", Kind: KindMenu, Icon: "📖", Label: T("Glossary: every term explained", "Glosarium: semua istilah dijelaskan"), Answer: ansGlossary}}
	for _, c := range glossCats {
		intro, cat := c.Intro, c.ID
		nodes = append(nodes, &Node{ID: "gloss." + c.ID, Kind: KindMenu, Icon: c.Icon, Label: c.Label, Answer: func(t *turn) string {
			n, total := t.a.glossaryLearned(cat)
			return intro.String() + "\n\n" + F("Learned in this group: **%d of %d**.", "Sudah dipelajari di kelompok ini: **%d dari %d**.", n, total)
		}})
	}
	for i := range glossary {
		g := &glossary[i]
		n := &Node{ID: "gloss." + g.Cat + "." + g.ID, Kind: KindGuide, Icon: "📘",
			Label:  T(g.Name+" — "+g.Full.EN, nzs(g.NameID, g.Name)+" — "+nzs(g.Full.ID, g.Full.EN)),
			Answer: func(t *turn) string { return g.answer(t) }}
		if g.Lesson != "" {
			n.Next = []string{g.Lesson}
		}
		nodes = append(nodes, n)
	}
	return nodes
}

// answer is the Smart AI's explanation of a term, with this PC's value.
func (g *gTerm) answer(t *turn) string {
	var b strings.Builder
	// the essence first, then what it is on the page it was asked from
	fmt.Fprintf(&b, "**%s** — %s\n\n**%s** %s", g.name(), g.Full.String(), S("In short:", "Intinya:"), g.Core.String())
	here := ""
	if d, ok := pageDef(t.page, g.ID); ok {
		here = d.String()
		fmt.Fprintf(&b, S("\n\n**On the page %s:** %s", "\n\n**Di halaman %s:** %s"), glossPageNames[t.page].String(), here)
	}
	// then only what was not said yet
	rest := unsaid(g.Long.String(), here)
	if extra := unsaid(g.More.String(), here+" "+g.Long.String()); extra != "" {
		rest = strings.TrimSpace(rest + " " + extra)
	}
	if rest != "" {
		b.WriteString("\n\n" + rest)
	}
	if g.Live != nil {
		if l := liveLine(g.Live(t.s)); l != "" {
			b.WriteString("\n\n" + l)
		}
	}
	return b.String()
}

func ansGlossary(t *turn) string {
	n, total := t.a.glossaryLearned("")
	return F("The glossary explains every technical or foreign word the app uses — %d terms in %d groups. You have learned **%d of %d**: every term you open counts, and medals wait at 10, 50 and all of them. The AT commands of the modem have a dictionary of their own in here, with two more medals.\n\nTip: in the app, terms are underlined with dots; point at one (or tap it) for a quick explanation. Each page ends with the terms it uses and a short quiz: a word you get right there counts as learned, too.",
		"Glosarium menjelaskan setiap kata teknis atau asing yang dipakai aplikasi — %d istilah dalam %d kelompok. Anda sudah mempelajari **%d dari %d**: setiap istilah yang dibuka dihitung, dan medali menanti di 10, 50 dan semuanya. Perintah AT modem punya kamusnya sendiri di dalam sini, dengan dua medali lagi.\n\nTips: di aplikasi, istilah bergaris bawah titik-titik; arahkan kursor (atau ketuk) untuk penjelasan singkat. Setiap halaman diakhiri daftar istilah yang dipakainya dan sebuah kuis singkat: kata yang Anda jawab benar di sana juga dihitung sudah dipelajari.", total, len(glossCats), n, total)
}

// glossaryNode is the Smart AI question of a term.
func glossaryNode(g *gTerm) string { return "gloss." + g.Cat + "." + g.ID }

// glossaryLearned counts the terms opened so far (cat "" = all groups).
func (a *Assistant) glossaryLearned(cat string) (learned, total int) {
	for i := range glossary {
		g := &glossary[i]
		if cat != "" && g.Cat != cat {
			continue
		}
		total++
		if a.prog.seen(glossaryNode(g)) {
			learned++
		}
	}
	return learned, total
}

// glossaryCount is the progress for the medals: words and AT commands apart.
func (a *Assistant) glossaryCount() engine.GlossaryCount {
	var c engine.GlossaryCount
	for i := range glossary {
		g := &glossary[i]
		got, all := &c.Words, &c.AllWords
		if g.Use != "" {
			got, all = &c.Commands, &c.AllCommands
		}
		*all++
		if a.prog.seen(glossaryNode(g)) {
			*got++
		}
	}
	return c
}

// isGlossaryTerm reports whether a question is a glossary term.
func isGlossaryTerm(id string) bool {
	return strings.HasPrefix(id, "gloss.") && strings.Count(id, ".") == 2
}

// Glossary returns the terms in a language with what the user learned.
func (a *Assistant) Glossary(lang string) []GlossaryEntry {
	out := GlossaryIn(lang)
	for i := range out {
		out[i].Learned = a.prog.seen(out[i].Node)
	}
	return out
}

// GlossaryEntry is a term for the interface's pop-ups.
type GlossaryEntry struct {
	ID      string   `json:"id"`
	Node    string   `json:"node"`
	Cat     string   `json:"cat"`
	Name    string   `json:"name"`
	Full    string   `json:"full"` // the name written out (spelled) or a gloss
	Spelled bool     `json:"spelled,omitempty"`
	Core    string   `json:"core"` // the essence, in one sentence
	More    string   `json:"more"` // what is worth knowing next
	Match   []string `json:"match"`
	// Here is what the term means on a page, by page ("signal",
	// "settings.network", "setup" …), MatchOn the words that mean it there only
	Here    map[string]string   `json:"here,omitempty"`
	MatchOn map[string][]string `json:"matchOn,omitempty"`
	Learned bool                `json:"learned,omitempty"` // opened in Smart AI
	Use     string              `json:"use,omitempty"`     // an AT command: ask, set, risk, cost, report, absent or family
	Try     string              `json:"try,omitempty"`     // its form that only reads
}

// Glossary returns the terms in the active language.
func Glossary() []GlossaryEntry { return GlossaryIn("") }

// GlossaryIn returns the terms in a language ("" = the active one), so the
// interface gets its own language even while the service switches.
func GlossaryIn(lang string) []GlossaryEntry {
	if lang == "" {
		lang = i18n.Lang()
	}
	id := i18n.Normalize(lang) == i18n.ID
	out := make([]GlossaryEntry, 0, len(glossary))
	for _, g := range glossary {
		name := g.Name
		if id && g.NameID != "" {
			name = g.NameID
		}
		out = append(out, GlossaryEntry{ID: g.ID, Node: "gloss." + g.Cat + "." + g.ID, Cat: g.Cat, Name: name,
			Full: g.Full.In(lang), Spelled: spelledOut[g.ID] || g.Use != "" && g.Use != atFamily, Core: g.Core.In(lang), More: g.More.In(lang), Match: g.Match, MatchOn: g.MatchOn, Here: pageMeanings(g.ID, lang), Use: g.Use, Try: g.Try})
	}
	return out
}

// name is the term in the active language.
func (g *gTerm) name() string {
	if i18n.IsID() && g.NameID != "" {
		return g.NameID
	}
	return g.Name
}
