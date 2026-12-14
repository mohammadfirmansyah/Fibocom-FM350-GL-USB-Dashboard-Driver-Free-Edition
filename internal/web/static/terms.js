'use strict';
/* Terms: every technical or foreign word the interface shows is linked to
   its explanation, like a learning app. An explanation has two parts: the
   essence of the word (the same everywhere, different from every other
   word), then what it is on the page it stands on: which card, button or
   value, and what to do with it there. Only conversations with Smart AI and
   "All words" use the general text instead.
   The first time a term appears in a card it gets a dotted underline:
   pointing at it, focusing it or tapping it opens the explanation with a
   button to the lesson in Smart AI. Every page also ends with "Terms on
   this page": the words of its text right now, each quoted the way the page
   shows it, with a way to its place. The glossary comes from the service in
   the active language (/api/ai/glossary; the setup screen has the same).
   AT commands are words as well: the modem data, the typed lines of the
   terminal and the log link to the AT dictionary, and the terminal explains
   a command while it is being typed. */
(function () {
  const { h, put, icon, api, bus, L } = App;

  let terms = [];
  let byId = new Map();
  let rules = [], general = [], rulesFor = null; // {re, id(word)}: how the words are found, here and anywhere
  let loading = false, loadedLang = '', failedAt = 0;

  // never read: navigation, code, form values, other people's messages
  // (a "CS" in an SMS is customer service), the player's rank ("Operator"
  // is not the mobile company there), short weekdays ("Sel" is Tuesday in
  // Indonesian, not a cell) and the glossary itself with the AT dictionary
  const CHROME = '.hud-top, .tabbar, .more-menu, .settings-nav, .toasts, .app-foot, .term-pop, .page-gloss, .terminal > :not(.cmd), .at-help, .at-list, .at-dict, .skeleton-list, ' +
    '.sms-bubble, .sms-convs, .ach-rank, .weekdays, .sr-only, code, pre, kbd, svg, canvas, script, style, select, option, textarea, input, [contenteditable]';
  // read and listed under "Terms on this page", but not underlined: a link
  // inside another control would fight over the click, and the user's own
  // words stay as typed (form labels are fine: the click only explains)
  const NOLINK = 'button, a, summary, .term, .mono, .pill, .chart, .msg.user, .chat-compose, [aria-hidden="true"]';
  // a conversation in the dashboard speaks about anything: there a word has
  // its general meaning (the installer's conversation is the page itself, and
  // the greeting belongs to the Smart AI page it opens)
  const TALK = '.shell .chat-log', GREETING = '.ai-page .chat-log > .msg.ai:first-child';
  const talk = (el) => !!el.closest(TALK) && !el.closest(GREETING);
  const visible = (el) => !el.closest('[hidden]') && (!el.checkVisibility || el.checkVisibility({ visibilityProperty: true, contentVisibilityAuto: true }));
  // a term is linked once per box
  const BOX = '.card, .panel, .hud-panel, .hud-core, .zone, .msg, .settings-notes, .zone-lock, .modal, .list-item, section';

  // ---------------------------------------------------------------- the page and its meanings
  /** The page on screen: "signal", "settings.network", "setup". */
  function where() {
    if (document.querySelector('.setup')) return 'setup';
    const id = App.currentPage || 'home';
    if (id !== 'settings') return id;
    const q = location.hash.split('?')[1] || '';
    return 'settings.' + (new URLSearchParams(q).get('section') || 'connection');
  }
  /** What a term is on a page; '' when that page has nothing of its own to say. */
  const role = (t, at) => (t.here && (t.here[at] || t.here[at.split('.')[0]])) || '';

  // ---------------------------------------------------------------- finding the words
  const PATH = /(?:https?:\/\/|[\w-]+(?:\.[\w-]+)*\.(?:com|org|net|io|dev)\/|[A-Za-z]:\\)\S*/g;
  const esc = (s) => s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
  /** Words come as "SIM" (exact), "~band" (any letter case) or "/pattern" (a
      family of names such as B3, n78 or +CEREG); the first two also with an
      ending: "SIMs", "bands", "SIM-nya", "operatornya". Whole words only: no
      letter or digit right before or after. Some words mean another term on
      certain pages (matchOn). */
  const ENDING = '(?:s|-?nya)?';
  function compile(at) {
    const exact = new Map(), any = new Map(), patterns = [];
    const add = (m, id) => {
      if (m[0] === '~') any.set(m.slice(1).toLowerCase(), id);
      else if (m[0] === '/') patterns.push([m.slice(1), id]);
      else exact.set(m, id);
    };
    for (const t of terms) for (const m of t.match || []) add(m, t.id);
    if (at) for (const t of terms) for (const m of (t.matchOn && (t.matchOn[at] || t.matchOn[at.split('.')[0]])) || []) add(m, t.id);
    const alt = (map) => [...map.keys()].sort((a, b) => b.length - a.length).map(esc).join('|'); // longest first
    const re = (src, flags) => new RegExp('(?<![\\p{L}\\p{N}_])' + src + '(?![\\p{L}\\p{N}_])', flags);
    // AT commands are many, but all of them have a plus: texts without one
    // need not be tried against them
    const out = patterns.map(([src, id]) => ({ re: re('(' + src + ')', 'gu'), id: () => id, plus: /^(?:\(\?:AT\)\?)?\\\+/.test(src) }));
    if (exact.size) out.push({ re: re('(' + alt(exact) + ')' + ENDING, 'gu'), id: (w) => exact.get(w) });
    if (any.size) out.push({ re: re('(' + alt(any) + ')' + ENDING, 'giu'), id: (w) => any.get(w.toLowerCase()) });
    return out;
  }
  function build() {
    byId = new Map(terms.map((t) => [t.id, t]));
    general = compile('');
    rulesFor = null;
  }
  /** The page's own vocabulary, rebuilt when the page changes. */
  function rulesHere() {
    const at = where();
    if (rulesFor !== at) {
      const own = terms.some((t) => t.matchOn && (t.matchOn[at] || t.matchOn[at.split('.')[0]]));
      rules = own ? compile(at) : general;
      rulesFor = at;
    }
    return rules;
  }

  async function load() {
    // the token is in place once the dashboard or the setup screen is drawn
    if (loading || Date.now() - failedAt < 5000 || !document.querySelector('.shell, .setup')) return;
    loading = true;
    const lang = App.lang();
    try {
      const list = await api('/api/ai/glossary?lang=' + encodeURIComponent(lang));
      if (Array.isArray(list)) { terms = list; loadedLang = lang; build(); schedule(true); bus.emit('terms'); }
    } catch (e) { failedAt = Date.now(); } finally { loading = false; }
  }

  /** Finds the terms in one text: [{start, end, id}], first match wins. */
  function find(text, using) {
    const found = [];
    const plus = text.includes('+');
    for (const r of using || rulesHere()) {
      if (r.plus && !plus) continue;
      r.re.lastIndex = 0;
      let m;
      while ((m = r.re.exec(text))) {
        const id = r.id(m[1]);
        if (id) found.push({ start: m.index, end: m.index + m[0].length, id });
      }
    }
    found.sort((a, b) => a.start - b.start || b.end - a.end);
    // web addresses and folder paths are not sentences
    const paths = found.length && /[/\\]/.test(text) ? [...text.matchAll(PATH)].map((m) => [m.index, m.index + m[0].length]) : [];
    const keep = [];
    let pos = -1;
    for (const f of found) if (f.start >= pos && !paths.some(([a, b]) => f.start >= a && f.end <= b)) { keep.push(f); pos = f.end; }
    return keep;
  }

  function termEl(id, text) {
    const t = byId.get(id);
    return h('span.term', { tabindex: '0', role: 'button', 'aria-haspopup': 'dialog', dataset: { term: id },
      'aria-label': text + ' — ' + L('explain', 'jelaskan') + (t ? ': ' + t.core : '') }, text);
  }

  // where each term stands on the page: best in a label (a title, a button, a
  // value), for that is what its explanation speaks of, then in a sentence,
  // then in the zone header or around the greeting, last in a conversation
  let spots = new Map();
  const CHATTER = 3;
  function rank(el) {
    if (talk(el)) return CHATTER;
    if (el.closest('.zone, .chat')) return 2;
    return (el.matches('.term') ? el.parentElement : el).textContent.length > 40 ? 1 : 0;
  }

  /** Links the terms under root; collect notes where they stand and returns
      their ids in reading order. */
  function scan(root, collect) {
    const seen = [];
    if (!root || !general.length) return seen;
    const here = rulesHere();
    const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT, {
      acceptNode(n) {
        const v = n.nodeValue;
        if (!v || v.length < 2 || !/[A-Za-z]/.test(v)) return NodeFilter.FILTER_REJECT;
        const p = n.parentElement;
        return p && !p.closest(CHROME) ? NodeFilter.FILTER_ACCEPT : NodeFilter.FILTER_REJECT;
      },
    });
    const work = [];
    for (let n = walker.nextNode(); n; n = walker.nextNode()) work.push(n);
    for (const node of work) {
      const text = node.nodeValue, parent = node.parentElement;
      const hits = find(text, talk(parent) ? general : here);
      if (!hits.length || !visible(parent)) continue;
      if (collect) {
        const r = rank(parent);
        for (const f of hits) {
          seen.push(f.id);
          const s = spots.get(f.id);
          if (!s || r < s.rank) spots.set(f.id, { el: parent, rank: r, word: text.slice(f.start, f.end) });
        }
      }
      if (parent.closest(NOLINK)) continue;
      const box = parent.closest(BOX) || root;
      const frag = document.createDocumentFragment();
      let last = 0, linked = false;
      const done = new Set();
      for (const f of hits) {
        if (done.has(f.id) || box.querySelector('.term[data-term="' + f.id + '"]')) continue;
        done.add(f.id);
        if (f.start > last) frag.appendChild(document.createTextNode(text.slice(last, f.start)));
        frag.appendChild(termEl(f.id, text.slice(f.start, f.end)));
        last = f.end;
        linked = true;
      }
      if (!linked) continue;
      if (last < text.length) frag.appendChild(document.createTextNode(text.slice(last)));
      // in a flex or grid row every piece would become an item of its own,
      // with gaps inside the sentence: keep the text together there
      const row = /flex|grid/.test(getComputedStyle(parent).display);
      node.parentNode.replaceChild(row ? h('span', frag) : frag, node);
    }
    return seen;
  }

  /** Texts of the glossary may hold `code`: a command or an answer. */
  const rich = (s) => String(s || '').split('`').map((x, i) => (i % 2 ? h('code', x) : x)).filter(Boolean);

  // ---------------------------------------------------------------- AT commands
  // what a command does when it is sent
  const USES = () => ({
    ask: ['good', L('only reads', 'hanya membaca')],
    set: ['', L('? reads, = changes', '? membaca, = mengubah')],
    risk: ['warn', L('asks you first', 'minta izin dulu')],
    cost: ['warn', L('can cost credit', 'bisa memakan pulsa')],
    report: ['', L('sent by the modem', 'dikirim modem')],
    absent: ['', L('not on this modem', 'tidak ada di modem ini')],
    family: ['', L('a whole family', 'satu keluarga')],
  });
  const useTag = (u) => (u ? h('span.at-use' + (u[0] ? '.' + u[0] : ''), u[1]) : null);
  /** A command as typed ("at+csq?"): its entry and the form it has. */
  function command(text) {
    const s = String(text || '').trim().toUpperCase();
    if (!/^(AT|\+)/.test(s)) return null;
    const hit = find(s, general).find((f) => f.start === 0), t = hit && byId.get(hit.id);
    return t ? { t, form: /=\?$/.test(s) ? 'test' : /\?$/.test(s) ? 'read' : s.includes('=') ? 'set' : 'run' } : null;
  }
  /** One line may hold several commands ("AT+CSQ;+CFUN=0", "ATE0+CFUN=0"). */
  function commandLine(text) {
    const parts = (String(text || '').match(/(?:"[^"]*"|[^;"])+/g) || []).flatMap((p) => p.trim().replace(/^(AT[^+"]+)\+/i, '$1;+').split(/;(?=\+)/));
    return parts.map((p, i) => command(i && !/^\+/.test(p) ? 'AT' + p : p)).filter(Boolean);
  }
  /** The explanation of a typed command, for the terminal: what it is, how to
      read the answer and what this very form does. */
  function commandCard(c) {
    const at = where(), { t, form } = c, known = t.use && !/^(report|absent|family)$/.test(t.use);
    const calm = t.use === 'ask' || form === 'read' || form === 'test';
    const how = !known ? ''
      : form === 'test' ? L('=? lists the permitted values. Nothing changes.', '=? menyebut nilai yang diizinkan. Tidak ada yang berubah.')
        : form === 'read' ? L('? asks for the present value. Nothing changes.', '? menanyakan nilai saat ini. Tidak ada yang berubah.')
          : t.use === 'ask' ? (form === 'set' ? L('What follows the = only says what to read.', 'Yang ada setelah = hanya menyebut apa yang dibaca.') : L('Sent like this, the modem simply answers.', 'Dikirim seperti ini, modem cukup menjawab.'))
            : t.use === 'set' ? L('Sent like this, it changes a setting of the modem.', 'Dikirim seperti ini, setelan modem berubah.')
              : L('Nothing goes out before you have said yes.', 'Tidak ada yang dikirim sebelum Anda setuju.');
    return [
      h('div.at-top', h('span.tp-name', t.name), h('span.at-full', t.full), known ? useTag(calm ? ['good', L('only reads', 'hanya membaca')] : USES()[t.use]) : useTag(USES()[t.use]),
        App.chat && App.askAI ? App.button('', { kind: 'ghost', size: 'sm', icon: 'book', aria: L('Learn with Smart AI', 'Belajar dengan Smart AI'), onClick: () => learn(t, at) }) : null),
      h('p.tp-core', t.core),
      h('p.tp-def', rich(t.more), how ? [' ', h('span.at-how', how)] : null),
    ];
  }
  /** Everything said about a command, for the search of the dictionary. */
  const aboutCommand = (t) => [t.name, t.full, t.core, t.more, role(t, 'diagnostics'), (USES()[t.use] || [])[1]].join('\n').toLowerCase();
  /** The AT dictionary by chapter: [{name, icon, list}]. */
  function dictionary() {
    return CHAPTERS.filter(([cat]) => /^at/.test(cat)).map(([cat, ic, label]) => ({ name: label().replace(/^.*· /, ''), icon: ic, list: terms.filter((t) => t.cat === cat) })).filter((c) => c.list.length);
  }
  /** The commands that begin with what is typed, for the terminal. */
  function commands(prefix) {
    const p = String(prefix || '').trim().toUpperCase(), out = [];
    for (const t of terms) {
      if (!t.use || /^(report|absent|family)$/.test(t.use)) continue;
      const names = t.name.split(' / ');
      for (const name of names) if (name.startsWith(p) && name !== p) out.push({ name, t, send: t.try && t.try.startsWith(name) ? t.try : name });
    }
    return out.sort((a, b) => (a.name < b.name ? -1 : 1));
  }

  // ---------------------------------------------------------------- the word in its place
  /** An element's text in one line, without pictures, empty values and the
      NEW badge. */
  const flat = (el) => (el.innerText || '').replace(/\s*\n\s*/g, ' · ').replace(/[^\S\n]+/g, ' ').trim()
    .split(' · ').map((s) => s.replace(/^[·\s]+|[·\s]+$/g, '')).filter((s) => /[\p{L}\p{N}]/u.test(s) && s !== L('NEW', 'BARU')).join(' · ');
  // a complete little unit of the page: a label with its value and hint
  const UNIT = 'button, a, li, tr, label, summary, .step, .bubble, .core-tag, .mod, .mrow, .radio-card, .list-item, .card, .panel, .hud-panel, .hud-core, .zone';
  /** The text around a term as the page shows it right now: its own line, or
      the unit it belongs to when the line is only a label or a value. */
  function around(s) {
    if (!s || !s.el.isConnected) return '';
    let el = s.el;
    while (el.parentElement && getComputedStyle(el).display.startsWith('inline')) el = el.parentElement;
    // a list of details: the name together with its value
    const part = el.closest('dt, dd');
    if (part) {
      const dt = part.matches('dt') ? part : part.previousElementSibling, dd = part.matches('dd') ? part : part.nextElementSibling;
      return cut([dt, dd].filter(Boolean).map(flat).filter(Boolean).join(' · '), s.word);
    }
    // a command of the modem data: the fact it fills
    const row = el.closest('.inv-cmd') && el.closest('.inv-row');
    if (row) return cut(flat(row.querySelector('.inv-label')) + ' · ' + flat(row.querySelector('.inv-value')), s.word);
    const line = flat(el), whole = line.includes(' · '); // "Local · offline" says enough
    let text = line;
    for (let up = el; !whole && text.length < 30 && up && !up.matches('.content, .page, .setup-main, main'); up = up.parentElement) {
      const more = flat(up);
      if (more.length > 140) { text = more.slice(Math.max(0, more.indexOf(line))); break; } // a long box: from the word's line on
      text = more;
      if (up.matches(UNIT)) break;
    }
    return cut(text, s.word);
  }
  /** At most a line of text around the word. */
  function cut(text, word) {
    const at = Math.max(0, text.toLowerCase().indexOf(word.toLowerCase()));
    let from = Math.max(0, at - 34), to = Math.min(text.length, at + word.length + 62);
    if (from > 0) { const gap = text.indexOf(' ', from); if (gap >= 0 && gap < at) from = gap + 1; }
    if (to < text.length) { const gap = text.lastIndexOf(' ', to); if (gap > at + word.length + 12) to = gap; } // a long path is cut anywhere
    return (from > 0 ? '… ' : '') + text.slice(from, to) + (to < text.length ? ' …' : '');
  }
  /** Leads to a term's place on the page: scrolls there, lights it up and
      opens its explanation. */
  function goTo(id) {
    const s = spots.get(id);
    if (!s || !s.el.isConnected || !visible(s.el)) { schedule(true); return; }
    const box = s.el.closest(BOX) || s.el;
    const word = s.el.matches('.term') ? s.el : s.el.querySelector('.term[data-term="' + id + '"]') || box.querySelector('.term[data-term="' + id + '"]') || s.el;
    const calm = window.matchMedia('(prefers-reduced-motion: reduce)').matches;
    word.scrollIntoView({ block: 'center', behavior: calm ? 'auto' : 'smooth' });
    word.classList.add('term-here');
    setTimeout(() => word.classList.remove('term-here'), 2600);
    if (word.matches('.term')) setTimeout(() => { if (word.isConnected) show(word); }, calm ? 30 : 450);
  }

  // ---------------------------------------------------------------- page glossary
  function pageHosts() {
    const content = document.querySelector('.shell .content');
    // the Smart AI page keeps the conversation at full height: its terms
    // go at the end of the side column
    if (content) return { root: content, host: content.querySelector('.ai-page > .ai-side') || content };
    const main = document.querySelector('.setup .setup-main');
    if (main) return { root: main, host: main }; // full width below the guide and the side cards
    return null;
  }
  let lastKey = '';
  // the chapters of the glossary, in reading order
  const CHAPTERS = [
    ['sig', 'tower', () => L('Signal & radio', 'Sinyal & radio')],
    ['net', 'globe', () => L('Network & internet', 'Jaringan & internet')],
    ['sim', 'sim', () => L('SIM & identity', 'SIM & identitas')],
    ['app', 'cpu', () => L('Modem, Windows & AI', 'Modem, Windows & AI')],
    ['atm', 'terminal', () => L('AT commands · the modem', 'Perintah AT · modem')],
    ['ats', 'key', () => L('AT commands · SIM & eSIM', 'Perintah AT · SIM & eSIM')],
    ['atn', 'tower', () => L('AT commands · network & signal', 'Perintah AT · jaringan & sinyal')],
    ['atd', 'globe', () => L('AT commands · data session', 'Perintah AT · sesi data')],
    ['atx', 'sms', () => L('AT commands · SMS & phonebook', 'Perintah AT · SMS & buku telepon')],
    ['game', 'trophy', () => L('The game', 'Permainan')],
  ];
  /** The words of the page as it reads now, in a steady order. Live values
      come and go, so a word leaves the list only after a few seconds; a new
      page, section or language starts over. */
  let listed = new Map(), listedFor = '', showAll = false, query = '', tidyT = 0;
  const GONE_AFTER = 5000;
  function steady(ids) {
    const now = Date.now(), fresh = new Set(ids), at = App.lang() + ':' + where();
    if (at !== listedFor) { showAll = false; query = ''; listed = new Map(); listedFor = at; }
    for (const id of fresh) if (byId.has(id)) listed.set(id, now);
    const gone = [...listed.keys()].filter((id) => !fresh.has(id));
    const moved = gone.length * 2 > listed.size; // another tab of the same page
    for (const id of gone) if (moved || now - listed.get(id) >= GONE_AFTER) listed.delete(id);
    clearTimeout(tidyT);
    if (gone.length && !moved) tidyT = setTimeout(() => schedule(false), GONE_AFTER);
    return [...listed.keys()];
  }
  const badge = (t) => (t.learned ? h('span.pg-badge.done', icon('check', 'sm'), L('Learned', 'Dipelajari')) : h('span.pg-badge', L('NEW', 'BARU')));
  /** Opens the lesson; asked from a page it starts with what the word is there. */
  const learn = (t, at) => App.askAI(t.node + (at && role(t, at) ? '@' + at : ''));
  function termCard(t, canAsk, at) {
    const spot = at ? spots.get(t.id) : null;
    const here = at && !(spot && spot.rank === CHATTER) ? role(t, at) : '';
    const body = [h('span.pg-top', h('span.pg-name', t.name), canAsk ? badge(t) : null), t.spelled ? h('span.pg-full', t.full) : null,
      h('span.pg-core', t.core), h('span.pg-def', rich(here || t.more)), t.use ? h('span.pg-use', useTag(USES()[t.use])) : null];
    return h('div.pg-term' + (t.learned ? '.learned' : ''), { dataset: { id: t.id } },
      canAsk ? h('button.pg-main', { type: 'button', title: L('Learn with Smart AI', 'Belajar dengan Smart AI'), onclick: () => learn(t, here ? at : '') }, body) : h('div.pg-main', body),
      spot ? h('button.pg-where', { type: 'button', title: L('Show it on the page', 'Tunjukkan di halaman'), 'aria-label': t.name + ' — ' + L('show it on the page', 'tunjukkan di halaman'), onclick: () => goTo(t.id) },
        icon('crosshair', 'sm'), h('span.pg-quote', around(spot))) : null);
  }
  /** Keeps the quotes in step with the values on the page. */
  function refreshQuotes(card) {
    for (const el of card.querySelectorAll('.pg-term[data-id] .pg-quote')) {
      const text = around(spots.get(el.closest('.pg-term').dataset.id));
      if (text && el.textContent !== text) el.textContent = text;
    }
  }
  /** Shows the words that match the search: by name and spelling, or by
      their explanation when no name matches. */
  function search(list, none) {
    const q = query.trim().toLowerCase();
    const cards = [...list.querySelectorAll('.pg-term')].map((el) => [el, byId.get(el.dataset.id)]);
    const spelled = (t) => [t.name, t.full, ...(t.match || []).filter((m) => m[0] !== '/').map((m) => m.replace(/^~/, ''))].join('\n').toLowerCase();
    let hit = (t) => spelled(t).includes(q);
    if (q && !cards.some(([, t]) => hit(t))) hit = (t) => (t.core + '\n' + t.more).toLowerCase().includes(q);
    let n = 0;
    for (const [el, t] of cards) { el.hidden = !!q && !hit(t); if (!el.hidden) n++; }
    for (const ch of list.children) ch.hidden = !ch.querySelector('.pg-term:not([hidden])');
    none.hidden = n > 0;
  }
  /** The card at the end of every page: its words by chapter, each with its
      essence and its part on this page, the learning quest and the quiz.
      "All words" opens the whole glossary with a search. */
  function renderPageGlossary(ids) {
    const hosts = pageHosts();
    if (!hosts) return;
    const card = hosts.host.querySelector(':scope > .page-gloss');
    const page = steady(ids), at = where();
    const shown = showAll ? terms : page.map((id) => byId.get(id)).filter(Boolean);
    const key = App.lang() + ':' + at + (showAll ? ':all:' : ':') + shown.map((t) => t.id + (t.learned ? '+' : '')).join(',');
    if (!shown.length) { if (card) card.remove(); lastKey = key; return; }
    if (card && key === lastKey && hosts.host.lastElementChild === card) { if (!showAll) refreshQuotes(card); return; }
    lastKey = key;
    const canAsk = !!(App.chat && App.askAI);
    // the reading quest: how many of these words are learned
    const done = shown.filter((t) => t.learned).length, all = terms.filter((t) => t.learned).length;
    const complete = canAsk && done === shown.length;
    const quest = canAsk ? h('div.pg-quest' + (complete ? '.complete' : ''), { title: L(`${all} of ${terms.length} terms learned in total — medals at 10, 50 and all of them`, `Total ${all} dari ${terms.length} istilah dipelajari — medali di 10, 50 dan semuanya`) },
      App.meter((done / shown.length) * 100, 'good', { label: L('Terms learned here', 'Istilah dipelajari di sini') }),
      h('span.pg-prog', h('b', done + '/' + shown.length), ' ', L('learned', 'dipelajari'))) : h('span.pg-count', String(shown.length));
    const title = showAll ? (complete ? L('You know every word!', 'Anda menguasai semua kata!') : L('All words', 'Semua kata'))
      : complete ? L('You know every term on this page!', 'Anda menguasai semua istilah di halaman ini!') : L('Terms on this page', 'Istilah di halaman ini');
    const sub = showAll ? L('The whole glossary, chapter by chapter, in general terms.', 'Seluruh glosarium, bab demi bab, dengan arti umumnya.')
      : L('First what the word is, then what it does on this page.', 'Pertama arti katanya, lalu perannya di halaman ini.') +
        (canAsk ? ' ' + L('Tap one for its lesson, or play the quiz: both count toward the medals.', 'Ketuk satu untuk pelajarannya, atau main kuis: keduanya dihitung untuk medali.') : '');
    const scope = App.seg([['page', L('This page', 'Halaman ini')], ['all', L('All words', 'Semua kata')]], showAll ? 'all' : 'page',
      (v) => { showAll = v === 'all'; query = ''; renderPageGlossary(page); const c = document.querySelector('.page-gloss'); const f = c && c.querySelector(showAll ? '.pg-find' : '.seg [aria-pressed="true"]'); if (f) f.focus({ preventScroll: true }); },
      L('Which words to show', 'Kata yang ditampilkan'));
    const list = h('div.pg-chaps', CHAPTERS.map(([cat, ic, label]) => [shown.filter((t) => t.cat === cat), ic, label()]).filter(([l]) => l.length).map(([l, ic, label]) => h('div.pg-chap',
      h('div.pg-chap-head', icon(ic, 'sm'), h('span.pg-chap-name', label), h('span.pg-chap-n', canAsk ? l.filter((t) => t.learned).length + '/' + l.length : String(l.length))),
      h('div.pg-list', l.map((t) => termCard(t, canAsk, showAll ? '' : at))))));
    const none = h('p.muted.small', { hidden: true }, L('No such word in the glossary. Try a shorter one.', 'Kata ini tidak ada di glosarium. Coba yang lebih pendek.'));
    const box = showAll ? h('input.pg-find', { type: 'search', value: query, placeholder: L('Search a word, e.g. PDP', 'Cari kata, mis. PDP'), 'aria-label': L('Search the glossary', 'Cari di glosarium'), oninput: (e) => { query = e.target.value; search(list, none); } }) : null;
    const fresh = h('section.card.page-gloss' + (complete ? '.complete' : ''), { 'aria-label': title },
      h('div.card-head', h('span.icon-box', icon(complete ? 'trophy' : 'book')), h('div.grow', h('div.card-title', title), h('div.card-sub', sub)), quest, scope,
        canAsk && App.quiz ? App.button(L('Play the quiz', 'Main kuis'), { kind: 'learn', size: 'sm', icon: 'target', onClick: () => App.quiz.play(showAll ? {} : { ids: page, at }) }) : null),
      box, list, none);
    if (query) search(list, none);
    const typing = !!(card && box && card.contains(document.activeElement) && document.activeElement.matches('.pg-find'));
    if (card) card.replaceWith(fresh); else hosts.host.appendChild(fresh);
    if (typing) { box.focus({ preventScroll: true }); box.setSelectionRange(query.length, query.length); }
  }

  // ---------------------------------------------------------------- the pop-up
  let pop = null, popFor = null, showT = 0, hideT = 0;
  function popup() {
    if (pop) return pop;
    pop = h('div.term-pop', { role: 'dialog', hidden: true });
    pop.addEventListener('pointerenter', () => clearTimeout(hideT));
    pop.addEventListener('pointerleave', () => hideSoon());
    pop.addEventListener('keydown', (e) => { if (e.key === 'Escape') { const f = popFor; hide(); if (f) f.focus(); } });
    document.body.appendChild(pop);
    return pop;
  }
  function show(el) {
    const t = byId.get(el.dataset.term);
    if (!t) return;
    clearTimeout(hideT);
    const p = popup();
    popFor = el;
    const canAsk = !!(App.chat && App.askAI);
    const at = talk(el) ? '' : where(), here = at ? role(t, at) : '';
    put(p,
      h('div.tp-head', h('span.tp-top', h('span.tp-name', t.name), canAsk ? badge(t) : null), t.spelled ? h('span.tp-full', t.full) : null),
      h('p.tp-core', t.core),
      h('p.tp-def', here ? h('span.tp-here', L('On this page', 'Di halaman ini')) : null, rich(here || t.more)),
      t.use ? h('p.tp-use', useTag(USES()[t.use])) : null,
      canAsk ? h('div.tp-acts', App.button(L('Learn with Smart AI', 'Belajar dengan Smart AI'), { kind: 'learn', size: 'sm', icon: 'book', onClick: () => { hide(); learn(t, here ? at : ''); } }),
        t.try ? App.button(L('Into the terminal', 'Ke terminal'), { size: 'sm', icon: 'terminal', onClick: () => { hide(); App.go('diagnostics', { at: t.try }); } }) : null) : null);
    p.setAttribute('aria-label', t.name);
    p.hidden = false;
    place();
    el.setAttribute('aria-expanded', 'true');
  }
  /** Below the term, or above it when there is no room, inside the window.
      It follows the term while the page scrolls and waits out of sight
      while the term is off screen (focus can scroll it into view). */
  function place() {
    if (!pop || pop.hidden || !popFor) return;
    if (!popFor.isConnected) { hide(); return; }
    const r = popFor.getBoundingClientRect(), W = window.innerWidth, H = window.innerHeight;
    const away = r.bottom < 0 || r.top > H || !r.width;
    pop.style.visibility = away ? 'hidden' : '';
    if (away) return;
    const pw = Math.min(340, W - 16);
    pop.style.width = pw + 'px';
    const ph = pop.offsetHeight;
    let top = r.bottom + 8;
    if (top + ph > H - 8 && r.top - ph - 8 > 8) top = r.top - ph - 8;
    const left = Math.max(8, Math.min(r.left + r.width / 2 - pw / 2, W - pw - 8));
    pop.style.left = Math.round(left) + 'px';
    pop.style.top = Math.round(Math.max(8, top)) + 'px';
  }
  function hide() {
    clearTimeout(showT);
    clearTimeout(hideT);
    if (pop) pop.hidden = true;
    if (popFor) popFor.setAttribute('aria-expanded', 'false');
    popFor = null;
  }
  function hideSoon() { clearTimeout(hideT); hideT = setTimeout(hide, 220); }

  document.addEventListener('pointerover', (e) => {
    const el = e.target instanceof Element && e.target.closest('.term');
    if (!el || e.pointerType !== 'mouse') return;
    clearTimeout(hideT);
    if (popFor === el) return;
    clearTimeout(showT);
    showT = setTimeout(() => show(el), 280);
  });
  document.addEventListener('pointerout', (e) => {
    const el = e.target instanceof Element && e.target.closest('.term');
    if (!el) return;
    clearTimeout(showT);
    if (popFor === el) hideSoon();
  });
  document.addEventListener('click', (e) => {
    const el = e.target instanceof Element && e.target.closest('.term');
    if (el) { e.preventDefault(); if (popFor === el) hide(); else show(el); return; }
    if (pop && !pop.hidden && !(e.target instanceof Element && e.target.closest('.term-pop'))) hide();
  });
  document.addEventListener('keydown', (e) => {
    const el = e.target instanceof Element && e.target.closest('.term');
    if (el && (e.key === 'Enter' || e.key === ' ')) {
      e.preventDefault();
      show(el);
      const b = pop && pop.querySelector('button');
      if (b) b.focus();
    } else if (e.key === 'Escape' && pop && !pop.hidden) hide();
  });
  document.addEventListener('focusin', (e) => {
    const el = e.target instanceof Element && e.target.closest('.term');
    if (el && popFor !== el) show(el);
    else if (pop && !pop.hidden && !(e.target instanceof Element && (e.target.closest('.term-pop') || e.target.closest('.term')))) hide();
  });
  let placeRaf = 0;
  const follow = () => { if (pop && !pop.hidden && !placeRaf) placeRaf = requestAnimationFrame(() => { placeRaf = 0; place(); }); };
  window.addEventListener('scroll', follow, true);
  window.addEventListener('resize', follow);

  // ---------------------------------------------------------------- keeping up with the page
  let tickT = 0, observer = null;
  function tick() {
    tickT = 0;
    try { pass(); } catch (e) { console.error('terms', e); }
  }
  function pass() {
    if (!terms.length || loadedLang !== App.lang()) { load(); return; }
    const hosts = pageHosts();
    spots = new Map();
    const ids = hosts ? scan(hosts.root, true) : [];
    // the Smart AI side panel and other boxes outside the page
    const drawer = document.querySelector('.shell .drawer');
    if (drawer) scan(drawer, false);
    if (hosts) renderPageGlossary(ids);
    if (observer) observer.takeRecords(); // our own changes are not news
  }
  /** One pass shortly after a change; changes made meanwhile are seen by
      that same pass (a throttle, so pages that never stop updating — live
      values, typing effects — are covered too). */
  function schedule(now) {
    if (now) { clearTimeout(tickT); tickT = setTimeout(tick, 0); return; }
    if (tickT) return;
    tickT = setTimeout(tick, 450);
  }
  function watch() {
    const app = document.getElementById('app');
    if (!app || observer) return;
    observer = new MutationObserver((records) => {
      for (const r of records) {
        const t = r.target instanceof Element ? r.target : r.target.parentElement;
        if (t && (t.closest('.term-pop') || t.closest('.page-gloss'))) continue;
        schedule(false);
        return;
      }
    });
    observer.observe(app, { childList: true, subtree: true, characterData: true });
    schedule(false);
  }
  bus.on('lang', () => { terms = []; general = []; rulesFor = null; lastKey = ''; listed = new Map(); hide(); schedule(true); });
  /** A term opened in Smart AI becomes "learned": the marks follow. */
  let learnT = 0;
  bus.on('aiProgress', () => {
    clearTimeout(learnT);
    learnT = setTimeout(async () => {
      if (!terms.length) return;
      const lang = App.lang();
      try {
        const list = await api('/api/ai/glossary?lang=' + encodeURIComponent(lang));
        if (!Array.isArray(list) || lang !== App.lang()) return;
        const before = terms.filter((t) => t.learned).length;
        terms = list;
        byId = new Map(terms.map((t) => [t.id, t]));
        if (terms.filter((t) => t.learned).length !== before) { schedule(true); bus.emit('terms'); }
      } catch (e) { /* offline: the marks catch up on the next change */ }
    }, 600);
  });
  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', watch); else watch();

  App.terms = {
    refresh: () => schedule(true),
    find, where, learn, rich, command, commandLine, commandCard, commands, dictionary, aboutCommand,
    /** What to say after the essence: the term's part on a page, or the general text. */
    detail: (t, at) => (at && role(t, at)) || t.more,
    get list() { return terms; },
  };
})();
