'use strict';
/* Smart AI — a question game. The assistant answers only the template
   questions it offers as buttons (the choice keyboard): every button has an
   answer and opens the next branch. Answers stream from the local engine (or
   from Claude for a deeper answer, when configured); tool activity shows as
   chips and every action waits for the user's approval. One instance is
   shared by the Smart AI page and the side drawer. */
(function () {
  const { h, put, append, icon, button, fmt, api, post, streamPost, store, bus, L } = App;

  const TOOLS = {
    get_status: ['Reading the status', 'Membaca status'],
    run_diagnostics: ['Diagnostics', 'Diagnostik'],
    get_signal_details: ['Signal details', 'Detail sinyal'],
    get_radio_details: ['Radio details', 'Detail radio'],
    get_usage: ['Data usage', 'Pemakaian kuota'],
    get_history: ['Statistics history', 'Riwayat statistik'],
    list_sms: ['Reading SMS', 'Membaca SMS'],
    get_sim_info: ['SIM information', 'Info SIM'],
    get_operator_info: ['Operator information', 'Info operator'],
    get_settings: ['Reading the settings', 'Membaca pengaturan'],
    get_recent_events: ['Recent events', 'Peristiwa terbaru'],
    get_achievements: ['Achievements', 'Pencapaian'],
    get_modem_clock: ['Modem clock', 'Jam modem'],
    connect: ['Connecting', 'Menyambungkan'],
    disconnect: ['Disconnecting', 'Memutuskan'],
    reconnect: ['Reconnecting', 'Sambung ulang'],
    restart_radio: ['Restarting the radio', 'Restart radio'],
    reboot_modem: ['Rebooting the modem', 'Reboot modem'],
    reset_usb: ['Resetting the modem USB', 'Reset USB modem'],
    set_airplane_mode: ['Airplane mode', 'Mode pesawat'],
    run_speed_test: ['Speed test', 'Uji kecepatan'],
    send_sms: ['Sending an SMS', 'Mengirim SMS'],
    send_ussd: ['Sending USSD', 'Mengirim USSD'],
    operator_sms_query: ['Operator SMS service', 'Layanan SMS operator'],
    set_network_mode: ['Network mode & bands', 'Mode jaringan & band'],
    set_5g_mode: ['5G mode', 'Mode 5G'],
    set_operator_auto: ['Automatic operator', 'Operator otomatis'],
    sync_modem_clock: ['Syncing the modem clock', 'Sinkron jam modem'],
    set_language: ['Language', 'Bahasa'],
    run_schedule: ['Running a schedule', 'Menjalankan jadwal'],
    set_data_plan: ['Data plan', 'Paket data'],
    set_apn: ['APN', 'APN'],
    set_dns: ['DNS', 'DNS'],
    set_route_priority: ['Windows route priority', 'Prioritas rute Windows'],
    set_auto_connect: ['Auto-connect', 'Sambung otomatis'],
    usage_override: ['Continue past the limit', 'Lanjutkan melewati kuota'],
    switch_sim_slot: ['Switching the SIM slot', 'Pindah slot SIM'],
    set_slot_kind: ['Slot type', 'Jenis slot'],
    esim_enable_profile: ['Enabling an eSIM profile', 'Mengaktifkan profil eSIM'],
    esim_send_notifications: ['Sending eSIM notifications', 'Mengirim notifikasi eSIM'],
    install_driver: ['Installing the driver', 'Memasang driver'],
    stop_legacy_scripts: ['Stopping old scripts', 'Menghentikan skrip lama'],
  };
  const toolName = (t) => (TOOLS[t] ? L(TOOLS[t][0], TOOLS[t][1]) : t);
  const engineName = (e) => (e === 'claude' ? 'Claude' : L('Smart AI · local', 'Smart AI · lokal'));
  /** Paints a piece of chat chrome now, and again after a language switch
      (the conversation itself stays in the language it was written in). */
  function localized(el, paint) { el.dataset.tx = ''; el._tx = paint; paint(); return el; }
  function pageLabel(pg) {
    const m = {
      home: ['Open the dashboard', 'Buka dasbor'], signal: ['Open the Signal page', 'Buka halaman Sinyal'], usage: ['Open the Data page', 'Buka halaman Kuota'],
      stats: ['Open Statistics', 'Buka Statistik'], sms: ['Open SMS', 'Buka SMS'], sim: ['Open SIM & eSIM', 'Buka SIM & eSIM'],
      diagnostics: ['Open Diagnostics', 'Buka Diagnostik'], settings: ['Open Settings', 'Buka Pengaturan'],
      achievements: ['Open Achievements', 'Buka Pencapaian'], ai: ['Open the question explorer', 'Buka penjelajah pertanyaan'],
    }[pg];
    return m ? L(m[0], m[1]) : pg;
  }
  const ss = {
    get(k) { try { return sessionStorage.getItem(k) || ''; } catch (e) { return ''; } },
    set(k, v) { try { sessionStorage.setItem(k, v); } catch (e) { /* ignore */ } },
    del(k) { try { sessionStorage.removeItem(k); } catch (e) { /* ignore */ } },
  };

  // ------------------------------------------------------------ safe markdown-lite
  function inline(text) {
    const out = [];
    const re = /(\*\*[^*\n]+\*\*|`[^`\n]+`|https?:\/\/[^\s<>()"']+[^\s<>()"'.,;:!?])/g;
    let last = 0, m;
    while ((m = re.exec(text))) {
      if (m.index > last) out.push(text.slice(last, m.index));
      const t = m[0];
      if (t.startsWith('**')) out.push(h('strong', t.slice(2, -2)));
      else if (t.startsWith('`')) out.push(h('code', t.slice(1, -1)));
      else {
        const a = h('a', { href: t, rel: 'noopener noreferrer' }, t);
        a.addEventListener('click', (e) => { e.preventDefault(); App.openExternal(t); });
        out.push(a);
      }
      last = m.index + t.length;
    }
    if (last < text.length) out.push(text.slice(last));
    return out;
  }
  function markdown(text) {
    const frag = document.createDocumentFragment();
    const lines = String(text || '').replace(/\r/g, '').split('\n');
    let para = [], list = null, kind = '', code = null;
    const flushPara = () => {
      if (!para.length) return;
      const p = h('p');
      para.forEach((l, i) => { if (i) p.appendChild(h('br')); append(p, inline(l)); });
      frag.appendChild(p);
      para = [];
    };
    const flushList = () => { if (list) frag.appendChild(list); list = null; kind = ''; };
    for (const raw of lines) {
      const line = raw.replace(/\s+$/, '');
      if (code) {
        if (/^```/.test(line)) { frag.appendChild(h('pre', h('code', code.join('\n')))); code = null; } else code.push(raw);
        continue;
      }
      if (/^```/.test(line)) { flushPara(); flushList(); code = []; continue; }
      if (!line.trim()) { flushPara(); flushList(); continue; }
      let m;
      if ((m = /^\s*[-*•]\s+(.*)$/.exec(line))) {
        flushPara();
        if (kind !== 'ul') { flushList(); list = h('ul'); kind = 'ul'; }
        list.appendChild(h('li', inline(m[1])));
        continue;
      }
      if ((m = /^\s*(\d+)[.)]\s+(.*)$/.exec(line))) {
        flushPara();
        if (kind !== 'ol') { flushList(); list = h('ol', { start: m[1] }); kind = 'ol'; }
        list.appendChild(h('li', inline(m[2])));
        continue;
      }
      if ((m = /^#{1,4}\s+(.*)$/.exec(line))) { flushPara(); flushList(); frag.appendChild(h('h4', inline(m[1]))); continue; }
      flushList();
      para.push(line);
    }
    if (code) frag.appendChild(h('pre', h('code', code.join('\n'))));
    flushPara();
    flushList();
    return frag;
  }
  App.markdown = markdown;

  // ------------------------------------------------------------ one assistant turn
  class Turn {
    constructor(view, engine) {
      this.view = view;
      this.text = '';
      this.engine = engine || 'local';
      this.meta = h('div.msg-meta');
      this.toolsBox = h('div.tools', { hidden: true });
      this.bubble = h('div.bubble', h('span.typing', { 'aria-label': L('Smart AI is answering', 'Smart AI sedang menjawab') }, h('i'), h('i'), h('i')));
      this.extra = h('div.col', { hidden: true });
      this.el = h('div.msg.ai', this.meta, this.toolsBox, this.bubble, this.extra);
      this.running = [];
      this.confirms = 0;
      this.done = false;
      this.setEngine(engine);
    }
    setEngine(e, time) {
      if (e) this.engine = e;
      if (time) this.time = time;
      if (!this.at) this.at = new Date();
      localized(this.meta, () => put(this.meta, this.engine === 'claude' ? icon('ai', 'sm') : icon('cpu', 'sm'), engineName(this.engine), ' · ', this.time ? fmt.dateTime(this.time) : fmt.time(this.at)));
    }
    hasContent() { return !!this.text || this.toolsBox.children.length > 0 || this.confirms > 0; }
    appendText(t) {
      if (!t) return;
      this.text += (this.text && !this.text.endsWith('\n') && this.pendingBreak ? '\n\n' : '') + t;
      this.pendingBreak = false;
      if (!this.raf) this.raf = requestAnimationFrame(() => { this.raf = 0; put(this.bubble, markdown(this.text)); this.view.follow(); });
    }
    tool(ev) {
      this.toolsBox.hidden = false;
      if (ev.status === 'running') {
        const chip = h('span.tool-chip.running');
        localized(chip, () => { const name = toolName(ev.tool); put(chip, App.spinner('sm'), name + (ev.text && ev.text !== name ? ' — ' + ev.text : '')); });
        chip.dataset.tool = ev.tool;
        this.running.push(chip);
        this.toolsBox.appendChild(chip);
        this.pendingBreak = !!this.text;
        return;
      }
      let chip = null;
      for (let i = this.running.length - 1; i >= 0; i--) if (this.running[i].dataset.tool === ev.tool) { chip = this.running.splice(i, 1)[0]; break; }
      const ic = ev.status === 'ok' ? 'checkCircle' : ev.status === 'declined' ? 'x' : 'xCircle';
      const nchip = h('span.tool-chip.' + ev.status);
      localized(nchip, () => put(nchip, icon(ic, 'sm'), toolName(ev.tool) + (ev.status === 'declined' ? L(' (cancelled)', ' (dibatalkan)') : ev.status === 'error' ? L(' — failed', ' — gagal') + (ev.text ? ': ' + ev.text : '') : '')));
      if (chip) chip.replaceWith(nchip); else this.toolsBox.appendChild(nchip);
      if (ev.tool === 'run_diagnostics' && ev.status === 'ok' && ev.data && Array.isArray(ev.data.checks)) this.diagnosis(ev.data);
    }
    diagnosis(d) {
      this.extra.hidden = false;
      const items = d.checks.filter((c) => c.status !== 'ok').slice(0, 8);
      const box = h('div.confirm-card',
        h('div.ct', App.statusIcon(d.status === 'fail' ? 'fail' : d.status === 'warn' ? 'warn' : 'ok'), h('span', d.summary || L('Diagnostics result', 'Hasil diagnostik'))),
        items.length ? h('div.list', items.map((c) => h('div.list-item', App.statusIcon(c.status), h('div.li-body', h('div.li-title', c.title), h('div.li-text', c.detail), c.fix ? h('div.li-text', L('Tip: ', 'Saran: ') + c.fix) : null))))
          : h('div.muted.small', L('Every check passed.', 'Semua pemeriksaan lolos.')),
        h('div.row', button(L('Open Diagnostics', 'Buka Diagnostik'), { size: 'sm', icon: 'diagnostics', onClick: () => App.go('diagnostics') })));
      this.extra.appendChild(box);
    }
    confirm(c) {
      this.confirms++;
      this.extra.hidden = false;
      const yes = button(c.danger ? L('Yes, run it', 'Ya, jalankan') : L('Run', 'Jalankan'), { kind: c.danger ? 'danger solid' : 'primary', size: 'sm', icon: 'check' });
      const no = button(L('Cancel', 'Batal'), { size: 'sm' });
      const status = h('span.muted.small');
      const card = h('div.confirm-card' + (c.danger ? '.danger' : ''), { role: 'group', 'aria-label': L('Confirm the action', 'Konfirmasi tindakan') },
        h('div.ct', icon(c.danger ? 'alert' : 'shield', c.danger ? 'crit-ink' : ''), h('span', c.title || toolName(c.tool))),
        h('div.muted.small', c.danger
          ? L('This can interrupt the connection for a moment. Approve only if you are sure.', 'Tindakan ini dapat memutus koneksi sementara. Setujui hanya bila Anda yakin.')
          : L('Smart AI asks for your approval before changing anything.', 'Smart AI meminta izin Anda sebelum mengubah apa pun.')),
        h('div.row', yes, no, status));
      const answer = (approve) => {
        yes.disabled = true; no.disabled = true;
        card.classList.add('done');
        status.textContent = approve ? L('Approved', 'Disetujui') : L('Cancelled', 'Dibatalkan');
        this.view.answerConfirm(c, approve);
      };
      yes.addEventListener('click', () => answer(true));
      no.addEventListener('click', () => answer(false));
      this.extra.appendChild(card);
      this.view.pendingConfirms.push(card);
      this.pendingBreak = !!this.text;
    }
    finish() {
      if (this.done) return;
      this.done = true;
      if (this.raf) { cancelAnimationFrame(this.raf); this.raf = 0; }
      if (this.text) put(this.bubble, markdown(this.text));
      else this.bubble.remove();
      for (const c of this.running) { c.classList.remove('running'); put(c, icon('clock', 'sm'), c.textContent); }
      if (!this.hasContent()) this.el.remove();
    }
    remove() { this.done = true; this.el.remove(); }
  }

  // ------------------------------------------------------------ the view
  const KIND_CLASS = { menu: 'k-menu', info: 'k-info', action: 'k-action', guide: 'k-guide', back: 'k-nav', home: 'k-nav', page: 'k-page', deep: 'k-deep', quiz: 'k-quiz' };

  class ChatView {
    constructor() {
      this.convId = ss.get('fm350.conv');
      try { this.mode = localStorage.getItem('fm350.aiMode') || 'auto'; } catch (e) { this.mode = 'auto'; }
      this.busy = false;
      this.abort = null;
      this.pendingConfirms = [];
      this.idleWaiters = [];
      this.keysData = [];
      this.started = false;
      this.progress = null;
      this.log = h('div.chat-log', { role: 'log', 'aria-live': 'polite' });
      this.keys = h('div.chat-keys', { role: 'group' });
      this.head = h('div.chat-head');
      this.stopBtn = button('', { kind: 'ghost', size: 'sm', icon: 'stop', onClick: () => { if (this.abort) this.abort.abort(); } });
      this.stopBtn.hidden = true;
      // typed messages: answered by Claude while the cloud mode is on (the
      // local Smart AI answers its question buttons only)
      this.input = h('textarea.cc-input', { rows: 1, maxlength: 4000, spellcheck: 'true' });
      this.sendBtn = button('', { kind: 'primary', size: 'sm', icon: 'send', onClick: () => this.sendTyped() });
      this.ccNote = h('div.cc-note');
      this.composer = h('div.chat-compose', { hidden: true }, h('div.cc-row', this.input, this.sendBtn), this.ccNote);
      this.input.addEventListener('keydown', (e) => {
        if (e.key === 'Enter' && !e.shiftKey && !e.isComposing) { e.preventDefault(); this.sendTyped(); }
      });
      this.input.addEventListener('input', () => this.growInput());
      // the choices follow the conversation like a game dialogue: portrait,
      // lines, then "your move" (no gap between the last line and the keys)
      this.dockLabel = h('div.dock-label', { 'aria-hidden': 'true' });
      this.dock = h('div.chat-dock', this.dockLabel, this.keys, this.composer);
      this.hero = h('div.chat-hero', { 'aria-hidden': 'true' });
      this.scroller = h('div.chat-scroll', this.hero, this.log, this.dock);
      this.el = h('div.chat', this.head, this.scroller);
      this.anchor = null;
      bus.on('aiStatus', () => this.renderHead());
      bus.on('config', () => this.renderHead());
      this.relabelStatic();
      this.history = this.convId ? this.loadHistory() : Promise.resolve(false);
    }
    // ---------------------------------------------------------- chrome
    relabelStatic() {
      this.log.setAttribute('aria-label', L('Smart AI conversation', 'Percakapan Smart AI'));
      this.keys.setAttribute('aria-label', L('Questions you can ask', 'Pertanyaan yang bisa diajukan'));
      this.stopBtn.setAttribute('aria-label', L('Stop the answer', 'Hentikan jawaban'));
      this.stopBtn.title = this.stopBtn.getAttribute('aria-label');
      this.dockLabel.textContent = L('Your move', 'Giliran Anda');
      this.input.placeholder = L('Ask Claude anything about your modem…', 'Tanya Claude apa saja tentang modem Anda…');
      this.input.setAttribute('aria-label', L('Message to Claude', 'Pesan untuk Claude'));
      this.sendBtn.setAttribute('aria-label', L('Send', 'Kirim'));
      this.sendBtn.title = L('Send (Enter)', 'Kirim (Enter)');
      this.ccNote.textContent = L('Enter sends, Shift+Enter adds a line. Typed messages go to Claude (Anthropic); phone numbers and IDs are masked first.',
        'Enter mengirim, Shift+Enter menambah baris. Pesan yang diketik dikirim ke Claude (Anthropic); nomor HP dan ID disamarkan lebih dulu.');
      this.renderHero();
      this.renderHead();
    }
    /** The co-pilot portrait at the top of the conversation: it fills the
        free space while the talk is short and scrolls away as it grows. */
    renderHero() {
      put(this.hero,
        h('div.hero-portrait', h('i.hp-ring'), h('i.hp-ring.r2'), h('i.hp-dot'), h('span.ai-orb.hero-orb', icon('ai', 'lg'))),
        h('div.hero-name', 'Smart AI'));
    }
    renderHead(flash) {
      const st = store.aiStatus;
      const p = (st && st.progress) || this.progress || { discovered: 0, total: 0, percent: 0 };
      this.progress = p;
      const cloud = !!(st && st.cloudReady && st.enabled);
      if (!cloud && this.mode === 'claude') this.mode = 'auto';
      let modeCtl;
      if (cloud) {
        modeCtl = App.select([['auto', L('Auto', 'Otomatis')], ['local', L('Local', 'Lokal')], ['claude', 'Claude']], this.mode, { 'aria-label': L('Answer engine', 'Mesin jawaban'), class: 'sm' });
        modeCtl.addEventListener('change', () => {
          this.mode = modeCtl.value;
          try { localStorage.setItem('fm350.aiMode', this.mode); } catch (e) { /* ignore */ }
          this.renderHead();
        });
      } else {
        modeCtl = h('span.chip.static', { title: L('Answers come from the built-in engine on this computer.', 'Jawaban berasal dari mesin bawaan di komputer ini.') }, icon('cpu', 'sm'), h('span.chip-t', L('Local · offline', 'Lokal · offline')));
      }
      const ex = h('div.explorer' + (flash ? '.flash' : ''), { title: L(`${p.discovered} of ${p.total} topics discovered`, `${p.discovered} dari ${p.total} topik dijelajahi`) },
        icon('radar', 'sm'), h('span.ex-label', L('Explorer', 'Penjelajah')),
        h('span.ex-bar', h('i', { style: { width: (p.percent || 0) + '%' } })),
        h('span.ex-num', `${p.discovered}/${p.total}`));
      put(this.head, ex, h('span.grow'), modeCtl, this.stopBtn,
        button('', { kind: 'ghost', size: 'sm', icon: 'home', aria: L('Main menu', 'Menu utama'), onClick: () => this.ask('root') }),
        button('', { kind: 'ghost', size: 'sm', icon: 'plus', aria: L('New conversation', 'Percakapan baru'), onClick: () => this.reset() }));
      const de = document.getElementById('drawer-engine');
      if (de) de.textContent = cloud && this.mode === 'claude' ? 'Claude · ' + (st.modelName || st.model) : cloud && st.cloudEnabled && this.mode === 'auto' ? L('Claude (cloud mode)', 'Claude (mode cloud)') : L('Question game · local', 'Permainan tanya · lokal');
      this.updateComposer();
    }
    /** Typed messages reach Claude: Smart AI on, a key saved, and the cloud
        mode on (or Claude picked for this chat). */
    cloudChat() {
      const st = store.aiStatus;
      return !!(st && st.enabled && st.cloudReady && (this.mode === 'claude' || (this.mode !== 'local' && st.cloudEnabled)));
    }
    updateComposer() {
      const on = this.cloudChat();
      if (this.composer.hidden === on) this.composer.hidden = !on;
      this.dockLabel.textContent = on ? L('Your move — pick or type', 'Giliran Anda — pilih atau ketik') : L('Your move', 'Giliran Anda');
    }
    growInput() {
      const el = this.input;
      el.style.height = 'auto';
      if (el.scrollHeight) el.style.height = Math.min(el.scrollHeight + 2, 160) + 'px';
    }
    /** Sends the typed message to Claude. */
    async sendTyped() {
      const text = this.input.value.trim();
      if (!text || this.busy) return;
      if (!this.cloudChat()) { this.updateComposer(); return; }
      this.input.value = '';
      this.growInput();
      this.started = true;
      await this.idle();
      this.retireConfirms();
      await this.stream('/api/ai/chat', { conversationId: this.convId, text, mode: this.mode }, {});
      if (this.el.isConnected && !this.composer.hidden) this.input.focus();
    }
    /** Rebuilds the texts after a language switch; keeps the conversation. */
    async relabel() {
      this.relabelStatic();
      for (const el of this.log.querySelectorAll('[data-tx]')) if (el._tx) el._tx();
      if (!this.keysData.length || this.busy) return;
      // nothing asked yet: the greeting itself is said in the new language
      // (a conversation keeps the language it was held in)
      if (this.log.querySelector('.msg') && !this.log.querySelector('.msg.user')) { await this.reset(); return; }
      const tree = await fetchTree();
      if (!tree) return;
      const byId = {};
      (function walk(n) { byId[n.id] = n; for (const c of n.children || []) walk(c); })(tree.root);
      this.renderKeys(this.keysData.map((o) => {
        const n = byId[o.id];
        if (n) return Object.assign({}, o, { label: n.label });
        if (o.kind === 'home') return Object.assign({}, o, { label: L('Main menu', 'Menu utama') });
        if (o.kind === 'deep') return Object.assign({}, o, { label: L('Deeper answer from Claude', 'Jawaban lebih dalam dari Claude') });
        if (o.kind === 'page') return Object.assign({}, o, { label: o.id.includes('?at=') ? L('Put it into the terminal', 'Masukkan ke terminal') : pageLabel(o.id.slice(5)) });
        if (o.kind === 'quiz') return Object.assign({}, o, { label: L('Play the word quiz', 'Main kuis kata') });
        return o;
      }));
    }
    focus() {
      setTimeout(() => {
        const k = this.keys.querySelector('button.key:not([disabled])');
        if (k) k.focus();
      }, 30);
    }
    setCompact(on) { this.el.classList.toggle('compact', !!on); this.shown(); }
    /** Keeps the latest exchange in view: from its first line when it is
        taller than the view, otherwise down to the choices. */
    follow() {
      const sc = this.scroller;
      const end = sc.scrollHeight - sc.clientHeight;
      if (end <= 0) return;
      const a = this.anchor && this.anchor.isConnected ? this.anchor : null;
      const top = a ? a.getBoundingClientRect().top - sc.getBoundingClientRect().top + sc.scrollTop - 12 : end;
      sc.scrollTop = Math.max(0, Math.min(top, end));
    }
    scrollToEnd() { this.follow(); }
    /** First time the chat is visible: greet with the status and the menu. */
    async shown() {
      if (this.started) return;
      this.started = true;
      const had = await this.history;
      if (!had && !this.busy && !this.log.querySelector('.msg')) this.ask('root', { quiet: true });
    }
    setConv(id) {
      if (!id || id === this.convId) return;
      this.convId = id;
      ss.set('fm350.conv', id);
    }
    // ---------------------------------------------------------- the choice keyboard
    renderKeys(opts) {
      this.keysData = Array.isArray(opts) ? opts : [];
      ss.set('fm350.chatKeys', JSON.stringify(this.keysData));
      const main = [], nav = [];
      for (const o of this.keysData) (o.kind === 'back' || o.kind === 'home' || o.kind === 'page' ? nav : main).push(o);
      put(this.keys,
        main.length ? h('div.keys-main', main.map((o) => this.key(o))) : null,
        nav.length ? h('div.keys-nav', nav.map((o) => this.key(o))) : null);
      this.setKeysDisabled(this.busy);
    }
    key(o) {
      const b = h('button.key.' + (KIND_CLASS[o.kind] || 'k-info'), { type: 'button', dataset: { id: o.id, kind: o.kind } },
        o.icon ? h('span.k-ic', { 'aria-hidden': 'true' }, o.icon) : null,
        h('span.k-label', o.label),
        o.new && o.kind !== 'back' && o.kind !== 'home' && o.kind !== 'page' ? h('span.k-new', L('NEW', 'BARU')) : null,
        o.kind === 'menu' ? icon('chevronRight', 'sm') : o.kind === 'page' ? icon('external', 'sm') : null);
      if (o.kind === 'action') b.title = L('Asks for your approval before anything changes', 'Meminta persetujuan Anda sebelum mengubah apa pun');
      b.addEventListener('click', () => this.ask(o.id));
      return b;
    }
    setKeysDisabled(on) {
      this.dock.classList.toggle('is-busy', !!on);
      this.sendBtn.disabled = !!on;
      for (const b of this.keys.querySelectorAll('button.key')) b.disabled = !!on;
    }
    async rootKeys() {
      const tree = await fetchTree();
      if (!tree) return [];
      return (tree.root.children || []).filter((c) => !c.param).map((c) => ({ id: c.id, label: c.label, icon: c.icon, kind: c.kind, new: !c.visited }));
    }
    // ---------------------------------------------------------- log
    async loadHistory() {
      let turns;
      try { turns = await api('/api/ai/history?id=' + encodeURIComponent(this.convId)); } catch (e) { turns = null; }
      if (!Array.isArray(turns) || !turns.length) {
        this.convId = '';
        ss.del('fm350.conv');
        ss.del('fm350.chatKeys');
        return false;
      }
      if (this.busy || this.log.querySelector('.msg')) return true; // already chatting
      for (const t of turns) {
        if (t.role === 'user') this.addUser(t.text, t.time);
        else if (t.role === 'assistant') {
          const turn = new Turn(this, t.engine);
          turn.text = t.text;
          this.log.appendChild(turn.el);
          turn.finish();
          turn.setEngine(t.engine, t.time);
        } else if (t.role === 'action') this.log.appendChild(h('div.msg.ai', h('span.tool-chip', icon('zap', 'sm'), t.text)));
        else if (t.role === 'notice') this.addNotice(t.text, false);
      }
      let saved = null;
      try { saved = JSON.parse(ss.get('fm350.chatKeys') || 'null'); } catch (e) { saved = null; }
      this.renderKeys(Array.isArray(saved) && saved.length ? saved : await this.rootKeys());
      const users = this.log.querySelectorAll('.msg.user');
      this.anchor = users.length ? users[users.length - 1] : this.log.lastElementChild;
      this.follow();
      return true;
    }
    addUser(text, time) {
      const at = new Date();
      const meta = h('div.msg-meta');
      localized(meta, () => { meta.textContent = L('You', 'Anda') + ' · ' + (time ? fmt.dateTime(time) : fmt.time(at)); });
      const el = h('div.msg.user', h('div.bubble', text), meta);
      this.log.appendChild(el);
      return el;
    }
    addNotice(text, error) {
      if (!text) return;
      this.log.appendChild(h('div.msg.notice', h('div.notice-line' + (error ? '.error' : ''), icon(error ? 'alert' : 'info', 'sm'), h('span', text))));
    }
    discovered(d) {
      if (d.data) {
        this.progress = d.data;
        if (store.aiStatus) store.aiStatus.progress = d.data;
        bus.emit('aiProgress', d.data);
      }
      this.renderHead(true);
      const t = h('span');
      localized(t, () => { t.textContent = L('New topic discovered', 'Topik baru dijelajahi'); });
      this.log.appendChild(h('div.msg.discover', h('span.disc-chip', icon('star', 'sm'), t, h('b', '+1'))));
    }
    retireConfirms() {
      // a new question makes unanswered confirmations obsolete (the service declines them)
      for (const c of this.pendingConfirms) {
        const btns = c.querySelectorAll('button');
        if (btns[0] && !btns[0].disabled) { btns.forEach((b) => { b.disabled = true; }); c.classList.add('done'); }
      }
      this.pendingConfirms = [];
    }
    setBusy(on) {
      this.busy = on;
      this.stopBtn.hidden = !on;
      this.setKeysDisabled(on);
      if (!on) { const w = this.idleWaiters; this.idleWaiters = []; w.forEach((f) => f()); }
    }
    idle() { return this.busy ? new Promise((r) => this.idleWaiters.push(r)) : Promise.resolve(); }
    // ---------------------------------------------------------- asking
    /** Asks one template question by its id ("sig.now", "deep:sig.now",
        "sim.slot.to:2"); "page:<id>" opens a page instead, "quiz:<chapter>"
        the word quiz. */
    async ask(nodeId, opts) {
      nodeId = String(nodeId || '').trim();
      if (!nodeId) return;
      opts = opts || {};
      if (nodeId.startsWith('page:')) { const [pg, q] = nodeId.slice(5).split('?'); App.go(pg, q ? Object.fromEntries(new URLSearchParams(q)) : null); return; }
      if (nodeId.startsWith('quiz:')) { App.quiz.play({ cat: nodeId.slice(5) }); return; }
      this.started = true;
      await this.idle();
      this.retireConfirms();
      await this.stream('/api/ai/chat', { conversationId: this.convId, nodeId, mode: opts.mode || this.mode }, opts);
    }
    send(nodeId, opts) { return this.ask(nodeId, opts); }
    async answerConfirm(c, approve) {
      await this.idle();
      this.pendingConfirms = this.pendingConfirms.filter((x) => !x.classList.contains('done'));
      await this.stream('/api/ai/confirm', { conversationId: this.convId, confirmId: c.id, approve }, {});
    }
    async stream(path, body, opts) {
      this.setBusy(true);
      const ctrl = new AbortController();
      this.abort = ctrl;
      let turn = null, gotKeys = false;
      this.anchor = null;
      const newTurn = (engine) => { turn = new Turn(this, engine); this.log.appendChild(turn.el); if (!this.anchor) this.anchor = turn.el; this.follow(); return turn; };
      const ensure = (engine) => (turn && !turn.done ? turn : newTurn(engine));
      try {
        await streamPost(path, body, (ev, d) => {
          if (ev === 'end') { this.setConv(d.conversationId); return; }
          if (ev !== 'chat') return;
          this.setConv(d.conversationId);
          switch (d.type) {
            case 'user': if (!opts.quiet) { const u = this.addUser(d.text); if (!this.anchor) this.anchor = u; } break;
            case 'discover': this.discovered(d); break;
            case 'start':
              if (turn && !turn.done && turn.hasContent()) { turn.finish(); newTurn(d.engine); }
              else ensure(d.engine).setEngine(d.engine);
              break;
            case 'delta': ensure(d.engine).appendText(d.text); break;
            case 'tool': ensure(d.engine).tool(d); break;
            case 'confirm': if (d.confirm) ensure(d.engine).confirm(d.confirm); break;
            case 'options': gotKeys = true; this.renderKeys(d.options || []); break;
            case 'notice':
            case 'error':
              if (turn && !turn.done) { if (turn.hasContent()) turn.finish(); else turn.remove(); }
              turn = null;
              this.addNotice(d.text, d.type === 'error');
              break;
            case 'done': if (turn) turn.finish(); break;
            default: break;
          }
          this.follow();
        }, ctrl.signal);
      } catch (e) {
        if (turn && !turn.done) { if (turn.hasContent()) turn.finish(); else turn.remove(); }
        if (e && e.name === 'AbortError') this.addNotice(L('Answer stopped.', 'Jawaban dihentikan.'), false);
        else this.addNotice(App.errorText(e), true);
      } finally {
        if (turn && !turn.done) turn.finish();
        this.abort = null;
        this.setBusy(false);
        if (!gotKeys && !this.keysData.length) this.renderKeys(await this.rootKeys());
        this.follow();
      }
    }
    async reset() {
      if (this.busy && this.abort) this.abort.abort();
      await this.idle();
      const id = this.convId;
      this.convId = '';
      this.pendingConfirms = [];
      ss.del('fm350.conv');
      ss.del('fm350.chatKeys');
      if (id) post('/api/ai/reset', { conversationId: id }).catch(() => {});
      put(this.log);
      this.anchor = null;
      this.ask('root', { quiet: true });
    }
  }

  /** The question tree (labels follow the service language). */
  async function fetchTree() {
    try {
      const t = await api('/api/ai/tree');
      store.aiTree = t;
      if (t && t.progress && store.aiStatus) store.aiStatus.progress = t.progress;
      return t;
    } catch (e) { return null; }
  }

  App.ChatView = ChatView;
  App.fetchAITree = fetchTree;
  App.toolName = toolName;
})();
