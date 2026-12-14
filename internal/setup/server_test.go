package setup

// Tests of the setup screen's local server. The administrator prompt is
// replaced by a fake, so nothing is installed and no UAC dialog appears; the
// per-user language value is restored afterwards.

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/sys/windows/registry"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/i18n"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/web"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/winapi"
)

type fakeElevate struct {
	mu    sync.Mutex
	calls []string
	err   error
}

func (f *fakeElevate) run(args string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, args)
	return f.err
}

type setupReply struct {
	status int
	OK     bool            `json:"ok"`
	Data   json.RawMessage `json:"data"`
	Error  string          `json:"error"`
	Code   string          `json:"code"`
}

func setupCall(t *testing.T, s *Server, method, path, body string, token bool) setupReply {
	t.Helper()
	var rd io.Reader
	if body != "" {
		rd = strings.NewReader(body)
	}
	req, err := http.NewRequest(method, strings.TrimSuffix(s.URL(), "/")+path, rd)
	if err != nil {
		t.Fatal(err)
	}
	if token {
		req.Header.Set("X-Auth-Token", s.Token())
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	out := setupReply{status: res.StatusCode}
	raw, _ := io.ReadAll(res.Body)
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("%s %s: not JSON: %s", method, path, raw)
	}
	return out
}

// keepUILang restores the per-user language value as it was.
func keepUILang(t *testing.T) {
	k, err := registry.OpenKey(registry.CURRENT_USER, userKey, registry.QUERY_VALUE)
	old, had := "", false
	if err == nil {
		old, _, err = k.GetStringValue("Language")
		had = err == nil
		k.Close()
	}
	lang := i18n.Lang()
	t.Cleanup(func() {
		i18n.Set(lang)
		if had {
			_ = SetUILang(old)
			return
		}
		if k, err := registry.OpenKey(registry.CURRENT_USER, userKey, registry.SET_VALUE); err == nil {
			_ = k.DeleteValue("Language")
			k.Close()
		}
	})
}

func startSetupServer(t *testing.T, f *fakeElevate) *Server {
	t.Helper()
	t.Setenv("TMP", t.TempDir()) // progress files go to a private folder
	t.Setenv("TEMP", os.Getenv("TMP"))
	s := NewServer(web.FS(), f.run)
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return s
}

func TestSetupServerBasics(t *testing.T) {
	keepUILang(t)
	s := startSetupServer(t, &fakeElevate{})
	if r := setupCall(t, s, "GET", "/api/ping", "", false); r.status != 200 || !r.OK {
		t.Fatalf("ping: %d", r.status)
	}
	if r := setupCall(t, s, "GET", "/api/info", "", false); r.status != 401 {
		t.Errorf("info without token: %d", r.status)
	}
	var info map[string]any
	r := setupCall(t, s, "GET", "/api/info", "", true)
	_ = json.Unmarshal(r.Data, &info)
	if info["mode"] != "setup" || info["lang"] != i18n.Lang() {
		t.Errorf("info: %v", info)
	}

	// language switch: process language and the remembered per-user value
	for _, c := range []struct{ send, want string }{{"id", "id"}, {"en", "en"}, {"xx", "en"}, {"ID", "id"}} {
		r := setupCall(t, s, "POST", "/api/setup/lang", `{"lang":"`+c.send+`"}`, true)
		var d map[string]string
		_ = json.Unmarshal(r.Data, &d)
		if !r.OK || d["lang"] != c.want || i18n.Lang() != c.want || UILang() != c.want {
			t.Errorf("lang %q: reply %v, process %q, stored %q", c.send, d, i18n.Lang(), UILang())
		}
	}
	i18n.Set(i18n.ID)
	if r := setupCall(t, s, "POST", "/api/setup/lang", `{bad`, true); r.status != 422 || r.Error != "permintaan tidak valid" {
		t.Errorf("bad lang request (id): %d %q", r.status, r.Error)
	}
	i18n.Set(i18n.EN)
	if r := setupCall(t, s, "POST", "/api/setup/chat", `{bad`, true); r.status != 422 || r.Error != "invalid request" {
		t.Errorf("bad chat request (en): %d %q", r.status, r.Error)
	}

	var rep PreflightReport
	r = setupCall(t, s, "GET", "/api/setup/status", "", true)
	if err := json.Unmarshal(r.Data, &rep); err != nil || !r.OK || len(rep.Checks) == 0 {
		t.Errorf("status: ok=%v checks=%d err=%v", r.OK, len(rep.Checks), err)
	}
	// the conversation: an empty choice opens it, every menu entry answers,
	// and an unknown id is refused with a message in the screen's language
	var ans Reply
	r = setupCall(t, s, "POST", "/api/setup/chat", `{}`, true)
	if err := json.Unmarshal(r.Data, &ans); err != nil || !strings.Contains(ans.Text, "Smart AI") || len(ans.Choices) == 0 || len(ans.Menu) < 10 {
		t.Fatalf("chat greeting: %+v %v", ans, err)
	}
	for _, c := range ans.Menu {
		if c.ID == ChoiceInstall || c.ID == ChoiceStart {
			continue // actions are covered by the install flow tests
		}
		var a Reply
		r := setupCall(t, s, "POST", "/api/setup/chat", `{"choice":"`+c.ID+`"}`, true)
		if err := json.Unmarshal(r.Data, &a); err != nil || !r.OK || a.Text == "" || a.Action != "" || len(a.Menu) == 0 {
			t.Errorf("chat %q: %d %+v %v", c.ID, r.status, a, err)
		}
	}
	if r := setupCall(t, s, "POST", "/api/setup/chat", `{"choice":"format_disk"}`, true); r.status != 422 || r.Error != "unknown question" {
		t.Errorf("unknown choice: %d %q", r.status, r.Error)
	}
	if r := setupCall(t, s, "POST", "/api/setup/chat", `{"choice":"`+strings.Repeat("x", 2000)+`"}`, true); r.status != 422 || r.Error != "invalid request" {
		t.Errorf("oversized chat request: %d %q", r.status, r.Error)
	}
	if r := setupCall(t, s, "POST", "/api/setup/nope", "{}", true); r.status != 404 {
		t.Errorf("unknown endpoint: %d", r.status)
	}
}

func TestSetupInstallFlow(t *testing.T) {
	keepUILang(t)
	i18n.Set(i18n.EN)
	f := &fakeElevate{err: winapi.ErrElevationCancelled}
	s := startSetupServer(t, f)

	// UAC declined: a clear code, and nothing left "running"
	r := setupCall(t, s, "POST", "/api/setup/install", `{}`, true)
	if r.status != 403 || r.Code != "elevation_cancelled" || r.Error == "" {
		t.Fatalf("declined UAC: %d %q %q", r.status, r.Code, r.Error)
	}
	var run map[string]any
	_ = json.Unmarshal(setupCall(t, s, "GET", "/api/setup/progress", "", true).Data, &run)
	if run["running"] != false {
		t.Errorf("after a declined prompt: %v", run)
	}

	// another failure to launch is reported as it is
	f.err = errors.New("launch failed")
	if r := setupCall(t, s, "POST", "/api/setup/install", `{}`, true); r.status != 422 || r.Error != "launch failed" {
		t.Errorf("launch failure: %d %q", r.status, r.Error)
	}

	// accepted: the installer gets the options and the screen's language
	f.err = nil
	r = setupCall(t, s, "POST", "/api/setup/install", `{"desktop":false,"tray":false}`, true)
	if !r.OK {
		t.Fatalf("install: %d %s", r.status, r.Error)
	}
	args := f.calls[len(f.calls)-1]
	for _, want := range []string{"--install", "--progress ", "--keep-pid " + strconv.Itoa(os.Getpid()), "--lang en", "--no-desktop", "--no-tray"} {
		if !strings.Contains(args, want) {
			t.Errorf("installer arguments %q lack %q", args, want)
		}
	}
	progress := progressPath(t, args)

	// a second click while UAC is still open does not open a second prompt
	n := len(f.calls)
	r = setupCall(t, s, "POST", "/api/setup/install", `{}`, true)
	var again map[string]any
	_ = json.Unmarshal(r.Data, &again)
	if len(f.calls) != n || again["already"] != true {
		t.Errorf("second click launched another installer (%d → %d): %v", n, len(f.calls), again)
	}

	var p Progress
	_ = json.Unmarshal(setupCall(t, s, "GET", "/api/setup/progress", "", true).Data, &p)
	if p.Step != "elevate" || !strings.Contains(p.Message, "administrator approval") {
		t.Errorf("waiting for UAC: %+v", p)
	}

	// the elevated installer reports progress through the file
	rep := newReporter(progress, "install", nil)
	rep.step("copy", 40, "Copying the app")
	_ = json.Unmarshal(setupCall(t, s, "GET", "/api/setup/progress", "", true).Data, &p)
	if p.Step != "copy" || p.Percent != 40 || p.Done {
		t.Errorf("progress: %+v", p)
	}
	rep.finish(nil, "Installed")
	_ = json.Unmarshal(setupCall(t, s, "GET", "/api/setup/progress", "", true).Data, &p)
	if !p.Done || !p.OK {
		t.Errorf("finished: %+v", p)
	}
	if _, err := os.Stat(progress); !os.IsNotExist(err) {
		t.Errorf("the progress file was not removed: %v", err)
	}
	_ = json.Unmarshal(setupCall(t, s, "GET", "/api/setup/progress", "", true).Data, &run)
	if run["running"] != false {
		t.Errorf("after finishing: %v", run)
	}

	// the prompt was closed without an answer: after a minute the screen is told
	r = setupCall(t, s, "POST", "/api/setup/install", `{}`, true)
	if !r.OK {
		t.Fatal(r.Error)
	}
	s.mu.Lock()
	s.launched = time.Now().Add(-2 * time.Minute)
	s.mu.Unlock()
	i18n.Set(i18n.ID)
	r = setupCall(t, s, "GET", "/api/setup/progress", "", true)
	if r.status != 422 || !strings.Contains(r.Error, "pemasang tidak berjalan") {
		t.Errorf("abandoned prompt: %d %q", r.status, r.Error)
	}
}

func progressPath(t *testing.T, args string) string {
	t.Helper()
	_, rest, ok := strings.Cut(args, "--progress ")
	if !ok {
		t.Fatalf("no progress path in %q", args)
	}
	var p string
	if strings.HasPrefix(rest, `"`) {
		p, _, _ = strings.Cut(rest[1:], `"`)
	} else {
		p, _, _ = strings.Cut(rest, " ")
	}
	if !strings.EqualFold(filepath.Dir(p), filepath.Clean(os.Getenv("TMP"))) {
		t.Errorf("progress file %q is outside the temporary folder", p)
	}
	return p
}
