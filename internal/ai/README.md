# Smart AI, glossary and AT dictionary

Smart AI is a tree of questions. Every answer belongs to a button it offered, and reads the modem's live data. That is why it works offline and never makes things up. The cloud mode with Claude is optional and uses the same tools.

| Files | Contents |
|---|---|
| `nodes_a.go`, `nodes_b.go` | The questions and their answers |
| `tree.go`, `ai.go`, `chat.go` | The conversation and the progress in the explorer |
| `glossary*.go` | The words and what each one is |
| `pages_a.go`, `pages_b.go`, `pages_c.go` | What a word means on each page |
| `glossary_at*.go` | The AT dictionary |
| `quiz.go` | The word quiz |
| `insights.go` | The tips on the dashboard |
| `tools.go` | What Smart AI may look up or do; whatever changes something asks first |
| `models.go`, `cloud.go` | The models of your Claude account and the cloud mode |

## Add a word

1. Add a `gTerm` to one of the `glossary*.go` files: its id, its name, and in `Match` the spellings that link to it.
2. Give it an essence in `glossary_meanings.go`: one sentence that is true of this word and of no other.
3. Say what it means on every page where it appears, in `pages_*.go`. Write about that page: which card, switch or value it is, and what to do with it there.

`go test ./internal/ai` names everything that is missing, such as a page without a meaning, two words with the same essence, or an abbreviation nobody explains.

## Add an AT command

Add an `atCommand` to `glossary_at_a.go` or `glossary_at_b.go`: what it does, how to read the answer, and a form that only reads. A test fails when the app sends a command without an entry.

Explain only what is documented or what the modem showed. MediaTek publishes no manual for its `AT+E…` commands, so they are explained as a family.

## Add a question

Add a `Node` to `nodes_a.go` or `nodes_b.go`. The part of the id before the last dot is its parent, so `sig.explain` belongs to `sig`. `Answer` gets the live data, and `Next` lists the questions to offer afterwards.

---

**Bahasa Indonesia.** Smart AI adalah pohon pertanyaan: setiap jawaban berasal dari tombol yang ditawarkannya dan membaca data modem secara langsung, jadi tetap berjalan offline dan tidak mengarang. Untuk menambah istilah, isi `gTerm` di `glossary*.go`, intinya di `glossary_meanings.go`, dan artinya per halaman di `pages_*.go`. Untuk menambah perintah AT, isi `atCommand` di `glossary_at_*.go`. Perintah `go test ./internal/ai` menyebutkan semua yang masih kurang.
