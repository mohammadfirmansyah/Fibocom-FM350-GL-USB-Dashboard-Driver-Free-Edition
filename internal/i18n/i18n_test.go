package i18n

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"testing"
)

func withLang(t *testing.T, l string) {
	t.Helper()
	old := Lang()
	Set(l)
	t.Cleanup(func() { Set(old) })
}

func TestNormalize(t *testing.T) {
	for in, want := range map[string]string{"id": ID, "ID": ID, "in": ID, "id-ID": ID, "id_ID": ID, "Indonesian": ID,
		"en": EN, "en-US": EN, "": EN, "xx": EN, " id ": ID} {
		if got := Normalize(in); got != want {
			t.Errorf("Normalize(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestErrorsFollowTheLanguage(t *testing.T) {
	withLang(t, EN)
	base := Err("the SIM is not ready", "SIM belum siap")
	wrapped := Errorf("slot %d: %w", "slot %d: %w", 2, base)
	outer := Errorf("switching failed: %w", "gagal berpindah: %w", wrapped)

	if outer.Error() != "switching failed: slot 2: the SIM is not ready" {
		t.Errorf("en: %q", outer.Error())
	}
	Set(ID)
	if outer.Error() != "gagal berpindah: slot 2: SIM belum siap" {
		t.Errorf("id: %q", outer.Error())
	}
	if ErrorIn(EN, outer) != "switching failed: slot 2: the SIM is not ready" {
		t.Errorf("ErrorIn(en): %q", ErrorIn(EN, outer))
	}
	if !errors.Is(outer, base) || !errors.Is(wrapped, base) {
		t.Error("errors.Is does not see the wrapped error")
	}
	var pe *fs.PathError
	pathErr := &fs.PathError{Op: "open", Path: "x", Err: fs.ErrNotExist}
	if e := Errorf("reading: %w", "membaca: %w", pathErr); !errors.As(e, &pe) || !errors.Is(e, fs.ErrNotExist) {
		t.Error("errors.As/Is through a standard error")
	}
	// %v does not wrap, as with fmt.Errorf
	if e := Errorf("x: %v", "x: %v", base); errors.Is(e, base) {
		t.Error("the v verb must not wrap")
	}
	if e := Errorf("100%% done: %w", "100%% selesai: %w", base); e.Error() != "100% selesai: SIM belum siap" {
		t.Errorf("percent escape: %q", e.Error())
	}
	if ErrorIn(EN, nil) != "" || ErrorIn(EN, errors.New("plain")) != "plain" {
		t.Error("ErrorIn with nil / a plain error")
	}
}

func TestTextAndFormatting(t *testing.T) {
	withLang(t, EN)
	mode := T("4G only", "Hanya 4G")
	err := Err("timeout", "waktu habis")
	tx := Tf("Applying %s: %v", "Menerapkan %s: %v", mode, err)
	if tx.EN != "Applying 4G only: timeout" || tx.ID != "Menerapkan Hanya 4G: waktu habis" {
		t.Errorf("Tf: %+v", tx)
	}
	if got := F("Mode: %s", "Mode: %s", mode); got != "Mode: 4G only" {
		t.Errorf("F en: %q", got)
	}
	Set(ID)
	if got := F("Mode: %s", "Mode: %s", mode); got != "Mode: Hanya 4G" {
		t.Errorf("F id: %q", got)
	}
	if tx.String() != tx.ID || tx.In(EN) != tx.EN {
		t.Error("Text rendering")
	}
	if (Text{EN: "only en"}).String() != "only en" || (Text{ID: "hanya id"}).In(EN) != "hanya id" {
		t.Error("a Text with one language falls back to it")
	}
	if !(Text{}).IsZero() || Same("x").EN != Same("x").ID {
		t.Error("IsZero / Same")
	}
	args := []any{1, "a"}
	if out := ArgsIn(EN, args); &out[0] != &args[0] {
		t.Error("ArgsIn copies a slice without localized values")
	}
	got := fmt.Sprint(ArgsIn(EN, []any{err, mode, 3}))
	if got != "[timeout 4G only 3]" {
		t.Errorf("ArgsIn: %s", got)
	}
}

func TestNum(t *testing.T) {
	for _, c := range []struct {
		v      float64
		digits int
		en, id string
	}{{78.06, 1, "78.1", "78,1"}, {-97.6, 0, "−98", "−98"}, {-3.25, 1, "−3.2", "−3,2"}, {1.5, 2, "1.50", "1,50"}} {
		if got := Num(c.v, c.digits); got.EN != c.en || got.ID != c.id {
			t.Errorf("Num(%v, %d) = %+v, want %q and %q", c.v, c.digits, got, c.en, c.id)
		}
	}
	defer Set(EN)
	Set(ID)
	if got := F("%s MB", "%s MB", Num(2.5, 1)); got != "2,5 MB" {
		t.Errorf("as an argument: %q", got)
	}
}

func TestSentinel(t *testing.T) {
	withLang(t, EN)
	s := NewError("not found", "tidak ditemukan")
	w := Errorf("loading: %w", "memuat: %w", s)
	if !errors.Is(w, s) || w.Error() != "loading: not found" {
		t.Errorf("sentinel en: %q", w.Error())
	}
	Set(ID)
	if w.Error() != "memuat: tidak ditemukan" {
		t.Errorf("sentinel id: %q", w.Error())
	}
}

func TestTextJSON(t *testing.T) {
	withLang(t, ID)
	var v struct{ A, B Text }
	// a plain string is data saved before the field became bilingual
	if err := json.Unmarshal([]byte(`{"A":"ended abnormally","B":{"en":"new session","id":"sesi baru"}}`), &v); err != nil {
		t.Fatal(err)
	}
	if v.A != Same("ended abnormally") || v.B.String() != "sesi baru" || v.B.In(EN) != "new session" {
		t.Errorf("decoded %+v", v)
	}
	b, err := json.Marshal(T("Connected", "Terhubung"))
	if err != nil || string(b) != `{"en":"Connected","id":"Terhubung"}` {
		t.Errorf("encoded %s, %v", b, err)
	}
	var bad Text
	if err := json.Unmarshal([]byte(`42`), &bad); err == nil {
		t.Error("a number must not decode as text")
	}
}

func TestErrText(t *testing.T) {
	withLang(t, EN)
	if !ErrText(nil).IsZero() {
		t.Error("nil error must give no text")
	}
	w := Errorf("saving: %w", "menyimpan: %w", NewError("disk full", "disk penuh"))
	if got := ErrText(w); got.EN != "saving: disk full" || got.ID != "menyimpan: disk penuh" {
		t.Errorf("localized error: %+v", got)
	}
	if got := ErrText(errors.New("EOF")); got != Same("EOF") {
		t.Errorf("plain error: %+v", got)
	}
}
