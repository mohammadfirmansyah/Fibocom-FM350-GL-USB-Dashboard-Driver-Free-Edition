package ai

// The AT dictionary: the commands the app sends, the ones it shows in the
// modem data and the log, and those a curious user may type in the terminal.
// Each one is a word of the glossary like any other, with an essence of its
// own, the way to read its answer and its part on the Diagnostics page.
//
// The answers quoted here come from an FM350-GL; the names and values follow
// the standards (3GPP TS 27.007 and 27.005). MediaTek's private commands have
// no public manual, so they are explained honestly as the family they are.

import (
	"net/url"
	"strings"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/i18n"
)

// What a command does when you send it. The terminal shows it beside the
// explanation, and the lesson tells how to type it.
const (
	atAsk    = "ask"    // only reads
	atSet    = "set"    // = changes a setting of the modem
	atRisk   = "risk"   // = can cut the connection, restart the modem or lock the SIM: the terminal asks first
	atCost   = "cost"   // can cost credit: the terminal asks first
	atReport = "report" // sent by the modem on its own
	atAbsent = "absent" // the FM350-GL does not have it
	atFamily = "family" // a whole group of commands
)

type atCommand struct {
	id, cat string
	name    string // as typed, several with " / "
	use     string
	try     string // a form that only reads, ready to type ("" = none)
	full    i18n.Text
	core    i18n.Text // the essence, different from every other word
	more    i18n.Text // how to read the answer
	here    i18n.Text // its part on the Diagnostics page
	long    i18n.Text // how to type it, when the usual sentence does not fit
	match   []string  // further spellings
}

// atChapters are the groups of the dictionary.
var atChapters = []termCat{
	{"atm", "⌨", T("AT commands: the modem itself", "Perintah AT: modemnya sendiri"),
		T("The commands about the modem: who it is, how warm it is, its clock and its main switch. Pick one.",
			"Perintah tentang modemnya: siapa dia, seberapa panas, jamnya dan sakelar utamanya. Pilih salah satu.")},
	{"ats", "🔑", T("AT commands: SIM & eSIM", "Perintah AT: SIM & eSIM"),
		T("The commands that talk to the SIM: PIN, card number, slots and the eSIM chip. Pick one.",
			"Perintah yang berbicara dengan SIM: PIN, nomor kartu, slot dan chip eSIM. Pilih salah satu.")},
	{"atn", "📡", T("AT commands: network & signal", "Perintah AT: jaringan & sinyal"),
		T("The commands about the operator, the registration, the towers and the reception. Pick one.",
			"Perintah tentang operator, registrasi, menara dan penerimaan sinyal. Pilih salah satu.")},
	{"atd", "🔌", T("AT commands: data session", "Perintah AT: sesi data"),
		T("The commands that open the way to the internet: APN, address, name servers and speed limit. Pick one.",
			"Perintah yang membuka jalan ke internet: APN, alamat, server nama dan batas kecepatan. Pilih salah satu.")},
	{"atx", "✉", T("AT commands: SMS & phonebook", "Perintah AT: SMS & buku telepon"),
		T("The commands for texts, operator codes and the phonebook. Pick one.",
			"Perintah untuk pesan, kode operator dan buku telepon. Pilih salah satu.")},
}

// atForm is what may follow the name of a command: ? reads, =? lists the
// permitted values, = sets or selects something.
const atForm = `(?:=\?|\?|=[^\s;]*)?`

// terms turns a command into a word of the glossary.
func (c *atCommand) term() gTerm {
	g := gTerm{ID: c.id, Cat: c.cat, Name: c.name, Full: c.full, Core: c.core, More: c.more, Long: c.usage(), Match: c.match, Use: c.use, Try: c.try}
	for _, n := range strings.Split(c.name, " / ") {
		if cmd, ok := strings.CutPrefix(n, "AT+"); ok && c.use != atFamily {
			g.Match = append(g.Match, `/(?:AT)?\+`+cmd+atForm)
		}
	}
	return g
}

// usage tells how to type the command and what can happen.
func (c *atCommand) usage() i18n.Text {
	if c.long.EN != "" {
		return c.long
	}
	code := "`" + c.try + "`"
	switch {
	case c.use == atAsk && strings.Contains(c.try, "="):
		return T("Type "+code+"; what follows the = only says what to read, and nothing is changed.", "Ketik "+code+"; yang ada setelah = hanya menyebut apa yang dibaca, dan tidak ada yang berubah.")
	case c.use == atAsk:
		return T("Type "+code+"; it only reads, so you may send it as often as you like.", "Ketik "+code+"; perintah ini hanya membaca, jadi boleh dikirim sesering yang Anda mau.")
	case c.use == atSet && c.try != "":
		return T("Type "+code+" to see the present value. With = and a new value the modem changes, and the app may set it back.", "Ketik "+code+" untuk melihat nilai saat ini. Dengan = dan nilai baru, modem berubah, dan aplikasi bisa mengembalikannya.")
	case c.use == atSet:
		return T("It takes its values after an = and changes the modem, so know what you write.", "Nilainya ditulis setelah tanda = dan mengubah modem, jadi pastikan Anda paham isinya.")
	case c.use == atRisk && c.try != "":
		return T("Type "+code+" to look, which is safe. Everything else can cut the connection, restart the modem or lock the SIM, and needs your yes.", "Ketik "+code+" untuk melihat, itu aman. Selebihnya bisa memutus koneksi, memulai ulang modem atau mengunci SIM, dan perlu persetujuan Anda.")
	case c.use == atRisk:
		return T("It can cut the connection, restart the modem or lock the SIM. Nothing goes out before you say yes.", "Perintah ini bisa memutus koneksi, memulai ulang modem atau mengunci SIM. Tidak ada yang dikirim sebelum Anda setuju.")
	case c.use == atCost:
		return T("It can cost credit, so nothing goes out before you say yes.", "Perintah ini bisa memakan pulsa, jadi tidak ada yang dikirim sebelum Anda setuju.")
	case c.use == atReport:
		return T("This line is sent by the modem on its own, whenever there is a reason.", "Baris ini dikirim modem atas kemauannya sendiri, setiap kali ada alasannya.")
	}
	return T("This modem answers it with `+CME ERROR: unknown`.", "Modem ini menjawabnya dengan `+CME ERROR: unknown`.")
}

// atTerms are the words of the dictionary, the families last. Where a command
// and its family both fit, the first one wins; that is also why the whole
// dictionary stands before the general word "AT commands".
func atTerms() []gTerm {
	var single, family []gTerm
	for i := range atCommands {
		if c := &atCommands[i]; c.use == atFamily {
			family = append(family, c.term())
		} else {
			single = append(single, c.term())
		}
	}
	return append(single, family...)
}

// terminalOption offers to put a command into the terminal of the
// Diagnostics page, where one press sends it.
func terminalOption(nodeID string) (Option, bool) {
	if !isGlossaryTerm(nodeID) {
		return Option{}, false
	}
	i := glossaryIndex(nodeID[strings.LastIndex(nodeID, ".")+1:])
	if i < 0 || glossary[i].Try == "" {
		return Option{}, false
	}
	return Option{ID: "page:diagnostics?at=" + url.QueryEscape(glossary[i].Try), Label: S("Put it into the terminal", "Masukkan ke terminal"), Icon: "⌨", Kind: "page"}, true
}

func init() {
	for i := range atCommands {
		defsDiagnostics[atCommands[i].id] = atCommands[i].here
	}
}
