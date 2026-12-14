package ai

// Typed messages: while the cloud mode is on, the user can write to Claude
// in their own words besides picking the template questions. The local
// Smart AI answers its template questions only, so without Claude a typed
// message gets its menu instead.

import (
	"context"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/i18n"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/logx"
)

// MaxChatRunes is the longest message the user can type.
const MaxChatRunes = 4000

// CleanChatText trims a typed message: no control characters, at most two
// empty lines in a row, at most MaxChatRunes characters.
func CleanChatText(s string) string {
	s = strings.Map(func(r rune) rune {
		switch {
		case r == '\n' || r == '\t':
			return r
		case r == '\r':
			return -1
		case unicode.IsControl(r) || r == 0x200B || r == 0xFEFF: // zero-width space, byte order mark
			return -1
		}
		return r
	}, s)
	for strings.Contains(s, "\n\n\n\n") {
		s = strings.ReplaceAll(s, "\n\n\n\n", "\n\n\n")
	}
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > MaxChatRunes {
		s = string(r[:MaxChatRunes])
	}
	return s
}

// numberRun finds digit sequences long enough to be an identifier or a
// phone number: 8 digits or more, optionally grouped by spaces or dashes.
var numberRun = regexp.MustCompile(`\+?\d(?:[ \-]?\d){7,}`)

// MaskForCloud hides identifiers (IMEI, IMSI, ICCID, EID) and phone numbers
// in text sent to the cloud, keeping the last 4 digits.
func MaskForCloud(s string) string {
	return numberRun.ReplaceAllStringFunc(s, func(m string) string {
		digits := 0
		for _, r := range m {
			if r >= '0' && r <= '9' {
				digits++
			}
		}
		keep := 4
		var b strings.Builder
		seen := 0
		for _, r := range m {
			if r >= '0' && r <= '9' {
				seen++
				if seen <= digits-keep {
					b.WriteRune('•')
					continue
				}
			}
			b.WriteRune(r)
		}
		return b.String()
	})
}

// Chat answers a message the user typed.
func (a *Assistant) Chat(ctx context.Context, convID, text, mode string, emit Emit) (string, error) {
	c := a.conv(convID)
	c.mu.Lock()
	defer c.mu.Unlock()
	out := func(ev ChatEvent) {
		ev.ConversationID = c.ID
		if ev.Time.IsZero() {
			ev.Time = time.Now()
		}
		emit(ev)
	}
	text = CleanChatText(text)
	if text == "" {
		return c.ID, i18n.Err("type a message first", "ketik pesan terlebih dahulu")
	}
	node := c.node
	if node == nil {
		node = catalog["root"]
	}
	t := &turn{a: a, ctx: ctx, c: c, out: out, node: node, s: a.e.Snapshot()}
	if !a.cloudReady() || !a.useCloud(mode) {
		root := catalog["root"]
		t.node = root
		out(ChatEvent{Type: "start", Engine: EngineLocal})
		msg := S("Typed questions are answered by Claude, which is off right now (Settings → Smart AI → Use Claude). The local Smart AI answers the questions below — pick one.",
			"Pertanyaan yang diketik dijawab oleh Claude, yang sedang nonaktif (Pengaturan → Smart AI → Gunakan Claude). Smart AI lokal menjawab pertanyaan di bawah — pilih salah satu.")
		out(ChatEvent{Type: "delta", Engine: EngineLocal, Text: msg})
		c.add("assistant", msg, EngineLocal)
		out(ChatEvent{Type: "options", Node: root.ID, Options: a.optionsFor(t)})
		out(ChatEvent{Type: "done", Engine: EngineLocal})
		return c.ID, nil
	}
	if len(c.pend) > 0 { // a new message cancels confirmations nobody answered
		a.declineAll(ctx, c, out)
	}
	c.add("user", text, "")
	out(ChatEvent{Type: "user", Text: text})
	out(ChatEvent{Type: "start", Engine: EngineClaude})
	a.pushCloudUser(c, a.contextLine()+"\n\nUser message (typed): "+MaskForCloud(text))
	if err := a.cloudLoop(ctx, c, out); err != nil {
		if ctx.Err() != nil {
			return c.ID, ctx.Err()
		}
		a.trimDangling(c)
		msg := cloudErrorText(err)
		logx.Warnf("ai", "Claude: %v", err)
		out(ChatEvent{Type: "notice", Text: msg})
		c.add("notice", msg, EngineClaude)
	}
	if len(c.pend) == 0 {
		out(ChatEvent{Type: "options", Node: node.ID, Options: a.optionsFor(t)})
	}
	out(ChatEvent{Type: "done", Engine: EngineClaude})
	return c.ID, nil
}
