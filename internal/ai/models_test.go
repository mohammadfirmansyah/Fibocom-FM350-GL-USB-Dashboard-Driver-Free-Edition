package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/config"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/engine"
)

func TestNearestEffort(t *testing.T) {
	all := []string{"low", "medium", "high", "xhigh", "max"}
	three := []string{"low", "medium", "high"}
	cases := []struct {
		want     string
		accepted []string
		got      string
	}{
		{"max", all, "max"}, {"xhigh", three, "high"}, {"max", three, "high"}, {"medium", three, "medium"},
		{"low", []string{"high", "max"}, "high"}, {"high", nil, ""}, {"bogus", three, "medium"},
	}
	for _, c := range cases {
		if got := nearestEffort(c.want, c.accepted); got != c.got {
			t.Errorf("nearestEffort(%q, %v) = %q, want %q", c.want, c.accepted, got, c.got)
		}
	}
}

func TestShapeFor(t *testing.T) {
	newest := CloudModel{ID: "n", Thinking: "adaptive", Efforts: effortLevels, Fallbacks: true, MaxOutput: 128000}
	s := shapeFor(newest, true, "max", false)
	if s.thinking != "adaptive" || s.effort != "max" || !s.fallbacks || s.maxTokens != 64000 || !s.eager {
		t.Errorf("newest model: %+v", s)
	}
	old := CloudModel{ID: "o", Thinking: "budget", MaxOutput: 8192}
	s = shapeFor(old, true, "max", false)
	if s.thinking != "budget" || s.budget != 4096 || s.maxTokens != 8192 || s.effort != "" || s.fallbacks {
		t.Errorf("budget model: %+v", s)
	}
	if s = shapeFor(old, true, "low", false); s.thinking != "none" {
		t.Errorf("a budget model thinks at low effort: %+v", s)
	}
	plain := CloudModel{ID: "p", Thinking: "none", MaxOutput: 4096}
	if s = shapeFor(plain, true, "medium", false); s.thinking != "none" || s.maxTokens != 4096 || s.effort != "" {
		t.Errorf("plain model: %+v", s)
	}
	for _, s := range []requestShape{shapeFor(newest, true, "high", true), shapeFor(CloudModel{}, false, "high", false)} {
		if s.thinking != "none" || s.effort != "" || s.fallbacks || s.eager || s.maxTokens > 4096 {
			t.Errorf("basic request: %+v", s)
		}
	}
	// the request body follows the shape
	body, _ := json.Marshal(shapeFor(old, true, "high", false).params("o", nil))
	var m map[string]any
	_ = json.Unmarshal(body, &m)
	th, _ := m["thinking"].(map[string]any)
	if th["type"] != "enabled" || th["budget_tokens"] != float64(4096) || m["output_config"] != nil || m["fallbacks"] != nil {
		t.Errorf("budget request: %s", body)
	}
	body, _ = json.Marshal(shapeFor(newest, true, "medium", false).params("n", nil))
	m = nil
	_ = json.Unmarshal(body, &m)
	th, _ = m["thinking"].(map[string]any)
	oc, _ := m["output_config"].(map[string]any)
	tools, _ := m["tools"].([]any)
	first, _ := tools[0].(map[string]any)
	if th["type"] != "adaptive" || oc["effort"] != "medium" || m["fallbacks"] != "default" || first["eager_input_streaming"] != true {
		t.Errorf("adaptive request: %s", body)
	}
}

func TestResolveAndReplace(t *testing.T) {
	d := func(s string) time.Time { v, _ := time.Parse("2006-01-02", s); return v }
	list := []CloudModel{
		{ID: "claude-opus-9", Line: "opus", Lifecycle: "active", Created: d("2027-05-01")},
		{ID: "claude-opus-5-5", Line: "opus", Lifecycle: "active", Created: d("2026-09-01")},
		{ID: "claude-opus-old", Line: "opus", Lifecycle: "retired", Created: d("2028-01-01")},
		{ID: "claude-sonnet-x", Line: "sonnet", Lifecycle: "deprecated", Created: d("2027-01-01")},
	}
	sortModels(list)
	cases := map[string]string{"auto:opus": "claude-opus-9", "auto:sonnet": "claude-sonnet-5-5", "auto:unknown": DefaultModel, "": DefaultModel, "claude-x": "claude-x"}
	for in, want := range cases {
		if got := resolveModelIn(list, in); got != want {
			t.Errorf("resolve(%q) = %q, want %q", in, got, want)
		}
	}
	if got := replacementFor(list, "claude-opus-old"); got != "claude-opus-9" {
		t.Errorf("replacement of a retired opus = %q", got)
	}
	if got := replacementFor(list, "claude-unknown"); got != DefaultModel {
		t.Errorf("replacement of an unknown model = %q", got)
	}
	if got := replacementFor(nil, "claude-unknown"); got != DefaultModel {
		t.Errorf("replacement without a list = %q", got)
	}
	if !ValidModelID("auto:opus") || !ValidModelID("claude-opus-5-5") || ValidModelID("Claude Opus") || ValidModelID("x") {
		t.Error("model id check")
	}
}

func TestParseToolInput(t *testing.T) {
	tl := &Tool{Name: "t", Schema: map[string]any{
		"mode":  enumProp("m", "a", "b"),
		"n":     prop("integer", "n"),
		"on":    prop("boolean", "on"),
		"bands": map[string]any{"type": "array", "items": map[string]any{"type": "integer"}},
	}, Required: []string{"mode"}}
	good := []string{`{"mode":"a"}`, `{"mode":"b","n":3,"on":true,"bands":[1,3]}`, `{"mode":"a","extra":1}`}
	for _, in := range good {
		if _, bad := parseToolInput(tl, in); bad != "" {
			t.Errorf("%s rejected: %s", in, bad)
		}
	}
	bad := []string{``, `{"mode":"a"`, `{"mode":"c"}`, `{"mode":"a","n":1.5}`, `{"mode":"a","on":"yes"}`, `{"mode":"a","bands":[1,"x"]}`, `[1]`}
	for _, in := range bad {
		if _, msg := parseToolInput(tl, in); !strings.Contains(msg, "INVALID_JSON") {
			t.Errorf("%q accepted", in)
		}
	}
}

func TestTypedTextCleaning(t *testing.T) {
	zeroWidth := string(rune(0x200B))
	if got := CleanChatText("  hi\r\n\n\n\n\nthere\x00" + zeroWidth + " "); got != "hi\n\n\nthere" {
		t.Errorf("clean = %q", got)
	}
	long := strings.Repeat("é", MaxChatRunes+50)
	if got := CleanChatText(long); len([]rune(got)) != MaxChatRunes {
		t.Errorf("long text kept %d runes", len([]rune(got)))
	}
	cases := map[string]string{
		"IMEI 356938035643809":       "IMEI •••••••••••3809",
		"call 0812-3456-7890 please": "call ••••-••••-7890 please",
		"+62 812 3456 7890":          "+•• ••• •••• 7890",
		"signal -95 dBm on band 40":  "signal -95 dBm on band 40",
		"year 2026, code *123#":      "year 2026, code *123#",
	}
	for in, want := range cases {
		if got := MaskForCloud(in); got != want {
			t.Errorf("MaskForCloud(%q) = %q, want %q", in, got, want)
		}
	}
}

// ----------------------------------------------------------------------------
// A fake Claude API: the model list, streamed answers and tool calls

type fakeAPI struct {
	mu       sync.Mutex
	requests []map[string]any
	betas    []string
	models   []map[string]any
	// reply decides each answer: status (0 = stream), and the SSE events
	reply func(body map[string]any, n int) (int, string)
}

func modelJSON(id, line, lifecycle, created string, thinking string, efforts []string, maxOut int, fallbacks bool) map[string]any {
	sup := func(b bool) map[string]any { return map[string]any{"supported": b} }
	ef := map[string]any{"supported": len(efforts) > 0}
	for _, l := range effortLevels {
		has := false
		for _, e := range efforts {
			has = has || e == l
		}
		ef[l] = sup(has)
	}
	fb := []string{}
	if fallbacks {
		fb = []string{"claude-opus-5"}
	}
	return map[string]any{"type": "model", "id": id, "display_name": strings.ToUpper(id[:1]) + id[1:], "created_at": created + "T00:00:00Z",
		"lifecycle": lifecycle, "line": line, "max_input_tokens": 200000, "max_tokens": maxOut, "allowed_fallback_models": fb,
		"capabilities": map[string]any{"thinking": map[string]any{"supported": thinking != "none", "types": map[string]any{
			"adaptive": sup(thinking == "adaptive"), "enabled": sup(thinking == "budget"), "disabled": sup(true), "between_tools": sup(false)}},
			"effort": ef, "image_input": sup(true)}}
}

func sse(events ...string) string { return strings.Join(events, "") }
func ev(name string, data any) string {
	b, _ := json.Marshal(data)
	return "event: " + name + "\ndata: " + string(b) + "\n\n"
}
func textAnswer(model, text string) string {
	return sse(
		ev("message_start", map[string]any{"type": "message_start", "message": map[string]any{"id": "msg_1", "type": "message", "role": "assistant", "model": model, "content": []any{}, "stop_reason": nil, "usage": map[string]any{"input_tokens": 10, "output_tokens": 1}}}),
		ev("content_block_start", map[string]any{"type": "content_block_start", "index": 0, "content_block": map[string]any{"type": "text", "text": ""}}),
		ev("content_block_delta", map[string]any{"type": "content_block_delta", "index": 0, "delta": map[string]any{"type": "text_delta", "text": text}}),
		ev("content_block_stop", map[string]any{"type": "content_block_stop", "index": 0}),
		ev("message_delta", map[string]any{"type": "message_delta", "delta": map[string]any{"stop_reason": "end_turn", "stop_sequence": nil}, "usage": map[string]any{"output_tokens": 5}}),
		ev("message_stop", map[string]any{"type": "message_stop"}))
}
func toolCall(model, id, tool string, parts ...string) string {
	evs := []string{
		ev("message_start", map[string]any{"type": "message_start", "message": map[string]any{"id": "msg_t", "type": "message", "role": "assistant", "model": model, "content": []any{}, "stop_reason": nil, "usage": map[string]any{"input_tokens": 10, "output_tokens": 1}}}),
		ev("content_block_start", map[string]any{"type": "content_block_start", "index": 0, "content_block": map[string]any{"type": "tool_use", "id": id, "name": tool, "input": map[string]any{}}}),
	}
	for _, p := range parts {
		evs = append(evs, ev("content_block_delta", map[string]any{"type": "content_block_delta", "index": 0, "delta": map[string]any{"type": "input_json_delta", "partial_json": p}}))
	}
	evs = append(evs,
		ev("content_block_stop", map[string]any{"type": "content_block_stop", "index": 0}),
		ev("message_delta", map[string]any{"type": "message_delta", "delta": map[string]any{"stop_reason": "tool_use", "stop_sequence": nil}, "usage": map[string]any{"output_tokens": 9}}),
		ev("message_stop", map[string]any{"type": "message_stop"}))
	return sse(evs...)
}
func apiErrorBody(typ, msg string) string {
	b, _ := json.Marshal(map[string]any{"type": "error", "error": map[string]any{"type": typ, "message": msg}})
	return string(b)
}

func (f *fakeAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/v1/models":
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"data": f.models, "has_more": false})
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/v1/models/"):
		id := strings.TrimPrefix(r.URL.Path, "/v1/models/")
		for _, m := range f.models {
			if m["id"] == id {
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(m)
				return
			}
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(404)
		_, _ = io.WriteString(w, apiErrorBody("not_found_error", "model: "+id))
	case r.Method == http.MethodPost && r.URL.Path == "/v1/messages":
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		_ = json.Unmarshal(raw, &body)
		f.mu.Lock()
		f.requests = append(f.requests, body)
		f.betas = append(f.betas, r.Header.Get("anthropic-beta"))
		n := len(f.requests)
		f.mu.Unlock()
		status, out := f.reply(body, n)
		if status != 0 {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			_, _ = io.WriteString(w, out)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, out)
	default:
		w.WriteHeader(404)
	}
}

func (f *fakeAPI) last() map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.requests[len(f.requests)-1]
}

// cloudAssistant starts an assistant whose cloud mode talks to the fake API.
func cloudAssistant(t *testing.T, f *fakeAPI, model, effort string) *Assistant {
	t.Helper()
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	apiBaseURL = srv.URL
	t.Cleanup(func() { apiBaseURL = "" })
	dir := testDataDir(t)
	store, err := config.Open(filepath.Join(dir, "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Update(func(c *config.Config) error {
		c.AI.Enabled, c.AI.CloudEnabled = true, true
		c.AI.APIKey = config.Secret("sk-ant-test-key-0123456789")
		c.AI.Model, c.AI.Effort = model, effort
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return New(engine.New(store, engine.Options{NoModem: true}))
}

type chatResult struct {
	text, notices string
	tools         []string
}

func chat(t *testing.T, a *Assistant, msg string) chatResult {
	t.Helper()
	var r chatResult
	var tb, nb strings.Builder
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	_, err := a.Chat(ctx, "", msg, "auto", func(ev ChatEvent) {
		switch ev.Type {
		case "delta":
			tb.WriteString(ev.Text)
		case "notice", "error":
			nb.WriteString(ev.Text + "\n")
		case "tool":
			r.tools = append(r.tools, ev.Tool+":"+ev.Status)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	r.text, r.notices = tb.String(), nb.String()
	return r
}

func TestCloudChatFollowsTheModelList(t *testing.T) {
	f := &fakeAPI{models: []map[string]any{
		modelJSON("claude-opus-9", "opus", "active", "2027-05-01", "adaptive", effortLevels, 128000, true),
		modelJSON("claude-opus-5-5", "opus", "active", "2026-09-01", "adaptive", effortLevels, 128000, true),
		modelJSON("claude-old-1", "haiku", "active", "2025-10-01", "budget", nil, 8192, false),
	}}
	f.reply = func(body map[string]any, n int) (int, string) {
		return 0, textAnswer(fmt.Sprint(body["model"]), "Hello from Claude")
	}

	// "always the newest Opus" resolves to the newest model the API lists
	a := cloudAssistant(t, f, "auto:opus", "medium")
	r := chat(t, a, "Is my signal good? My number is 081234567890")
	if r.text != "Hello from Claude" {
		t.Fatalf("answer %q (notices %q)", r.text, r.notices)
	}
	req := f.last()
	th, _ := req["thinking"].(map[string]any)
	oc, _ := req["output_config"].(map[string]any)
	if req["model"] != "claude-opus-9" || th["type"] != "adaptive" || oc["effort"] != "medium" || req["fallbacks"] != "default" {
		t.Errorf("newest-model request: model=%v thinking=%v output_config=%v fallbacks=%v", req["model"], req["thinking"], req["output_config"], req["fallbacks"])
	}
	if !strings.Contains(f.betas[len(f.betas)-1], "server-side-fallback-2026-07-01") {
		t.Errorf("fallback beta header missing: %q", f.betas[len(f.betas)-1])
	}
	msgs, _ := json.Marshal(req["messages"])
	if strings.Contains(string(msgs), "081234567890") || !strings.Contains(string(msgs), "User message (typed)") {
		t.Errorf("the typed message must reach Claude masked: %s", msgs)
	}
	cat := a.Models(context.Background(), false, "")
	if len(cat.Models) != 3 || cat.Auto[0].Resolved != "claude-opus-9" {
		t.Errorf("catalog %+v", cat)
	}
	if st := a.Status(); !st.CloudChat || st.ModelID != "claude-opus-9" || !st.Fallbacks {
		t.Errorf("status %+v", st)
	}

	// an older model gets a thinking budget and no effort setting
	a = cloudAssistant(t, f, "claude-old-1", "max")
	if r = chat(t, a, "hello"); r.text == "" {
		t.Fatalf("no answer from the older model: %q", r.notices)
	}
	req = f.last()
	th, _ = req["thinking"].(map[string]any)
	if th["type"] != "enabled" || th["budget_tokens"] != float64(4096) || req["max_tokens"] != float64(8192) || req["output_config"] != nil || req["fallbacks"] != nil {
		t.Errorf("older-model request: %v", req)
	}
}

func TestCloudChatRecovers(t *testing.T) {
	models := []map[string]any{
		modelJSON("claude-opus-5-5", "opus", "active", "2026-09-01", "adaptive", effortLevels, 128000, true),
		modelJSON("claude-picky-1", "sonnet", "active", "2026-10-01", "adaptive", effortLevels, 64000, true),
		modelJSON("claude-gone-0", "opus", "retired", "2024-01-01", "none", nil, 4096, false),
	}
	// a request feature the model rejects: retried as a basic request
	f := &fakeAPI{models: models}
	f.reply = func(body map[string]any, n int) (int, string) {
		if body["fallbacks"] != nil || body["thinking"] != nil {
			return 400, apiErrorBody("invalid_request_error", "this model does not accept that")
		}
		return 0, textAnswer(fmt.Sprint(body["model"]), "plain answer")
	}
	a := cloudAssistant(t, f, "claude-picky-1", "high")
	if r := chat(t, a, "hi"); r.text != "plain answer" {
		t.Fatalf("no recovery from a rejected request: %q / %q", r.text, r.notices)
	}
	if !a.safeModels["claude-picky-1"] || f.last()["max_tokens"] != float64(4096) {
		t.Errorf("basic request not kept: %v", f.last())
	}

	// a model the key cannot use: another one answers, with a notice
	f = &fakeAPI{models: models}
	f.reply = func(body map[string]any, n int) (int, string) {
		if body["model"] == "claude-unknown-7" {
			return 404, apiErrorBody("not_found_error", "model: claude-unknown-7")
		}
		return 0, textAnswer(fmt.Sprint(body["model"]), "answer from the default")
	}
	a = cloudAssistant(t, f, "claude-unknown-7", "medium")
	r := chat(t, a, "hi")
	if r.text != "answer from the default" || !strings.Contains(r.notices, "claude-unknown-7") || f.last()["model"] != DefaultModel {
		t.Errorf("unavailable model: text %q notices %q model %v", r.text, r.notices, f.last()["model"])
	}

	// a retired model: the newest model of its line answers
	f = &fakeAPI{models: models}
	f.reply = func(body map[string]any, n int) (int, string) { return 0, textAnswer(fmt.Sprint(body["model"]), "ok") }
	a = cloudAssistant(t, f, "claude-gone-0", "medium")
	if r = chat(t, a, "hi"); f.last()["model"] != "claude-opus-5-5" || !strings.Contains(r.notices, "Claude-gone-0") {
		t.Errorf("retired model: model %v notices %q", f.last()["model"], r.notices)
	}

	// a momentary overload inside the stream is retried once
	f = &fakeAPI{models: models}
	f.reply = func(body map[string]any, n int) (int, string) {
		if n == 1 {
			return 0, ev("error", map[string]any{"type": "error", "error": map[string]any{"type": "overloaded_error", "message": "busy"}})
		}
		return 0, textAnswer(fmt.Sprint(body["model"]), "after the retry")
	}
	a = cloudAssistant(t, f, "claude-opus-5-5", "medium")
	if r = chat(t, a, "hi"); r.text != "after the retry" {
		t.Errorf("overload not retried: %q / %q", r.text, r.notices)
	}
}

// TestServerSideFallback: when Anthropic lets another model answer, the chat
// says which one; an ordinary answer says nothing.
func TestServerSideFallback(t *testing.T) {
	f := &fakeAPI{models: []map[string]any{
		modelJSON("claude-opus-9", "opus", "active", "2027-05-01", "adaptive", effortLevels, 128000, true),
		modelJSON("claude-sonnet-9", "sonnet", "active", "2027-04-01", "adaptive", effortLevels, 64000, false),
	}}
	stepIn := true
	f.reply = func(body map[string]any, n int) (int, string) {
		out := textAnswer("claude-sonnet-9", "Happy to help.")
		if stepIn {
			out = strings.Replace(out, `"usage":{"output_tokens":5}`,
				`"usage":{"output_tokens":5,"iterations":[{"type":"message","model":"claude-opus-9","input_tokens":10,"output_tokens":0},{"type":"fallback_message","model":"claude-sonnet-9","input_tokens":10,"output_tokens":5}]}`, 1)
			if !strings.Contains(out, "fallback_message") {
				t.Error("the fake answer carries no fallback entry")
			}
		}
		return 0, out
	}
	a := cloudAssistant(t, f, "claude-opus-9", "medium")
	r := chat(t, a, "hi")
	if r.text != "Happy to help." || !strings.Contains(r.notices, "Claude-opus-9") || !strings.Contains(r.notices, "Claude-sonnet-9 answered instead") {
		t.Errorf("fallback not announced: text %q notices %q", r.text, r.notices)
	}
	stepIn = false
	if r = chat(t, a, "hi again"); r.notices != "" {
		t.Errorf("an ordinary answer needs no notice: %q", r.notices)
	}
}

// TestGlossaryStaysLocal: tapping a word never costs an API request, also
// with Claude switched on; only "deeper" asks Claude.
func TestGlossaryStaysLocal(t *testing.T) {
	f := &fakeAPI{models: []map[string]any{modelJSON("claude-opus-5-5", "opus", "active", "2026-09-01", "adaptive", effortLevels, 128000, true)}}
	f.reply = func(body map[string]any, n int) (int, string) { return 0, textAnswer("claude-opus-5-5", "Deeper.") }
	a := cloudAssistant(t, f, "claude-opus-5-5", "medium")
	ask := func(node string) string {
		var b strings.Builder
		if _, err := a.Ask(context.Background(), "", node, "auto", func(ev ChatEvent) {
			if ev.Type == "delta" {
				b.WriteString(ev.Text)
			}
		}); err != nil {
			t.Fatal(err)
		}
		return b.String()
	}
	if got := ask("gloss.net.pdp"); !strings.Contains(got, "PDP") || len(f.requests) != 0 {
		t.Errorf("a lesson went to the API (%d requests): %q", len(f.requests), got)
	}
	if got := ask("learn.apn"); got != "Deeper." || len(f.requests) != 1 {
		t.Errorf("other questions still use Claude in cloud mode: %q, %d requests", got, len(f.requests))
	}
	if got := ask("deep:gloss.net.pdp"); got != "Deeper." || len(f.requests) != 2 {
		t.Errorf("a deeper answer must ask Claude: %q, %d requests", got, len(f.requests))
	}
}

func TestCloudToolCall(t *testing.T) {
	f := &fakeAPI{models: []map[string]any{modelJSON("claude-opus-5-5", "opus", "active", "2026-09-01", "adaptive", effortLevels, 128000, true)}}
	f.reply = func(body map[string]any, n int) (int, string) {
		switch n {
		case 1: // a read-only tool, its input streamed in pieces
			return 0, toolCall("claude-opus-5-5", "toolu_1", "get_status", "{", "}")
		case 2: // the result must come back for that call
			b, _ := json.Marshal(body["messages"])
			if !strings.Contains(string(b), `"tool_use_id":"toolu_1"`) {
				return 400, apiErrorBody("invalid_request_error", "missing tool result")
			}
			return 0, toolCall("claude-opus-5-5", "toolu_2", "get_status", `{"bogus":`)
		case 3: // a broken input is answered with INVALID_JSON, not run
			b, _ := json.Marshal(body["messages"])
			if !strings.Contains(string(b), "INVALID_JSON") {
				return 400, apiErrorBody("invalid_request_error", "missing error result")
			}
			return 0, textAnswer("claude-opus-5-5", "All good.")
		}
		return 500, apiErrorBody("api_error", "unexpected")
	}
	a := cloudAssistant(t, f, "claude-opus-5-5", "medium")
	r := chat(t, a, "How is my connection?")
	if r.text != "All good." || len(r.tools) != 2 || r.tools[1] != "get_status:ok" {
		t.Errorf("tool flow: text %q tools %v notices %q", r.text, r.tools, r.notices)
	}
}

func TestTypedMessageWithoutCloud(t *testing.T) {
	dir := testDataDir(t)
	store, err := config.Open(filepath.Join(dir, "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	a := New(engine.New(store, engine.Options{NoModem: true}))
	var text strings.Builder
	var opts []Option
	_, err = a.Chat(context.Background(), "", "hello there", "auto", func(ev ChatEvent) {
		if ev.Type == "delta" {
			text.WriteString(ev.Text)
		}
		if ev.Type == "options" {
			opts = ev.Options
		}
	})
	if err != nil || !strings.Contains(text.String(), "Claude") || len(opts) == 0 {
		t.Errorf("without Claude a typed message gets the menu: %q %d %v", text.String(), len(opts), err)
	}
}

// TestFutureLevels: levels the API adds after this build are read, offered
// and sent as they are.
func TestFutureLevels(t *testing.T) {
	raw := `{"supported":true,"low":{"supported":true},"medium":{"supported":false},"max":{"supported":true},"ultra":{"supported":true},"Bad Key":{"supported":true}}`
	if got := effortsOf(raw); strings.Join(got, ",") != "low,max,ultra" {
		t.Errorf("effortsOf = %v", got)
	}
	if got := nearestEffort("ultra", []string{"low", "ultra"}); got != "ultra" {
		t.Errorf("a future level the model accepts = %q", got)
	}
	if got := nearestEffort("high", []string{"ultra"}); got != "ultra" {
		t.Errorf("a model with only future levels = %q", got)
	}
	m := CloudModel{ID: "claude-next", Thinking: "adaptive", Efforts: []string{"low", "ultra"}, MaxOutput: 256000}
	body, _ := json.Marshal(shapeFor(m, true, "ultra", false).params("claude-next", nil))
	if !strings.Contains(string(body), `"effort":"ultra"`) {
		t.Errorf("the future level is not sent: %s", body)
	}
	if !ValidModelID("claude-next-7-preview") {
		t.Error("a future model id is refused")
	}
}
