package ai

// More glossary terms: the rest of the radio and network vocabulary, the
// modem and Windows words, and the words of the learning game itself.

import (
	"fmt"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/engine"
)

var glossaryMore = []gTerm{
	// ------------------------------------------------------------ signal & radio
	{ID: "umts", Cat: "sig", Name: "3G (UMTS / WCDMA)", Full: T("the third mobile generation", "generasi seluler ketiga"),
		Long: T("3G reaches a few Mbps (up to about 42 Mbps with HSPA+). Many operators are switching it off to reuse its frequencies for 4G and 5G, so a modem stuck on 3G usually means weak 4G coverage.",
			"3G mencapai beberapa Mbps (hingga sekitar 42 Mbps dengan HSPA+). Banyak operator mematikannya untuk memakai ulang frekuensinya bagi 4G dan 5G, jadi modem yang tertahan di 3G biasanya berarti cakupan 4G lemah."),
		Match: []string{"3G", "UMTS", "WCDMA", "HSPA+", "HSPA"}, Lesson: "learn.band"},
	{ID: "netmode", Cat: "sig", Name: "Network mode", NameID: "Mode jaringan", Full: T("which generations the modem may use", "generasi yang boleh dipakai modem"),
		Long: T("Forcing \"4G only\" can stop a modem from hopping onto a weak 5G edge; automatic is best for most places. The mode is stored in the modem and survives restarts.",
			"Memaksa \"hanya 4G\" bisa mencegah modem melompat ke tepi 5G yang lemah; otomatis paling baik untuk kebanyakan tempat. Mode ini disimpan di modem dan tetap ada setelah dinyalakan ulang."),
		Match: []string{"~network mode", "~network modes", "~mode jaringan"}, Lesson: "learn.nsa"},
	{ID: "csq", Cat: "sig", Name: "CSQ", Full: T("signal quality index (AT+CSQ)", "indeks kualitas sinyal (AT+CSQ)"),
		Long: T("CSQ dates from 2G modems: each step is about 2 dB. It still works everywhere, but RSRP, RSRQ and SINR describe 4G and 5G far better.",
			"CSQ berasal dari modem 2G: setiap langkah sekitar 2 dB. Masih berfungsi di mana saja, tetapi RSRP, RSRQ dan SINR jauh lebih tepat menggambarkan 4G dan 5G."),
		Match: []string{"CSQ"}, Lesson: "learn.rsrp"},
	{ID: "cellid", Cat: "sig", Name: "Cell ID / TAC / eNB", Full: T("the numbers that name a cell and its area", "nomor yang menamai sel dan wilayahnya"),
		Long: T("In LTE the cell ID is the eNB number times 256 plus the sector. Noting these numbers tells you whether the modem stays on the same tower when you move it.",
			"Di LTE, Cell ID adalah nomor eNB dikali 256 ditambah nomor sektor. Mencatat nomor-nomor ini menunjukkan apakah modem tetap di menara yang sama saat Anda memindahkannya."),
		Match: []string{"Cell ID", "~cell IDs", "~ID sel", "TAC", "eNB"}, Lesson: "learn.pci"},
	{ID: "handover", Cat: "sig", Name: "Handover", Full: T("moving to another cell while connected", "pindah ke sel lain saat tersambung"),
		Long: T("Frequent handovers back and forth between two cells (ping-pong) cost speed; locking a band or moving the modem a little often calms it down.",
			"Handover yang sering bolak-balik antara dua sel (ping-pong) menurunkan kecepatan; mengunci band atau menggeser modem sedikit sering menenangkannya."),
		Match: []string{"~handover", "~handovers"}, Lesson: "learn.pci"},
	{ID: "uldl", Cat: "sig", Name: "Uplink / downlink (UL / DL)", Full: T("send and receive directions", "arah kirim dan terima"),
		Long: T("Networks give far more capacity to the downlink, so upload speeds are usually a fraction of download speeds. Carrier aggregation is often downlink-only.",
			"Jaringan memberi kapasitas jauh lebih besar untuk downlink, sehingga kecepatan unggah biasanya hanya sebagian dari kecepatan unduh. Carrier aggregation sering hanya untuk downlink."),
		Match: []string{"~uplink", "~downlink", "UL", "DL"}},
	{ID: "core", Cat: "sig", Name: "Core network (EPC / 5GC)", NameID: "Jaringan inti (EPC / 5GC)", Full: T("the operator's central network", "jaringan pusat operator"),
		Long: T("The core checks your SIM, gives you an IP address and routes your data to the internet. Which core you use is what tells NSA and SA apart. The complete systems are called EPS (4G) and 5GS (5G).",
			"Jaringan inti memeriksa SIM Anda, memberi alamat IP dan mengarahkan data ke internet. Jenis inti yang dipakai itulah yang membedakan NSA dan SA. Sistem lengkapnya disebut EPS (4G) dan 5GS (5G)."),
		Match: []string{"EPC", "5GC", "EPS", "5GS", "~core network", "~jaringan inti"}, Lesson: "learn.nsa"},
	{ID: "endc", Cat: "sig", Name: "EN-DC", Full: T("E-UTRA–NR Dual Connectivity", "E-UTRA–NR Dual Connectivity (koneksi ganda 4G+5G)"),
		Long: T("The 4G link carries the control signalling; the 5G link adds speed. If the 5G side fades, data keeps flowing over 4G.",
			"Koneksi 4G membawa sinyal kendali; koneksi 5G menambah kecepatan. Bila sisi 5G melemah, data tetap mengalir lewat 4G."),
		Match: []string{"EN-DC"}, Lesson: "learn.nsa"},
	{ID: "mimo", Cat: "sig", Name: "MIMO", Full: T("Multiple Input, Multiple Output", "Multiple Input, Multiple Output (banyak antena)"),
		Long: T("With 4×4 MIMO the modem receives four streams at once. All antennas need a clear signal, which is one more reason to place the modem well.",
			"Dengan MIMO 4×4 modem menerima empat aliran sekaligus. Semua antena butuh sinyal yang jelas — satu alasan lagi untuk menempatkan modem dengan baik."),
		Match: []string{"MIMO"}, Lesson: "learn.sinr"},
	{ID: "qam", Cat: "sig", Name: "QAM (modulation)", NameID: "QAM (modulasi)", Full: T("Quadrature Amplitude Modulation", "Quadrature Amplitude Modulation (cara menulis bit ke gelombang)"),
		Long: T("The modem picks the richest modulation the signal allows, moment by moment. That is why SINR, not just signal strength, decides your speed.",
			"Modem memilih modulasi paling padat yang diizinkan sinyal, dari waktu ke waktu. Karena itu SINR, bukan sekadar kekuatan sinyal, yang menentukan kecepatan."),
		Match: []string{"QAM", "~modulation", "~modulasi"}, Lesson: "learn.sinr"},
	{ID: "tddfdd", Cat: "sig", Name: "TDD / FDD", Full: T("Time / Frequency Division Duplex", "Time / Frequency Division Duplex (pembagian waktu / frekuensi)"),
		Long: T("B1, B3 and B8 are FDD; B40 and n78 are TDD. TDD bands give most of their time to downloads, so their upload is often lower.",
			"B1, B3 dan B8 adalah FDD; B40 dan n78 adalah TDD. Band TDD memberi sebagian besar waktunya untuk unduhan, sehingga unggahannya sering lebih rendah."),
		Match: []string{"TDD", "FDD"}, Lesson: "learn.band"},

	// ------------------------------------------------------------ network & internet
	{ID: "rndis", Cat: "net", Name: "RNDIS (USB network mode)", NameID: "RNDIS (mode jaringan USB)", Full: T("how the modem appears to Windows as a network card", "cara modem tampil di Windows sebagai kartu jaringan"),
		Long: T("In RNDIS mode Windows simply sees a wired network card and the app drives the modem through its AT port. The mode is stored in the modem.",
			"Pada mode RNDIS, Windows cukup melihat kartu jaringan kabel dan aplikasi mengendalikan modem lewat port AT-nya. Mode ini disimpan di modem."),
		Match: []string{"RNDIS", "MBIM", "NCM", "~USB network mode", "~mode jaringan USB"}},
	{ID: "adapter", Cat: "net", Name: "Network adapter", NameID: "Adaptor jaringan", Full: T("Windows' network card for a connection", "kartu jaringan Windows untuk sebuah koneksi"),
		Long: T("The app sets the modem adapter's DNS, MTU and route priority for you. You can see it in Windows Settings → Network & internet → Advanced network settings.",
			"Aplikasi mengatur DNS, MTU dan prioritas rute adaptor modem untuk Anda. Anda bisa melihatnya di Pengaturan Windows → Jaringan & internet → Pengaturan jaringan lanjutan."),
		Match: []string{"~network adapter", "~network adapters", "~adapter jaringan", "~adaptor jaringan", "~Windows adapter", "~adaptor Windows", "~modem adapter", "~modem's adapter", "~adaptor modem", "~adapter status", "~status adaptor", "/Ethernet [0-9]{1,3}"}},
	{ID: "papchap", Cat: "net", Name: "PAP / CHAP", Full: T("APN login methods", "cara login APN"),
		Long: T("Most consumer APNs need no login at all. Set PAP or CHAP only when your operator gives you a username and password for the APN.",
			"Sebagian besar APN konsumen tidak butuh login sama sekali. Isi PAP atau CHAP hanya bila operator memberi nama pengguna dan kata sandi untuk APN."),
		Match: []string{"PAP", "CHAP"}, Lesson: "learn.apn"},
	{ID: "attach", Cat: "net", Name: "Attach", Full: T("joining the network's data service", "bergabung ke layanan data jaringan"),
		Long: T("If the attach is rejected (for example an expired SIM or a wrong APN for attach), the modem cannot register; the app shows the reason the network gave.",
			"Bila attach ditolak (misalnya SIM kedaluwarsa atau APN attach yang salah), modem tidak bisa terdaftar; aplikasi menampilkan alasan dari jaringan."),
		Match: []string{"~attach APN", "~APN attach", "~LTE attach", "~attach LTE", "~packet attach", "~attach paket", "~attach"}, Lesson: "learn.apn"},
	{ID: "registration", Cat: "net", Name: "Network registration", NameID: "Registrasi jaringan", Full: T("being accepted by the network", "diterima oleh jaringan"),
		Long: T("The modem reports it with +CREG, +CEREG and +C5GREG. \"Denied\" usually means a SIM or account problem; \"searching\" means no usable cell was found.",
			"Modem melaporkannya dengan +CREG, +CEREG dan +C5GREG. \"Ditolak\" biasanya berarti masalah SIM atau akun; \"mencari\" berarti belum ada sel yang bisa dipakai."),
		Match: []string{"~network registration", "~registrasi jaringan", "~registration", "~registrasi", "~registered", "~terdaftar", "~register", "~registering", "~re-register", "~re-registering", "~re-registration", "~pendaftaran", "~pendaftaran ulang", "~mendaftar", "~mendaftar ulang", "~daftar ulang", "CREG", "CEREG", "C5GREG"}},
	{ID: "operator", Cat: "net", Name: "Operator", Full: T("the mobile network company", "perusahaan jaringan seluler"),
		Long: T("The operator is chosen automatically from the SIM; a manual choice is for roaming or tests. Each operator has its own APN, bands and USSD codes.",
			"Operator dipilih otomatis dari SIM; pilihan manual untuk roaming atau uji coba. Setiap operator punya APN, band dan kode USSD sendiri."),
		Match: []string{"~operator", "~operators", "~mobile operator"}},
	{ID: "bearer", Cat: "net", Name: "Bearer", Full: T("a data pipe with its own quality class", "jalur data dengan kelas kualitasnya sendiri"),
		Long: T("Each bearer has a QoS class (QCI/5QI) and limits (AMBR). Voice or special plans can add dedicated bearers with higher priority.",
			"Setiap bearer punya kelas QoS (QCI/5QI) dan batas (AMBR). Suara atau paket khusus bisa menambah bearer khusus dengan prioritas lebih tinggi."),
		Match: []string{"~bearer", "~default bearer"}},
	{ID: "vpn", Cat: "net", Name: "VPN", Full: T("Virtual Private Network", "Virtual Private Network (jaringan pribadi virtual)"),
		Long: T("If a VPN is active, some checks and the speed test measure the VPN rather than the modem. Pause it when you diagnose the connection.",
			"Bila VPN aktif, sebagian pemeriksaan dan uji kecepatan mengukur VPN, bukan modem. Jeda VPN saat mendiagnosis koneksi."),
		Match: []string{"VPN", "WARP", "Cloudflare WARP"}},
	{ID: "speedtest", Cat: "net", Name: "Speed test", NameID: "Uji kecepatan", Full: T("measuring download, upload and ping", "mengukur unduh, unggah dan ping"),
		Long: T("A test uses real data from your quota: about 80 MB for a light one, 380 MB for a full one. Run it in the same spot at different times to see how busy the cell gets.",
			"Satu uji memakai data sungguhan dari kuota Anda: sekitar 80 MB untuk yang ringan, 380 MB untuk yang penuh. Jalankan di tempat yang sama pada waktu berbeda untuk melihat seberapa sibuk selnya."),
		Match: []string{"~speed test", "~uji kecepatan", "~speedtest"}, Lesson: "speed.slow"},
	{ID: "quota", Cat: "net", Name: "Data plan & quota", NameID: "Paket data & kuota", Full: T("how much data you may use per cycle", "berapa banyak data yang boleh dipakai per siklus"),
		Long: T("Set the limit and the cycle start day under the Data zone. The app's count can differ slightly from the operator's, so leave a little margin.",
			"Atur batas dan hari mulai siklus di zona Kuota. Hitungan aplikasi bisa sedikit berbeda dengan operator, jadi sisakan sedikit ruang."),
		Match: []string{"~quota", "~kuota", "~data plan", "~data plans", "~plan size", "~package size", "~data guard", "~paket data", "~data limit", "~batas data", "~batas kuota", "~daily limit", "~batas harian", "~billing cycle", "~cycle", "~siklus"}, Lesson: "learn.fup"},
	{ID: "sms", Cat: "net", Name: "SMS", Full: T("Short Message Service", "Short Message Service (layanan pesan singkat)"),
		Long: T("Operators use SMS for balance, quota and one-time codes. The modem stores only a few dozen messages, so the app archives them for you.",
			"Operator memakai SMS untuk pulsa, kuota dan kode sekali pakai. Modem hanya menyimpan beberapa puluh pesan, jadi aplikasi mengarsipkannya untuk Anda."),
		Match: []string{"SMS"}, Lesson: "msg.storage"},
	{ID: "pulsa", Cat: "net", Name: "Balance (pulsa)", NameID: "Pulsa (saldo)", Full: T("prepaid credit", "kredit prabayar"),
		Long: T("Check it with the operator's USSD code or, where USSD is unavailable, with the operator's free SMS service — both are in the SMS zone.",
			"Cek dengan kode USSD operator atau, bila USSD tidak tersedia, dengan layanan SMS gratis operator — keduanya ada di zona SMS."),
		Match: []string{"~pulsa", "~balance", "~SIM credit"}, Lesson: "msg.balance"},

	// ------------------------------------------------------------ SIM & identity
	{ID: "esimnotif", Cat: "sim", Name: "eSIM notifications", NameID: "Notifikasi eSIM", Full: T("receipts the eSIM sends to the operator", "tanda terima yang dikirim eSIM ke operator"),
		Long: T("Pending notifications are harmless but should be sent once there is internet, so the operator's records match the chip. The SIM & eSIM zone sends them.",
			"Notifikasi yang tertunda tidak berbahaya, tetapi sebaiknya dikirim begitu ada internet agar catatan operator sesuai dengan chip. Zona SIM & eSIM mengirimkannya."),
		Match: []string{"~eSIM notification", "~eSIM notifications", "~notifikasi eSIM"}, Lesson: "learn.esim",
		// on these pages every notification is one of the eSIM chip
		MatchOn: map[string][]string{"sim": {"~notification", "~notifications", "~notifikasi"}, "diagnostics": {"~notification", "~notifications", "~notifikasi"}}},
	{ID: "phonebook", Cat: "sim", Name: "Phonebook", NameID: "Buku telepon", Full: T("contacts stored on the SIM", "kontak yang tersimpan di SIM"),
		Long: T("Some operators also store service numbers there, such as customer care or the SMS centre. The modem has a small phonebook of its own, too; it calls that one ME.",
			"Sebagian operator juga menyimpan nomor layanan di sana, seperti layanan pelanggan atau pusat SMS. Modem juga punya buku telepon kecil sendiri; modem menyebutnya ME."),
		Match: []string{"~phonebook", "~buku telepon", "ME"}},

	// ------------------------------------------------------------ modem & app
	{ID: "modem", Cat: "app", Name: "Modem", Full: T("modulator–demodulator", "modulator–demodulator"),
		Long: T("A modem has its own processor, firmware and SIM reader. The app talks to it through its AT port and shows everything it reports.",
			"Modem punya prosesor, firmware dan pembaca SIM sendiri. Aplikasi berbicara dengannya lewat port AT dan menampilkan semua yang dilaporkannya."),
		Match: []string{"~USB modem", "~5G modem", "~modem USB", "~modem 5G"}},
	{ID: "fm350", Cat: "app", Name: "FM350-GL", Full: T("Fibocom's 5G module", "modul 5G buatan Fibocom"),
		Long: T("It supports 5G (SA and NSA), 4G with carrier aggregation and 3G, a physical SIM and eSIM. Windows needs the MediaTek serial driver for its AT port, which the app installs.",
			"Modul ini mendukung 5G (SA dan NSA), 4G dengan carrier aggregation dan 3G, SIM fisik dan eSIM. Windows perlu driver serial MediaTek untuk port AT-nya, yang dipasang oleh aplikasi."),
		Match: []string{"FM350-GL", "FM350 GL", "FM350", "Fibocom", "Fibocom FM350-GL", "Fibocom FM350 GL"}},
	{ID: "chipset", Cat: "app", Name: "Chipset (MediaTek)", Full: T("the processor family inside the modem", "keluarga prosesor di dalam modem"),
		Long: T("The chipset decides which bands, speeds and features the modem can support; the firmware decides which of them are enabled.",
			"Chipset menentukan band, kecepatan dan fitur yang bisa didukung modem; firmware menentukan mana yang diaktifkan."),
		Match: []string{"MediaTek", "~chipset"}},
	{ID: "firmware", Cat: "app", Name: "Firmware", Full: T("the modem's own software", "perangkat lunak milik modem"),
		Long: T("Firmware differs between vendors and versions, which is why some features (like GPS on this modem) may be missing. The app shows the version in Diagnostics.",
			"Firmware berbeda antar vendor dan versi, karena itu sebagian fitur (seperti GPS di modem ini) bisa tidak ada. Aplikasi menampilkan versinya di Diagnostik."),
		Match: []string{"~firmware"}},
	{ID: "usb", Cat: "app", Name: "USB", Full: T("Universal Serial Bus", "Universal Serial Bus"),
		Long: T("Weak USB power makes a modem drop or restart under load. Plug it straight into the computer or use a powered hub.",
			"Daya USB yang lemah membuat modem putus atau restart saat beban berat. Colokkan langsung ke komputer atau pakai hub berdaya."),
		Match: []string{"USB", "~USB port", "~USB ports", "~port USB", "USB 3"}},
	{ID: "uac", Cat: "app", Name: "UAC", Full: T("User Account Control", "User Account Control (kontrol akun pengguna)"),
		Long: T("The installer asks once; choosing No changes nothing. Day-to-day use of the dashboard never needs administrator rights.",
			"Pemasang memintanya sekali; bila Anda memilih Tidak, tidak ada yang berubah. Pemakaian dasbor sehari-hari tidak pernah butuh hak administrator."),
		Match: []string{"UAC", "~administrator", "~administrators", "~administrator rights", "~hak administrator", "~administrator prompt"}},
	{ID: "log", Cat: "app", Name: "Log", Full: T("the record of what happened", "catatan kejadian"),
		Long: T("Logs stay on this PC. Identifiers are masked in them; the log folder can be opened from Diagnostics.",
			"Log tetap di PC ini. Identitas di dalamnya disamarkan; folder log bisa dibuka dari Diagnostik."),
		Match: []string{"~log", "~logs", "~log folder", "~folder log", "~event log", "~log peristiwa", "~log level", "~tingkat log"}},
	{ID: "report", Cat: "app", Name: "Support report", NameID: "Laporan dukungan", Full: T("everything needed to get help, in one file", "semua yang dibutuhkan untuk meminta bantuan, dalam satu berkas"),
		Long: T("Add it when you report a problem on GitHub: it shows the versions, the settings and the recent events without revealing private data.",
			"Lampirkan saat melaporkan masalah di GitHub: berisi versi, pengaturan dan kejadian terbaru tanpa membuka data pribadi."),
		Match: []string{"~support report", "~laporan dukungan"}},
	{ID: "checksum", Cat: "app", Name: "Checksum (SHA-256)", Full: T("a fingerprint of a file", "sidik jari sebuah berkas"),
		Long: T("Compare the value next to the exe with PowerShell: Get-FileHash \"Dashboard Fibocom FM350 GL.exe\".",
			"Bandingkan nilai di samping exe dengan PowerShell: Get-FileHash \"Dashboard Fibocom FM350 GL.exe\"."),
		Match: []string{"SHA-256", "~checksum"}, Lesson: "app.av"},
	{ID: "falsepos", Cat: "app", Name: "False positive", NameID: "Positif palsu", Full: T("a harmless file flagged by antivirus", "berkas aman yang ditandai antivirus"),
		Long: T("Antivirus programs judge unknown files by rules of thumb (heuristics), so a harmless one can look suspicious. Check the checksum, then report the false positive to the antivirus vendor; never turn the antivirus off for the app.",
			"Program antivirus menilai berkas yang belum dikenal dengan aturan kira-kira (heuristik), sehingga berkas aman bisa tampak mencurigakan. Periksa checksum, lalu laporkan positif palsu ke vendor antivirus; jangan pernah mematikan antivirus demi aplikasi."),
		Match: []string{"~false positive", "~false positives", "~positif palsu", "~antivirus", "~heuristics", "~heuristik", "Microsoft Defender"}, Lesson: "app.av"},
	{ID: "smartai", Cat: "app", Name: "Smart AI", Full: T("the app's co-pilot", "kopilot aplikasi"),
		Long: T("Every answer is about your own connection. Actions it proposes always wait for your approval.",
			"Setiap jawaban membahas koneksi Anda sendiri. Tindakan yang diusulkannya selalu menunggu persetujuan Anda."),
		Match: []string{"Smart AI"}, Lesson: "app.claude"},
	{ID: "cloud", Cat: "app", Name: "Cloud", Full: T("other people's computers on the internet", "komputer milik pihak lain di internet"),
		Long: T("Cloud mode needs your own API key. Only the question, a short status and masked tool results leave the PC; without internet, Smart AI returns to its local answers.",
			"Mode cloud memerlukan kunci API Anda sendiri. Hanya pertanyaan, ringkasan status dan hasil alat yang disamarkan yang keluar dari PC; tanpa internet, Smart AI kembali ke jawaban lokalnya."),
		Match: []string{"~cloud mode", "~mode cloud", "~cloud"}, Lesson: "app.claude"},
	{ID: "template", Cat: "app", Name: "Template question", NameID: "Pertanyaan template", Full: T("a question offered as a button", "pertanyaan yang ditawarkan sebagai tombol"),
		Long: T("Template questions are how the local Smart AI teaches without ever guessing: you explore the tree branch by branch.",
			"Pertanyaan template adalah cara Smart AI lokal mengajar tanpa pernah menebak: Anda menjelajahi pohonnya cabang demi cabang."),
		Match: []string{"~template question", "~template questions", "~pertanyaan template"}},

	// ------------------------------------------------------------ the game
	{ID: "zone", Cat: "game", Name: "Zone", NameID: "Zona", Full: T("one area of the app", "satu wilayah aplikasi"),
		Long: T("The strip at the top of a zone says what you learn there; \"Learn with Smart AI\" opens its first lesson.",
			"Strip di atas zona menjelaskan apa yang dipelajari di sana; \"Belajar dengan Smart AI\" membuka pelajaran pertamanya."),
		Match: []string{"~zone", "~zones", "~zona"}},
	{ID: "mission", Cat: "game", Name: "Mission & quests", NameID: "Misi & tantangan", Full: T("the goals of the game", "tujuan-tujuan permainan"),
		Long: T("A stage turns green once it is done; a red one tells you what to fix. Quests show their progress bar on the dashboard.",
			"Sebuah tahap menjadi hijau setelah selesai; yang merah memberi tahu apa yang perlu diperbaiki. Tantangan menampilkan bilah kemajuannya di dasbor."),
		Match: []string{"~mission", "~missions", "~quest", "~quests", "~misi", "~tantangan", "~stage", "~stages", "~tahap"}},
	{ID: "loadout", Cat: "game", Name: "Loadout", Full: T("the settings Smart AI equips for you", "setelan yang dipasang Smart AI untuk Anda"),
		Long: T("Tap a module to hear why it is set that way. A MANUAL badge means you chose the value yourself.",
			"Ketuk sebuah modul untuk mendengar alasannya. Lencana MANUAL berarti Anda sendiri yang memilih nilainya."),
		Match: []string{"~loadout"}},
	{ID: "medal", Cat: "game", Name: "Medal", NameID: "Medali", Full: T("an achievement", "sebuah pencapaian"),
		Long: T("Some medals are secret until you find them. The Achievements zone lists them all with their progress.",
			"Sebagian medali rahasia sampai Anda menemukannya. Zona Pencapaian menampilkan semuanya beserta kemajuannya."),
		Match: []string{"~medal", "~medals", "~medali", "~achievement", "~achievements", "~pencapaian"}, Lesson: "ach.next"},
	{ID: "xp", Cat: "game", Name: "XP", Full: T("experience points", "poin pengalaman"),
		Long: T("Every zone has medals to earn and Smart AI topics to discover. XP turns learning the modem into a game.",
			"Setiap zona punya medali untuk diraih dan topik Smart AI untuk ditemukan. XP menjadikan belajar modem sebuah permainan."),
		Match: []string{"XP"}, Lesson: "ach.level"},
	{ID: "level", Cat: "game", Name: "Level & rank", NameID: "Level & pangkat", Full: T("your progress in the game", "kemajuan Anda dalam permainan"),
		Long: T("Each level needs more XP than the one before. Your level and rank sit in the top-left badge of the app.",
			"Setiap level butuh XP lebih banyak dari sebelumnya. Level dan pangkat Anda ada di lencana kiri atas aplikasi."),
		Match: []string{"LEVEL", "Level", "/Level [0-9]{1,2} — \\p{L}+", "~Recruit to Operator", "~Rekrut ke Operator", "~your level", "~level Anda", "~reached level", "~mencapai level", "~levels and milestones", "~rank", "~ranks", "~peringkat", "~pangkat"}, MatchOn: map[string][]string{"achievements": {"~level"}}, Lesson: "ach.level"},
	{ID: "mastery", Cat: "game", Name: "Mastery", NameID: "Penguasaan", Full: T("medals earned in a zone", "medali yang diraih di sebuah zona"),
		Long: T("Tap the mastery bar to see the zone's medals in the Achievements zone.",
			"Ketuk bilah penguasaan untuk melihat medali zona itu di zona Pencapaian."),
		Match: []string{"~mastery", "~penguasaan"}},
	{ID: "explorer", Cat: "game", Name: "Explorer", NameID: "Penjelajah", Full: T("Smart AI topics discovered", "topik Smart AI yang sudah ditemukan"),
		Long: T("The explorer map shows every branch and its progress. Discovering topics earns medals, glossary terms included.",
			"Peta penjelajah menampilkan setiap cabang dan kemajuannya. Menemukan topik memberi medali, termasuk istilah glosarium."),
		Match: []string{"~explorer", "~explorer map", "~penjelajah", "~peta penjelajah"}},
	{ID: "quiz", Cat: "game", Name: "Word quiz", NameID: "Kuis kata", Full: T("five quick questions", "lima pertanyaan cepat"),
		Long: T("It starts with the words you have not learned yet. A perfect score earns a medal, and a wrong answer simply shows you the explanation.",
			"Kuis dimulai dari kata yang belum Anda pelajari. Nilai sempurna memberi medali, dan jawaban yang keliru cukup menampilkan penjelasannya."),
		Match: []string{"~quiz", "~quizzes", "~word quiz", "~word quizzes", "~kuis", "~kuis kata"}, Lesson: "ach.next"},
	{ID: "copilot", Cat: "game", Name: "Co-pilot", NameID: "Kopilot", Full: T("Smart AI at your side", "Smart AI di samping Anda"),
		Long: T("Press \"Ask Smart AI\" whenever the co-pilot says something you want to understand better.",
			"Tekan \"Tanya Smart AI\" kapan pun kopilot mengatakan sesuatu yang ingin Anda pahami lebih dalam."),
		Match: []string{"~co-pilot", "~copilot", "~kopilot"}},
}

// this PC's values for terms of this file that have one (set on the
// combined list, which the questions point into)
func init() {
	for i := range glossary {
		g := &glossary[i]
		switch g.ID {
		case "cellid":
			g.Live = func(s engine.Snapshot) string {
				if c := s.Signal.Serving; c != nil && c.CellID > 0 {
					out := fmt.Sprintf("Cell ID %d", c.CellID)
					if c.TAC > 0 {
						out += fmt.Sprintf(" · TAC %d", c.TAC)
					}
					return out
				}
				return ""
			}
		case "operator":
			g.Live = func(s engine.Snapshot) string { return nzs(s.Operator.Serving, s.Signal.Operator) }
		case "netmode":
			g.Live = func(s engine.Snapshot) string { return s.Signal.Tech }
		}
	}
}
