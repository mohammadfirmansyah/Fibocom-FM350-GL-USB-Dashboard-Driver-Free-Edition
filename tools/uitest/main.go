// uitest clicks through the whole app in headless Microsoft Edge and writes a
// report. It is a module of its own, so the app does not depend on it.
//
// The dashboard runs as a console preview without modem access (--no-modem),
// so the installed app and the connection are not touched:
//
//	cd tools\uitest
//	go run . -exe "..\..\dist\Dashboard Fibocom FM350 GL.exe" -out report
//
// It opens every page, presses every button in English and in Indonesian,
// follows dialogs, and records messages, console errors, exceptions and failed
// requests. It checks the shell (zone tabs, Smart AI panel, theme), takes
// screenshots, measures at six window sizes whether anything is wider than
// the window, cut off or covered, and looks for words of the wrong language.
// This takes about an hour; -click=false leaves out the buttons (5 minutes).
//
// The setup screen is served by a test, with an administrator prompt that
// always cancels:
//
//	set FM350_SETUP_PREVIEW=15m
//	go test ./internal/setup -run TestPreview -v -timeout 20m
//	(in tools\uitest) go run . -setup-url "<the address it prints>" -out report-setup
//
// The exit code is 1 when a check failed, the console showed an error or
// something was wider than the window.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/chromedp/cdproto/browser"
	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/cdproto/input"
	"github.com/chromedp/cdproto/log"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/chromedp"
)

var (
	fExe      = flag.String("exe", "", "app executable (started in console preview mode)")
	fOut      = flag.String("out", "", "output folder")
	fEdge     = flag.String("edge", `C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe`, "Edge executable")
	fPages    = flag.String("pages", "", "comma-separated page ids (default: all)")
	fClick    = flag.Bool("click", true, "click every button")
	fClickID  = flag.Bool("click-id", true, "repeat the click pass in Indonesian")
	fShots    = flag.Bool("shots", true, "take screenshots")
	fSetupURL = flag.String("setup-url", "", "test the setup screen at this address instead of the dashboard")
)

type issue struct {
	Kind  string `json:"kind"`
	Text  string `json:"text"`
	Where string `json:"where"`
}

type clickResult struct {
	Lang    string   `json:"lang"`
	Page    string   `json:"page"`
	Label   string   `json:"label"`
	Nth     int      `json:"nth"`
	Skipped string   `json:"skipped,omitempty"`
	Toasts  []string `json:"toasts,omitempty"`
	Modal   string   `json:"modal,omitempty"`
	Modal2  string   `json:"modalAction,omitempty"`
	Toasts2 []string `json:"toastsAfterModal,omitempty"`
	Inline  []string `json:"inline,omitempty"`
	Nav     string   `json:"nav,omitempty"`
	Drawer  bool     `json:"drawer,omitempty"`
	Issues  []issue  `json:"issues,omitempty"`
}

type report struct {
	URL       string              `json:"url"`
	Checks    []string            `json:"checks"`
	Clicks    []clickResult       `json:"clicks"`
	Issues    []issue             `json:"issues"`
	Requests  map[string]int      `json:"failedRequests"`
	WrongLang map[string][]string `json:"wrongLanguage"`
	Overflow  []string            `json:"overflow"`
	Layout    []string            `json:"layout"`
	Shots     []string            `json:"shots"`
}

var (
	mu      sync.Mutex
	pending []issue
	where   = "start"
)

func record(kind, text string) {
	mu.Lock()
	defer mu.Unlock()
	pending = append(pending, issue{Kind: kind, Text: text, Where: where})
}

func take() []issue {
	mu.Lock()
	defer mu.Unlock()
	out := pending
	pending = nil
	return out
}

func setWhere(w string) {
	mu.Lock()
	where = w
	mu.Unlock()
}

var pagesAll = []string{"home", "ai", "signal", "usage", "sms", "sim", "stats", "achievements", "diagnostics",
	"settings?section=connection", "settings?section=network", "settings?section=watchdog", "settings?section=notify",
	"settings?section=schedules", "settings?section=ai", "settings?section=sim", "settings?section=sms",
	"settings?section=appearance", "settings?section=advanced", "settings?section=app"}

// never clicked even in the preview: they act on this computer, not on the modem
var deny = regexp.MustCompile(`(?i)uninstall|copot|hapus (instalasi|aplikasi)|stop (the )?(old|legacy)|hentikan skrip|skrip lama|old scripts|reset usb|usb reset|reset (the )?usb|install (the )?driver|pasang driver|reinstall|pasang ulang|open (the )?(log|data|app)? ?folder|buka folder|quit|exit app|keluar aplikasi|restart (the )?service|stop (the )?service|mulai ulang layanan|hentikan layanan`)

// buttons that dismiss a dialog
var cancelRe = regexp.MustCompile(`(?i)^(cancel|close|batal|tutup|not now|nanti|no|tidak|back|kembali|done|selesai|ok)$`)

const lib = `
(() => {
  if (window.__t) return;
  const vis = (el) => { const r = el.getBoundingClientRect(); if (r.width < 2 || r.height < 2) return false; if (el.checkVisibility && !el.checkVisibility()) return false; const cs = getComputedStyle(el); return cs.visibility !== 'hidden' && cs.display !== 'none'; };
  const lab = (el) => ((el.getAttribute('aria-label') || el.getAttribute('title') || el.innerText || el.textContent || '').replace(/\s+/g, ' ').trim().slice(0, 90)) || ('<' + el.tagName.toLowerCase() + '.' + String(el.className || '').split(' ').join('.') + '>');
  const all = (root) => {
    const n = {}; // word cards and linked words share one handler: four of each per page are enough
    return [...root.querySelectorAll('button, [role="button"], a.btn, label.switch, label.chip-select, summary, [role="tab"]')]
      .filter((el) => vis(el) && !el.disabled && !(el.closest('label.switch') && el.tagName !== 'LABEL'))
      .filter((el) => { const k = ['pg-main', 'pg-where', 'term'].find((c) => el.classList.contains(c)); if (!k) return true; n[k] = (n[k] || 0) + 1; return n[k] <= 4; });
  };
  window.__t = {
    list(inModal) {
      const root = inModal ? document.querySelector('.modal') : document.querySelector('#content');
      if (!root) return [];
      const seen = new Map();
      return all(root).filter((el) => inModal || !el.closest('.modal-back')).map((el) => { const l = lab(el); const n = seen.get(l) || 0; seen.set(l, n + 1); return { label: l, nth: n }; });
    },
    click(label, nth, inModal) {
      const root = inModal ? document.querySelector('.modal') : document.querySelector('#content');
      if (!root) return false;
      let n = 0;
      for (const el of all(root)) {
        if (!inModal && el.closest('.modal-back')) continue;
        if (lab(el) !== label) continue;
        if (n++ !== nth) continue;
        el.scrollIntoView({ block: 'center' });
        el.click();
        return true;
      }
      return false;
    },
    state() {
      const m = document.querySelector('.modal');
      const inline = [...document.querySelectorAll('.modal .error, .modal .field-error, .modal .inline-error, .modal .crit, #content .inline-error, #content .field-error')]
        .filter(vis).map((e) => e.textContent.replace(/\s+/g, ' ').trim()).filter(Boolean);
      return {
        toasts: [...document.querySelectorAll('.toast')].map((t) => ([...t.classList].filter((c) => c !== 'toast').join('.') + ': ' + ((t.querySelector('.t1') || {}).textContent || '') + ((t.querySelector('.t2') || {}).textContent ? ' — ' + t.querySelector('.t2').textContent : ''))),
        modal: m ? ((m.querySelector('.modal-title') || {}).textContent || '(untitled)') : '',
        foot: m ? [...m.querySelectorAll('.modal-foot button')].filter((b) => !b.disabled).map((b) => b.textContent.replace(/\s+/g, ' ').trim()) : [],
        inline, hash: location.hash, drawer: !!document.querySelector('.shell.ai-open'),
      };
    },
    clearToasts() { document.querySelectorAll('.toast').forEach((t) => t.remove()); },
    closeModals() {
      for (let i = 0; i < 5 && document.querySelector('.modal-back'); i++) document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
      document.querySelectorAll('.modal-back').forEach((b) => b.remove());
      if (window.App && App.setDrawer && document.querySelector('.shell.ai-open')) App.setDrawer(false, false);
    },
    texts() {
      const out = new Set();
      const w = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
      for (let n = w.nextNode(); n; n = w.nextNode()) {
        const p = n.parentElement;
        if (!p || p.closest('script, style, code, pre, .mono, textarea, [data-raw], .chat-log .msg')) continue;
        const s = n.textContent.replace(/\s+/g, ' ').trim();
        if (s.length < 3 || !vis(p)) continue;
        out.add(s);
      }
      for (const el of document.querySelectorAll('[aria-label], [title], [placeholder]')) {
        if (el.closest('.chat-log .msg')) continue;
        for (const a of ['aria-label', 'title', 'placeholder']) { const v = el.getAttribute(a); if (v && v.length > 2) out.add(v.trim()); }
      }
      return [...out];
    },
    overflow() {
      const doc = document.documentElement.scrollWidth - window.innerWidth;
      // elements wider than the window inside scrolling containers do not
      // widen the document, so look for them too
      const wide = [];
      for (const el of document.querySelectorAll('#app *')) {
        const r = el.getBoundingClientRect();
        if (r.width < 2 || r.right <= window.innerWidth + 1 || !vis(el)) continue;
        if (el.closest('.tab-track, .settings-nav, .table-wrap, .terminal, .chart, .tabs, pre, .inv-raw, .keys-nav, .seg')) continue;
        let p = el.parentElement, clipped = false;
        while (p && p !== document.body) { const o = getComputedStyle(p).overflowX; if (o === 'auto' || o === 'scroll' || o === 'hidden') { const pr = p.getBoundingClientRect(); if (pr.right <= window.innerWidth + 1) { clipped = true; break; } } p = p.parentElement; }
        if (clipped) continue;
        const cls = typeof el.className === 'string' ? el.className : (el.className && el.className.baseVal) || '';
        wide.push((el.tagName.toLowerCase() + '.' + cls.split(' ').filter(Boolean).join('.')).slice(0, 60) + ' +' + Math.round(r.right - window.innerWidth) + 'px');
        if (wide.length >= 6) break;
      }
      return { doc, wide };
    },
    layout() {
      // tabs in one row, text cut by its box, and controls hidden under
      // another element (only for controls fully inside the window)
      const out = { rows: 0, clip: [], ell: [], cover: [] };
      const tabs = [...document.querySelectorAll('.tab-track > .tab')].filter(vis);
      out.rows = new Set(tabs.map((t) => Math.round(t.getBoundingClientRect().top))).size;
      const name = (el) => { const cls = typeof el.className === 'string' ? el.className : (el.className && el.className.baseVal) || ''; return (el.tagName.toLowerCase() + '.' + cls.split(' ').filter(Boolean).join('.')).slice(0, 56); };
      const txt = (el) => (el.innerText || el.textContent || '').replace(/\s+/g, ' ').trim().slice(0, 48);
      const SKIP = '.backdrop, .sr-only, .tt-ghost, .chart, .terminal, .table-wrap, pre, .meter, .m-bar, .zm-bar, .ms-beam, .xp, .ex-bar, .br-bar, .bars, svg, .skeleton-list, .tab-lens, .ring-wrap';
      for (const el of document.querySelectorAll('#app *')) {
        if (!vis(el) || el.closest(SKIP)) continue;
        const cs = getComputedStyle(el);
        const hx = (cs.overflowX === 'hidden' || cs.overflowX === 'clip') && el.scrollWidth > el.clientWidth + 1;
        const hy = (cs.overflowY === 'hidden' || cs.overflowY === 'clip') && el.scrollHeight > el.clientHeight + 1;
        if (!hx && !hy) continue;
        if (cs.textOverflow === 'ellipsis' && hx && !hy) { if (out.ell.length < 40) out.ell.push(name(el) + ' "' + txt(el) + '"'); continue; }
        if (out.clip.length < 40) out.clip.push(name(el) + (hx ? ' x+' + (el.scrollWidth - el.clientWidth) : '') + (hy ? ' y+' + (el.scrollHeight - el.clientHeight) : '') + ' "' + txt(el) + '"');
      }
      const W = window.innerWidth, H = window.innerHeight;
      for (const el of document.querySelectorAll('#app button, #app a[href], #app input, #app select, #app textarea, #app summary')) {
        if (!vis(el) || el.closest('[hidden], .sr-only')) continue;
        const r = el.getBoundingClientRect();
        if (r.left < 0 || r.top < 0 || r.right > W || r.bottom > H) continue;
        // a control cut off by its own scroll box is reached by scrolling, not covered
        let clipped = false;
        for (let sb = el.parentElement; sb && sb !== document.body; sb = sb.parentElement) {
          const o = getComputedStyle(sb).overflowY;
          if (o === 'auto' || o === 'scroll' || o === 'hidden') { const b = sb.getBoundingClientRect(); if (r.top < b.top - 1 || r.bottom > b.bottom + 1) { clipped = true; break; } }
        }
        if (clipped) continue;
        const x = r.left + r.width / 2, y = r.top + r.height / 2;
        const top = document.elementFromPoint(x, y);
        if (!top || top === el || el.contains(top) || top.contains(el)) continue;
        if (top.closest('.drawer, .scrim, .toasts, .modal-back, .more-menu') && !el.closest('.drawer, .modal-back, .more-menu')) continue;
        const lbl = el.closest('label');
        if (lbl && lbl.contains(top)) continue;
        // a control in a scrolled box may sit under the box's sticky header
        let sc = el.parentElement, under = false;
        while (sc && sc !== document.body) { const o = getComputedStyle(sc).overflowY; if ((o === 'auto' || o === 'scroll') && sc.scrollTop > 0) { under = true; break; } sc = sc.parentElement; }
        if (under) continue;
        // a sticky bar (the pinned message box) only hides what scrolling reaches
        let sticky = false;
        for (let p = top; p && p !== document.body; p = p.parentElement) { if (getComputedStyle(p).position === 'sticky') { sticky = !p.contains(el); break; } }
        if (sticky) continue;
        out.cover.push(name(el) + ' "' + (txt(el) || el.getAttribute('aria-label') || '') + '" under ' + name(top));
        if (out.cover.length >= 25) break;
      }
      return out;
    },
    failed() { const f = window.__failed || []; window.__failed = []; return f; },
  };
})();
`

// fetch guard: requests that act on this computer are answered locally;
// failed answers are remembered (the browser's own network events for the
// loopback address are not reliable through the debugging protocol)
const guard = `
(() => {
  window.open = (u) => { (window.__opened = window.__opened || []).push(String(u)); return null; };
  const blocked = ['/api/legacy/stop', '/api/driver/install', '/api/modem/reset-usb'];
  const f = window.fetch.bind(window);
  window.fetch = (input, init) => {
    const u = String(input && input.url || input);
    const path = u.replace(location.origin, '').replace(/[?#].*$/, '');
    if (blocked.some((b) => u.includes(b))) {
      console.warn('[uitest] blocked ' + u);
      return Promise.resolve(new Response(JSON.stringify({ ok: false, error: 'blocked by the UI test' }), { status: 403, headers: { 'Content-Type': 'application/json' } }));
    }
    return f(input, init).then((r) => { if (!r.ok) (window.__failed = window.__failed || []).push(r.status + ' ' + ((init && init.method) || 'GET') + ' ' + path); return r; },
      (e) => { (window.__failed = window.__failed || []).push('network ' + path + ' ' + (e && e.name)); throw e; });
  };
})();
`

var (
	idWords = regexp.MustCompile(`(?i)\b(yang|dan|tidak|belum|dengan|untuk|dari|pada|sudah|akan|atau|ini|itu|bisa|harus|sedang|silakan|masukkan|pilih|simpan|hapus|terhubung|koneksi|pengaturan|kuota|pemakaian|sinyal|jaringan|gagal|berhasil)\b`)
	enWords = regexp.MustCompile(`(?i)\b(the|and|with|your|you|is|are|not|of|to|for|from|this|that|will|has|have|been|or|on|at|by|no|yes|loading|failed|settings|connect|disconnect|save|cancel|delete|close)\b`)
)

func main() {
	flag.Parse()
	if *fOut == "" || (*fExe == "" && *fSetupURL == "") {
		fmt.Println("usage: uitest -exe <app.exe> -out <folder>   |   uitest -setup-url <url> -out <folder>")
		os.Exit(2)
	}
	must(os.MkdirAll(filepath.Join(*fOut, "shots"), 0o755))
	if *fSetupURL != "" {
		setupMain(*fSetupURL)
	} else {
		dashboardMain()
	}
	if failure {
		os.Exit(1)
	}
}

func dashboardMain() {
	data := filepath.Join(*fOut, "data")
	_ = os.RemoveAll(data)
	must(os.MkdirAll(data, 0o755))

	app := exec.Command(*fExe, "--console", "--no-modem", "--data", data)
	logf, _ := os.Create(filepath.Join(*fOut, "app-console.txt"))
	app.Stdout, app.Stderr = logf, logf
	must(app.Start())
	defer func() { _ = app.Process.Kill(); _ = app.Wait() }()

	var rt struct {
		Port  int    `json:"port"`
		Token string `json:"token"`
	}
	for i := 0; i < 100; i++ {
		b, err := os.ReadFile(filepath.Join(data, "runtime.json"))
		if err == nil && json.Unmarshal(b, &rt) == nil && rt.Port > 0 {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	if rt.Port == 0 {
		fmt.Println("the app did not publish runtime.json")
		os.Exit(1)
	}
	origin := fmt.Sprintf("http://127.0.0.1:%d", rt.Port)
	ctx, stop := startBrowser(origin+"/#token="+rt.Token, `#content .page`)
	defer stop()

	rep := report{URL: origin, Requests: map[string]int{}, WrongLang: map[string][]string{}}
	pages := pagesAll
	if *fPages != "" {
		pages = strings.Split(*fPages, ",")
	}

	// pass 1: English, light — screenshots and the language scan
	setLang(ctx, "en")
	setTheme(ctx, "light")
	visitAll(ctx, &rep, pages, "en-light", idWords)
	// the shell: tabs, Smart AI panel, learn buttons, theme
	chromeChecks(ctx, &rep)
	// pass 2: click everything (English)
	if *fClick {
		for _, p := range pages {
			clickPage(ctx, &rep, "en", p)
		}
	}
	// pass 3: Indonesian, dark
	setLang(ctx, "id")
	setTheme(ctx, "dark")
	visitAll(ctx, &rep, pages, "id-dark", enWords)
	if *fClick && *fClickID {
		for _, p := range pages {
			clickPage(ctx, &rep, "id", p)
		}
	}
	// pass 4: other window sizes, English, light
	setLang(ctx, "en")
	setTheme(ctx, "light")
	for _, sz := range []struct {
		name string
		w, h int64
		all  bool
	}{{"laptop", 1280, 800, false}, {"small", 1024, 640, false}, {"tablet", 820, 1180, false}, {"narrow", 390, 844, true}, {"tiny", 340, 640, false}} {
		must(chromedp.Run(ctx, emulation.SetDeviceMetricsOverride(sz.w, sz.h, 1, false)))
		for _, p := range pages {
			nav(ctx, p)
			checkOverflow(ctx, &rep, sz.name, p)
			checkLayout(ctx, &rep, sz.name, p)
			if sz.all || p == "home" || p == "ai" || p == "signal" || p == "sms" || strings.HasPrefix(p, "settings?section=connection") {
				shot(ctx, &rep, sz.name+"-en-"+p)
			}
		}
		// the Smart AI panel over the page at this size
		var x any
		_ = eval(ctx, `(App.go('signal'), App.setDrawer(true, false), true)`, &x)
		time.Sleep(900 * time.Millisecond)
		checkOverflow(ctx, &rep, sz.name, "signal+drawer")
		shot(ctx, &rep, sz.name+"-en-drawer")
		_ = eval(ctx, `(App.setDrawer(false, false), true)`, &x)
	}
	must(chromedp.Run(ctx, emulation.ClearDeviceMetricsOverride()))
	setWhere("end")
	collectFailed(ctx, &rep)
	rep.Issues = append(rep.Issues, take()...)
	finish(&rep)
}

func finish(rep *report) {
	b, _ := json.MarshalIndent(rep, "", "  ")
	must(os.WriteFile(filepath.Join(*fOut, "report.json"), b, 0o644))
	writeText(rep)
	failed, clicks, skipped, issues := 0, 0, 0, len(rep.Issues)
	for _, c := range rep.Checks {
		if strings.HasPrefix(c, "FAIL") {
			failed++
		}
	}
	for _, c := range rep.Clicks {
		if c.Skipped != "" {
			skipped++
		} else {
			clicks++
		}
		issues += len(c.Issues)
	}
	fmt.Printf("%d of %d checks passed, %d buttons pressed (%d left out), %d console errors, %d places wider than the window\n",
		len(rep.Checks)-failed, len(rep.Checks), clicks, skipped, issues, len(rep.Overflow))
	fmt.Println("report:", filepath.Join(*fOut, "report.txt"))
	failure = failed+issues+len(rep.Overflow) > 0
}

// failure is the result of the run, for the exit code.
var failure bool

// startBrowser opens headless Edge on url and waits for sel.
func startBrowser(url, sel string) (context.Context, func()) {
	profile, _ := os.MkdirTemp("", "uitest-edge-*")
	opts := append(chromedp.DefaultExecAllocatorOptions[:],
		chromedp.ExecPath(*fEdge),
		chromedp.UserDataDir(profile),
		chromedp.WindowSize(1440, 900),
		chromedp.Flag("disable-background-networking", true),
		chromedp.Flag("disable-component-update", true),
		chromedp.Flag("disable-sync", true),
		chromedp.Flag("no-pings", true),
		chromedp.Flag("disable-features", "msEdgeSidebarV2,msUndersideButton,Translate,msShoppingTrigger"),
	)
	actx, cancelA := chromedp.NewExecAllocator(context.Background(), opts...)
	// protocol events this chromedp version cannot decode are not test results
	ctx, cancel := chromedp.NewContext(actx, chromedp.WithErrorf(func(string, ...any) {}))
	chromedp.ListenTarget(ctx, func(ev any) {
		switch e := ev.(type) {
		case *runtime.EventConsoleAPICalled:
			if e.Type == runtime.APITypeError || e.Type == runtime.APITypeWarning || e.Type == runtime.APITypeAssert {
				var parts []string
				for _, a := range e.Args {
					if len(a.Value) > 0 {
						parts = append(parts, string(a.Value))
					} else {
						parts = append(parts, a.Description)
					}
				}
				txt := strings.Join(parts, " ")
				if strings.Contains(txt, "[uitest]") {
					return
				}
				record("console."+string(e.Type), txt)
			}
		case *runtime.EventExceptionThrown:
			d := e.ExceptionDetails
			desc := d.Text
			if d.Exception != nil && d.Exception.Description != "" {
				desc += " " + d.Exception.Description
			}
			record("exception", fmt.Sprintf("%s (%s:%d)", desc, d.URL, d.LineNumber))
		case *log.EventEntryAdded:
			if e.Entry.Source == log.SourceNetwork {
				return // failed API calls are collected by the fetch guard
			}
			if e.Entry.Level == log.LevelError || e.Entry.Level == log.LevelWarning {
				record("log."+string(e.Entry.Level), e.Entry.Text+" "+e.Entry.URL)
			}
		case *page.EventJavascriptDialogOpening:
			record("native-dialog", e.Message)
			go func() { _ = chromedp.Run(ctx, page.HandleJavaScriptDialog(false)) }()
		}
	})
	origin := url
	if i := strings.Index(url, "/#"); i > 0 {
		origin = url[:i]
	}
	must(chromedp.Run(ctx,
		runtime.Enable(), log.Enable(),
		browser.SetDownloadBehavior(browser.SetDownloadBehaviorBehaviorDeny),
		browser.GrantPermissions([]browser.PermissionType{browser.PermissionTypeClipboardReadWrite, browser.PermissionTypeClipboardSanitizedWrite}).WithOrigin(origin),
		chromedp.ActionFunc(func(ctx context.Context) error {
			_, err := page.AddScriptToEvaluateOnNewDocument(guard + lib).Do(ctx)
			return err
		}),
		chromedp.Navigate(url),
		chromedp.WaitVisible(sel, chromedp.ByQuery),
		chromedp.Sleep(1500*time.Millisecond),
	))
	return ctx, func() { cancel(); cancelA(); _ = os.RemoveAll(profile) }
}

func must(err error) {
	if err != nil {
		fmt.Println("fatal:", err)
		os.Exit(1)
	}
}

func eval(ctx context.Context, js string, v any) error {
	return chromedp.Run(ctx, chromedp.Evaluate(js, v, func(p *runtime.EvaluateParams) *runtime.EvaluateParams { return p.WithAwaitPromise(true) }))
}

func collectFailed(ctx context.Context, rep *report) {
	var list []string
	_ = eval(ctx, `window.__t ? window.__t.failed() : []`, &list)
	for _, f := range list {
		rep.Requests[f]++
	}
}

func checkOverflow(ctx context.Context, rep *report, size, p string) {
	var o struct {
		Doc  int      `json:"doc"`
		Wide []string `json:"wide"`
	}
	_ = eval(ctx, `window.__t.overflow()`, &o)
	if o.Doc > 1 {
		rep.Overflow = append(rep.Overflow, fmt.Sprintf("[%s] %s: page %dpx wider than the window", size, p, o.Doc))
	}
	for _, w := range o.Wide {
		rep.Overflow = append(rep.Overflow, fmt.Sprintf("[%s] %s: %s", size, p, w))
	}
}

func checkLayout(ctx context.Context, rep *report, size, p string) {
	var o struct {
		Rows  int      `json:"rows"`
		Clip  []string `json:"clip"`
		Ell   []string `json:"ell"`
		Cover []string `json:"cover"`
	}
	_ = eval(ctx, `window.__t.layout()`, &o)
	if o.Rows > 1 {
		rep.Layout = append(rep.Layout, fmt.Sprintf("[%s] %s: zone tabs in %d rows", size, p, o.Rows))
	}
	for _, c := range o.Clip {
		rep.Layout = append(rep.Layout, fmt.Sprintf("[%s] %s: clipped %s", size, p, c))
	}
	for _, c := range o.Ell {
		rep.Layout = append(rep.Layout, fmt.Sprintf("[%s] %s: ellipsis %s", size, p, c))
	}
	for _, c := range o.Cover {
		rep.Layout = append(rep.Layout, fmt.Sprintf("[%s] %s: covered %s", size, p, c))
	}
}

func setLang(ctx context.Context, l string) {
	setWhere("lang " + l)
	var x any
	_ = eval(ctx, `App.chooseLang('`+l+`').then(() => App.lang())`, &x)
	time.Sleep(600 * time.Millisecond)
}

func setTheme(ctx context.Context, t string) {
	var x any
	_ = eval(ctx, `(App.applyTheme('`+t+`'), document.documentElement.getAttribute('data-theme'))`, &x)
}

func nav(ctx context.Context, p string) {
	id, q, _ := strings.Cut(p, "?")
	js := `App.go('` + id + `')`
	if q != "" {
		k, v, _ := strings.Cut(q, "=")
		js = `App.go('` + id + `', {` + k + `: '` + v + `'})`
	}
	var x any
	_ = eval(ctx, `(window.__t.closeModals(), window.__t.clearToasts(), `+js+`, true)`, &x)
	time.Sleep(900 * time.Millisecond)
}

func shot(ctx context.Context, rep *report, name string) {
	if !*fShots {
		return
	}
	var buf []byte
	if err := chromedp.Run(ctx, chromedp.FullScreenshot(&buf, 80)); err != nil {
		record("shot", err.Error())
		return
	}
	name = strings.NewReplacer("?section=", "-", "?", "-", "=", "-", "+", "-").Replace(name) + ".jpg"
	path := filepath.Join(*fOut, "shots", name)
	if os.WriteFile(path, buf, 0o644) == nil {
		rep.Shots = append(rep.Shots, path)
	}
}

func visitAll(ctx context.Context, rep *report, pages []string, tag string, wrong *regexp.Regexp) {
	for _, p := range pages {
		setWhere(tag + " " + p)
		nav(ctx, p)
		time.Sleep(600 * time.Millisecond)
		shot(ctx, rep, tag+"-"+p)
		checkLayout(ctx, rep, tag, p)
		scanLang(ctx, rep, tag+" "+p, wrong)
		rep.Issues = append(rep.Issues, take()...)
	}
}

func scanLang(ctx context.Context, rep *report, key string, wrong *regexp.Regexp) {
	var texts []string
	_ = chromedp.Run(ctx, chromedp.Evaluate(`window.__t.texts()`, &texts))
	for _, s := range texts {
		if wrong.MatchString(s) {
			rep.WrongLang[key] = appendUnique(rep.WrongLang[key], s)
		}
	}
}

func appendUnique(list []string, s string) []string {
	for _, x := range list {
		if x == s {
			return list
		}
	}
	return append(list, s)
}

// chromeChecks exercises the shell itself: every zone tab, the zone
// header, the Smart AI panel (button, Esc, learn) and the theme button.
func chromeChecks(ctx context.Context, rep *report) {
	setWhere("shell")
	check := func(name string, ok bool, detail string) {
		s := "PASS " + name
		if !ok {
			s = "FAIL " + name + " — " + detail
		}
		rep.Checks = append(rep.Checks, s)
	}
	var tabs []string
	_ = eval(ctx, `[...document.querySelectorAll('.tabbar a.tab')].map((a) => a.dataset.page)`, &tabs)
	check("10 zone tabs on top", len(tabs) == 10, fmt.Sprint(tabs))
	var geo struct{ TabTop, ContentTop, TabH float64 }
	_ = eval(ctx, `(() => { const t = document.querySelector('.tabbar').getBoundingClientRect(), c = document.querySelector('#content').getBoundingClientRect(); return { TabTop: t.top, ContentTop: c.top, TabH: t.height }; })()`, &geo)
	check("tab bar above the content", geo.TabTop < geo.ContentTop && geo.TabH > 30, fmt.Sprintf("%+v", geo))
	for _, id := range tabs {
		var r struct {
			Hash, Title, Current, Kicker string
			Desc                         bool
		}
		_ = eval(ctx, `(async () => { document.querySelector('.tabbar a.tab[data-page="`+id+`"]').click(); await new Promise((r) => setTimeout(r, 900));
			// the zone strip: kicker and description, the page title as an
			// accessible h1 (the tab names the zone); Home has its mission panel instead
			const z = document.querySelector('#content .zone');
			const h1 = document.querySelector('#content h1');
			return { Hash: location.hash, Title: h1 ? h1.textContent : '', Kicker: z ? (z.querySelector('.zone-kicker') || {}).textContent || '' : '',
				Desc: !!(z && z.querySelector('.zone-desc')), Current: (document.querySelector('.tabbar a[aria-current="page"]') || {dataset:{}}).dataset.page || '' }; })()`, &r)
		ok := strings.HasPrefix(r.Hash, "#/"+id) && r.Title != "" && r.Current == id && (id == "home" || (r.Desc && r.Kicker != ""))
		check("tab "+id, ok, fmt.Sprintf("%+v", r))
	}
	var d struct{ Open, Closed, Learn, Pressed bool }
	_ = eval(ctx, `(async () => { App.go('signal'); await new Promise((r) => setTimeout(r, 800));
		document.querySelector('.ai-btn').click(); await new Promise((r) => setTimeout(r, 500));
		const open = !!document.querySelector('.shell.ai-open') && !document.querySelector('.drawer').hidden;
		const pressed = document.querySelector('.ai-btn').getAttribute('aria-pressed') === 'true';
		document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true })); await new Promise((r) => setTimeout(r, 300));
		const closed = !document.querySelector('.shell.ai-open');
		const before = document.querySelectorAll('.drawer .chat-log .msg').length;
		const learn = document.querySelector('#content .zone .btn.learn'); if (learn) learn.click();
		await new Promise((r) => setTimeout(r, 2500));
		const after = document.querySelectorAll('.drawer .chat-log .msg').length;
		const res = { Open: open, Closed: closed, Pressed: pressed, Learn: !!document.querySelector('.shell.ai-open') && after > before };
		App.setDrawer(false, false); return res; })()`, &d)
	check("Smart AI button opens the panel", d.Open && d.Pressed, fmt.Sprintf("%+v", d))
	check("Esc closes the panel", d.Closed, fmt.Sprintf("%+v", d))
	check("learn button asks Smart AI", d.Learn, fmt.Sprintf("%+v", d))
	var th struct{ Before, After string }
	_ = eval(ctx, `(async () => { const b = document.documentElement.getAttribute('data-theme'); document.querySelector('.hud-actions .btn.icon-only').click(); await new Promise((r) => setTimeout(r, 600)); return { Before: b || '', After: document.documentElement.getAttribute('data-theme') || '' }; })()`, &th)
	check("theme button switches the theme", th.Before != th.After, fmt.Sprintf("%+v", th))
	setTheme(ctx, "light")
	var x any
	_ = eval(ctx, `(App.saveConfig({ theme: 'light' }, null, null), true)`, &x)
	rep.Issues = append(rep.Issues, take()...)
}

type uiState struct {
	Toasts []string `json:"toasts"`
	Modal  string   `json:"modal"`
	Foot   []string `json:"foot"`
	Inline []string `json:"inline"`
	Hash   string   `json:"hash"`
	Drawer bool     `json:"drawer"`
}

type item struct {
	Label string `json:"label"`
	Nth   int    `json:"nth"`
}

func clickPage(ctx context.Context, rep *report, lang, p string) {
	nav(ctx, p)
	var items []item
	_ = chromedp.Run(ctx, chromedp.Evaluate(`window.__t.list(false)`, &items))
	take() // page-load noise was recorded by the visit pass
	for _, it := range items {
		r := clickResult{Lang: lang, Page: p, Label: it.Label, Nth: it.Nth}
		setWhere(fmt.Sprintf("%s %s ▸ %s", lang, p, it.Label))
		if deny.MatchString(it.Label) {
			r.Skipped = "acts on this computer"
			rep.Clicks = append(rep.Clicks, r)
			continue
		}
		nav(ctx, p)
		var before uiState
		_ = chromedp.Run(ctx, chromedp.Evaluate(`window.__t.state()`, &before))
		var ok bool
		_ = chromedp.Run(ctx, chromedp.Evaluate(fmt.Sprintf(`window.__t.click(%q, %d, false)`, it.Label, it.Nth), &ok))
		if !ok {
			r.Skipped = "not found after reload"
			rep.Clicks = append(rep.Clicks, r)
			continue
		}
		time.Sleep(1100 * time.Millisecond)
		var st uiState
		_ = chromedp.Run(ctx, chromedp.Evaluate(`window.__t.state()`, &st))
		r.Toasts, r.Modal, r.Inline, r.Drawer = st.Toasts, st.Modal, st.Inline, st.Drawer && !before.Drawer
		if st.Hash != before.Hash {
			r.Nav = st.Hash
		}
		if st.Modal != "" {
			// press the dialog's action (the first button that does not just close it)
			for _, b := range st.Foot {
				if cancelRe.MatchString(b) || deny.MatchString(b) {
					continue
				}
				r.Modal2 = b
				_ = chromedp.Run(ctx, chromedp.Evaluate(`window.__t.clearToasts()`, nil))
				var ok2 bool
				_ = chromedp.Run(ctx, chromedp.Evaluate(fmt.Sprintf(`window.__t.click(%q, 0, true)`, b), &ok2))
				time.Sleep(1500 * time.Millisecond)
				var st2 uiState
				_ = chromedp.Run(ctx, chromedp.Evaluate(`window.__t.state()`, &st2))
				r.Toasts2, r.Inline = st2.Toasts, append(r.Inline, st2.Inline...)
				if st2.Modal != "" && st2.Modal != st.Modal {
					r.Modal2 += " → " + st2.Modal
				}
				break
			}
		}
		r.Issues = take()
		rep.Clicks = append(rep.Clicks, r)
	}
	collectFailed(ctx, rep)
}

// ---------------------------------------------------------------- setup screen

func setupMain(url string) {
	ctx, stop := startBrowser(url, `.dlg-opt`)
	defer stop()
	rep := report{URL: url, Requests: map[string]int{}, WrongLang: map[string][]string{}}
	check := func(name string, ok bool, detail string) {
		s := "PASS " + name
		if !ok {
			s = "FAIL " + name + " — " + detail
		}
		rep.Checks = append(rep.Checks, s)
	}
	waitIdle := func() {
		var x any
		_ = eval(ctx, `(async () => { for (let i = 0; i < 40; i++) { if (!document.querySelector('.chat-log .typing') && !document.querySelector('.dlg-opt[disabled]')) break; await new Promise((r) => setTimeout(r, 150)); } return true; })()`, &x)
		time.Sleep(250 * time.Millisecond)
	}
	setupLang := func(l string) {
		var x any
		_ = eval(ctx, `(async () => { const b = document.querySelector('.lang-seg button[data-v="`+l+`"]'); if (b && b.getAttribute('aria-pressed') !== 'true') b.click(); await new Promise((r) => setTimeout(r, 1500)); return document.documentElement.lang; })()`, &x)
		waitIdle()
	}
	setWhere("setup start")
	var first struct {
		Choices  int
		Textarea bool
		Greeting string
	}
	_ = eval(ctx, `({ Choices: document.querySelectorAll('.dlg-opt').length, Textarea: !!document.querySelector('.setup textarea, .setup input[type=text]'),
		Greeting: (document.querySelector('.chat-log .msg.ai .bubble') || {}).textContent || '' })`, &first)
	check("no text box: answer buttons only", !first.Textarea && first.Choices > 0, fmt.Sprintf("%+v", first))
	check("greeting shown", strings.Contains(first.Greeting, "Smart AI"), first.Greeting)
	// before anything is asked, the greeting follows the EN/ID switch
	for _, g := range [][2]string{{"id", "Halo"}, {"en", "Hi!"}} {
		setupLang(g[0])
		var say struct {
			N    int
			Text string
		}
		_ = eval(ctx, `({ N: document.querySelectorAll('.chat-log .msg').length, Text: (document.querySelector('.chat-log .msg.ai .bubble') || {}).textContent || '' })`, &say)
		check("["+g[0]+"] greeting follows the language switch", say.N == 1 && strings.HasPrefix(strings.TrimSpace(say.Text), g[1]), fmt.Sprintf("%+v", say))
	}

	for _, lang := range []string{"en", "id"} {
		setupLang(lang)
		for _, theme := range []string{"light", "dark"} {
			setTheme(ctx, theme)
			time.Sleep(300 * time.Millisecond)
			shot(ctx, &rep, "setup-"+lang+"-"+theme)
		}
		setTheme(ctx, "light")
		wrong := idWords
		if lang == "id" {
			wrong = enWords
		}
		scanLang(ctx, &rep, "setup "+lang, wrong)
		// open the full menu and try every question
		var ids []string
		_ = eval(ctx, `(async () => { const t = [...document.querySelectorAll('.dialogue .btn')].find((b) => /All questions|Semua pertanyaan/.test(b.textContent)); if (t) t.click(); await new Promise((r) => setTimeout(r, 200));
			return [...document.querySelectorAll('.dlg-opt')].map((b) => b.dataset.id); })()`, &ids)
		check("["+lang+"] full question menu", len(ids) >= 12, fmt.Sprint(ids))
		for _, id := range ids {
			if id == "start_service" {
				continue // would start the service installed on this PC
			}
			setWhere("setup " + lang + " ▸ " + id)
			var res struct {
				Before, After int
				Reply, User   string
				Error         bool
			}
			_ = eval(ctx, `(async () => {
				const before = document.querySelectorAll('.chat-log .msg.ai').length;
				let b = document.querySelector('.dlg-opt[data-id="`+id+`"]');
				if (!b) { const t = [...document.querySelectorAll('.dialogue .btn')].find((x) => /All questions|Semua pertanyaan/.test(x.textContent)); if (t) t.click(); await new Promise((r) => setTimeout(r, 200)); b = document.querySelector('.dlg-opt[data-id="`+id+`"]'); }
				if (!b) return { Before: before, After: before, Reply: 'button not found' };
				b.click();
				for (let i = 0; i < 40; i++) { await new Promise((r) => setTimeout(r, 150)); if (!document.querySelector('.chat-log .typing')) break; }
				await new Promise((r) => setTimeout(r, 400));
				const msgs = document.querySelectorAll('.chat-log .msg.ai .bubble');
				const users = document.querySelectorAll('.chat-log .msg.user .bubble');
				const last = msgs[msgs.length - 1];
				return { Before: before, After: document.querySelectorAll('.chat-log .msg.ai').length, Reply: last ? last.textContent.slice(0, 160) : '',
					User: users.length ? users[users.length - 1].textContent : '', Error: /Sorry, something went wrong|Maaf, terjadi galat/.test(last ? last.textContent : '') };
			})()`, &res)
			waitIdle()
			ok := res.After > res.Before && res.Reply != "" && !res.Error
			if id == "install" {
				ok = ok && (strings.Contains(res.Reply, "cancelled") || strings.Contains(res.Reply, "dibatalkan"))
			}
			check("["+lang+"] answer "+id, ok, fmt.Sprintf("%+v", res))
			rep.Issues = append(rep.Issues, take()...)
		}
		// keyboard: digit 1 picks the first reply
		var before int
		_ = eval(ctx, `document.querySelectorAll('.chat-log .msg.ai').length`, &before)
		_ = chromedp.Run(ctx, chromedp.ActionFunc(func(ctx context.Context) error {
			if err := input.DispatchKeyEvent(input.KeyDown).WithKey("1").WithCode("Digit1").WithText("1").WithWindowsVirtualKeyCode(49).Do(ctx); err != nil {
				return err
			}
			return input.DispatchKeyEvent(input.KeyUp).WithKey("1").WithCode("Digit1").WithWindowsVirtualKeyCode(49).Do(ctx)
		}))
		time.Sleep(1200 * time.Millisecond)
		waitIdle()
		var after int
		_ = eval(ctx, `document.querySelectorAll('.chat-log .msg.ai').length`, &after)
		check("["+lang+"] key 1 picks the first reply", after > before, fmt.Sprintf("before %d after %d", before, after))
		// the install button in the mission card (UAC is a fake that cancels)
		var inst struct {
			Disabled bool
			Reply    string
		}
		_ = eval(ctx, `(async () => { const b = document.querySelector('.mission .btn.primary'); if (!b || b.disabled) return { Disabled: true, Reply: '' };
			b.click(); for (let i = 0; i < 30; i++) { await new Promise((r) => setTimeout(r, 200)); if (!b.classList.contains('busy')) break; }
			await new Promise((r) => setTimeout(r, 400));
			const msgs = document.querySelectorAll('.chat-log .msg.ai .bubble'); return { Disabled: false, Reply: msgs[msgs.length - 1].textContent.slice(0, 160) }; })()`, &inst)
		check("["+lang+"] mission install button → cancelled UAC is explained", !inst.Disabled && (strings.Contains(inst.Reply, "cancelled") || strings.Contains(inst.Reply, "dibatalkan")), fmt.Sprintf("%+v", inst))
		rep.Issues = append(rep.Issues, take()...)
	}
	// language switch relabels the answer buttons
	setupLang("en")
	var enLabels []string
	_ = eval(ctx, `[...document.querySelectorAll('.dlg-opt .dlg-label')].map((e) => e.textContent)`, &enLabels)
	setupLang("id")
	var idLabels []string
	_ = eval(ctx, `[...document.querySelectorAll('.dlg-opt .dlg-label')].map((e) => e.textContent)`, &idLabels)
	check("language switch relabels the answer buttons", len(enLabels) > 0 && len(idLabels) == len(enLabels) && strings.Join(enLabels, "|") != strings.Join(idLabels, "|"),
		fmt.Sprintf("en %v / id %v", enLabels, idLabels))
	for _, lang := range []string{"en", "id"} {
		setupLang(lang)
		var general []string
		_ = eval(ctx, `(async () => { await new Promise((r) => setTimeout(r, 900)); return [...document.querySelectorAll('.page-gloss .pg-term')].filter((c) => { const t = App.terms.list.find((x) => x.id === c.dataset.id); return !t || !t.here || c.querySelector('.pg-def').textContent !== t.here.setup; }).map((c) => c.dataset.id); })()`, &general)
		var n int
		_ = eval(ctx, `document.querySelectorAll('.page-gloss .pg-term').length`, &n)
		check(fmt.Sprintf("[%s] all %d words are explained for this page", lang, n), n > 20 && len(general) == 0, strings.Join(general, ", "))
	}
	setupLang("en")
	for _, sz := range []struct {
		name string
		w, h int64
	}{{"laptop", 1280, 800}, {"tablet", 820, 1180}, {"narrow", 390, 844}} {
		must(chromedp.Run(ctx, emulation.SetDeviceMetricsOverride(sz.w, sz.h, 1, false)))
		time.Sleep(500 * time.Millisecond)
		checkOverflow(ctx, &rep, sz.name, "setup")
		shot(ctx, &rep, "setup-"+sz.name)
	}
	must(chromedp.Run(ctx, emulation.ClearDeviceMetricsOverride()))
	setWhere("setup end")
	collectFailed(ctx, &rep)
	rep.Issues = append(rep.Issues, take()...)
	finish(&rep)
}

func writeText(rep *report) {
	var b strings.Builder
	fmt.Fprintf(&b, "UI test of %s\n\n== Checks ==\n", rep.URL)
	fails := 0
	for _, c := range rep.Checks {
		b.WriteString("- " + c + "\n")
		if strings.HasPrefix(c, "FAIL") {
			fails++
		}
	}
	fmt.Fprintf(&b, "(%d checks, %d failed)\n\n== Issues (console errors, exceptions) ==\n", len(rep.Checks), fails)
	n := 0
	for _, c := range rep.Clicks {
		for _, is := range c.Issues {
			n++
			fmt.Fprintf(&b, "- [%s] %s @ %s\n", is.Kind, is.Text, is.Where)
		}
	}
	for _, is := range rep.Issues {
		n++
		fmt.Fprintf(&b, "- [%s] %s @ %s\n", is.Kind, is.Text, is.Where)
	}
	if n == 0 {
		b.WriteString("(none)\n")
	}
	b.WriteString("\n== Overflow (wider than the window) ==\n")
	if len(rep.Overflow) == 0 {
		b.WriteString("(none)\n")
	}
	for _, o := range rep.Overflow {
		b.WriteString("- " + o + "\n")
	}
	b.WriteString("\n== Layout (tab rows, clipped text, covered controls) ==\n")
	if len(rep.Layout) == 0 {
		b.WriteString("(none)\n")
	}
	for _, o := range rep.Layout {
		b.WriteString("- " + o + "\n")
	}
	b.WriteString("\n== Failed requests (expected without a modem: 503 no_modem etc.) ==\n")
	var keys []string
	for k := range rep.Requests {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Fprintf(&b, "- %s ×%d\n", k, rep.Requests[k])
	}
	b.WriteString("\n== Possible wrong-language text ==\n")
	var tags []string
	for tag := range rep.WrongLang {
		tags = append(tags, tag)
	}
	sort.Strings(tags)
	for _, tag := range tags {
		fmt.Fprintf(&b, "[%s]\n", tag)
		for _, s := range rep.WrongLang[tag] {
			b.WriteString("  · " + s + "\n")
		}
	}
	b.WriteString("\n== Clicks ==\n")
	for _, c := range rep.Clicks {
		fmt.Fprintf(&b, "[%s] %s ▸ %q", c.Lang, c.Page, c.Label)
		if c.Nth > 0 {
			fmt.Fprintf(&b, " #%d", c.Nth+1)
		}
		if c.Skipped != "" {
			fmt.Fprintf(&b, " — skipped (%s)\n", c.Skipped)
			continue
		}
		b.WriteString("\n")
		if c.Nav != "" {
			fmt.Fprintf(&b, "    nav → %s\n", c.Nav)
		}
		if c.Drawer {
			b.WriteString("    Smart AI panel opened\n")
		}
		for _, t := range c.Toasts {
			fmt.Fprintf(&b, "    toast: %s\n", t)
		}
		if c.Modal != "" {
			fmt.Fprintf(&b, "    dialog: %s\n", c.Modal)
		}
		if c.Modal2 != "" {
			fmt.Fprintf(&b, "    dialog action: %s\n", c.Modal2)
		}
		for _, t := range c.Toasts2 {
			fmt.Fprintf(&b, "    toast after action: %s\n", t)
		}
		for _, t := range c.Inline {
			fmt.Fprintf(&b, "    inline: %s\n", t)
		}
		if c.Toasts == nil && c.Modal == "" && c.Nav == "" && c.Inline == nil && !c.Drawer {
			b.WriteString("    (no visible feedback)\n")
		}
	}
	_ = os.WriteFile(filepath.Join(*fOut, "report.txt"), []byte(b.String()), 0o644)
}
