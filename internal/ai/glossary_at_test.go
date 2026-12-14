package ai

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/config"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/engine"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/i18n"
)

// listedByModem is what an FM350-GL answers to AT+CLAC.
const listedByModem = `AT+CMEE AT+ESUO AT+ELCE AT+EFD AT+ESSTQ AT+ESIMAPP AT+CTZR AT+ECSG AT+EFCELL AT+ECELL AT+EONS AT+EOPS AT+COPS AT+ECAL
	AT+EDRAT AT+EMODCFG AT+ECREG AT+ECGREG AT+CIREG AT+ECEREG AT+EREGINFO AT+EIPRL AT+EDEFROAM AT+EPBSE AT+ENBR AT+CPOL AT$ROAM AT+EFSS AT+ERFTX
	AT+ESRVSTATE AT+EAPC AT+EROAMBAR AT+CAPL AT+ERAT AT+EGMSS AT+ERPRAT AT+E5GOPT`

// commandEntry is the entry a command on the Diagnostics page leads to.
func commandEntry(f *glossFinder, cmd string) *gTerm {
	for _, h := range f.find(cmd) {
		if h.start == 0 {
			return &glossary[glossaryIndex(h.id)]
		}
	}
	return nil
}

// TestEveryATCommandIsExplained: each command the app sends, offers or
// understands has an entry of its own in the AT dictionary, and whatever else
// the modem lists belongs at least to a family.
func TestEveryATCommandIsExplained(t *testing.T) {
	f := newGlossFinder(t, "diagnostics")
	command := regexp.MustCompile(`\bAT(?:\+[A-Z][A-Z0-9]+|E[01]|I\b|&F)`)
	seen := map[string]string{}
	err := filepath.WalkDir("..", func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.HasSuffix(p, "_test.go") || strings.Contains(p, "glossary") || strings.Contains(p, "pages_") {
			return err
		}
		if e := filepath.Ext(p); e != ".go" && e != ".js" {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		for _, c := range command.FindAllString(string(b), -1) {
			if seen[c] == "" {
				seen[c] = filepath.Base(p)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	delete(seen, "AT+XXX") // a stand-in in comments
	if len(seen) < 60 {
		t.Fatalf("only %d commands found in the sources", len(seen))
	}
	for c, file := range seen {
		for _, form := range []string{c, c + "?", c + "=?", c + "=1"} {
			if strings.HasSuffix(c, "I") && len(c) == 3 || c == "ATE0" || c == "ATE1" || c == "AT&F" {
				form = c
			}
			if g := commandEntry(f, form); g == nil || g.Use == "" || g.Use == atFamily {
				t.Errorf("%s (%s) has no entry in the AT dictionary", form, file)
				break
			}
		}
	}
	// the lines a modem sends on its own
	port, err := os.ReadFile(filepath.Join("..", "at", "port.go"))
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`alwaysURC = \[\]string\{([^}]*)\}`).FindStringSubmatch(string(port))
	if m == nil {
		t.Fatal("list of spontaneous lines not found")
	}
	for _, q := range regexp.MustCompile(`"([^"]+)"`).FindAllStringSubmatch(m[1], -1) {
		if g := commandEntry(f, strings.TrimSuffix(q[1], ":")); g == nil || g.Use == "" || g.Use == atFamily {
			t.Errorf("%s has no entry in the AT dictionary", q[1])
		}
	}
	for _, c := range strings.Fields(listedByModem) {
		if g := commandEntry(f, c); g == nil {
			t.Errorf("%s, listed by the modem, is not explained", c)
		} else if strings.HasPrefix(c, "AT+E") && g.Use == "" {
			t.Errorf("%s should lead to MediaTek's commands, not to %q", c, g.Name)
		}
	}
	// a command and its longer relatives do not get mixed up
	for c, want := range map[string]string{
		"AT+CSQ": "atcsq", "AT+CREG?": "atcreg", "AT+CGREG?": "atcgreg", "AT+C5GNSSAIRDP=?": "atc5gnssai", "AT+CMGS=20": "atcmgs",
		`AT+CLCK="SC",2`: "atclck", "+CMTI": "atcmti", "AT+CGEQOSRDP=1": "atcgeqosrdp", "AT+GTNEW=1": "atgt", "AT+ERAT?": "atmtk", "AT+CNEW?": "at", "AT": "at",
	} {
		if g := commandEntry(f, c); g == nil || g.ID != want {
			t.Errorf("%s leads to %+v, want %s", c, g, want)
		}
	}
}

// TestATDictionary: every entry knows what sending it does, and the form it
// offers for the terminal really only reads.
func TestATDictionary(t *testing.T) {
	uses := map[string]bool{atAsk: true, atSet: true, atRisk: true, atCost: true, atReport: true, atAbsent: true, atFamily: true}
	for _, c := range atCommands {
		if !uses[c.use] {
			t.Errorf("%s: unknown use %q", c.id, c.use)
		}
		if c.use == atAsk && c.try == "" {
			t.Errorf("%s only reads, but offers no form to try", c.id)
		}
		if c.try != "" {
			if engine.IsRiskyAT(c.try) {
				t.Errorf("%s: the form to try, %s, needs a confirmation", c.id, c.try)
			}
			if c.use != atAsk && !strings.HasSuffix(c.try, "?") && c.id != "atclck" {
				t.Errorf("%s: %s could change the modem", c.id, c.try)
			}
		}
		if c.use == atRisk || c.use == atCost {
			for _, n := range strings.Split(c.name, " / ") {
				if cmd := n + map[bool]string{true: "=1", false: ""}[strings.Contains(n, "+")]; !engine.IsRiskyAT(cmd) {
					t.Errorf("%s: the terminal would send %s without asking", c.id, cmd)
				}
			}
		}
		if _, ok := pageDef("diagnostics", c.id); !ok {
			t.Errorf("%s has no meaning on the Diagnostics page", c.id)
		}
	}
}

// TestATLessons: a lesson of the dictionary leads to the terminal, and the
// commands have medals of their own.
func TestATLessons(t *testing.T) {
	store, err := config.Open(filepath.Join(testDataDir(t), "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	e := engine.New(store, engine.Options{NoModem: true})
	a := New(e)
	learned, offered := 0, 0
	for i := range glossary {
		g := &glossary[i]
		if g.Use == "" || learned == 10 {
			continue
		}
		learned++
		var opts []Option
		if _, err := a.Ask(context.Background(), "", glossaryNode(g)+"@diagnostics", "local", func(ev ChatEvent) {
			if ev.Type == "options" {
				opts = ev.Options
			}
		}); err != nil {
			t.Fatal(err)
		}
		for _, o := range opts {
			if strings.HasPrefix(o.ID, "page:diagnostics?at=AT") {
				offered++
				if g.Try == "" || o.Label != S("Put it into the terminal", "Masukkan ke terminal") {
					t.Errorf("%s: unexpected option %+v", g.ID, o)
				}
			}
		}
	}
	if offered < 5 {
		t.Errorf("only %d of %d lessons lead to the terminal", offered, learned)
	}
	if c := a.glossaryCount(); c.Commands != 10 || c.Words != 0 || c.AllCommands != len(atCommands) || c.AllWords+c.AllCommands != len(glossary) {
		t.Errorf("count after ten commands: %+v", c)
	}
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		for _, m := range e.Achievements().Achievements {
			if m.ID == "at_10" && m.Unlocked {
				return
			}
		}
		if time.Now().After(end) {
			t.Fatal("the medal for ten AT commands was not awarded")
		}
	}
}

// TestATTextsAreReadable: code stands in backticks, so the interface can set
// it apart, and every backtick has a partner.
func TestATTextsAreReadable(t *testing.T) {
	for _, g := range glossary {
		for name, txt := range map[string]i18n.Text{"core": g.Core, "more": g.More, "long": g.Long} {
			for _, lang := range []string{i18n.EN, i18n.ID} {
				if s := txt.In(lang); strings.Count(s, "`")%2 != 0 || name == "core" && strings.Contains(s, "`") {
					t.Errorf("%s/%s [%s]: backticks: %q", g.ID, name, lang, s)
				}
			}
		}
	}
}
