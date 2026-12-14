package engine

import (
	"path/filepath"
	"testing"
	"time"
)

func TestNormalizeNumber(t *testing.T) {
	cases := []struct{ in, mcc, want string }{
		{"0881 0000 0001", "510", "+6288100000001"},
		{"+62 881-0000-0001", "", "+6288100000001"},
		{"6288100000001", "", "+6288100000001"},
		{"881000000012", "510", "+62881000000012"}, // bare national number, as operator replies write it
		{"0881 0000 0001", "", "088100000001"},     // country unknown: kept national
		{"12345", "510", ""},
		{"0881-abc", "510", ""},
		{"", "510", ""},
	}
	for _, c := range cases {
		if got := NormalizeNumber(c.in, c.mcc); got != c.want {
			t.Errorf("NormalizeNumber(%q, %q) = %q, want %q", c.in, c.mcc, got, c.want)
		}
	}
}

func TestNumberInReply(t *testing.T) {
	if got := numberInReply("Your Smartfren Number 881000000012 .", "510"); got != "+62881000000012" {
		t.Errorf("995 reply: %q", got)
	}
	if got := numberInReply("Sisa kuota 1234567 KB s.d. 31-12-2026", "510"); got != "" {
		t.Errorf("quota figure taken as a number: %q", got)
	}
}

func TestMaskPhoneNumbersWhole(t *testing.T) {
	cases := map[string]string{
		"Your Smartfren Number 881000000012 .": "Your Smartfren Number 8810•••••012 .",
		"dari +6281100000001":                  "dari +628•••••••001",
		"hubungi 088100000001 ya":              "hubungi 0881•••••001 ya",
		"Sisa 1234567 KB":                      "Sisa 1234567 KB", // not a phone number
		"kode 3636":                            "kode 3636",
	}
	for in, want := range cases {
		if got := MaskPhoneNumbers(in); got != want {
			t.Errorf("MaskPhoneNumbers(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestNumberStoreKeepsUserNumber(t *testing.T) {
	s := openNumberStore(filepath.Join(t.TempDir(), "numbers.json"))
	const iccid = "8962090000000000001F"
	if _, err := s.put(iccid, LineNumber{Number: "+6288100000001", Source: NumberFromUser, At: time.Now()}, true); err != nil {
		t.Fatal(err)
	}
	// a learned number never replaces what the user entered
	if changed, _ := s.put(iccid, LineNumber{Number: "+6288100000002", Source: NumberFromOperator, At: time.Now()}, false); changed {
		t.Fatal("learned number replaced the user's")
	}
	if n, ok := s.get(iccid); !ok || n.Number != "+6288100000001" {
		t.Fatalf("get = %+v %v", n, ok)
	}
	// the key ignores the ICCID's F padding, and the file holds no ICCID
	if _, ok := s.get("8962090000000000001"); !ok {
		t.Fatal("padding changed the key")
	}
	reopened := openNumberStore(s.path)
	if n, ok := reopened.get(iccid); !ok || n.Number != "+6288100000001" {
		t.Fatalf("not persisted: %+v %v", n, ok)
	}
	for k := range reopened.d.Lines {
		if k == iccid || len(k) != 24 {
			t.Fatalf("store key %q is not a hash", k)
		}
	}
	// an empty number forgets it
	if _, err := s.put(iccid, LineNumber{}, true); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.get(iccid); ok {
		t.Fatal("number not forgotten")
	}
}
