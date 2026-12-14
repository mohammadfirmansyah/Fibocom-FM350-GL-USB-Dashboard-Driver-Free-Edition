package ai

// Claude models, read live from the Models API.
//
// The model choices in Settings and the shape of every cloud request follow
// what the API reports for the account: a newly released model appears by
// itself, a retired one disappears, and each request uses only the features
// its model accepts (thinking type, effort levels, output limit, server-side
// fallback). Nothing about a particular model is built in, apart from the
// defaults used before the first list has been fetched.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/appinfo"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/i18n"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/logx"
)

// DefaultModel is used until the user picks another one.
const DefaultModel = "claude-opus-5-5"

// AutoPrefix marks the choice "always the newest model of a line"
// ("auto:opus"); it is resolved against the live list on every request.
const AutoPrefix = "auto:"

// models of a line used while no list has been fetched yet (offline)
var builtinNewest = map[string]string{
	"opus": "claude-opus-5-5", "sonnet": "claude-sonnet-5-5", "haiku": "claude-haiku-5-5", "fable": "claude-fable-5-2",
}

var effortLevels = []string{"low", "medium", "high", "xhigh", "max"}

// modelIDPattern is what a model id (or an auto choice) can look like.
var modelIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9.:@_-]{1,99}$`)

// ValidModelID reports whether s can be a model id or an auto choice.
func ValidModelID(s string) bool { return modelIDPattern.MatchString(s) }

// CloudModel is one Claude model as the API describes it.
type CloudModel struct {
	ID        string     `json:"id"`
	Name      string     `json:"name"`
	Line      string     `json:"line,omitempty"`      // opus | sonnet | haiku | fable | mythos | …
	Lifecycle string     `json:"lifecycle"`           // active | deprecated | retired
	Created   time.Time  `json:"created"`             // release date
	RetiresAt *time.Time `json:"retiresAt,omitempty"` // scheduled retirement
	MaxInput  int64      `json:"maxInput,omitempty"`  // context window (tokens)
	MaxOutput int64      `json:"maxOutput,omitempty"` // largest max_tokens
	Thinking  string     `json:"thinking"`            // adaptive | budget | none
	Efforts   []string   `json:"efforts,omitempty"`   // accepted effort levels, low → max
	Fallbacks bool       `json:"fallbacks"`           // accepts server-side fallback
	Vision    bool       `json:"vision,omitempty"`
}

// AutoModel is the choice "always the newest model of a line".
type AutoModel struct {
	ID       string `json:"id"`       // auto:opus
	Line     string `json:"line"`     // opus
	Resolved string `json:"resolved"` // the model it stands for now
	Name     string `json:"name"`     // its display name
}

// ModelCatalog is the list offered in Settings.
type ModelCatalog struct {
	Models    []CloudModel `json:"models"`
	Auto      []AutoModel  `json:"auto"`
	Default   string       `json:"default"`
	Source    string       `json:"source"` // api | cache | builtin
	FetchedAt time.Time    `json:"fetchedAt,omitzero"`
	Error     string       `json:"error,omitempty"`
}

// stored list (no key is stored, only a hash that tells whose list it is)
type modelCache struct {
	KeyHash   string       `json:"keyHash"`
	FetchedAt time.Time    `json:"fetchedAt"`
	Models    []CloudModel `json:"models"`
}

const (
	modelListTTL   = 12 * time.Hour
	modelListRetry = 2 * time.Minute // after a failed fetch
)

func modelsFile() string { return filepath.Join(appinfo.PrivateDir(), "ai-models.json") }

func keyHash(key string) string {
	if key == "" {
		return ""
	}
	h := sha256.Sum256([]byte(key))
	return hex.EncodeToString(h[:8])
}

// fromModelInfo turns the API's description into the app's.
func fromModelInfo(m anthropic.BetaModelInfo) CloudModel {
	cm := CloudModel{ID: m.ID, Name: m.DisplayName, Line: string(m.Line), Lifecycle: string(m.Lifecycle),
		Created: m.CreatedAt, MaxInput: m.MaxInputTokens, MaxOutput: m.MaxTokens}
	if cm.Name == "" {
		cm.Name = m.ID
	}
	if cm.Lifecycle == "" {
		cm.Lifecycle = "active"
	}
	if !m.RetiresAt.IsZero() {
		t := m.RetiresAt
		cm.RetiresAt = &t
	}
	switch th := m.Capabilities.Thinking.Types; {
	case th.Adaptive.Supported:
		cm.Thinking = "adaptive"
	case th.Enabled.Supported:
		cm.Thinking = "budget"
	default:
		cm.Thinking = "none"
	}
	if ef := m.Capabilities.Effort; ef.Supported {
		cm.Efforts = effortsOf(ef.RawJSON())
	}
	cm.Fallbacks = len(m.AllowedFallbackModels) > 0
	cm.Vision = m.Capabilities.ImageInput.Supported
	return cm
}

// effortsOf reads the effort levels a model accepts from the API's own
// description, so a level added after this build still shows up: the known
// levels in their order, then any new ones.
func effortsOf(raw string) []string {
	var caps map[string]json.RawMessage
	if json.Unmarshal([]byte(raw), &caps) != nil {
		return nil
	}
	var known, extra []string
	for k, v := range caps {
		var leaf struct {
			Supported bool `json:"supported"`
		}
		if k == "supported" || json.Unmarshal(v, &leaf) != nil || !leaf.Supported || !effortName.MatchString(k) {
			continue
		}
		if slices.Contains(effortLevels, k) {
			known = append(known, k)
		} else {
			extra = append(extra, k)
		}
	}
	sort.Slice(known, func(i, j int) bool {
		return slices.Index(effortLevels, known[i]) < slices.Index(effortLevels, known[j])
	})
	sort.Strings(extra)
	return append(known, extra...)
}

// effortName is what an effort level can look like.
var effortName = regexp.MustCompile(`^[a-z][a-z0-9_-]{1,15}$`)

// listModels reads every model the key can see. The server-side fallback
// header adds each model's accepted fallbacks; an account that cannot use
// that beta gets the list without it.
func listModels(ctx context.Context, key string) ([]CloudModel, error) {
	c := newAPIClient(key, 1, 30*time.Second)
	read := func(betas []anthropic.AnthropicBeta) ([]CloudModel, error) {
		pager := c.Beta.Models.ListAutoPaging(ctx, anthropic.BetaModelListParams{Limit: anthropic.Int(100), Betas: betas})
		var out []CloudModel
		for pager.Next() {
			out = append(out, fromModelInfo(pager.Current()))
			if len(out) >= 500 {
				break
			}
		}
		return out, pager.Err()
	}
	out, err := read([]anthropic.AnthropicBeta{anthropic.AnthropicBetaServerSideFallback2026_07_01})
	var apiErr *anthropic.Error
	if err != nil && errors.As(err, &apiErr) && apiErr.StatusCode == 400 {
		out, err = read(nil)
	}
	if err != nil {
		return nil, err
	}
	sortModels(out)
	return out, nil
}

// getModel reads one model (also a retired or unlisted one).
func getModel(ctx context.Context, key, id string) (CloudModel, error) {
	c := newAPIClient(key, 1, 20*time.Second)
	m, err := c.Beta.Models.Get(ctx, id, anthropic.BetaModelGetParams{Betas: []anthropic.AnthropicBeta{anthropic.AnthropicBetaServerSideFallback2026_07_01}})
	var apiErr *anthropic.Error
	if err != nil && errors.As(err, &apiErr) && apiErr.StatusCode == 400 {
		m, err = c.Beta.Models.Get(ctx, id, anthropic.BetaModelGetParams{})
	}
	if err != nil {
		return CloudModel{}, err
	}
	return fromModelInfo(*m), nil
}

// sortModels: active before deprecated before retired, newest first.
func sortModels(list []CloudModel) {
	rank := map[string]int{"active": 0, "deprecated": 1, "retired": 2}
	sort.SliceStable(list, func(i, j int) bool {
		if rank[list[i].Lifecycle] != rank[list[j].Lifecycle] {
			return rank[list[i].Lifecycle] < rank[list[j].Lifecycle]
		}
		if !list[i].Created.Equal(list[j].Created) {
			return list[i].Created.After(list[j].Created)
		}
		return list[i].ID < list[j].ID
	})
}

// ----------------------------------------------------------------------------
// The assistant's copy of the list

// loadModelCache reads the stored list once.
func (a *Assistant) loadModelCache() {
	a.modelsMu.Lock()
	defer a.modelsMu.Unlock()
	if a.modelsLoaded {
		return
	}
	a.modelsLoaded = true
	b, err := os.ReadFile(modelsFile())
	if err != nil {
		return
	}
	var mc modelCache
	if json.Unmarshal(b, &mc) == nil && len(mc.Models) > 0 {
		a.models = mc
	}
}

func (a *Assistant) saveModelCache(mc modelCache) {
	b, err := json.Marshal(mc)
	if err != nil {
		return
	}
	_ = os.MkdirAll(appinfo.PrivateDir(), 0o755)
	if err := os.WriteFile(modelsFile(), b, 0o600); err != nil {
		logx.Warnf("ai", "saving the model list: %v", err)
	}
}

// refreshModels fetches the list now with key (the saved key when "").
// A list fetched with another key is returned but not kept.
func (a *Assistant) refreshModels(ctx context.Context, key string) ([]CloudModel, error) {
	saved := string(a.e.Config().Get().AI.APIKey)
	if key == "" {
		key = saved
	}
	if key == "" {
		return nil, i18n.Err("no Claude API key saved yet", "kunci API Claude belum diisi")
	}
	list, err := listModels(ctx, key)
	a.modelsMu.Lock()
	defer a.modelsMu.Unlock()
	a.modelsTried = time.Now()
	if err != nil {
		a.modelsErr = cloudErrorText(err)
		logx.Warnf("ai", "model list: %v", err)
		return nil, err
	}
	a.modelsErr = ""
	if key == saved {
		a.models = modelCache{KeyHash: keyHash(key), FetchedAt: time.Now(), Models: list}
		go a.saveModelCache(a.models)
	}
	return list, nil
}

// knownModels returns the list for the saved key, refreshing it when it is
// stale (in the background unless wait is set).
func (a *Assistant) knownModels(ctx context.Context, wait bool) ([]CloudModel, time.Time) {
	a.loadModelCache()
	key := string(a.e.Config().Get().AI.APIKey)
	a.modelsMu.Lock()
	mc := a.models
	stale := key != "" && (mc.KeyHash != keyHash(key) || time.Since(mc.FetchedAt) > modelListTTL) && time.Since(a.modelsTried) > modelListRetry
	a.modelsMu.Unlock()
	if mc.KeyHash != keyHash(key) {
		mc = modelCache{} // another account's list
	}
	if stale {
		if wait {
			if list, err := a.refreshModels(ctx, ""); err == nil {
				return list, time.Now()
			}
		} else {
			a.modelsMu.Lock()
			a.modelsTried = time.Now()
			a.modelsMu.Unlock()
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
				defer cancel()
				_, _ = a.refreshModels(ctx, "")
			}()
		}
	}
	return mc.Models, mc.FetchedAt
}

func findModel(list []CloudModel, id string) (CloudModel, bool) {
	for _, m := range list {
		if m.ID == id {
			return m, true
		}
	}
	return CloudModel{}, false
}

// newestOf is the most recent active model of a line.
func newestOf(list []CloudModel, line string) (CloudModel, bool) {
	var best CloudModel
	found := false
	for _, m := range list {
		if m.Line != line || m.Lifecycle != "active" {
			continue
		}
		if !found || m.Created.After(best.Created) {
			best, found = m, true
		}
	}
	return best, found
}

// resolveModelIn turns a saved choice into a model id.
func resolveModelIn(list []CloudModel, choice string) string {
	choice = strings.TrimSpace(choice)
	if choice == "" {
		return DefaultModel
	}
	line, ok := strings.CutPrefix(choice, AutoPrefix)
	if !ok {
		return choice
	}
	if m, ok := newestOf(list, line); ok {
		return m.ID
	}
	if id, ok := builtinNewest[line]; ok {
		return id
	}
	return DefaultModel
}

// replacementFor picks the model to use when id cannot be used (retired, or
// not available to the account): the newest active model of the same line,
// else the default, else the newest active model of any line.
func replacementFor(list []CloudModel, id string) string {
	if m, ok := findModel(list, id); ok && m.Line != "" {
		if n, ok := newestOf(list, m.Line); ok && n.ID != id {
			return n.ID
		}
	}
	if id != DefaultModel {
		if m, ok := findModel(list, DefaultModel); ok && m.Lifecycle == "active" {
			return DefaultModel
		}
		if len(list) == 0 {
			return DefaultModel
		}
	}
	for _, m := range list { // sorted: active and newest first
		if m.Lifecycle == "active" && m.ID != id {
			return m.ID
		}
	}
	return ""
}

// Models returns the catalog for Settings (refresh: fetch it now, with key
// when one is given, e.g. a key typed but not saved yet).
func (a *Assistant) Models(ctx context.Context, refresh bool, key string) ModelCatalog {
	cat := ModelCatalog{Default: DefaultModel, Source: "builtin"}
	var list []CloudModel
	var at time.Time
	if refresh || key != "" {
		l, err := a.refreshModels(ctx, key)
		if err != nil {
			cat.Error = cloudErrorText(err)
		} else {
			list, at, cat.Source = l, time.Now(), "api"
		}
	}
	if list == nil && key == "" {
		list, at = a.knownModels(ctx, false)
		if list != nil {
			cat.Source = "cache"
		}
		a.modelsMu.Lock()
		if cat.Error == "" {
			cat.Error = a.modelsErr
		}
		a.modelsMu.Unlock()
	}
	cat.Models, cat.FetchedAt = list, at
	if cat.Models == nil {
		cat.Models = []CloudModel{}
	}
	cat.Auto = autoChoices(list)
	return cat
}

// autoChoices offers "always the newest" for every line the list has (the
// usual lines while no list is known).
func autoChoices(list []CloudModel) []AutoModel {
	lines := []string{}
	for _, m := range list {
		if m.Lifecycle == "active" && m.Line != "" && !slices.Contains(lines, m.Line) {
			lines = append(lines, m.Line)
		}
	}
	if len(list) == 0 {
		lines = []string{"opus", "sonnet", "haiku"}
	}
	order := map[string]int{"opus": 0, "sonnet": 1, "haiku": 2, "fable": 3, "mythos": 4}
	sort.SliceStable(lines, func(i, j int) bool {
		oi, ok1 := order[lines[i]]
		oj, ok2 := order[lines[j]]
		if !ok1 {
			oi = 9
		}
		if !ok2 {
			oj = 9
		}
		return oi < oj
	})
	out := []AutoModel{}
	for _, l := range lines {
		id := resolveModelIn(list, AutoPrefix+l)
		name := id
		if m, ok := findModel(list, id); ok {
			name = m.Name
		}
		out = append(out, AutoModel{ID: AutoPrefix + l, Line: l, Resolved: id, Name: name})
	}
	return out
}

// ----------------------------------------------------------------------------
// Request shape for one model

// requestShape is what one request may contain for its model.
type requestShape struct {
	model     CloudModel
	known     bool // described by the API (else only the basics are sent)
	maxTokens int64
	thinking  string // adaptive | budget | none
	budget    int64
	effort    string // "" = not sent
	fallbacks bool
	eager     bool // eager input streaming on the tools
}

// nearestEffort maps the saved level to one the model accepts: the same
// level, else the closest lower one, else the closest higher one.
func nearestEffort(want string, accepted []string) string {
	if len(accepted) == 0 {
		return ""
	}
	if slices.Contains(accepted, want) {
		return want // also a level newer than this build
	}
	wi := slices.Index(effortLevels, want)
	if wi < 0 {
		wi, want = 1, effortLevels[1] // an unknown level counts as medium
		if slices.Contains(accepted, want) {
			return want
		}
	}
	for i := wi - 1; i >= 0; i-- {
		if slices.Contains(accepted, effortLevels[i]) {
			return effortLevels[i]
		}
	}
	for i := wi + 1; i < len(effortLevels); i++ {
		if slices.Contains(accepted, effortLevels[i]) {
			return effortLevels[i]
		}
	}
	return accepted[0] // only levels newer than this build
}

// shapeFor decides the request features for a model. safe asks for the
// plainest request every Claude model accepts (used after the API rejected
// a richer one).
func shapeFor(m CloudModel, known bool, effort string, safe bool) requestShape {
	s := requestShape{model: m, known: known, maxTokens: 16000, thinking: "none"}
	if effort == "xhigh" || effort == "max" {
		s.maxTokens = 64000 // long thinking needs room (streaming keeps it safe from timeouts)
	}
	if known && m.MaxOutput > 0 && s.maxTokens > m.MaxOutput {
		s.maxTokens = m.MaxOutput
	}
	if safe || !known {
		if !known || s.maxTokens > 4096 {
			s.maxTokens = min(s.maxTokens, 4096)
		}
		return s
	}
	s.thinking = m.Thinking
	if s.thinking == "budget" {
		// a fixed thinking budget (older models): only for the thorough levels
		if (effort == "high" || effort == "xhigh" || effort == "max") && s.maxTokens >= 4096 {
			s.budget = min(int64(8000), s.maxTokens/2)
		} else {
			s.thinking = "none"
		}
	}
	s.effort = nearestEffort(effort, m.Efforts)
	s.fallbacks = m.Fallbacks
	s.eager = true
	return s
}

// betaEffort passes the level as the API names it (levels added after this
// build included).
func betaEffort(s string) anthropic.BetaOutputConfigEffort {
	if s == "" {
		return anthropic.BetaOutputConfigEffortMedium
	}
	return anthropic.BetaOutputConfigEffort(s)
}

// params builds the Messages request for a shape.
func (s requestShape) params(model string, msgs []anthropic.BetaMessageParam) anthropic.BetaMessageNewParams {
	p := anthropic.BetaMessageNewParams{
		Model:     anthropic.Model(model),
		MaxTokens: s.maxTokens,
		System: []anthropic.BetaTextBlockParam{{
			Text:         systemPrompt,
			CacheControl: anthropic.NewBetaCacheControlEphemeralParam(),
		}},
		Tools:    cloudTools(s.eager),
		Messages: msgs,
	}
	switch s.thinking {
	case "adaptive":
		p.Thinking = anthropic.BetaThinkingConfigParamUnion{OfAdaptive: &anthropic.BetaThinkingConfigAdaptiveParam{}}
	case "budget":
		p.Thinking = anthropic.BetaThinkingConfigParamOfEnabled(s.budget)
	}
	if s.effort != "" {
		p.OutputConfig = anthropic.BetaOutputConfigParam{Effort: betaEffort(s.effort)}
	}
	if s.fallbacks {
		// a safety-classifier decline is answered server-side by the
		// model Anthropic recommends for it, instead of failing the chat
		p.Fallbacks = anthropic.BetaFallbacksParamOfDefault()
		p.Betas = []anthropic.AnthropicBeta{anthropic.AnthropicBetaServerSideFallback2026_07_01}
	}
	if s.known {
		p.CacheControl = anthropic.NewBetaCacheControlEphemeralParam()
	}
	return p
}

// apiBaseURL points the clients at another server (tests only).
var apiBaseURL string

// newAPIClient creates a Claude API client for one key.
func newAPIClient(key string, retries int, timeout time.Duration) anthropic.Client {
	opts := []option.RequestOption{option.WithAPIKey(key), option.WithMaxRetries(retries), option.WithRequestTimeout(timeout)}
	if apiBaseURL != "" {
		opts = append(opts, option.WithBaseURL(apiBaseURL))
	}
	return anthropic.NewClient(opts...)
}
