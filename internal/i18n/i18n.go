// Package i18n selects user-facing text in English (the default) or
// Indonesian. Text is written inline as pairs, S("Connected", "Terhubung"),
// so both languages live next to the code that uses them.
package i18n

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"sync/atomic"
)

// Language codes.
const (
	EN = "en"
	ID = "id"
)

var cur atomic.Value // string

func init() { cur.Store(EN) }

// Normalize maps any language tag to EN or ID (English when unknown).
func Normalize(lang string) string {
	l := strings.ToLower(strings.TrimSpace(lang))
	if l == "id" || l == "in" || strings.HasPrefix(l, "id-") || strings.HasPrefix(l, "id_") || l == "indonesia" || l == "indonesian" {
		return ID
	}
	return EN
}

// Lang returns the active language code.
func Lang() string { return cur.Load().(string) }

// IsID reports whether Indonesian is active.
func IsID() bool { return Lang() == ID }

// Set changes the active language.
func Set(lang string) { cur.Store(Normalize(lang)) }

// S returns en or id according to the active language.
func S(en, id string) string {
	if IsID() {
		return id
	}
	return en
}

// F formats the en or id template according to the active language.
// Text and localized-error arguments are rendered in that language too.
func F(en, id string, a ...any) string {
	l := Lang()
	return fmt.Sprintf(pick(l, en, id), argsIn(l, a)...)
}

// Err returns an error whose message is rendered in the language active
// each time it is printed, so an error kept for display (the last error of
// the connection, for example) follows a language switch.
func Err(en, id string) error { return &sentinel{Text{EN: en, ID: id}} }

// Errorf formats a localized error; %w wraps as with fmt.Errorf (errors.Is
// and errors.As see the wrapped errors). Like Err, the message is rendered
// in the active language when printed, and so are localized arguments.
func Errorf(en, id string, a ...any) error {
	return &locError{en: en, id: id, args: a, wrap: fmt.Errorf(en, a...)}
}

// ErrorIn renders err in the given language when it was made by this
// package (other errors print as they are). Logs use it to stay in English.
func ErrorIn(lang string, err error) string {
	if err == nil {
		return ""
	}
	if le, ok := err.(langError); ok {
		return le.in(Normalize(lang))
	}
	return err.Error()
}

// ArgsIn renders localized errors and Text values among a for the language
// (for formatting a message in a fixed language, e.g. English logs).
func ArgsIn(lang string, a []any) []any { return argsIn(Normalize(lang), a) }

// langError is an error that can render itself in either language.
type langError interface{ in(lang string) string }

func pick(lang, en, id string) string {
	if lang == ID && id != "" {
		return id
	}
	return en
}

func argsIn(lang string, a []any) []any {
	var out []any
	for i, v := range a {
		var r any
		switch x := v.(type) {
		case langError:
			r = x.in(lang)
		case Text:
			r = x.In(lang)
		default:
			continue
		}
		if out == nil {
			out = append([]any(nil), a...)
		}
		out[i] = r
	}
	if out == nil {
		return a
	}
	return out
}

// locError is the error made by Errorf.
type locError struct {
	en, id string
	args   []any
	wrap   error // fmt.Errorf(en, args...): gives Unwrap the same structure
}

func (e *locError) Error() string { return e.in(Lang()) }

func (e *locError) in(lang string) string {
	return fmt.Sprintf(verbW(pick(lang, e.en, e.id)), argsIn(lang, e.args)...)
}

func (e *locError) Unwrap() []error {
	switch w := e.wrap.(type) {
	case interface{ Unwrap() []error }:
		return w.Unwrap()
	case interface{ Unwrap() error }:
		if u := w.Unwrap(); u != nil {
			return []error{u}
		}
	}
	return nil
}

// verbW turns the %w verbs of a template into %v (Sprintf does not wrap).
func verbW(s string) string {
	if !strings.Contains(s, "%w") {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '%' && i+1 < len(s) {
			switch s[i+1] {
			case '%':
				b.WriteString("%%")
				i++
				continue
			case 'w':
				b.WriteString("%v")
				i++
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// Text is a message kept in both languages, for tables built once and
// rendered later in whatever language is active then.
type Text struct {
	EN string `json:"en"`
	ID string `json:"id"`
}

// T builds a Text.
func T(en, id string) Text { return Text{EN: en, ID: id} }

// Tf formats both templates with the same arguments; Text and localized
// error arguments are rendered in the language of each template.
func Tf(en, id string, a ...any) Text {
	return Text{EN: fmt.Sprintf(en, argsIn(EN, a)...), ID: fmt.Sprintf(id, argsIn(ID, a)...)}
}

// Num writes a number the way each language does: with a decimal comma in
// Indonesian, and with a true minus sign in both.
func Num(v float64, digits int) Text {
	s := strings.Replace(strconv.FormatFloat(v, 'f', digits, 64), "-", "−", 1)
	return Text{EN: s, ID: strings.Replace(s, ".", ",", 1)}
}

// Same is a Text with one string for both languages (an already rendered
// message, a name).
func Same(s string) Text { return Text{EN: s, ID: s} }

// String renders the Text in the active language.
func (t Text) String() string {
	if IsID() && t.ID != "" {
		return t.ID
	}
	if t.EN == "" {
		return t.ID
	}
	return t.EN
}

// In renders the Text in the given language.
func (t Text) In(lang string) string {
	if Normalize(lang) == ID && t.ID != "" {
		return t.ID
	}
	if t.EN == "" {
		return t.ID
	}
	return t.EN
}

// IsZero reports whether both languages are empty.
func (t Text) IsZero() bool { return t.EN == "" && t.ID == "" }

// UnmarshalJSON reads {"en":…,"id":…} or, for data saved before a field
// became bilingual, a plain string (kept for both languages).
func (t *Text) UnmarshalJSON(b []byte) error {
	if len(b) > 0 && b[0] == '"' {
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
		*t = Same(s)
		return nil
	}
	type plain Text
	var p plain
	if err := json.Unmarshal(b, &p); err != nil {
		return err
	}
	*t = Text(p)
	return nil
}

// ErrText keeps an error message in both languages (errors made by this
// package are rendered in each; other errors print as they are).
func ErrText(err error) Text {
	if err == nil {
		return Text{}
	}
	return Text{EN: ErrorIn(EN, err), ID: ErrorIn(ID, err)}
}

// sentinel is an error whose message follows the language active when it
// is printed, for package-level errors created before the language is known.
type sentinel struct{ t Text }

func (e *sentinel) Error() string { return e.t.String() }

func (e *sentinel) in(lang string) string { return e.t.In(lang) }

// NewError returns a sentinel error (compare with errors.Is) whose message
// is rendered in the active language each time it is printed.
func NewError(en, id string) error { return &sentinel{Text{EN: en, ID: id}} }
