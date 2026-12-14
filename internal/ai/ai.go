package ai

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/driverpkg"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/engine"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/i18n"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/privacy"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/usage"
)

// Engines.
const (
	EngineLocal  = "local"
	EngineClaude = "claude"
)

// ChatEvent is streamed to the UI while the assistant works.
type ChatEvent struct {
	// start | user | discover | delta | tool | confirm | options | notice | done | error
	Type           string    `json:"type"`
	ConversationID string    `json:"conversationId,omitempty"`
	Engine         string    `json:"engine,omitempty"`
	Node           string    `json:"node,omitempty"`
	Text           string    `json:"text,omitempty"`
	Tool           string    `json:"tool,omitempty"`
	Status         string    `json:"status,omitempty"` // running | ok | error | declined
	Confirm        *Confirm  `json:"confirm,omitempty"`
	Options        []Option  `json:"options,omitempty"`
	Data           any       `json:"data,omitempty"`
	Time           time.Time `json:"time"`
}

// Confirm asks the user to approve an action.
type Confirm struct {
	ID     string `json:"id"`
	Tool   string `json:"tool"`
	Title  string `json:"title"`
	Danger bool   `json:"danger"`
}

// Emit receives chat events (must not block for long).
type Emit func(ChatEvent)

// Turn is one entry of a conversation transcript.
type Turn struct {
	Role   string    `json:"role"` // user | assistant | action | notice
	Text   string    `json:"text"`
	Engine string    `json:"engine,omitempty"`
	Time   time.Time `json:"time"`
}

type pendingAction struct {
	id     string
	tool   *Tool
	args   Args
	useID  string // Claude tool_use id ("" = local engine)
	title  string
	danger bool
	node   *Node // question that proposed the action
	arg    string
}

// Conversation holds one chat.
type Conversation struct {
	ID      string
	mu      sync.Mutex
	turns   []Turn
	cloud   []anthropic.BetaMessageParam
	pend    []*pendingAction
	results []anthropic.BetaContentBlockParamUnion
	node    *Node // last question asked
	updated time.Time
}

// Assistant is the Smart AI.
type Assistant struct {
	e  *engine.Engine
	mu sync.Mutex
	cs map[string]*Conversation

	cloudMu    sync.Mutex
	cloudKey   string
	client     *anthropic.Client
	lastCloud  string          // last cloud error (empty = ok)
	safeModels map[string]bool // models that get the basic request (models.go)

	// the Claude models the API offers (models.go)
	modelsMu     sync.Mutex
	models       modelCache
	modelsLoaded bool
	modelsTried  time.Time
	modelsErr    string

	ins  *insights
	prog *progress
}

// New creates the assistant.
func New(e *engine.Engine) *Assistant {
	a := &Assistant{e: e, cs: map[string]*Conversation{}, prog: openProgress(progressPath()), safeModels: map[string]bool{}}
	a.ins = newInsights(a)
	bindEngine(e)
	return a
}

// Start launches background analysis (insights).
func (a *Assistant) Start(ctx context.Context) { go a.ins.loop(ctx) }

func newID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func (a *Assistant) conv(id string) *Conversation {
	a.mu.Lock()
	defer a.mu.Unlock()
	// expire idle conversations
	for k, c := range a.cs {
		if time.Since(c.updated) > 12*time.Hour {
			delete(a.cs, k)
		}
	}
	if id != "" {
		if c, ok := a.cs[id]; ok {
			return c
		}
	} else {
		id = newID()
	}
	c := &Conversation{ID: id, updated: time.Now()}
	a.cs[id] = c
	return c
}

// Status describes assistant availability.
type Status struct {
	Enabled      bool     `json:"enabled"`
	CloudEnabled bool     `json:"cloudEnabled"`
	CloudReady   bool     `json:"cloudReady"` // API key present
	CloudChat    bool     `json:"cloudChat"`  // typed messages go to Claude
	Model        string   `json:"model"`
	ModelID      string   `json:"modelId"` // the model a request uses now (auto choices resolved)
	ModelName    string   `json:"modelName"`
	Effort       string   `json:"effort"`
	LastError    string   `json:"lastError,omitempty"`
	Fallbacks    bool     `json:"serverSideFallbacks"`
	Progress     Progress `json:"progress"`
	Language     string   `json:"language"`
}

// Status returns the assistant status.
func (a *Assistant) Status() Status {
	cfg := a.e.Config().Get()
	pv := a.progressView()
	a.cloudMu.Lock()
	defer a.cloudMu.Unlock()
	st := Status{Enabled: cfg.AI.Enabled, CloudEnabled: cfg.AI.CloudEnabled, CloudReady: cfg.AI.APIKey != "",
		Model: cfg.AI.Model, Effort: cfg.AI.Effort, LastError: a.lastCloud, Progress: pv, Language: i18n.Lang()}
	st.CloudChat = st.Enabled && st.CloudEnabled && st.CloudReady
	a.cloudMu.Unlock()
	list, _ := a.knownModels(context.Background(), false)
	a.cloudMu.Lock()
	st.ModelID = resolveModelIn(list, cfg.AI.Model)
	st.ModelName = nameIn(list, st.ModelID)
	if m, ok := findModel(list, st.ModelID); ok {
		st.Fallbacks = m.Fallbacks && !a.safeModels[m.ID]
	}
	return st
}

// History returns a conversation transcript.
func (a *Assistant) History(id string) []Turn {
	a.mu.Lock()
	c, ok := a.cs[id]
	a.mu.Unlock()
	if !ok {
		return []Turn{}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]Turn{}, c.turns...)
}

// Reset forgets a conversation.
func (a *Assistant) Reset(id string) {
	a.mu.Lock()
	delete(a.cs, id)
	a.mu.Unlock()
}

func (c *Conversation) add(role, text, eng string) {
	if strings.TrimSpace(text) == "" {
		return
	}
	c.turns = append(c.turns, Turn{Role: role, Text: text, Engine: eng, Time: time.Now()})
	if len(c.turns) > 200 {
		c.turns = c.turns[len(c.turns)-200:]
	}
	c.updated = time.Now()
}

// useCloud reports whether template questions go to Claude: only when the
// user enabled the cloud mode (or picked it for this request) and a key is
// saved. The local engine answers otherwise.
func (a *Assistant) useCloud(mode string) bool {
	cfg := a.e.Config().Get()
	switch mode {
	case EngineLocal:
		return false
	case EngineClaude:
		return cfg.AI.APIKey != ""
	}
	return cfg.AI.CloudEnabled && cfg.AI.APIKey != ""
}

// Confirm approves or declines a pending action and continues the chat.
func (a *Assistant) Confirm(ctx context.Context, convID, confirmID string, approve bool, emit Emit) error {
	a.mu.Lock()
	c, ok := a.cs[convID]
	a.mu.Unlock()
	if !ok {
		return i18n.Err("conversation not found (it may have expired)", "percakapan tidak ditemukan (mungkin sudah kedaluwarsa)")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	out := func(ev ChatEvent) {
		ev.ConversationID = c.ID
		if ev.Time.IsZero() {
			ev.Time = time.Now()
		}
		emit(ev)
	}
	var p *pendingAction
	for i, x := range c.pend {
		if x.id == confirmID {
			p = x
			c.pend = append(c.pend[:i], c.pend[i+1:]...)
			break
		}
	}
	if p == nil {
		return i18n.Err("this confirmation is no longer valid", "konfirmasi ini sudah tidak berlaku")
	}
	eng := EngineLocal
	if p.useID != "" {
		eng = EngineClaude
	}
	out(ChatEvent{Type: "start", Engine: eng})
	res, rerr, ran := a.resolve(ctx, c, p, approve, out)
	node := p.node
	if node == nil {
		node = c.node
	}
	if node == nil {
		node = catalog["root"]
	}
	t := &turn{a: a, ctx: ctx, c: c, out: out, node: node, arg: p.arg, s: a.e.Snapshot()}
	if p.useID == "" {
		// local engine: report the outcome directly
		var msg string
		switch {
		case !ran:
			msg = S("OK, the action was cancelled.", "Baik, tindakan dibatalkan.")
		case rerr != nil:
			msg = S("Failed: ", "Gagal: ") + rerr.Error()
		default:
			msg = describeResult(p.tool.Name, res)
		}
		out(ChatEvent{Type: "delta", Text: msg})
		c.add("assistant", msg, EngineLocal)
		out(ChatEvent{Type: "options", Node: node.ID, Options: a.optionsFor(t)})
		out(ChatEvent{Type: "done", Engine: EngineLocal})
		return nil
	}
	c.results = append(c.results, a.toolResultBlock(p.useID, res, rerr, ran))
	if len(c.pend) > 0 { // other confirmations of the same turn still open
		out(ChatEvent{Type: "done", Engine: EngineClaude})
		return nil
	}
	c.cloud = append(c.cloud, anthropic.NewBetaUserMessage(c.results...))
	c.results = nil
	if err := a.cloudLoop(ctx, c, out); err != nil {
		a.trimDangling(c)
		msg := cloudErrorText(err)
		out(ChatEvent{Type: "notice", Text: msg})
		c.add("notice", msg, EngineClaude)
	}
	if len(c.pend) == 0 {
		out(ChatEvent{Type: "options", Node: node.ID, Options: a.optionsFor(t)})
	}
	out(ChatEvent{Type: "done", Engine: EngineClaude})
	return nil
}

// resolve runs (or declines) a pending action.
func (a *Assistant) resolve(ctx context.Context, c *Conversation, p *pendingAction, approve bool, out func(ChatEvent)) (any, error, bool) {
	if !approve {
		out(ChatEvent{Type: "tool", Tool: p.tool.Name, Status: "declined"})
		c.add("action", S("Cancelled: ", "Dibatalkan: ")+p.title, "")
		return nil, nil, false
	}
	out(ChatEvent{Type: "tool", Tool: p.tool.Name, Status: "running", Text: p.title})
	res, err := runTool(ctx, a.e, p.tool, p.args)
	st := "ok"
	if err != nil {
		st = "error"
		c.add("action", S("Failed: ", "Gagal: ")+p.title+" — "+err.Error(), "")
	} else {
		c.add("action", S("Done: ", "Dijalankan: ")+p.title, "")
	}
	out(ChatEvent{Type: "tool", Tool: p.tool.Name, Status: st, Data: res, Text: errText(err)})
	return res, err, true
}

func (a *Assistant) declineAll(ctx context.Context, c *Conversation, out func(ChatEvent)) {
	for _, p := range c.pend {
		if p.useID != "" {
			c.results = append(c.results, a.toolResultBlock(p.useID, nil, nil, false))
		}
	}
	c.pend = nil
	if len(c.results) > 0 {
		// the declined results open the next user turn (the new text joins it)
		c.cloud = append(c.cloud, anthropic.NewBetaUserMessage(c.results...))
		c.results = nil
	}
}

// trimDangling removes trailing user content that never got an answer.
func (a *Assistant) trimDangling(c *Conversation) {
	for len(c.cloud) > 0 && c.cloud[len(c.cloud)-1].OfUser != nil {
		last := c.cloud[len(c.cloud)-1].OfUser
		var keep []anthropic.BetaContentBlockParamUnion
		for _, b := range last.Content {
			if b.OfToolResult != nil {
				keep = append(keep, b)
			}
		}
		if len(keep) > 0 {
			last.Content = keep // tool results answer the previous assistant turn
			break
		}
		c.cloud = c.cloud[:len(c.cloud)-1]
	}
	// an assistant turn with tool_use but no results cannot be continued
	if n := len(c.cloud); n > 0 && c.cloud[n-1].OfAssistant != nil {
		for _, b := range c.cloud[n-1].OfAssistant.Content {
			if b.OfToolUse != nil {
				c.cloud = c.cloud[:n-1]
				break
			}
		}
	}
}

func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func runTool(ctx context.Context, e *engine.Engine, t *Tool, in Args) (res any, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = i18n.Errorf("internal error in tool %s: %v", "kesalahan internal alat %s: %v", t.Name, r)
		}
	}()
	for _, k := range t.Required {
		if _, ok := in[k]; !ok {
			return nil, i18n.Errorf("parameter %q is required", "parameter %q wajib diisi", k)
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Minute)
	defer cancel()
	return t.Run(ctx, e, in)
}

// cloudVersions are the versions that stay readable in what Claude receives:
// they are written like IP addresses, which are masked.
func (a *Assistant) cloudVersions() []string {
	return []string{driverpkg.Version, a.e.Snapshot().Device.DriverVersion}
}

// toolResultBlock is the only way tool results reach the cloud: identifiers,
// addresses and the identity of the serving cell are removed here.
func (a *Assistant) toolResultBlock(useID string, res any, err error, ran bool) anthropic.BetaContentBlockParamUnion {
	switch {
	case !ran:
		return anthropic.NewBetaToolResultBlock(useID, "The user DECLINED this action; it was not run.", false)
	case err != nil:
		return anthropic.NewBetaToolResultBlock(useID, "FAILED: "+privacy.Text(err.Error(), a.cloudVersions()...), true)
	}
	return anthropic.NewBetaToolResultBlock(useID, encodeResult(res, a.cloudVersions()...), false)
}

func encodeResult(res any, versions ...string) string {
	if s, ok := res.(string); ok {
		return privacy.Text(s, versions...)
	}
	b, err := json.Marshal(privacy.Data(res, versions...))
	if err != nil {
		return "null"
	}
	const limit = 24000
	if len(b) > limit {
		return string(b[:limit]) + "…(truncated)"
	}
	return string(b)
}

// contextLine is a compact live summary prepended to cloud user messages
// (it also tells the model which language to answer in).
func (a *Assistant) contextLine() string {
	v := buildStatus(a.e)
	parts := []string{v.State}
	if v.Network != "" {
		parts = append(parts, v.Network+" "+v.Tech)
	}
	if v.SignalScore > 0 {
		parts = append(parts, fmt.Sprintf("signal %d/100", v.SignalScore))
	}
	lang := "English"
	if i18n.IsID() {
		lang = "Indonesian (Bahasa Indonesia)"
	}
	return "[App context " + time.Now().Format("2006-01-02 15:04") + ": " + strings.Join(parts, " • ") + " • answer in " + lang + "]"
}

func cloudErrorText(err error) string {
	var apiErr *anthropic.Error
	if errors.As(err, &apiErr) {
		switch apiErr.StatusCode {
		case 401:
			return S("The Claude API key is not valid (check Settings → Smart AI).", "Kunci API Claude tidak valid (periksa di Pengaturan → Smart AI).")
		case 403:
			return S("The Claude API key may not use this model.", "Kunci API Claude tidak diizinkan memakai model ini.")
		case 404:
			return S("Claude model not found (check the model name in Settings → Smart AI).", "Model Claude tidak ditemukan (periksa nama model di Pengaturan → Smart AI).")
		case 402:
			return S("The Claude Console account has no credit left.", "Saldo/kredit akun Claude Console habis.")
		case 429:
			return S("The Claude usage limit is reached for the moment.", "Batas pemakaian Claude tercapai sementara.")
		case 529, 503, 500:
			return S("The Claude service is busy.", "Layanan Claude sedang sibuk.")
		}
		return F("Claude refused the request (HTTP %d).", "Claude menolak permintaan (HTTP %d).", apiErr.StatusCode)
	}
	s := err.Error()
	if strings.Contains(s, "no such host") || strings.Contains(s, "dial tcp") || strings.Contains(s, "timeout") {
		return S("Claude cannot be reached (no internet).", "Claude tidak dapat dihubungi (tidak ada internet).")
	}
	return S("Claude is not available right now.", "Claude tidak tersedia saat ini.")
}

// describeResult renders a tool result for the local engine.
func describeResult(name string, res any) string {
	switch v := res.(type) {
	case string:
		return v
	case engine.SpeedResult:
		msg := F("Speed test done: download %s Mbps, upload %s Mbps, ping %.0f ms (jitter %.0f ms) — server %s, %s.",
			"Uji kecepatan selesai: unduh %s Mbps, unggah %s Mbps, ping %.0f ms (jitter %.0f ms) — server %s, %s.",
			dec1(v.DownMbps), dec1(v.UpMbps), v.PingMs, v.JitterMs, v.Server, nzs(v.Tech, S("cellular", "seluler")))
		if v.Note != "" {
			msg += " " + v.Note
		}
		return msg
	case engine.OperatorSMSResult:
		msg := F("📨 Reply from %s after %.0f s:\n\n%s", "📨 Balasan dari %s setelah %.0f dtk:\n\n%s", v.From, v.Seconds, v.Reply)
		if v.NumberSaved {
			msg += "\n\n" + S("📞 The reply names this SIM's phone number — it is saved and shown on the SIM & eSIM page.",
				"📞 Balasan menyebut nomor HP SIM ini — nomor disimpan dan tampil di halaman SIM & eSIM.")
		}
		return msg
	case engine.ClockInfo:
		return F("Modem clock set: %s (difference to Windows now %.0f s).", "Jam modem diatur: %s (selisih dengan Windows kini %.0f dtk).",
			v.Modem.Local().Format("2006-01-02 15:04:05"), v.DriftSeconds)
	case map[string]any:
		if name == "send_sms" {
			return F("SMS sent (%v part(s)).", "SMS terkirim (%v bagian).", v["parts"])
		}
		if name == "esim_send_notifications" {
			return F("eSIM notifications: %v sent, %v failed.", "Notifikasi eSIM: %v terkirim, %v gagal.", v["sent"], v["failed"])
		}
		if s, ok := v["summary"].(string); ok {
			return S("Saved. ", "Tersimpan. ") + s
		}
		if n, ok := v["stopped"]; ok {
			return F("%v old script process(es) stopped.", "%v proses skrip lama dihentikan.", n)
		}
		if _, ok := v["installed"]; ok {
			return S("Modem driver installed.", "Driver modem terpasang.")
		}
		if m, ok := v["message"].(string); ok {
			return m
		}
	}
	if r, ok := res.(interface{ GetText() string }); ok {
		return r.GetText()
	}
	b, _ := json.Marshal(res)
	if len(b) > 400 {
		b = append(b[:400], []byte("…")...)
	}
	return S("Done: ", "Selesai: ") + string(b)
}

// ----------------------------------------------------------------------------
// Insights (proactive suggestions)

// Insight is a proactive suggestion shown in the AI panel.
type Insight struct {
	ID      string    `json:"id"`
	Level   string    `json:"level"` // info | warn | tip
	Title   string    `json:"title"`
	Text    string    `json:"text"`
	Node    string    `json:"node,omitempty"` // template question that explains / fixes it
	Created time.Time `json:"created"`
}

// Insights returns current suggestions (most important first).
func (a *Assistant) Insights() []Insight { return a.ins.list() }

type insights struct {
	a     *Assistant
	mu    sync.Mutex
	items map[string]Insight
	lang  string
}

func newInsights(a *Assistant) *insights { return &insights{a: a, items: map[string]Insight{}} }

func (in *insights) list() []Insight {
	if l := i18n.Lang(); l != in.currentLang() {
		in.refresh() // language switched: rebuild the texts now
	}
	in.mu.Lock()
	defer in.mu.Unlock()
	out := make([]Insight, 0, len(in.items))
	for _, v := range in.items {
		out = append(out, v)
	}
	rank := map[string]int{"warn": 0, "info": 1, "tip": 2}
	sort.Slice(out, func(i, j int) bool {
		if rank[out[i].Level] != rank[out[j].Level] {
			return rank[out[i].Level] < rank[out[j].Level]
		}
		return out[i].Created.After(out[j].Created)
	})
	return out
}

func (in *insights) currentLang() string {
	in.mu.Lock()
	defer in.mu.Unlock()
	return in.lang
}

func (in *insights) loop(ctx context.Context) {
	t := time.NewTicker(30 * time.Second)
	defer t.Stop()
	for {
		in.refresh()
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (in *insights) refresh() {
	cur := computeInsights(in.a.e)
	in.mu.Lock()
	defer in.mu.Unlock()
	in.lang = i18n.Lang()
	next := map[string]Insight{}
	for _, v := range cur {
		if old, ok := in.items[v.ID]; ok {
			v.Created = old.Created
		} else {
			v.Created = time.Now()
		}
		next[v.ID] = v
	}
	in.items = next
}

// usageLine summarizes the data plan in one sentence.
func usageLine(u usage.Status, p configPlan) string {
	used := usage.FormatBytes(u.UsedCounted)
	today := usage.FormatBytes(int64(u.Today.Total()))
	if p.Enabled && u.Limit > 0 {
		return F("%s of %s (%.0f%%) this cycle, %s left, today %s, the cycle ends in %s",
			"%s dari %s (%.0f%%) pada siklus ini, sisa %s, hari ini %s, siklus berakhir %s lagi",
			used, usage.FormatBytes(u.Limit), u.Percent, usage.FormatBytes(max(u.Remaining, 0)), today, counted(int(math.Round(u.DaysLeft)), "day", "days", "hari"))
	}
	return F("%s this cycle, today %s (no data limit set)", "%s pada siklus ini, hari ini %s (batas kuota belum diatur)", used, today)
}
