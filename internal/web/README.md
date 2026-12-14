# The interface

Plain HTML, CSS and JavaScript, built into the executable. There is no framework, no build step and nothing from the internet: the content security policy allows only the app's own files.

| File in `static` | Contents |
|---|---|
| `index.html` | The page that loads everything else |
| `app.css` | The whole look, light and dark |
| `theme.js`, `boot.js` | Theme before the first paint, then setup screen or dashboard |
| `app.js` | Language, API, live data, top bar, dialogs |
| `charts.js` | The charts |
| `chat.js` | The question game of Smart AI |
| `terms.js`, `quiz.js` | The underlined words and the word quiz |
| `setup.js` | The setup screen |
| `pages/*.js` | One file per zone |

## Rules

- **Two languages, side by side:** `L('Connected', 'Terhubung')`. A text of the server arrives as `{en, id}`.
- **Values are text, never HTML.** What comes from the modem or the network goes into `textContent`.
- **A page registers itself** with `App.page('signal', { … })` and draws from the live snapshot.
- **New words need a meaning** for the page they stand on, see [Smart AI](../ai/README.md#add-a-word).

Look at a change without a modem: build the app, start it with `--console --no-modem --data <folder>`, and open the address it prints.

---

**Bahasa Indonesia.** Antarmukanya HTML, CSS dan JavaScript biasa yang tertanam di dalam program, tanpa kerangka kerja dan tanpa apa pun dari internet. Setiap teks ditulis dua bahasa berdampingan, dan setiap zona punya satu berkas di `static/pages`. Nilai dari modem selalu dimasukkan sebagai teks, tidak pernah sebagai HTML.
