package setup

import (
	"errors"
	"strings"
	"testing"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/device"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/i18n"
)

func ids(cs []Choice) []string {
	out := make([]string, 0, len(cs))
	for _, c := range cs {
		out = append(out, c.ID)
	}
	return out
}

func hasID(cs []Choice, id string) bool {
	for _, c := range cs {
		if c.ID == id {
			return true
		}
	}
	return false
}

func TestSetupAssistantChoices(t *testing.T) {
	defer i18n.Set(i18n.Lang())
	ready := PreflightReport{Ready: true, Mode: "install", Checks: []Check{{ID: "windows", Title: "Windows", Status: "ok", Detail: "Windows 11"}}}

	type tc struct{ id, want, action string }
	run := func(lang string, cases []tc) {
		i18n.Set(lang)
		for _, c := range cases {
			r, err := Answer(c.id, ready)
			if err != nil || !strings.Contains(r.Text, c.want) || r.Action != c.action {
				t.Errorf("[%s] %q → action %q text %.70q err %v; want %q / %q", lang, c.id, r.Action, r.Text, err, c.want, c.action)
			}
		}
	}
	run(i18n.EN, []tc{
		{"", "Smart AI", ""},
		{ChoiceRecheck, "Everything is ready", ""},
		{ChoiceInstall, "Ready!", "install"},
		{ChoiceWhat, "What will be installed", ""},
		{ChoiceService, "heart of the app", ""},
		{ChoiceSafe, "Safe:", ""},
		{ChoiceInternet, "does not need the internet", ""},
		{ChoiceTime, "About one minute", ""},
		{ChoiceAdmin, "Administrator rights", ""},
		{ChoiceModem, "The modem is not visible yet", ""},
		{ChoiceDriver, "MediaTek USB Port", ""},
		{ChoiceSIM, "SIM & eSIM", ""},
		{ChoiceSmartAI, "two modes", ""},
		{ChoiceScripts, "replaces the Fibocom Connect", ""},
		{ChoiceUninstall, "Remove it at any time", ""},
		{ChoiceWhyNot, "Nothing is blocking it", ""},
		{ChoiceStart, "not installed yet", ""},
		{" what ", "What will be installed", ""}, // ids are trimmed
	})
	run(i18n.ID, []tc{
		{"", "Halo!", ""},
		{ChoiceInstall, "Siap!", "install"},
		{ChoiceWhat, "Yang akan dipasang", ""},
		{ChoiceSafe, "Aman:", ""},
		{ChoiceTime, "Sekitar satu menit", ""},
		{ChoiceUninstall, "Menghapus kapan saja", ""},
	})

	// unknown ids are refused, in the active language
	i18n.Set(i18n.EN)
	if _, err := Answer("format_disk", ready); !errors.Is(err, ErrUnknownChoice) || err.Error() != "unknown question" {
		t.Errorf("unknown choice: %v", err)
	}
	i18n.Set(i18n.ID)
	if _, err := Answer("format_disk", ready); err == nil || err.Error() != "pertanyaan tidak dikenal" {
		t.Errorf("unknown choice (id): %v", err)
	}
}

func TestSetupAssistantMenu(t *testing.T) {
	defer i18n.Set(i18n.Lang())
	ready := PreflightReport{Ready: true, Mode: "install"}

	// every entry of the menu answers, in both languages, with labels
	// written for that language and no duplicate ids
	labels := map[string]map[string]string{}
	for _, lang := range []string{i18n.EN, i18n.ID} {
		i18n.Set(lang)
		menu := Menu(ready)
		if len(menu) < 12 || menu[0].ID != ChoiceInstall || !menu[0].Primary {
			t.Fatalf("[%s] menu: %v", lang, ids(menu))
		}
		seen := map[string]bool{}
		for _, c := range menu {
			if seen[c.ID] {
				t.Errorf("[%s] duplicate menu id %q", lang, c.ID)
			}
			seen[c.ID] = true
			if strings.TrimSpace(c.Label) == "" {
				t.Errorf("[%s] %q has no label", lang, c.ID)
			}
			if labels[c.ID] == nil {
				labels[c.ID] = map[string]string{}
			}
			labels[c.ID][lang] = c.Label
			r, err := Answer(c.ID, ready)
			if err != nil || r.Text == "" || len(r.Menu) != len(menu) {
				t.Errorf("[%s] %q: %v %+v", lang, c.ID, err, r)
			}
			for _, f := range r.Choices {
				if !seen[f.ID] && !hasID(menu, f.ID) {
					t.Errorf("[%s] %q offers %q, which is not in the menu", lang, c.ID, f.ID)
				}
			}
		}
	}
	for id, l := range labels {
		if id != ChoiceSmartAI && l[i18n.EN] == l[i18n.ID] {
			t.Errorf("%q has the same label in both languages: %q", id, l[i18n.EN])
		}
	}

	// the install verb follows the mode
	i18n.Set(i18n.EN)
	for mode, want := range map[string]string{"install": "Install now", "upgrade": "Update now", "reinstall": "Reinstall", "downgrade": "Install this version"} {
		p := ready
		p.Mode = mode
		if m := Menu(p); m[0].Label != want {
			t.Errorf("mode %s: install label %q, want %q", mode, m[0].Label, want)
		}
	}
	// the modem entry reads differently once the modem is plugged in
	plugged := ready
	plugged.Device = device.Info{Present: true, ATPort: "COM9"}
	for _, c := range Menu(plugged) {
		if c.ID == ChoiceModem && c.Label != "Is my modem detected?" {
			t.Errorf("modem label with a modem present: %q", c.Label)
		}
	}
	if r, _ := Answer(ChoiceModem, plugged); !strings.Contains(r.Text, "COM9") {
		t.Errorf("modem answer with a modem present: %q", r.Text)
	}
}

func TestSetupAssistantStates(t *testing.T) {
	defer i18n.Set(i18n.Lang())
	i18n.Set(i18n.EN)

	// blocked: no install action anywhere, the reason is given
	blocked := PreflightReport{Ready: false, Mode: "install", Checks: []Check{{Title: "Windows", Status: "fail", Detail: "too old"}}}
	if hasID(Menu(blocked), ChoiceInstall) || !hasID(Menu(blocked), ChoiceWhyNot) {
		t.Errorf("blocked menu: %v", ids(Menu(blocked)))
	}
	for _, id := range []string{ChoiceInstall, ChoiceWhyNot, ""} {
		r, err := Answer(id, blocked)
		if err != nil || r.Action != "" || !strings.Contains(r.Text, "too old") || hasID(r.Choices, ChoiceInstall) {
			t.Errorf("blocked %q: %v %+v", id, err, r)
		}
	}

	// ready: "why not" is not offered
	ready := PreflightReport{Ready: true, Mode: "install"}
	if hasID(Menu(ready), ChoiceWhyNot) || hasID(Menu(ready), ChoiceStart) {
		t.Errorf("ready menu: %v", ids(Menu(ready)))
	}

	// installed but stopped: starting the service is offered and runs
	stopped := PreflightReport{Ready: true, Mode: "reinstall", State: State{Installed: true, ServiceExists: true}}
	m := Menu(stopped)
	if len(m) < 2 || m[0].ID != ChoiceStart || !m[0].Primary || m[1].ID != ChoiceInstall {
		t.Errorf("stopped menu: %v", ids(m))
	}
	if r, _ := Answer(ChoiceStart, stopped); r.Action != "start_service" {
		t.Errorf("start with a stopped service: %+v", r)
	}
	if r, _ := Answer("", stopped); !strings.Contains(r.Text, "stopped") || !hasID(r.Choices, ChoiceStart) {
		t.Errorf("greeting with a stopped service: %+v", r)
	}
	running := stopped
	running.State.ServiceRunning = true
	if r, _ := Answer(ChoiceStart, running); r.Action != "" || !strings.Contains(r.Text, "already running") {
		t.Errorf("start with a running service: %+v", r)
	}

	// the greeting lists only what needs attention
	warn := PreflightReport{Ready: true, Mode: "upgrade", State: State{InstalledVersion: "2026.1.0"},
		Checks: []Check{{Title: "Windows", Status: "ok", Detail: "fine"}, {Title: "Old scripts", Status: "warn", Detail: "2 running"}}}
	g, _ := Answer("", warn)
	if strings.Contains(g.Text, "fine") || !strings.Contains(g.Text, "2 running") || !strings.Contains(g.Text, "2026.1.0") {
		t.Errorf("greeting: %q", g.Text)
	}
}

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"2026.12.0", "2026.12.0", 0}, {"2026.12.1", "2026.12.0", 1}, {"2026.9.0", "2026.12.0", -1},
		{"2027.1", "2026.12.5", 1}, {"v2026.12.0", "2026.12", 0},
	}
	for _, c := range cases {
		if got := CompareVersions(c.a, c.b); got != c.want {
			t.Errorf("CompareVersions(%s,%s)=%d want %d", c.a, c.b, got, c.want)
		}
	}
}
