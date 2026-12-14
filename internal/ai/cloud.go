package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/i18n"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/logx"
)

const systemPrompt = `You are "Smart AI", the assistant inside the Windows app "Dashboard Fibocom FM350 GL" for the Fibocom FM350-GL 5G USB modem. You help beginners and experts use the modem and the app: monitor, explain, diagnose, fix and configure — and you teach: the app is a learning app, so every technical or foreign term you use is explained in plain words the first time it appears.

How the conversation works:
- A user message is either a template question picked from the app's menu, given as "Template question [node-id]: <question>", or a message the user typed, given as "User message (typed): <text>". Answer exactly what was asked, completely and concretely. After your answer the app shows follow-up questions as buttons, and the user can type again.
- Stay with the modem, the mobile connection, the SIM/eSIM, data usage, SMS/USSD, Windows networking and this app. For anything else, answer in one or two sentences at most and offer what you can help with instead.
- Each user message starts with an [App context …] line with a live summary and the language to answer in. Always answer in that language.
- Use the tools for real data. Never guess signal values, data usage, status or settings — call get_status, get_radio_details, run_diagnostics, get_usage and so on.
- For connection problems run run_diagnostics first, explain the most likely cause in plain words, then offer the fitting fix (reconnect, restart_radio, set_network_mode, set_5g_mode, set_apn, install_driver, stop_legacy_scripts, reset_usb).
- Tools that change something show a confirmation button in the app; the user decides. Do not ask for confirmation in the text — briefly say what will happen, then call the tool. If the user declines, respect it and offer an alternative.
- Be concise, friendly and step by step when useful. Use clear units (Mbps, GB, dBm, dB). When you use an abbreviation or an English technical term (RSRP, SINR, APN, eSIM, band, carrier aggregation, PIN/PUK, USSD …), say what it means in a few words.

Technical knowledge:
- LTE quality: RSRP > −80 dBm excellent, −80…−90 good, −90…−100 fair, < −100 weak, < −110 very weak. SINR > 20 dB excellent, 13…20 good, 0…13 fair, < 0 weak. RSRQ > −10 dB excellent, −10…−15 good, −15…−20 fair, lower weak. 5G NR uses similar values.
- "4G+" means carrier aggregation. "5G NSA" uses 4G (EPC core) as anchor; with +CSCON an NR link on the EPC core means NSA, a 5GC core means SA. Common bands in Indonesia: LTE B1, B3, B5, B8, B40; NR n1, n3, n40, n78 (operator dependent).
- Band locking helps when the modem keeps moving to a crowded/weak band, but hurts if that band disappears; suggest returning to automatic when unsure.
- Weak signal: modem position (near a window, higher), USB extension cable, avoid unpowered USB hubs; high temperature reduces speed.
- The automatic APN comes from the SIM operator; manual APNs are stored per SIM. PDP context 0 is the LTE attach APN set by the network. The modem supports physical SIM and eSIM (several profiles); slot/profile switches are verified and rolled back automatically when they fail.
- USSD needs circuit-switched or IMS service; on 4G/5G-only networks without IMS (e.g. Smartfren on this modem) USSD cannot reach the operator. The app then offers the operator's free self-service SMS (operator_sms_query, e.g. "CEK" to 995).
- NOT supported by this modem/firmware: GNSS/GPS (the firmware answers +CME ERROR), voice calls/VoLTE. Changing the IMEI is illegal — refuse politely.

Privacy: IMEI, IMSI, ICCID, EID, phone numbers and IP addresses are masked by the app (also in what the user types), and the cell's identity (cell ID, eNB, TAC) is left out because it reveals a place; never ask the user to send any of these.`

func newCloudText(s string) anthropic.BetaContentBlockParamUnion {
	return anthropic.NewBetaTextBlock(s)
}

func newCloudUser(b ...anthropic.BetaContentBlockParamUnion) anthropic.BetaMessageParam {
	return anthropic.NewBetaUserMessage(b...)
}

func (a *Assistant) cloudClient(key string) *anthropic.Client {
	a.cloudMu.Lock()
	defer a.cloudMu.Unlock()
	if a.client == nil || a.cloudKey != key {
		c := newAPIClient(key, 2, 3*time.Minute)
		a.client, a.cloudKey = &c, key
	}
	return a.client
}

// CloudTest is the result of testing an API key.
type CloudTest struct {
	Model  string       `json:"model"` // display name of the chosen model
	Note   string       `json:"note,omitempty"`
	Models ModelCatalog `json:"models"` // what the key can use
}

// TestCloud verifies an API key (the saved one when key is "") with model
// lookups, which cost no tokens: the chosen model and the list of models
// the key can use.
func (a *Assistant) TestCloud(ctx context.Context, key, model string) (CloudTest, error) {
	cfg := a.e.Config().Get()
	saved := string(cfg.AI.APIKey)
	if key == "" {
		key = saved
	}
	if key == "" {
		return CloudTest{}, i18n.Err("no Claude API key saved yet", "kunci API Claude belum diisi")
	}
	if model == "" {
		model = cfg.AI.Model
	}
	list, err := listModels(ctx, key)
	if err != nil {
		logx.Warnf("ai", "API key test: %v", err)
		return CloudTest{}, errors.New(cloudErrorText(err))
	}
	if key == saved {
		a.modelsMu.Lock()
		a.models = modelCache{KeyHash: keyHash(key), FetchedAt: time.Now(), Models: list}
		a.modelsErr, a.modelsTried = "", time.Now()
		a.modelsMu.Unlock()
		go a.saveModelCache(modelCache{KeyHash: keyHash(key), FetchedAt: time.Now(), Models: list})
	}
	res := CloudTest{Models: a.catalogOf(list)}
	id := resolveModelIn(list, model)
	m, ok := findModel(list, id)
	if !ok {
		if m, err = getModel(ctx, key, id); err != nil {
			repl := replacementFor(list, id)
			res.Model = id
			res.Note = F("%s is not available to this key; Smart AI uses %s instead.", "%s tidak tersedia untuk kunci ini; Smart AI memakai %s sebagai gantinya.", id, nameIn(list, repl))
			return res, nil
		}
	}
	res.Model = m.Name
	switch m.Lifecycle {
	case "retired":
		res.Note = F("%s has been retired; Smart AI uses %s instead — pick another model.", "%s sudah dipensiunkan; Smart AI memakai %s sebagai gantinya — pilih model lain.", m.Name, nameIn(list, replacementFor(list, m.ID)))
	case "deprecated":
		if m.RetiresAt != nil {
			res.Note = F("%s retires on %s.", "%s dipensiunkan pada %s.", m.Name, tglText(*m.RetiresAt))
		}
	}
	return res, nil
}

// catalogOf builds a catalog from a freshly fetched list.
func (a *Assistant) catalogOf(list []CloudModel) ModelCatalog {
	if list == nil {
		list = []CloudModel{}
	}
	return ModelCatalog{Default: DefaultModel, Source: "api", FetchedAt: time.Now(), Models: list, Auto: autoChoices(list)}
}

func nameIn(list []CloudModel, id string) string {
	if m, ok := findModel(list, id); ok {
		return m.Name
	}
	return id
}

func (a *Assistant) setCloudError(err error) {
	a.cloudMu.Lock()
	defer a.cloudMu.Unlock()
	if err == nil {
		a.lastCloud = ""
		return
	}
	a.lastCloud = cloudErrorText(err)
}

var (
	toolsOnce            sync.Once
	toolsPlain, toolsEag []anthropic.BetaToolUnionParam
)

// cloudTools describes the app's tools to Claude; eager streams their input
// as it is written (the input is then validated here, see parseToolInput).
func cloudTools(eager bool) []anthropic.BetaToolUnionParam {
	toolsOnce.Do(func() {
		for _, t := range registry {
			props := t.Schema
			if props == nil {
				props = map[string]any{}
			}
			desc := t.Description
			if t.Risk > RiskRead {
				desc += " Requires the user's confirmation (the app shows a confirmation button)."
			}
			for _, e := range []bool{false, true} {
				bt := anthropic.BetaToolParam{
					Name:        t.Name,
					Description: anthropic.String(desc),
					InputSchema: anthropic.BetaToolInputSchemaParam{Properties: props, Required: t.Required},
				}
				if e {
					bt.EagerInputStreaming = anthropic.Bool(true)
					toolsEag = append(toolsEag, anthropic.BetaToolUnionParam{OfTool: &bt})
				} else {
					toolsPlain = append(toolsPlain, anthropic.BetaToolUnionParam{OfTool: &bt})
				}
			}
		}
	})
	if eager {
		return toolsEag
	}
	return toolsPlain
}

// ----------------------------------------------------------------------------
// Tool input checks (streamed input is not validated by the API)

func invalidInput(raw string) string {
	b, _ := json.Marshal(map[string]string{"INVALID_JSON": raw})
	return string(b)
}

// parseToolInput decodes and checks a tool's input against its schema. On
// failure it returns the error text for Claude (the tool is not run).
func parseToolInput(t *Tool, raw string) (Args, string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		raw = "{}"
	}
	var args Args
	if !json.Valid([]byte(raw)) || json.Unmarshal([]byte(raw), &args) != nil || args == nil {
		return nil, invalidInput(raw)
	}
	for _, k := range t.Required {
		if _, ok := args[k]; !ok {
			return nil, invalidInput(raw) + " — missing required field " + k
		}
	}
	for k, v := range args {
		def, ok := t.Schema[k].(map[string]any)
		if !ok {
			continue // unknown fields are ignored by the tools
		}
		if msg := checkValue(def, v); msg != "" {
			return nil, invalidInput(raw) + " — field " + k + ": " + msg
		}
	}
	return args, ""
}

func checkValue(def map[string]any, v any) string {
	typ, _ := def["type"].(string)
	switch typ {
	case "string":
		s, ok := v.(string)
		if !ok {
			return "expected a string"
		}
		if enum, ok := def["enum"].([]string); ok && !slices.Contains(enum, s) {
			return "must be one of " + strings.Join(enum, ", ")
		}
	case "integer":
		f, ok := v.(float64)
		if !ok || f != math.Trunc(f) {
			return "expected an integer"
		}
	case "number":
		if _, ok := v.(float64); !ok {
			return "expected a number"
		}
	case "boolean":
		if _, ok := v.(bool); !ok {
			return "expected true or false"
		}
	case "array":
		list, ok := v.([]any)
		if !ok {
			return "expected an array"
		}
		if items, ok := def["items"].(map[string]any); ok {
			for i, x := range list {
				if msg := checkValue(items, x); msg != "" {
					return fmt.Sprintf("item %d: %s", i, msg)
				}
			}
		}
	case "object":
		if _, ok := v.(map[string]any); !ok {
			return "expected an object"
		}
	}
	return ""
}

// ----------------------------------------------------------------------------
// The conversation loop

// streamTurn streams one model response. emitted tells whether text already
// reached the user; inputs holds each tool call's streamed input by block.
func (a *Assistant) streamTurn(ctx context.Context, client *anthropic.Client, p anthropic.BetaMessageNewParams, out func(ChatEvent)) (msg anthropic.BetaMessage, text string, inputs map[int64]*strings.Builder, emitted bool, err error) {
	stream := client.Beta.Messages.NewStreaming(ctx, p)
	defer stream.Close()
	inputs = map[int64]*strings.Builder{}
	var sb strings.Builder
	for stream.Next() {
		ev := stream.Current()
		if err := msg.Accumulate(ev); err != nil {
			return msg, sb.String(), inputs, emitted, err
		}
		d, ok := ev.AsAny().(anthropic.BetaRawContentBlockDeltaEvent)
		if !ok {
			continue
		}
		switch x := d.Delta.AsAny().(type) {
		case anthropic.BetaTextDelta:
			if x.Text != "" {
				sb.WriteString(x.Text)
				emitted = true
				out(ChatEvent{Type: "delta", Engine: EngineClaude, Text: x.Text})
			}
		case anthropic.BetaInputJSONDelta:
			b := inputs[d.Index]
			if b == nil {
				b = &strings.Builder{}
				inputs[d.Index] = b
			}
			b.WriteString(x.PartialJSON)
		}
	}
	return msg, sb.String(), inputs, emitted, stream.Err()
}

// fallbackModel is the model that stepped in on Anthropic's side when the
// chosen one declined the request ("" when the chosen one answered).
func fallbackModel(msg *anthropic.BetaMessage) string {
	by := ""
	for _, it := range msg.Usage.Iterations {
		if it.Type == "fallback_message" {
			by = string(it.Model)
		}
	}
	return by
}

func apiError(err error) *anthropic.Error {
	var e *anthropic.Error
	if errors.As(err, &e) {
		return e
	}
	return nil
}

// cloudLoop runs Claude until it finishes the turn or waits for confirmations.
func (a *Assistant) cloudLoop(ctx context.Context, c *Conversation, out func(ChatEvent)) error {
	cfg := a.e.Config().Get()
	key := string(cfg.AI.APIKey)
	client := a.cloudClient(key)
	list, _ := a.knownModels(ctx, true)
	model := resolveModelIn(list, cfg.AI.Model)
	prof, known := findModel(list, model)
	if !known {
		if m, err := getModel(ctx, key, model); err == nil {
			prof, known = m, true
		}
	}
	if known && prof.Lifecycle == "retired" {
		if repl := replacementFor(list, model); repl != "" {
			out(ChatEvent{Type: "notice", Engine: EngineClaude, Text: F("%s has been retired — %s answers instead (choose another model in Settings → Smart AI).",
				"%s sudah dipensiunkan — %s menjawab sebagai gantinya (pilih model lain di Pengaturan → Smart AI).", prof.Name, nameIn(list, repl))})
			model = repl
			prof, known = findModel(list, repl)
		}
	}
	a.cloudMu.Lock()
	safe := a.safeModels[model]
	a.cloudMu.Unlock()
	replaced, retried, freshHistory := false, false, false
	steppedIn := ""

	for iter := 0; iter < 14; iter++ {
		shape := shapeFor(prof, known, cfg.AI.Effort, safe)
		msg, text, inputs, emitted, err := a.streamTurn(ctx, client, shape.params(model, c.cloud), out)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			ae := apiError(err)
			switch {
			case emitted || ae == nil:
				// a transport error, or the answer broke off after text was shown
			case ae.StatusCode == 404 && !replaced:
				// the model is not (or no longer) available to this key
				replaced = true
				if repl := replacementFor(list, model); repl != "" && repl != model {
					out(ChatEvent{Type: "notice", Engine: EngineClaude, Text: F("%s is not available to this API key — %s answers instead.",
						"%s tidak tersedia untuk kunci API ini — %s menjawab sebagai gantinya.", nameIn(list, model), nameIn(list, repl))})
					model = repl
					prof, known = findModel(list, repl)
					continue
				}
			case ae.StatusCode == 400 && ae.Type() == "invalid_request_error" && !safe:
				// a request feature this model rejects: from now on send it
				// the plainest request every Claude model accepts
				logx.Warnf("ai", "Claude %s rejected the request (%v); retrying with a basic request", model, err)
				safe = true
				a.cloudMu.Lock()
				a.safeModels[model] = true
				a.cloudMu.Unlock()
				continue
			case ae.StatusCode == 400 && ae.Type() == "invalid_request_error" && !freshHistory && len(c.cloud) > 1:
				// the stored conversation itself is refused: start a fresh
				// cloud conversation with the latest question only
				freshHistory = true
				if last := lastUserText(c.cloud); last != nil {
					logx.Warnf("ai", "Claude refused the conversation history (%v); starting a new one", err)
					c.cloud = []anthropic.BetaMessageParam{*last}
					continue
				}
			case !retried && (ae.Type() == "overloaded_error" || ae.Type() == "api_error" || ae.StatusCode >= 500):
				// a momentary failure inside the stream (not retried by the SDK)
				retried = true
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-time.After(1500 * time.Millisecond):
				}
				continue
			}
			a.setCloudError(err)
			return err
		}
		a.setCloudError(nil)
		if by := fallbackModel(&msg); by != "" && by != steppedIn { // said once per question
			steppedIn = by
			out(ChatEvent{Type: "notice", Engine: EngineClaude, Text: F("%s declined this request — %s answered instead.",
				"%s menolak permintaan ini — %s yang menjawab.", nameIn(list, model), nameIn(list, by))})
		}

		if msg.StopReason == anthropic.BetaStopReasonRefusal {
			// the refused turn is not kept (a cut-off tool call never runs)
			a.trimDangling(c)
			note := S("Sorry, the cloud model cannot answer this request.", "Maaf, permintaan ini tidak dapat dijawab oleh model cloud.")
			if cat := string(msg.StopDetails.Category); cat != "" {
				note += F(" (category: %s)", " (kategori: %s)", cat)
			}
			out(ChatEvent{Type: "notice", Engine: EngineClaude, Text: note})
			c.add("notice", note, EngineClaude)
			return nil
		}
		c.cloud = append(c.cloud, msg.ToParam())
		if t := strings.TrimSpace(text); t != "" {
			c.add("assistant", t, EngineClaude)
		}
		if msg.StopReason != anthropic.BetaStopReasonToolUse {
			if msg.StopReason == anthropic.BetaStopReasonMaxTokens {
				out(ChatEvent{Type: "notice", Engine: EngineClaude, Text: S("(the answer was cut off because it got too long)", "(jawaban terpotong karena terlalu panjang)")})
				a.trimDangling(c) // a tool call cut off by the limit is never run
			}
			return nil
		}

		// tool calls
		c.results = nil
		for i, block := range msg.Content {
			tu, ok := block.AsAny().(anthropic.BetaToolUseBlock)
			if !ok {
				continue
			}
			t := ToolByName(tu.Name)
			if t == nil {
				c.results = append(c.results, anthropic.NewBetaToolResultBlock(tu.ID, "Unknown tool: "+tu.Name, true))
				continue
			}
			raw := tu.JSON.Input.Raw()
			if b := inputs[int64(i)]; b != nil && b.Len() > 0 {
				raw = b.String()
			}
			args, bad := parseToolInput(t, raw)
			if bad != "" {
				c.results = append(c.results, anthropic.NewBetaToolResultBlock(tu.ID, bad, true))
				continue
			}
			if t.Risk == RiskRead {
				out(ChatEvent{Type: "tool", Engine: EngineClaude, Tool: t.Name, Status: "running"})
				res, err := runTool(ctx, a.e, t, args)
				st := "ok"
				if err != nil {
					st = "error"
				}
				out(ChatEvent{Type: "tool", Engine: EngineClaude, Tool: t.Name, Status: st, Text: errText(err)})
				c.results = append(c.results, a.toolResultBlock(tu.ID, res, err, true))
				continue
			}
			title := t.Description
			if t.Explain != nil {
				title = t.Explain(args)
			}
			p := &pendingAction{id: newID(), tool: t, args: args, useID: tu.ID, title: title, danger: t.Risk == RiskDanger}
			c.pend = append(c.pend, p)
		}
		if len(c.pend) > 0 {
			for _, p := range c.pend {
				out(ChatEvent{Type: "confirm", Engine: EngineClaude, Confirm: &Confirm{ID: p.id, Tool: p.tool.Name, Title: p.title, Danger: p.danger}})
			}
			return nil // continues in Confirm()
		}
		c.cloud = append(c.cloud, anthropic.NewBetaUserMessage(c.results...))
		c.results = nil
		if ctx.Err() != nil {
			return ctx.Err()
		}
	}
	logx.Warnf("ai", "tool iteration limit reached")
	return i18n.Err("too many tool steps in one answer", "terlalu banyak langkah alat dalam satu jawaban")
}

// lastUserText is the newest user message with its text only (a fresh
// conversation cannot carry results of tool calls it does not contain).
func lastUserText(msgs []anthropic.BetaMessageParam) *anthropic.BetaMessageParam {
	for i := len(msgs) - 1; i >= 0; i-- {
		u := msgs[i].OfUser
		if u == nil {
			continue
		}
		var keep []anthropic.BetaContentBlockParamUnion
		for _, b := range u.Content {
			if b.OfText != nil {
				keep = append(keep, b)
			}
		}
		if len(keep) > 0 {
			m := anthropic.NewBetaUserMessage(keep...)
			return &m
		}
	}
	return nil
}
