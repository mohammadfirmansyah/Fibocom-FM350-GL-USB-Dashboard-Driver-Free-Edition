'use strict';
/* The word quiz: five quick questions about the terms of a page or of a
   chapter of the glossary. It shows the essence of a word and asks for the
   word, then a word and asks for its essence. Every word has an essence of
   its own, so only one answer is right. A word answered right counts as
   learned, exactly like one opened in Smart AI; after each answer you see
   what the word does on the page you came from. Everything is in the
   glossary, so it works offline. */
(function () {
  const { h, put, icon, button, api, post, modal, bus, L } = App;
  const ROUNDS = 5, CHOICES = 4;

  const shuffle = (list) => {
    const a = list.slice();
    for (let i = a.length - 1; i > 0; i--) { const j = Math.floor(Math.random() * (i + 1)); [a[i], a[j]] = [a[j], a[i]]; }
    return a;
  };
  /** The words to ask: new ones of this page or chapter first, then known
      ones, then words from the rest of the glossary. */
  function pick(all, mine) {
    const own = shuffle(all.filter(mine)), rest = shuffle(all.filter((t) => !mine(t)));
    return [...own.filter((t) => !t.learned), ...own.filter((t) => t.learned), ...rest].slice(0, ROUNDS);
  }
  /** The essence of a word, with the word itself left out. */
  function blanked(t) {
    let out = '', last = 0;
    for (const f of App.terms.find(t.core)) if (f.id === t.id) { out += t.core.slice(last, f.start) + '____'; last = f.end; }
    return out + t.core.slice(last);
  }
  function question(all, t, i) {
    const forWord = i % 2 === 0; // asks for the word; otherwise for its meaning
    const text = (x) => (forWord ? x.name : blanked(x));
    const used = new Set([text(t)]), wrong = [];
    // wrong choices from the same chapter are the interesting ones
    const others = shuffle(all.filter((x) => x.id !== t.id));
    for (const x of [...others.filter((o) => o.cat === t.cat), ...others.filter((o) => o.cat !== t.cat)]) {
      if (wrong.length === CHOICES - 1) break;
      if (used.has(text(x))) continue;
      used.add(text(x));
      wrong.push(x);
    }
    return { t, forWord, prompt: forWord ? blanked(t) : t.name, options: shuffle([t, ...wrong]).map((x) => ({ text: text(x), right: x === t })) };
  }

  let open = null;
  /** play({ids, at}) asks about the terms of a page, play({cat}) about a chapter. */
  async function play(opt) {
    if (open) return;
    opt = opt || {};
    let all = App.terms.list;
    if (!all.length) {
      try { all = await api('/api/ai/glossary?lang=' + encodeURIComponent(App.lang())); } catch (e) { App.showError(e); return; }
    }
    if (open || !Array.isArray(all) || all.length < CHOICES) return;
    const ids = opt.ids && opt.ids.length ? new Set(opt.ids) : null;
    const qs = pick(all, (t) => (ids ? ids.has(t.id) : !opt.cat || t.cat === opt.cat)).map((t, i) => question(all, t, i));

    const right = [], wrong = [];
    let at = 0, choose = null, sent = null;
    const sub = h('span');
    const body = h('div.qz');
    const pips = h('div.qz-pips', { 'aria-hidden': 'true' }, qs.map(() => h('i')));

    /** Sends the answers once: at the end, or when the quiz is left early. */
    function submit() {
      const total = right.length + wrong.length;
      if (total && !sent) {
        sent = post('/api/ai/glossary/quiz', { right: right.map((t) => t.id), total })
          .then((r) => { bus.emit('aiProgress', r.progress); return r; }, () => null);
      }
      return sent;
    }
    const onKey = (e) => {
      if (!choose || e.ctrlKey || e.metaKey || e.altKey || !/^[1-9]$/.test(e.key)) return;
      e.preventDefault();
      choose(+e.key - 1);
    };
    const m = modal({ title: L('Word quiz', 'Kuis kata'), subtitle: sub, icon: 'target', body,
      onClose: () => {
        open = null;
        document.removeEventListener('keydown', onKey);
        submit();
        // the page's word list may have been redrawn with new marks meanwhile
        const back = document.activeElement === document.body && document.querySelector('.page-gloss .card-head .btn.learn');
        if (back) back.focus({ preventScroll: true });
      } });
    m.el.classList.add('quiz');
    open = m;
    document.addEventListener('keydown', onKey);

    function ask() {
      const q = qs[at];
      sub.textContent = L(`Question ${at + 1} of ${qs.length}`, `Soal ${at + 1} dari ${qs.length}`);
      pips.children[at].className = 'now';
      const note = h('div.qz-note', { role: 'status', 'aria-live': 'polite' });
      const opts = q.options.map((o, i) => h('button.qz-opt', { type: 'button', onclick: () => choose && choose(i) },
        h('span.qz-key', { 'aria-hidden': 'true' }, String(i + 1)), h('span.grow', o.text)));
      const prompt = h('div.qz-prompt' + (q.forWord ? '' : '.word'), { tabindex: '-1' }, q.prompt);
      put(body, pips, h('div.qz-ask', q.forWord ? L('Which word is explained here?', 'Kata apa yang dijelaskan di sini?') : L('What does this word mean?', 'Apa arti kata ini?')),
        prompt, h('div.qz-opts', opts), note);
      put(m.foot, button(L('Stop', 'Berhenti'), { kind: 'ghost', onClick: () => m.close() }));
      choose = (i) => {
        if (!q.options[i]) return;
        choose = null;
        const ok = q.options[i].right;
        (ok ? right : wrong).push(q.t);
        opts.forEach((b, j) => { b.disabled = true; if (q.options[j].right) b.classList.add('ok'); else if (j === i) b.classList.add('no'); });
        pips.children[at].className = ok ? 'ok' : 'no';
        put(note, h('div.qz-verdict' + (ok ? '.ok' : '.no'), icon(ok ? 'checkCircle' : 'info', 'sm'), h('b', ok ? L('Correct!', 'Benar!') : L('Not quite.', 'Belum tepat.')),
          h('span', h('b', q.t.name), q.t.spelled ? ' — ' + q.t.full : '')), h('p', App.terms.rich((q.forWord ? '' : q.t.core + ' ') + App.terms.detail(q.t, opt.at))));
        at++;
        const last = at === qs.length;
        const next = button(last ? L('See the result', 'Lihat hasil') : L('Next question', 'Soal berikutnya'), { kind: 'primary', icon: last ? 'flag' : 'chevronRight', onClick: last ? finish : ask });
        put(m.foot, next);
        next.focus();
        next.scrollIntoView({ block: 'nearest' });
      };
      setTimeout(() => { if (prompt.isConnected) prompt.focus({ preventScroll: true }); }, 30);
    }

    async function finish() {
      const n = right.length, total = qs.length;
      const stars = n === total ? 3 : n * 2 >= total ? 2 : n ? 1 : 0;
      sub.textContent = L('Result', 'Hasil');
      const news = h('p.qz-new');
      put(body, pips,
        h('div.qz-end',
          h('div.qz-stars', { role: 'img', 'aria-label': L(`${stars} of 3 stars`, `${stars} dari 3 bintang`) }, [1, 2, 3].map((i) => h('i' + (i <= stars ? '.on' : ''), icon('star')))),
          h('div.qz-score', h('b', String(n)), ' / ' + total),
          h('div.qz-head', n === total ? L('Perfect score!', 'Nilai sempurna!') : stars === 2 ? L('Well done!', 'Hebat!') : L('A good start — read the words below and try again.', 'Awal yang baik — baca kata-kata di bawah lalu coba lagi.')),
          news),
        h('div.qz-words', [...wrong, ...right].map((t) => {
          const ok = right.includes(t);
          return h('button.qz-word.' + (ok ? 'ok' : 'no'), { type: 'button', title: L('Learn with Smart AI', 'Belajar dengan Smart AI'), onclick: () => { m.close(); App.terms.learn(t, opt.at); } },
            icon(ok ? 'check' : 'book', 'sm'), h('span.grow', h('b', t.name), h('span', t.core)));
        })));
      const again = button(L('Play again', 'Main lagi'), { kind: 'primary', icon: 'refresh', onClick: () => { m.close(); play(opt); } });
      put(m.foot, button(L('Close', 'Tutup'), { kind: 'ghost', onClick: () => m.close() }), again);
      again.focus();
      const r = await submit();
      if (r) news.textContent = (r.new ? L(`${r.new} new word${r.new > 1 ? 's' : ''} learned. `, `${r.new} kata baru dipelajari. `) : '') + L(`You know ${r.learned} of ${r.terms} words.`, `Anda menguasai ${r.learned} dari ${r.terms} kata.`);
    }
    ask();
  }

  App.quiz = { play };
})();
