package ai

// Comparing what sentences say, so that a lesson does not tell the same
// thing twice and no two words of the glossary get the same definition
// (meanings_test.go).

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// fillers carry no meaning of their own when two sentences are compared.
var fillers = func() map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(`
		a an the of to in on at by for from with without into over under is are was be it its this that these those your you and or but so as than then
		one two some any all every each other another most more less own which who what when where how while once only just also too not no do does can
		has have had there here they them he she we our will would may must if out up down off
		yang dan di ke dari untuk dengan tanpa pada oleh ini itu adalah ada atau tetapi agar karena sebagai saat bila jika satu dua setiap semua
		sebuah seorang anda kita milik para lebih paling hanya juga tidak bukan bisa akan sudah masih sedang sampai seberapa apa siapa mana serta lalu
		dalam luar antara sendiri nya tempat`) {
		m[w] = true
	}
	return m
}()

// gist is the set of words that carry a sentence's meaning.
func gist(s string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		w = strings.TrimSuffix(strings.TrimSuffix(w, "nya"), "s")
		if len(w) > 1 && !fillers[w] {
			out[w] = true
		}
	}
	return out
}

func inBoth(a, b map[string]bool) int {
	n := 0
	for w := range a {
		if b[w] {
			n++
		}
	}
	return n
}

// alike is how much two sentences share of their meaning words (0 to 1).
func alike(a, b map[string]bool) float64 {
	both := inBoth(a, b)
	if n := len(a) + len(b) - both; n > 0 {
		return float64(both) / float64(n)
	}
	return 0
}

// sentences splits a text after a full stop, a question or an exclamation
// mark that is followed by a new beginning ("1.024", "mis. 50 GB" and
// "smdp.operator.com" stay whole).
func sentences(s string) []string {
	var out []string
	from := 0
	for i, r := range s {
		if r != '.' && r != '!' && r != '?' {
			continue
		}
		rest := s[i+1:]
		if !strings.HasPrefix(rest, " ") {
			continue
		}
		next, _ := utf8.DecodeRuneInString(rest[1:])
		word := s[strings.LastIndexAny(s[:i], " (")+1 : i]
		if unicode.IsLower(next) || unicode.IsDigit(next) || word == "mis" || word == "e.g" {
			continue
		}
		out = append(out, strings.TrimSpace(s[from:i+1]))
		from = i + 1
	}
	if last := strings.TrimSpace(s[from:]); last != "" {
		out = append(out, last)
	}
	return out
}

// unsaid keeps the sentences of more that said does not tell already.
func unsaid(more, said string) string {
	known := gist(said)
	var keep []string
	for _, s := range sentences(more) {
		if g := gist(s); len(g) > 0 && float64(inBoth(g, known))/float64(len(g)) < 0.5 {
			keep = append(keep, s)
		}
	}
	return strings.Join(keep, " ")
}
