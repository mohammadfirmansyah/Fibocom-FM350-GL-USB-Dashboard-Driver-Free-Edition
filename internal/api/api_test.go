package api

// End-to-end tests of the local API: a real server with a real engine in
// preview mode (no modem access), its data in a temporary folder. Every
// endpoint is called, every error path is checked for its HTTP status, its
// stable code and a message in both interface languages.

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/ai"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/appinfo"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/config"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/engine"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/i18n"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/web"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/winapi"
)

var tsrv struct {
	base  string
	port  int
	token string
	s     *Server
	e     *engine.Engine
}

func TestMain(m *testing.M) {
	os.Exit(runMain(m))
}

func runMain(m *testing.M) int {
	dir, err := os.MkdirTemp("", "fm350-api-test-*")
	if err != nil {
		fmt.Println(err)
		return 1
	}
	defer func() { // a medal may still be on its way to the disk
		for i := 0; i < 30; i++ {
			_ = os.RemoveAll(dir)
			time.Sleep(100 * time.Millisecond)
			if _, err := os.Stat(dir); os.IsNotExist(err) {
				break
			}
		}
	}()
	appinfo.SetDataDir(dir)
	for _, d := range []string{appinfo.PrivateDir(), appinfo.LogDir()} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			fmt.Println(err)
			return 1
		}
	}
	cfg, err := config.OpenDefault()
	if err != nil {
		fmt.Println(err)
		return 1
	}
	i18n.Set(cfg.Get().Language)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	e := engine.New(cfg, engine.Options{NoModem: true})
	a := ai.New(e)
	e.Start(ctx)
	a.Start(ctx)
	defer e.Stop()

	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		fmt.Println(err)
		return 1
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	s := New(Options{Engine: e, AI: a, UI: web.FS(), Port: port, Mode: "console"})
	if err := s.Start(ctx); err != nil {
		fmt.Println(err)
		return 1
	}
	tsrv.port, tsrv.token, tsrv.s, tsrv.e = s.port, s.Token(), s, e
	tsrv.base = "http://127.0.0.1:" + strconv.Itoa(s.port)
	return m.Run()
}

// ----------------------------------------------------------------------------
// helpers

type reply struct {
	status int
	header http.Header
	raw    []byte
	OK     bool            `json:"ok"`
	Data   json.RawMessage `json:"data"`
	Error  string          `json:"error"`
	Code   string          `json:"code"`
}

type opt func(*http.Request)

func noToken(r *http.Request)    { r.Header.Del("X-Auth-Token") }
func withHeader(k, v string) opt { return func(r *http.Request) { r.Header.Set(k, v) } }
func withHost(h string) opt      { return func(r *http.Request) { r.Host = h } }
func withTimeout(d time.Duration) opt {
	return func(r *http.Request) { *r = *r.WithContext(timeoutCtx(d)) }
}
func timeoutCtx(d time.Duration) context.Context {
	ctx, cancel := context.WithTimeout(context.Background(), d)
	time.AfterFunc(d+time.Second, cancel)
	return ctx
}

func call(t *testing.T, method, path string, body any, opts ...opt) reply {
	t.Helper()
	var rd io.Reader
	switch b := body.(type) {
	case nil:
	case string:
		rd = strings.NewReader(b)
	case []byte:
		rd = strings.NewReader(string(b))
	default:
		buf, err := json.Marshal(b)
		if err != nil {
			t.Fatal(err)
		}
		rd = strings.NewReader(string(buf))
	}
	req, err := http.NewRequest(method, tsrv.base+path, rd)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-Auth-Token", tsrv.token)
	if rd != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for _, o := range opts {
		o(req)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer res.Body.Close()
	out := reply{status: res.StatusCode, header: res.Header}
	out.raw, _ = io.ReadAll(res.Body)
	if strings.HasPrefix(res.Header.Get("Content-Type"), "application/json") {
		if err := json.Unmarshal(out.raw, &out); err != nil {
			t.Fatalf("%s %s: response is not JSON: %v\n%s", method, path, err, out.raw)
		}
	}
	return out
}

// inLang runs fn with the interface language set to lang.
func inLang(lang string, fn func()) {
	old := i18n.Lang()
	i18n.Set(lang)
	defer i18n.Set(old)
	fn()
}

// expectErr calls the endpoint in English and Indonesian and checks the
// status, the stable code and that the message exists in both languages.
func expectErr(t *testing.T, method, path string, body any, status int, code, enPart, idPart string, opts ...opt) {
	t.Helper()
	var en, id reply
	inLang(i18n.EN, func() { en = call(t, method, path, body, opts...) })
	inLang(i18n.ID, func() { id = call(t, method, path, body, opts...) })
	for _, r := range []struct {
		lang string
		rep  reply
		part string
	}{{"en", en, enPart}, {"id", id, idPart}} {
		if r.rep.status != status {
			t.Errorf("%s %s [%s]: status %d, want %d (%s)", method, path, r.lang, r.rep.status, status, r.rep.raw)
		}
		if r.rep.OK {
			t.Errorf("%s %s [%s]: ok=true on an error", method, path, r.lang)
		}
		if r.rep.Code != code {
			t.Errorf("%s %s [%s]: code %q, want %q", method, path, r.lang, r.rep.Code, code)
		}
		if r.rep.Error == "" {
			t.Errorf("%s %s [%s]: empty error message", method, path, r.lang)
		} else if r.part != "" && !strings.Contains(r.rep.Error, r.part) {
			t.Errorf("%s %s [%s]: error %q does not contain %q", method, path, r.lang, r.rep.Error, r.part)
		}
	}
	if en.Error != "" && en.Error == id.Error {
		t.Errorf("%s %s: the error is not translated: %q", method, path, en.Error)
	}
}

func expectOK(t *testing.T, method, path string, body any, opts ...opt) reply {
	t.Helper()
	r := call(t, method, path, body, opts...)
	if r.status != http.StatusOK || !r.OK {
		t.Fatalf("%s %s: status %d ok=%v: %s", method, path, r.status, r.OK, r.raw)
	}
	return r
}

func (r reply) into(t *testing.T, v any) {
	t.Helper()
	if err := json.Unmarshal(r.Data, v); err != nil {
		t.Fatalf("decoding data: %v\n%s", err, r.Data)
	}
}

// ----------------------------------------------------------------------------
// security policy

func TestGuardAuthentication(t *testing.T) {
	r := call(t, "GET", "/api/ping", nil, noToken)
	if r.status != 200 || !r.OK {
		t.Fatalf("ping without token: %d %s", r.status, r.raw)
	}
	var ping map[string]any
	r.into(t, &ping)
	if ping["product"] != appinfo.ProductName || ping["mode"] != "console" {
		t.Errorf("ping data: %v", ping)
	}

	expectErr(t, "GET", "/api/info", nil, 401, "", "invalid access token", "token akses tidak valid", noToken)
	expectErr(t, "GET", "/api/info", nil, 401, "", "invalid access token", "token akses tidak valid", withHeader("X-Auth-Token", strings.Repeat("0", 64)))
	expectErr(t, "POST", "/api/connect", nil, 401, "", "invalid access token", "token akses tidak valid", noToken)
	expectErr(t, "GET", "/api/nope", nil, 401, "", "invalid access token", "token akses tidak valid", noToken)

	// the three accepted ways to pass the token
	expectOK(t, "GET", "/api/info", nil, noToken, withHeader("Authorization", "Bearer "+tsrv.token))
	expectOK(t, "GET", "/api/info?token="+tsrv.token, nil, noToken)
	expectOK(t, "GET", "/api/info", nil)
	if r := call(t, "GET", "/api/info", nil, noToken, withHeader("Authorization", "Basic "+tsrv.token)); r.status != 401 {
		t.Errorf("basic auth accepted: %d", r.status)
	}
}

func TestGuardHostAndOrigin(t *testing.T) {
	p := strconv.Itoa(tsrv.port)
	for _, host := range []string{"evil.example:" + p, "127.0.0.1:1", "192.168.1.10:" + p, "127.0.0.1"} {
		if r := call(t, "GET", "/api/ping", nil, withHost(host)); r.status != 403 {
			t.Errorf("host %q: status %d, want 403", host, r.status)
		}
	}
	for _, host := range []string{"localhost:" + p, "127.0.0.1:" + p, "LOCALHOST:" + p} {
		if r := call(t, "GET", "/api/ping", nil, withHost(host)); r.status != 200 {
			t.Errorf("host %q: status %d, want 200", host, r.status)
		}
	}
	for _, o := range []string{"http://evil.example", "http://127.0.0.1:1", "null", "https://127.0.0.1:" + p} {
		if r := call(t, "POST", "/api/ai/reset", "{}", withHeader("Origin", o)); r.status != 403 {
			t.Errorf("origin %q: status %d, want 403", o, r.status)
		}
	}
	for _, o := range []string{"http://127.0.0.1:" + p, "http://localhost:" + p} {
		if r := call(t, "POST", "/api/ai/reset", "{}", withHeader("Origin", o)); r.status != 200 {
			t.Errorf("origin %q: status %d, want 200 (%s)", o, r.status, r.raw)
		}
	}
}

func TestSecurityHeaders(t *testing.T) {
	r := expectOK(t, "GET", "/api/state", nil)
	for k, v := range map[string]string{
		"X-Content-Type-Options": "nosniff", "X-Frame-Options": "DENY", "Referrer-Policy": "no-referrer",
		"Cache-Control": "no-store", "Cross-Origin-Opener-Policy": "same-origin",
	} {
		if got := r.header.Get(k); got != v {
			t.Errorf("%s = %q, want %q", k, got, v)
		}
	}
	ui := call(t, "GET", "/", nil, noToken)
	if ui.status != 200 || !strings.HasPrefix(ui.header.Get("Content-Type"), "text/html") {
		t.Fatalf("index: %d %s", ui.status, ui.header.Get("Content-Type"))
	}
	csp := ui.header.Get("Content-Security-Policy")
	for _, want := range []string{"default-src 'self'", "frame-ancestors 'none'"} {
		if !strings.Contains(csp, want) {
			t.Errorf("CSP %q lacks %q", csp, want)
		}
	}
}

func TestGuardRecoversPanics(t *testing.T) {
	h := Guard(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("boom") }),
		func() int { return 1234 }, func() string { return tsrv.token })
	for _, lang := range []string{i18n.EN, i18n.ID} {
		inLang(lang, func() {
			rec := newRecorder()
			req, _ := http.NewRequest("GET", "http://127.0.0.1:1234/api/x", nil)
			req.Host = "127.0.0.1:1234"
			req.Header.Set("X-Auth-Token", tsrv.token)
			h.ServeHTTP(rec, req)
			var env envelope
			_ = json.Unmarshal([]byte(rec.body.String()), &env)
			want := map[string]string{i18n.EN: "internal server error", i18n.ID: "kesalahan internal server"}[lang]
			if rec.code != 500 || env.Error != want {
				t.Errorf("[%s] panic: %d %q", lang, rec.code, env.Error)
			}
		})
	}
}

// ----------------------------------------------------------------------------
// routing and request decoding

func TestUnknownEndpoints(t *testing.T) {
	expectErr(t, "GET", "/api/nope", nil, 404, "", "unknown endpoint", "endpoint tidak dikenal")
	expectErr(t, "POST", "/api/nope", "{}", 404, "", "unknown endpoint", "endpoint tidak dikenal")
	expectErr(t, "POST", "/api/ping", "{}", 404, "", "unknown endpoint", "endpoint tidak dikenal")
	// the UI falls back to index.html for client-side routes
	r := call(t, "GET", "/settings/advanced", nil, noToken)
	if r.status != 200 || !strings.Contains(string(r.raw), "<html") {
		t.Errorf("SPA fallback: %d", r.status)
	}
	for path, ct := range map[string]string{"/app.js": "text/javascript", "/app.css": "text/css", "/index.html": "text/html"} {
		r := call(t, "GET", path, nil, noToken)
		if r.status != 200 || !strings.HasPrefix(r.header.Get("Content-Type"), ct) {
			t.Errorf("%s: %d %q", path, r.status, r.header.Get("Content-Type"))
		}
	}
}

func TestRequestDecoding(t *testing.T) {
	p := "/api/radio/airplane"
	expectErr(t, "POST", p, `{bad`, 400, "", "invalid JSON request: syntax error at byte", "permintaan JSON tidak valid: kesalahan sintaks pada byte")
	expectErr(t, "POST", p, `{"on":"yes"}`, 400, "", `"on" has the wrong type (expected true/false)`, `"on" bertipe salah (seharusnya true/false)`)
	expectErr(t, "POST", p, `{"on":`, 400, "", "the JSON is incomplete", "JSON tidak lengkap")
	expectErr(t, "POST", p, `[1,2]`, 400, "", "wrong value type (expected an object)", "tipe nilai salah (seharusnya objek)")
	big := `{"text":"` + strings.Repeat("a", maxBody+10) + `"}`
	expectErr(t, "POST", "/api/sms/analyze", big, 413, "", "the request is too large", "permintaan terlalu besar")
	expectErr(t, "POST", "/api/config", `{"mtu":"big"}`, 400, "", `invalid setting value: "mtu" has the wrong type (expected a number)`, `nilai pengaturan tidak valid: "mtu" bertipe salah (seharusnya angka)`)
	// an empty body means "defaults" (airplane off) and reaches the engine
	expectErr(t, "POST", p, nil, 503, "no_modem", "modem is not ready", "modem belum siap")
}

// ----------------------------------------------------------------------------
// read-only endpoints

func TestReadEndpoints(t *testing.T) {
	for _, p := range []string{
		"/api/info", "/api/state", "/api/events/recent?n=5", "/api/logs?n=10", "/api/config", "/api/usage",
		"/api/history", "/api/history?range=24h", "/api/history?range=bogus", "/api/cells", "/api/recoveries", "/api/speedtests",
		"/api/sms", "/api/sms?box=sent", "/api/sms/conversations", "/api/ussd/availability", "/api/ussd/history",
		"/api/network/modes", "/api/modem/inventory?cached=1", "/api/schedules/runs", "/api/achievements",
		"/api/sim/number", "/api/diagnose/last", "/api/legacy", "/api/ai/status", "/api/ai/insights", "/api/ai/tree",
		"/api/ai/history",
	} {
		r := call(t, "GET", p, nil)
		if r.status != 200 || !r.OK {
			t.Errorf("GET %s: %d %s", p, r.status, r.raw)
		}
	}
	var info Info
	expectOK(t, "GET", "/api/info", nil).into(t, &info)
	if info.Product != appinfo.ProductName || info.Mode != "console" || info.Port != tsrv.port || info.DataDir != appinfo.DataDir() {
		t.Errorf("info: %+v", info)
	}
	var runs []any
	expectOK(t, "GET", "/api/schedules/runs", nil).into(t, &runs)
	if runs == nil {
		t.Error("schedule runs must be a list, not null")
	}
}

func TestSupportReport(t *testing.T) {
	r := call(t, "GET", "/api/report", nil)
	if r.status != 200 || !strings.HasPrefix(r.header.Get("Content-Type"), "text/plain") {
		t.Fatalf("report: %d %q", r.status, r.header.Get("Content-Type"))
	}
	if !strings.Contains(string(r.raw), appinfo.ProductName) {
		t.Error("report lacks the product name")
	}
	// people attach the report to public issues
	for _, typ := range []string{"sms", "sms_status", "ussd"} {
		got := reportEvent(engine.Event{Type: typ, Level: "info", Title: "New SMS from MYBANK", Message: "Your code is 4711"})
		if strings.Contains(got, "MYBANK") || strings.Contains(got, "4711") || !strings.Contains(got, typ) {
			t.Errorf("message in the report: %q", got)
		}
	}
	if got := reportEvent(engine.Event{Type: "state", Level: "info", Title: "Connected", Message: "5G NSA"}); !strings.Contains(got, "Connected — 5G NSA") {
		t.Errorf("event line %q", got)
	}
	inLang(i18n.ID, func() {
		r := call(t, "GET", "/api/report", nil)
		if !strings.Contains(string(r.raw), "laporan dukungan") {
			t.Error("the Indonesian report is not translated")
		}
	})
}

// ----------------------------------------------------------------------------
// modem operations without a modem

func TestModemOperationsWithoutModem(t *testing.T) {
	const en, id = "modem is not ready", "modem belum siap"
	for _, c := range []struct {
		method, path string
		body         any
	}{
		{"POST", "/api/connect", nil},
		{"POST", "/api/reconnect", nil},
		{"POST", "/api/radio/airplane", `{"on":true}`},
		{"POST", "/api/radio/restart", nil},
		{"POST", "/api/modem/reboot", nil},
		{"POST", "/api/operators/scan", nil},
		{"POST", "/api/network/5g", `{"mode":"auto"}`},
		{"GET", "/api/radio/details", nil},
		{"GET", "/api/modem/clock", nil},
		{"POST", "/api/modem/clock/sync", nil},
		{"GET", "/api/modem/inventory", nil},
		{"POST", "/api/modem/inventory", nil},
		{"POST", "/api/sms/send", `{"number":"+6281234567890","text":"hello"}`},
		{"POST", "/api/sms/refresh", nil},
		{"POST", "/api/sms/center", `{"number":"+6281100000"}`},
		{"POST", "/api/ussd", `{"code":"*123#"}`},
		{"POST", "/api/ussd", `{"code":"rm -rf"}`},
		{"POST", "/api/ussd/sms", `{"id":""}`},
		{"GET", "/api/sim/slots", nil},
		{"POST", "/api/sim/slot", `{"slot":1}`},
		{"POST", "/api/sim/number/refresh", nil},
		{"GET", "/api/sim/phonebook", nil},
		{"POST", "/api/sim/pin", `{"pin":"1234"}`},
		{"POST", "/api/sim/puk", `{"puk":"12345678","newPin":"1234"}`},
		{"POST", "/api/sim/pin-lock", `{"enable":true,"pin":"1234"}`},
		{"POST", "/api/sim/pin-change", `{"oldPin":"1234","newPin":"4321"}`},
		{"GET", "/api/esim", nil},
		{"POST", "/api/esim/enable", `{"iccid":"8962000000000000001"}`},
		{"POST", "/api/esim/disable", `{"iccid":"8962000000000000001"}`},
		{"POST", "/api/esim/delete", `{"iccid":"8962000000000000001"}`},
		{"POST", "/api/esim/download", `{"activationCode":"LPA:1$smdp.example$ABC"}`},
		{"POST", "/api/esim/notifications/process", nil},
		{"POST", "/api/esim/notifications/remove", `{"sequence":1}`},
		{"POST", "/api/esim/smdp", `{"address":"smdp.example"}`},
		{"POST", "/api/at", `{"command":"ATI"}`},
		{"GET", "/api/modem/failure", nil},
	} {
		expectErr(t, c.method, c.path, c.body, 503, "no_modem", en, id)
	}
}

func TestOperationsThatNeedState(t *testing.T) {
	// a speed test needs a connection, not just a modem
	expectErr(t, "POST", "/api/speedtest", `{"mode":"light"}`, 422, "", "not connected to the internet", "belum terhubung ke internet")
	expectOK(t, "POST", "/api/speedtest/cancel", nil)
	expectErr(t, "POST", "/api/esim/discover", `{}`, 422, "", "IMEI", "IMEI")
	expectErr(t, "POST", "/api/ussd/cancel", nil, 503, "no_modem", "modem is not ready", "modem belum siap")
	expectErr(t, "POST", "/api/sim/number/use-reply", nil, 422, "", "", "")
	expectErr(t, "POST", "/api/sim/number", `{"number":"abc"}`, 422, "", "SIM is not ready", "SIM belum siap")

	// network settings are stored while the modem is away and applied later
	r0 := expectOK(t, "POST", "/api/network/mode", `{"mode":"auto"}`)
	if !strings.Contains(string(r0.Data), "applied when the modem is ready") {
		t.Errorf("network mode offline: %s", r0.Data)
	}
	inLang(i18n.ID, func() {
		r := expectOK(t, "POST", "/api/operator", `{"plmn":" 51010 "}`)
		if !strings.Contains(string(r.Data), "Operator 51010 dipilih — diterapkan saat modem siap") {
			t.Errorf("operator offline: %s", r.Data)
		}
	})
	expectOK(t, "POST", "/api/operator", `{"plmn":""}`)
	expectErr(t, "POST", "/api/network/mode", `{"mode":"bogus"}`, 422, "", "unknown network mode: bogus", "mode jaringan tidak dikenal: bogus")
	expectErr(t, "POST", "/api/operator", `{"plmn":"12"}`, 422, "", "5–6 digits", "5–6 digit")
	expectErr(t, "POST", "/api/operator", `{"plmn":"5101a"}`, 422, "", "5–6 digits", "5–6 digit")
	// disconnecting without a connection is harmless
	r := call(t, "POST", "/api/disconnect", nil)
	if r.status >= 500 {
		t.Errorf("disconnect: %d %s", r.status, r.raw)
	}
	if !winapi.IsElevated() { // never touch drivers/devices from a test run as admin
		expectErr(t, "POST", "/api/driver/install", nil, 422, "", "administrator rights", "hak administrator")
		expectErr(t, "POST", "/api/modem/reset-usb", nil, 422, "", "administrator rights", "hak administrator")
	}
}

func TestATSafety(t *testing.T) {
	for _, cmd := range []string{`AT+EGMR=1,7,"350000000000000"`, `at+egmr=1,7,"1"`, "AT+EGMR=1,10,\"1\""} {
		expectErr(t, "POST", "/api/at", map[string]any{"command": cmd, "confirmed": true}, 422, "", "IMEI", "IMEI")
	}
	const en, id = "must start with AT, be one line", "harus diawali AT, satu baris"
	expectErr(t, "POST", "/api/at", `{"command":""}`, 422, "", en, id)
	expectErr(t, "POST", "/api/at", `{"command":"ATI\r\nAT+CFUN=0"}`, 422, "", en, id)
	expectErr(t, "POST", "/api/at", `{"command":"ping 1.1.1.1"}`, 422, "", en, id)
	expectErr(t, "POST", "/api/at", map[string]string{"command": "AT" + strings.Repeat("I", 600)}, 422, "", en, id)
}

// ----------------------------------------------------------------------------
// validation of user input

func TestInputValidation(t *testing.T) {
	expectErr(t, "POST", "/api/sim/slot-mark", `{}`, 400, "", "no slot selected", "slot belum dipilih")
	expectErr(t, "POST", "/api/sim/slot", `{}`, 400, "", "no slot selected", "slot belum dipilih")
	expectErr(t, "POST", "/api/sms/delete", `{}`, 400, "", "no message selected", "tidak ada pesan yang dipilih")
	expectErr(t, "POST", "/api/sms/delete-all", `{"box":"inbox"}`, 400, "", "confirmation required", "konfirmasi diperlukan")
	expectErr(t, "POST", "/api/usage/reset", `{}`, 400, "", "confirmation is required", "konfirmasi diperlukan")
	expectErr(t, "GET", "/api/sms/item?id=nope", nil, 404, "", "message not found", "pesan tidak ditemukan")
	for _, p := range []string{"/api/esim/enable", "/api/esim/disable", "/api/esim/delete", "/api/esim/nickname"} {
		expectErr(t, "POST", p, `{"iccid":"  "}`, 400, "", "no eSIM profile selected", "profil eSIM belum dipilih")
	}
	expectErr(t, "POST", "/api/esim/download", `{}`, 400, "", "activation code", "kode aktivasi")
	expectErr(t, "POST", "/api/ai/chat", map[string]any{"nodeId": strings.Repeat("x", 201)}, 400, "", "unknown question", "pertanyaan tidak dikenal")
	expectErr(t, "POST", "/api/ai/test", `{}`, 422, "", "no Claude API key saved yet", "kunci API Claude belum diisi")
	expectErr(t, "POST", "/api/schedules/run", `{"id":"nope"}`, 422, "", "", "")
	expectErr(t, "POST", "/api/sms/send", `{"number":"","text":"x"}`, 422, "", "invalid recipient number", "nomor tujuan tidak valid")
	expectErr(t, "POST", "/api/sms/send", `{"number":"+628123","text":""}`, 422, "", "the message is empty", "isi pesan kosong")
}

func TestConfigValidation(t *testing.T) {
	cases := []struct {
		body   string
		en, id string
	}{
		{`{}`, "no settings were sent", "tidak ada pengaturan yang dikirim"},
		{`null`, "no settings were sent", "tidak ada pengaturan yang dikirim"},
		{`{"mtu":100}`, "the MTU must be 576–1500", "MTU harus 576–1500"},
		{`{"customDns":["dns.example"]}`, "invalid DNS address", "alamat DNS tidak valid"},
		{`{"customDns":["2606:4700::1111"]}`, "invalid DNS address", "alamat DNS tidak valid"},
		{`{"dnsMode":"custom","customDns":[]}`, "at least one DNS address", "minimal satu alamat DNS"},
		{`{"pingTargets":["a b"]}`, "invalid ping target", "target ping tidak valid"},
		{`{"pingTargets":[""]}`, "invalid ping target", "target ping tidak valid"},
		{`{"apn":"bad apn"}`, "invalid APN name", "nama APN tidak valid"},
		{`{"apnUser":"a\"b"}`, "must not contain quotes", "tidak boleh mengandung tanda kutip"},
		{`{"plan":{"limitBytes":-1}}`, "must not be negative", "tidak boleh negatif"},
		{`{"plan":{"period":"custom","customStart":"2026-13-45"}}`, "YYYY-MM-DD", "YYYY-MM-DD"},
		{`{"speedTestServer":"ftp://x"}`, "http(s) URL", "URL http(s)"},
		{`{"ai":{"apiKey":"short"}}`, "invalid Claude API key", "kunci API Claude tidak valid"},
		{`{"ai":"x"}`, "invalid 'ai' section", "bagian 'ai' tidak valid"},
		{`{"plan":5}`, "invalid 'plan' section", "bagian 'plan' tidak valid"},
		{`{"apnPassword":"dpapi:abc"}`, "invalid apnPassword value", "nilai apnPassword tidak valid"},
		{`{"apnPassword":5}`, "apnPassword must be text", "apnPassword harus berupa teks"},
		{`{"schedules":[{"action":"connect","time":"25:00"}]}`, "schedule 1: the time must be HH:MM", "jadwal 1: jam harus berformat HH:MM"},
		{`{"schedules":[{"action":"connect","time":"7:00"}]}`, "schedule 1: the time must be HH:MM", "jadwal 1: jam harus berformat HH:MM"},
		{`{"schedules":[{"action":"connect","time":"07:00"},{"action":"format_disk","time":"08:00"}]}`, `schedule 2: unknown action "format_disk"`, `jadwal 2: aksi tidak dikenal "format_disk"`},
		{`{"schedules":[{"action":"connect","time":"07:00","days":[7]}]}`, "invalid weekday 7", "hari tidak valid 7"},
		{`{"schedules":[{"action":"connect","time":"07:00","note":"` + strings.Repeat("x", 61) + `"}]}`, "longer than 60 characters", "lebih dari 60 karakter"},
	}
	for _, c := range cases {
		expectErr(t, "POST", "/api/config", c.body, 400, "", c.en, c.id)
	}
	var many []map[string]any
	for i := 0; i <= config.MaxSchedules; i++ {
		many = append(many, map[string]any{"action": "connect", "time": fmt.Sprintf("%02d:%02d", i%24, i)})
	}
	expectErr(t, "POST", "/api/config", map[string]any{"schedules": many}, 400, "", "at most 24 schedules", "maksimal 24 jadwal")

	// a rejected change leaves the stored settings untouched
	var cfg config.Config
	expectOK(t, "GET", "/api/config", nil).into(t, &cfg)
	if cfg.MTU == 100 || cfg.APN == "bad apn" || len(cfg.Schedules) != 0 {
		t.Errorf("a rejected value was stored: mtu=%d apn=%q schedules=%d", cfg.MTU, cfg.APN, len(cfg.Schedules))
	}
}

func TestConfigSaveAndReset(t *testing.T) {
	note := strings.Repeat("é", 60) // 60 characters, 120 bytes
	body := map[string]any{
		"mtu": 1400,
		"schedules": []map[string]any{
			{"id": "a", "enabled": true, "action": "disconnect", "time": "23:30", "days": []int{5, 1, 1, 3}, "note": note},
			{"id": "a", "enabled": false, "action": "connect", "time": "06:00"},
		},
	}
	var cfg config.Config
	expectOK(t, "POST", "/api/config", body).into(t, &cfg)
	if cfg.MTU != 1400 || len(cfg.Schedules) != 2 {
		t.Fatalf("saved config: mtu=%d schedules=%+v", cfg.MTU, cfg.Schedules)
	}
	s0, s1 := cfg.Schedules[0], cfg.Schedules[1]
	if fmt.Sprint(s0.Days) != "[1 3 5]" || s0.Note != note || s1.ID == s0.ID {
		t.Errorf("normalized schedules: %+v / %+v", s0, s1)
	}

	// secrets are stored but never echoed
	key := "sk-ant-api03-" + strings.Repeat("x", 40)
	r := expectOK(t, "POST", "/api/config", map[string]any{"ai": map[string]any{"apiKey": key}})
	if strings.Contains(string(r.raw), key) || strings.Contains(string(r.raw), "dpapi:") {
		t.Error("the API key is echoed")
	}
	g := expectOK(t, "GET", "/api/config", nil)
	if strings.Contains(string(g.raw), key) || !strings.Contains(string(g.raw), `"apiKeySet":true`) {
		t.Errorf("redaction: %s", g.raw)
	}
	expectOK(t, "POST", "/api/config", `{"clearApiKey":true}`)
	if g := expectOK(t, "GET", "/api/config", nil); strings.Contains(string(g.raw), `"apiKeySet":true`) {
		t.Error("the API key was not cleared")
	}

	// language switch: the server follows the setting at once
	expectOK(t, "POST", "/api/config", `{"language":"id"}`)
	waitLang(t, i18n.ID)
	if r := call(t, "POST", "/api/config", `{}`); !strings.Contains(r.Error, "tidak ada pengaturan") {
		t.Errorf("after switching to Indonesian: %q", r.Error)
	}
	expectOK(t, "POST", "/api/config", `{"language":"en"}`)
	waitLang(t, i18n.EN)

	expectErr(t, "POST", "/api/config/defaults", `{"section":"bogus"}`, 400, "", `unknown settings section: "bogus"`, `bagian pengaturan tidak dikenal: "bogus"`)
	for _, sec := range []string{"network", "watchdog", "notify", "ai"} {
		expectOK(t, "POST", "/api/config/defaults", map[string]string{"section": sec})
	}
	expectOK(t, "POST", "/api/config/defaults", `{"section":"network"}`).into(t, &cfg)
	if cfg.MTU != config.Default().MTU {
		t.Errorf("network reset kept mtu=%d", cfg.MTU)
	}
	expectOK(t, "POST", "/api/config/defaults", `{"section":"all"}`).into(t, &cfg)
	if len(cfg.Schedules) != 0 || cfg.Language != "en" {
		t.Errorf("full reset: schedules=%d language=%q", len(cfg.Schedules), cfg.Language)
	}
}

func waitLang(t *testing.T, lang string) {
	t.Helper()
	for i := 0; i < 50 && i18n.Lang() != lang; i++ {
		time.Sleep(20 * time.Millisecond)
	}
	if i18n.Lang() != lang {
		t.Fatalf("language is %q, want %q", i18n.Lang(), lang)
	}
}

// ----------------------------------------------------------------------------
// local features that work without a modem

func TestLocalFeatures(t *testing.T) {
	expectOK(t, "POST", "/api/usage/override", nil)
	expectOK(t, "POST", "/api/usage/reset", `{"confirm":true}`)
	expectOK(t, "POST", "/api/stats/reset", nil)
	expectOK(t, "POST", "/api/sms/read", `{"ids":["x"]}`)
	expectOK(t, "POST", "/api/sms/analyze", `{"text":"Sisa kuota 5 GB berlaku s/d 31-12-2026"}`)
	expectOK(t, "POST", "/api/ai/reset", `{"conversationId":"x"}`)

	var d engine.Diagnosis
	expectOK(t, "POST", "/api/diagnose", nil, withTimeout(2*time.Minute)).into(t, &d)
	if len(d.Checks) == 0 {
		t.Error("diagnosis without checks")
	}
	var last *engine.Diagnosis
	expectOK(t, "GET", "/api/diagnose/last", nil).into(t, &last)
	if last == nil || len(last.Checks) != len(d.Checks) {
		t.Error("the last diagnosis was not kept")
	}

	var legacy []any
	expectOK(t, "GET", "/api/legacy", nil).into(t, &legacy)
	if len(legacy) == 0 { // stopping is only exercised when there is nothing to stop
		var st map[string]int
		expectOK(t, "POST", "/api/legacy/stop", nil).into(t, &st)
		if st["stopped"] != 0 {
			t.Errorf("legacy stop: %v", st)
		}
	}
}

func TestUsageCorrection(t *testing.T) {
	expectOK(t, "POST", "/api/usage/correct", `{"clear":true}`)
	r := call(t, "POST", "/api/usage/correct", `{}`)
	if r.status != 400 {
		t.Errorf("empty correction: %d %s", r.status, r.raw)
	}
	r = call(t, "POST", "/api/usage/correct", `{"usedBytes":-5}`)
	if r.status != 400 {
		t.Errorf("negative correction: %d %s", r.status, r.raw)
	}
}

// ----------------------------------------------------------------------------
// streams

func readSSE(t *testing.T, res *http.Response, until string, limit time.Duration) []string {
	t.Helper()
	var events []string
	done := make(chan struct{})
	go func() {
		defer close(done)
		sc := bufio.NewScanner(res.Body)
		sc.Buffer(make([]byte, 1<<20), 8<<20)
		for sc.Scan() {
			if ev, ok := strings.CutPrefix(sc.Text(), "event: "); ok {
				events = append(events, ev)
				if ev == until {
					return
				}
			}
		}
	}()
	select {
	case <-done:
	case <-time.After(limit):
		res.Body.Close()
		<-done
		t.Errorf("stream: no %q event within %v (got %v)", until, limit, events)
	}
	return events
}

func openStream(t *testing.T, method, path, body string) (*http.Response, context.CancelFunc) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	var rd io.Reader
	if body != "" {
		rd = strings.NewReader(body)
	}
	req, _ := http.NewRequestWithContext(ctx, method, tsrv.base+path, rd)
	req.Header.Set("X-Auth-Token", tsrv.token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	if ct := res.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/event-stream") {
		cancel()
		t.Fatalf("%s: content type %q (status %d)", path, ct, res.StatusCode)
	}
	return res, cancel
}

func TestEventStream(t *testing.T) {
	res, cancel := openStream(t, "GET", "/api/events", "")
	defer cancel()
	defer res.Body.Close()
	ev := readSSE(t, res, "insights", 10*time.Second)
	if len(ev) < 3 || ev[0] != "hello" || ev[1] != "snapshot" {
		t.Errorf("event stream starts with %v", ev)
	}
}

func TestSmartAIChat(t *testing.T) {
	var tree struct {
		Root aiNode `json:"root"`
	}
	raw := expectOK(t, "GET", "/api/ai/tree", nil)
	raw.into(t, &tree)
	node := tree.Root.firstLeaf()
	if node == "" {
		t.Fatalf("the question tree is empty: %.300s", raw.Data)
	}
	for _, lang := range []string{i18n.EN, i18n.ID} {
		inLang(lang, func() {
			res, cancel := openStream(t, "POST", "/api/ai/chat", `{"nodeId":"`+node+`","mode":"local"}`)
			defer cancel()
			defer res.Body.Close()
			ev := readSSE(t, res, "end", 30*time.Second)
			if len(ev) < 2 || ev[0] != "chat" {
				t.Errorf("[%s] chat stream: %v", lang, ev)
			}
		})
	}
	// an unknown question and a stale confirmation end with an error event, not a hang
	res, cancel := openStream(t, "POST", "/api/ai/chat", `{"nodeId":"no.such.node"}`)
	ev := readSSE(t, res, "end", 15*time.Second)
	res.Body.Close()
	cancel()
	if len(ev) == 0 || ev[len(ev)-1] != "end" {
		t.Errorf("unknown node: %v", ev)
	}
	res, cancel = openStream(t, "POST", "/api/ai/confirm", `{"conversationId":"x","confirmId":"y","approve":true}`)
	ev = readSSE(t, res, "end", 15*time.Second)
	res.Body.Close()
	cancel()
	if len(ev) == 0 || ev[len(ev)-1] != "end" {
		t.Errorf("stale confirmation: %v", ev)
	}
}

// ----------------------------------------------------------------------------

type aiNode struct {
	ID       string   `json:"id"`
	Kind     string   `json:"kind"`
	Children []aiNode `json:"children"`
}

func (n aiNode) firstLeaf() string {
	if len(n.Children) == 0 && n.Kind != "menu" {
		return n.ID
	}
	for _, c := range n.Children {
		if id := c.firstLeaf(); id != "" {
			return id
		}
	}
	return ""
}

type recorder struct {
	code int
	h    http.Header
	body strings.Builder
}

func newRecorder() *recorder                    { return &recorder{code: 200, h: http.Header{}} }
func (r *recorder) Header() http.Header         { return r.h }
func (r *recorder) Write(b []byte) (int, error) { return r.body.Write(b) }
func (r *recorder) WriteHeader(c int)           { r.code = c }

// TestTypedChatModelsGlossary covers typed messages (answered by Claude only;
// without a key the menu comes back), the model catalog and the glossary.
func TestTypedChatModelsGlossary(t *testing.T) {
	res, cancel := openStream(t, "POST", "/api/ai/chat", `{"text":"how is my signal?","mode":"auto"}`)
	ev := readSSE(t, res, "end", 30*time.Second)
	res.Body.Close()
	cancel()
	if len(ev) < 2 || ev[len(ev)-1] != "end" {
		t.Errorf("typed message stream: %v", ev)
	}
	expectErr(t, "POST", "/api/ai/chat", map[string]any{"text": strings.Repeat("x", 20000)}, 400, "", "the message is empty or too long", "pesan kosong atau terlalu panjang")
	expectErr(t, "POST", "/api/ai/chat", map[string]any{"text": "\x00\x01 "}, 400, "", "the message is empty or too long", "pesan kosong atau terlalu panjang")

	// no key yet: the catalog offers the built-in choices, nothing is fetched
	var cat struct {
		Models  []any `json:"models"`
		Auto    []struct{ ID, Resolved string }
		Default string `json:"default"`
		Source  string `json:"source"`
	}
	expectOK(t, "GET", "/api/ai/models", nil).into(t, &cat)
	if cat.Source != "builtin" || cat.Default == "" || len(cat.Auto) == 0 || cat.Auto[0].ID != "auto:opus" || cat.Auto[0].Resolved == "" {
		t.Errorf("model catalog without a key: %+v", cat)
	}
	expectErr(t, "POST", "/api/ai/models", map[string]any{"apiKey": "has spaces"}, 400, "", "invalid API key", "kunci API tidak valid")

	// the glossary in each language
	for _, lang := range []string{i18n.EN, i18n.ID} {
		var list []struct{ ID, Node, Name, Full, Core, More string }
		expectOK(t, "GET", "/api/ai/glossary?lang="+lang, nil).into(t, &list)
		if len(list) < 40 {
			t.Fatalf("[%s] glossary has %d terms", lang, len(list))
		}
		for _, g := range list {
			if g.ID == "" || g.Node == "" || g.Name == "" || g.Core == "" || g.More == "" {
				t.Errorf("[%s] incomplete term %+v", lang, g)
			}
		}
		want := map[string]string{i18n.EN: "Signal score", i18n.ID: "Skor sinyal"}[lang]
		found := false
		for _, g := range list {
			found = found || g.Name == want
		}
		if !found {
			t.Errorf("[%s] glossary not in its language (no %q)", lang, want)
		}
	}

	// the word quiz: right answers become learned words
	var quiz struct{ Right, Total, New, Learned, Terms int }
	expectOK(t, "POST", "/api/ai/glossary/quiz", map[string]any{"right": []string{"pdp", "mtu"}, "total": 3}).into(t, &quiz)
	if quiz.Right != 2 || quiz.Total != 3 || quiz.Learned < 2 || quiz.Terms < 100 {
		t.Errorf("quiz result: %+v", quiz)
	}
	var list []struct {
		ID      string
		Learned bool
	}
	expectOK(t, "GET", "/api/ai/glossary?lang=en", nil).into(t, &list)
	for _, g := range list {
		if (g.ID == "pdp" || g.ID == "mtu") && !g.Learned {
			t.Errorf("%s was answered right but is not learned", g.ID)
		}
	}
	expectErr(t, "POST", "/api/ai/glossary/quiz", map[string]any{"right": []string{"nope"}, "total": 5}, 400, "", "invalid quiz result", "hasil kuis tidak valid")
	expectErr(t, "POST", "/api/ai/glossary/quiz", map[string]any{"right": []string{"pdp"}, "total": 0}, 400, "", "invalid quiz result", "hasil kuis tidak valid")
}
