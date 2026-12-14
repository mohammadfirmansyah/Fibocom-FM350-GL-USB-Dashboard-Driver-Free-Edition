package ai

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/appinfo"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/config"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/engine"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/i18n"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/modem"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/usage"
)

func TestParseBytes(t *testing.T) {
	cases := map[string]int64{"50 GB": 50 << 30, "1,5gb": 3 << 29, "500 MB": 500 << 20, "2T": 2 << 40, "30": 30 << 30, "0": 0}
	for in, want := range cases {
		got, ok := ParseBytes(in)
		if !ok || got != want {
			t.Errorf("ParseBytes(%q) = %d,%v want %d", in, got, ok, want)
		}
	}
	if _, ok := ParseBytes("banyak"); ok {
		t.Error("garbage accepted")
	}
}

func TestMasking(t *testing.T) {
	if got := MaskNumber("+6281234567890"); got != "+628•••••••890" {
		t.Errorf("MaskNumber = %q", got)
	}
	if got := MaskNumber("3636"); got != "3636" {
		t.Errorf("short code masked: %q", got)
	}
	if got := MaskID("8962090000001234"); got != "••••1234" {
		t.Errorf("MaskID = %q", got)
	}
}

func TestToolsWellFormed(t *testing.T) {
	seen := map[string]bool{}
	for _, tl := range Tools() {
		if seen[tl.Name] {
			t.Errorf("duplicate tool %s", tl.Name)
		}
		seen[tl.Name] = true
		if tl.Run == nil || tl.Description == "" {
			t.Errorf("tool %s incomplete", tl.Name)
		}
		if tl.Risk > RiskRead && tl.Explain == nil {
			t.Errorf("risky tool %s has no confirmation text", tl.Name)
		}
		for _, r := range tl.Required {
			if _, ok := tl.Schema[r]; !ok {
				t.Errorf("tool %s requires undeclared %s", tl.Name, r)
			}
		}
	}
	if len(cloudTools(false)) != len(Tools()) || len(cloudTools(true)) != len(Tools()) {
		t.Error("cloud tool conversion incomplete")
	}
}

// TestTreeIntegrity checks the question tree: every question has an answer
// or follow-ups, every link points to a real question, both languages are
// filled in and no question is unreachable.
func TestTreeIntegrity(t *testing.T) {
	if catalog["root"] == nil {
		t.Fatal("no root node")
	}
	kinds := map[string]bool{KindMenu: true, KindInfo: true, KindAction: true, KindGuide: true}
	pages := map[string]bool{"home": true, "signal": true, "usage": true, "stats": true, "sms": true, "sim": true,
		"diagnostics": true, "settings": true, "achievements": true, "ai": true}
	for _, n := range ordered {
		if !kinds[n.Kind] {
			t.Errorf("%s: unknown kind %q", n.ID, n.Kind)
		}
		if n.Answer == nil {
			t.Errorf("%s: no answer", n.ID)
		}
		if n.Label.EN == "" || n.Label.ID == "" {
			t.Errorf("%s: label missing a language (%q / %q)", n.ID, n.Label.EN, n.Label.ID)
		}
		if n.Kind == KindMenu && len(n.children) == 0 && n.Dynamic == nil {
			t.Errorf("%s: menu without questions", n.ID)
		}
		if n.Param {
			if n.Title == nil {
				t.Errorf("%s: parameterized question without a title", n.ID)
			}
			if p := catalog[n.parent]; p == nil || p.Dynamic == nil {
				t.Errorf("%s: parameterized question needs a parent with live options", n.ID)
			}
		}
		if n.ID != "root" && catalog[n.parent] == nil {
			t.Errorf("%s: orphan (parent %q missing)", n.ID, n.parent)
		}
		for _, id := range n.Next {
			c := catalog[id]
			switch {
			case c == nil:
				t.Errorf("%s: follow-up %q does not exist", n.ID, id)
			case c.Param:
				t.Errorf("%s: follow-up %q is parameterized", n.ID, id)
			}
		}
		for _, pg := range n.Pages {
			if !pages[pg] {
				t.Errorf("%s: unknown page %q", n.ID, pg)
			}
		}
	}
	if n := TotalQuestions(); n < 130 {
		t.Errorf("only %d questions", n)
	}
}

// TestInsightNodes keeps insight links valid.
func TestInsightNodes(t *testing.T) {
	for _, id := range []string{"app.service", "fix.busy", "data.limit", "data.forecast", "data.plan", "sig.improve",
		"sig.temp", "fix.drops", "fix.noint", "sim.esim.notify", "msg.storage", "msg.inbox", "sim.status"} {
		if n, _ := resolveNode(id); n == nil {
			t.Errorf("insight links to missing question %q", id)
		}
	}
}

// TestEveryAnswerRuns asks every question in both languages against an engine
// without a modem: each must produce an answer (or a confirmation) and a
// keyboard, never a panic or an empty reply.
func TestEveryAnswerRuns(t *testing.T) {
	dir := testDataDir(t)
	store, err := config.Open(filepath.Join(dir, "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	e := engine.New(store, engine.Options{NoModem: true})
	a := New(e)
	defer i18n.Set(i18n.EN)

	params := map[string]string{"msg.balance.sms": "smartfren-cek", "msg.balance.ussd": "*123#", "sim.slot.to": "2",
		"sim.slot.mark": "2", "sim.esim.on": "1234", "net.schedule.run": "x"}
	for _, lang := range []string{i18n.EN, i18n.ID} {
		for _, n := range ordered {
			if n.Probe {
				continue // runs network probes
			}
			i18n.Set(lang) // the language questions switch it
			id := n.ID
			if n.Param {
				id += ":" + params[n.ID]
			}
			var text strings.Builder
			var opts []Option
			confirm, done := false, false
			_, err := a.Ask(context.Background(), "", id, "local", func(ev ChatEvent) {
				switch ev.Type {
				case "delta":
					text.WriteString(ev.Text)
				case "options":
					opts = ev.Options
				case "confirm":
					confirm = true
				case "done":
					done = true
				}
			})
			if err != nil {
				t.Errorf("[%s] %s: %v", lang, id, err)
				continue
			}
			if !done {
				t.Errorf("[%s] %s: no done event", lang, id)
			}
			if strings.TrimSpace(text.String()) == "" && !confirm {
				t.Errorf("[%s] %s: empty answer", lang, id)
			}
			if strings.Contains(text.String(), "%!") {
				t.Errorf("[%s] %s: format error in %q", lang, id, text.String())
			}
			if len(opts) == 0 {
				t.Errorf("[%s] %s: no follow-up buttons", lang, id)
			}
		}
	}
	if a.progressView().Discovered == 0 {
		t.Error("discovery progress not recorded")
	}
}

// testDataDir points the app's data folder at a fresh temporary folder. A
// medal may still be on its way to the disk when the test ends, so the folder
// is removed until it stays away.
func testDataDir(t *testing.T) string {
	dir, err := os.MkdirTemp("", "fm350-ai-test-")
	if err != nil {
		t.Fatal(err)
	}
	appinfo.SetDataDir(dir)
	t.Cleanup(func() {
		appinfo.SetDataDir("")
		for i := 0; i < 30; i++ {
			_ = os.RemoveAll(dir)
			time.Sleep(100 * time.Millisecond)
			if _, err := os.Stat(dir); os.IsNotExist(err) {
				break
			}
		}
	})
	return dir
}

func TestBoundary(t *testing.T) {
	dir := testDataDir(t)
	store, err := config.Open(filepath.Join(dir, "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	a := New(engine.New(store, engine.Options{NoModem: true}))
	var text strings.Builder
	var opts []Option
	_, _ = a.Ask(context.Background(), "", "please tell me a joke", "local", func(ev ChatEvent) {
		if ev.Type == "delta" {
			text.WriteString(ev.Text)
		}
		if ev.Type == "options" {
			opts = ev.Options
		}
	})
	if !strings.Contains(text.String(), boundary()) {
		t.Errorf("free text got %q, want the boundary message", text.String())
	}
	if len(opts) == 0 {
		t.Error("the boundary answer must offer the main menu")
	}
}

// Everything Claude receives from the app goes through encodeResult: no
// identifiers, no addresses and nothing that names the cell (a place).
func TestWhatClaudeReceivesNamesNoPlace(t *testing.T) {
	cell := modem.Cell{Serving: true, RAT: "LTE", Band: "B3", PCI: 300, TAC: 0x1234, CellID: 0xABCDE01, ENB: 0xABCDE, Sector: 1}
	got := encodeResult(map[string]any{
		"serving": cell, "sessions": []usage.Session{{Tech: "5G NSA", IP: "10.23.4.5"}}, "driver": "version 3.22.43.1",
		"sim": "+6281234567890", "gateway": "10.23.4.1",
	}, "3.22.43.1")
	for _, s := range []string{"4660", "180150785", "703710", "tac", "cellId", "10.23.4.5", "10.23.4.1", "81234567890"} {
		if strings.Contains(got, s) {
			t.Errorf("%s reaches the cloud: %s", s, got)
		}
	}
	for _, s := range []string{`"band":"B3"`, `"pci":300`, "5G NSA", "version 3.22.43.1"} {
		if !strings.Contains(got, s) {
			t.Errorf("%s is missing: %s", s, got)
		}
	}
	if got := encodeResult("connected, IP 10.23.4.5"); got != "connected, IP 10.•.•.•" {
		t.Errorf("text result %q", got)
	}
}

func TestTrueMinus(t *testing.T) {
	for in, want := range map[string]string{
		"RSRP — yours: -98 dBm. Above −80 dBm": "RSRP — yours: −98 dBm. Above −80 dBm",
		"-3 dB (-12)":                            "−3 dB (−12)",
		"since 2026-12-14, 5G-ready, list:\n- 5": "since 2026-12-14, 5G-ready, list:\n- 5",
		"type `AT+X=1, -1` to get -1":            "type `AT+X=1, -1` to get −1",
	} {
		if got := trueMinus(in); got != want {
			t.Errorf("%q → %q, want %q", in, got, want)
		}
	}
}
