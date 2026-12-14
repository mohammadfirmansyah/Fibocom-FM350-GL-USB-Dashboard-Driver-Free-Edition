'use strict';
/* Smart AI page: the question game (conversation + choice keyboard), the
   explorer map of every topic, first-run onboarding, insights and the engine
   status. */
(function () {
  const { h, put, icon, button, fmt, post, act, store, card, kv, L } = App;
  const GB = 1073741824;

  function onboarding(ctx, done) {
    let step = 0;
    const body = h('div.steps');
    const el = card({ title: L('Welcome!', 'Selamat datang!'), sub: L('Smart AI sets up the app with you — 4 short steps', 'Smart AI menyiapkan aplikasi bersama Anda — 4 langkah singkat'), icon: 'ai' }, body);
    const titles = [L('Modem & connection', 'Modem & koneksi'), L('Data plan', 'Paket data'), L('Notifications & tray icon', 'Notifikasi & ikon tray'), L('Claude (optional)', 'Claude (opsional)')];
    const next = () => { step++; render(); };

    function stepConn() {
      const s = store.snap || {};
      const rows = [];
      const ok = (t) => h('span.st.st-ok', icon('checkCircle', 'sm'), h('span.st-label', t));
      const warn = (t) => h('span.st.st-warn', icon('alert', 'sm'), h('span.st-label', t));
      const present = s.device && s.device.present;
      // a to-do list: each row says what is done or what to do next (the
      // top bar already shows the live state, so it is not repeated here)
      rows.push(present ? ok(L('Modem ready', 'Modem siap') + (s.modem && s.modem.model ? ' (' + s.modem.model + ')' : '')) : warn(L('Plug the FM350-GL into a USB port', 'Colokkan FM350-GL ke port USB')));
      if (present) {
        rows.push(s.sim && s.sim.ready ? ok(L('SIM ready', 'SIM siap') + (s.operator && s.operator.home ? ' · ' + s.operator.home : '')) : warn(L('Insert or unlock the SIM', 'Pasang atau buka kunci SIM') + (s.sim && s.sim.status ? ' (' + s.sim.status + ')' : '')));
        rows.push(s.state === 'connected' ? ok(L('Online', 'Online') + (s.signal && s.signal.tech ? ' · ' + s.signal.tech : '')) : warn(App.canConnect(s) ? L('Press Connect to go online', 'Tekan Sambungkan untuk online') : L('Wait for the modem to finish', 'Tunggu modem selesai')));
      }
      const actions = [];
      if (App.canConnect(s)) actions.push(button(L('Connect', 'Sambungkan'), { kind: 'primary', size: 'sm', icon: 'power', onClick: (e) => App.toggleConnection(e.currentTarget) }));
      if (s.state !== 'connected') actions.push(button(L('Ask Smart AI', 'Tanya Smart AI'), { size: 'sm', icon: 'ai', onClick: () => App.chat && App.chat.ask(present ? 'fix.noint' : 'fix.notfound') }));
      actions.push(button(s.state === 'connected' ? L('Next', 'Lanjut') : L('Skip for now', 'Lewati dulu'), { size: 'sm', kind: s.state === 'connected' ? 'primary' : '', onClick: next }));
      return [h('div.col', { style: 'gap:6px' }, rows),
        h('div.small.muted', L('The service connects the modem automatically every time Windows starts and restores the connection when it drops.', 'Layanan menyambungkan modem otomatis setiap Windows menyala dan memulihkan koneksi bila putus.')),
        h('div.row.wrap', actions)];
    }
    function stepPlan() {
      const plan = (store.config && store.config.plan) || {};
      const limit = h('input', { type: 'number', min: 0, step: 0.5, value: plan.limitBytes ? +(plan.limitBytes / GB).toFixed(2) : '', placeholder: L('e.g. 50', 'mis. 50') });
      const day = h('input', { type: 'number', min: 1, max: 28, value: plan.cycleStartDay || 1 });
      const actionSel = App.select([['notify', L('Notify only', 'Beri tahu saja')], ['disconnect', L('Disconnect', 'Putuskan koneksi')]], plan.action || 'notify');
      const save = button(L('Save & continue', 'Simpan & lanjut'), { kind: 'primary', size: 'sm', icon: 'check' });
      save.addEventListener('click', async () => {
        const gb = parseFloat(String(limit.value).replace(',', '.'));
        if (!(gb > 0)) { App.toast('warn', L('Enter your plan size', 'Isi kuota paket'), L('Enter the plan size in GB, or choose "No limit".', 'Masukkan besar kuota dalam GB, atau pilih "Tanpa batas".')); limit.focus(); return; }
        const d = Math.max(1, Math.min(28, parseInt(day.value, 10) || 1));
        const r = await App.saveConfig({ plan: { enabled: true, limitBytes: Math.round(gb * GB), period: 'monthly', cycleStartDay: d, action: actionSel.value, warnPercents: plan.warnPercents && plan.warnPercents.length ? plan.warnPercents : [80, 90] } }, save, L('Data plan saved', 'Paket data disimpan'));
        if (r) next();
      });
      return [
        h('div.small.muted', L('Enter your plan so usage is counted per cycle, with warnings at 80% and 90%.', 'Masukkan kuota paket Anda agar pemakaian dihitung per siklus, dengan peringatan 80% & 90%.')),
        h('div.form-grid', App.field(L('Data per month (GB)', 'Kuota per bulan (GB)'), limit), App.field(L('Cycle start day', 'Tanggal mulai siklus'), day), h('div.full', App.field(L('When the data runs out', 'Saat kuota habis'), actionSel))),
        h('div.row.wrap', save, button(L('No limit (count only)', 'Tanpa batas (hanya hitung)'), { size: 'sm', onClick: next })),
      ];
    }
    function stepNotify() {
      const n = (store.config && store.config.notify) || {};
      const rows = [
        ['connection', L('Connected / disconnected', 'Koneksi tersambung/terputus'), n.connection],
        ['sms', L('New SMS', 'SMS baru'), n.sms],
        ['quota', L('Data warnings', 'Peringatan kuota'), n.quota],
        ['recovery', L('Automatic recovery', 'Pemulihan koneksi otomatis'), n.recovery],
      ].map(([k, t, v]) => { const r = App.switchRow(t, null, v); r.dataset.key = k; return r; });
      let tray = null;
      if (App.native.has('fm350_trayAutostart')) {
        tray = App.switchRow(L('Tray icon when Windows starts', 'Ikon tray saat masuk Windows'), L('Status, quick menu and notifications next to the clock', 'Status, menu cepat dan notifikasi di samping jam'), true);
        App.native.call('fm350_trayAutostart', null).then((v) => { tray.input.checked = !!v; }).catch(() => {});
      }
      const save = button(L('Save & continue', 'Simpan & lanjut'), { kind: 'primary', size: 'sm', icon: 'check' });
      save.addEventListener('click', async () => {
        const notify = Object.assign({}, n);
        for (const r of rows) notify[r.dataset.key] = r.input.checked;
        const ok = await App.saveConfig({ notify }, save, null);
        if (tray) await App.native.call('fm350_trayAutostart', tray.input.checked).catch((e) => App.showError(e));
        if (ok) next();
      });
      return [h('div.col', { style: 'gap:2px' }, rows, tray), h('div.row.wrap', save)];
    }
    function stepClaude() {
      const st = store.aiStatus || {};
      const keyIn = h('input', { type: 'password', placeholder: st.cloudReady ? L('Key saved — type to replace it', 'Kunci tersimpan — isi untuk mengganti') : 'sk-ant-…', autocomplete: 'off', spellcheck: 'false' });
      const test = button(L('Test key', 'Uji kunci'), { size: 'sm', icon: 'shield' });
      const result = h('div.small');
      test.addEventListener('click', async () => {
        result.textContent = '';
        const r = await act(test, () => post('/api/ai/test', { apiKey: keyIn.value.trim() }), null);
        if (r.ok) { result.className = 'small good-ink'; result.textContent = r.data.message; }
      });
      const save = button(L('Save & finish', 'Simpan & selesai'), { kind: 'primary', size: 'sm', icon: 'check' });
      save.addEventListener('click', async () => {
        const k = keyIn.value.trim();
        // a key entered here is an opt-in: the cloud mode is switched on with it
        if (k) { const ok = await App.saveConfig({ ai: { apiKey: k, cloudEnabled: true } }, save, L('Claude API key saved — type your questions in the chat', 'Kunci API Claude disimpan — ketik pertanyaan Anda di obrolan')); if (!ok) return; }
        finish(save);
      });
      return [
        h('div.small.muted', L('Smart AI already works fully offline. Optionally, a Claude API key lets you type any question to Claude in the chat and adds a "Deeper answer from Claude" button to every answer; the app always offers the newest Claude models your account can use. Get a key: Claude Console (console.anthropic.com) → API Keys → create a key and paste it here. Modem and SIM identifiers and typed phone numbers are masked before anything is sent.',
          'Smart AI sudah bekerja penuh secara offline. Opsional: kunci API Claude memungkinkan Anda mengetik pertanyaan apa pun untuk Claude di obrolan dan menambahkan tombol "Jawaban lebih dalam dari Claude" di setiap jawaban; aplikasi selalu menawarkan model Claude terbaru yang bisa dipakai akun Anda. Cara mendapatkan kunci: Claude Console (console.anthropic.com) → API Keys → buat kunci, lalu tempel di sini. Identitas modem dan SIM serta nomor HP yang diketik disamarkan sebelum dikirim.')),
        st.cloudReady ? h('div.st.st-ok.small', icon('checkCircle', 'sm'), h('span.st-label', L('An API key is already saved', 'Kunci API sudah tersimpan'))) : null,
        App.field(L('Claude API key', 'Kunci API Claude'), keyIn), result,
        h('div.row.wrap', save, test, button(L('Skip', 'Lewati'), { size: 'sm', onClick: () => finish(null) }),
          button(L('Open Claude Console', 'Buka Claude Console'), { size: 'sm', kind: 'ghost', icon: 'external', onClick: () => App.openExternal('https://console.anthropic.com/settings/keys') })),
      ];
    }
    async function finish(btn) {
      const ok = await App.saveConfig({ setupDone: true }, btn, null);
      if (ok) {
        App.toast('success', L('Setup complete', 'Penyiapan selesai'), L('The app is ready. Smart AI is always one click away.', 'Aplikasi siap dipakai. Smart AI selalu siap satu klik.'));
        done();
      }
    }
    function render() {
      const fns = [stepConn, stepPlan, stepNotify, stepClaude];
      put(body, titles.map((t, i) => h('div.step' + (i < step ? '.done' : i === step ? '.current' : ''),
        h('span.num', i < step ? icon('check', 'sm') : String(i + 1)),
        h('div.s-body', h('div.s-title', t), i === step ? fns[i]() : null))));
    }
    render();
    ctx.on('snap', () => { if (step === 0) { const f = document.activeElement; if (!body.contains(f) || f.tagName === 'BODY') render(); } });
    return el;
  }

  /** Explorer map: every branch of the question tree with its discovery. */
  function explorer(ctx) {
    // the total discovery count lives in the conversation header; the map
    // shows it per branch
    const body = h('div.explorer-map');
    const el = card({ title: L('Explorer map', 'Peta penjelajah'), sub: L('Every topic Smart AI can answer, branch by branch. Click one to ask it.', 'Semua topik yang bisa dijawab Smart AI, per cabang. Klik untuk menanyakannya.'), icon: 'radar', cls: 'explorer-card' }, body);
    const open = new Set();
    let tree = null;
    function chipsOf(node, depth, out) {
      for (const c of node.children || []) {
        if (c.param) continue;
        const b = h('button.topic' + (c.visited ? '.seen' : '') + (c.kind === 'menu' ? '.menu' : ''), { type: 'button', title: c.visited ? L('Discovered', 'Sudah dijelajahi') : L('Not discovered yet', 'Belum dijelajahi') },
          c.icon ? h('span.k-ic', { 'aria-hidden': 'true' }, c.icon) : null, h('span', c.label), c.visited ? icon('check', 'sm') : h('span.k-new', L('NEW', 'BARU')));
        b.style.marginLeft = depth ? depth * 10 + 'px' : '';
        b.addEventListener('click', () => { if (App.chat) App.chat.ask(c.id); });
        out.push(b);
        if (c.children && c.children.length) chipsOf(c, depth + 1, out);
      }
      return out;
    }
    function render() {
      if (!tree) { put(body, h('div.skeleton-list', { 'aria-hidden': 'true' }, h('i'), h('i'), h('i'), h('i'))); return; }
      put(body, (tree.root.children || []).map((br) => {
        const pct = br.total ? (br.discovered / br.total) * 100 : 0;
        const d = h('details.branch', { open: open.has(br.id) },
          h('summary', br.icon ? h('span.k-ic', { 'aria-hidden': 'true' }, br.icon) : null, h('span.grow', br.label),
            h('span.br-num' + (br.discovered >= br.total ? '.done' : ''), `${br.discovered}/${br.total}`),
            h('span.br-bar', h('i', { style: { width: pct + '%' } }))),
          h('div.topics', button(br.label, { size: 'sm', kind: 'ghost', icon: 'chevronRight', onClick: () => App.chat && App.chat.ask(br.id) }), chipsOf(br, 0, [])));
        d.addEventListener('toggle', () => { if (d.open) open.add(br.id); else open.delete(br.id); });
        return d;
      }));
    }
    let t = null;
    async function load() {
      const v = await App.fetchAITree();
      if (!ctx.alive) return;
      if (v) { tree = v; render(); }
    }
    render();
    load();
    ctx.on('aiProgress', () => { clearTimeout(t); t = setTimeout(load, 600); });
    return el;
  }

  App.page('ai', {
    title: 'Smart AI',
    mount(el, ctx) {
      const chatCard = h('section.card.chat-card', { 'aria-label': L('Smart AI conversation', 'Percakapan Smart AI') });
      const side = h('div.ai-side');
      el.appendChild(h('div.ai-page', chatCard, side));
      if (App.chat) {
        chatCard.appendChild(App.chat.el);
        App.chat.setCompact(false);
        App.chat.scrollToEnd(true);
        App.chat.focus();
      }
      const cfg = store.config || {};
      const welcome = ctx.params.get('welcome') === '1' || !cfg.setupDone;
      if (welcome && !cfg.setupDone) {
        const ob = onboarding(ctx, () => { ob.remove(); history.replaceState(null, '', location.pathname + '#/ai'); });
        side.appendChild(ob);
      }

      // engine status
      const engBody = h('div');
      const engCard = card({ title: L('Smart AI engine', 'Mesin Smart AI'), icon: 'cpu' }, engBody);
      function renderEngine() {
        const st = store.aiStatus || {};
        const effort = { low: L('Low', 'Rendah'), medium: L('Medium', 'Sedang'), high: L('High', 'Tinggi'), xhigh: L('Very high', 'Sangat tinggi'), max: L('Maximum', 'Maksimal') };
        const rows = [
          [L('Local engine (offline)', 'Mesin lokal (offline)'), h('span.st.st-ok', icon('checkCircle', 'sm'), h('span.st-label', L('Always on — answers every question button', 'Selalu aktif — menjawab setiap tombol pertanyaan')))],
          ['Claude (cloud)', st.cloudReady
            ? (st.enabled === false ? h('span.st.st-info', icon('info', 'sm'), h('span.st-label', L('Key saved, Claude switched off', 'Kunci ada, Claude dimatikan')))
              : h('span.st.st-ok', icon('checkCircle', 'sm'), h('span.st-label', (st.cloudEnabled ? L('Answers every question · ', 'Menjawab setiap pertanyaan · ') : L('"Deeper answer" button · ', 'Tombol "jawaban lebih dalam" · ')) + st.model)))
            : h('span.muted', L('Not set up (optional)', 'Belum diatur (opsional)'))],
        ];
        if (st.cloudReady) rows.push([L('Thinking effort', 'Upaya berpikir'), effort[st.effort] || st.effort]);
        if (st.cloudReady && st.serverSideFallbacks) rows.push([L('Model fallback', 'Cadangan model'), L('On (server-side fallback)', 'Aktif (server-side fallback)')]);
        if (st.lastError) rows.push([L('Last error', 'Galat terakhir'), h('span.crit-ink', st.lastError)]);
        put(engBody, kv(rows), h('div.card-foot', button(st.cloudReady ? L('Smart AI settings', 'Pengaturan Smart AI') : L('Add a Claude key', 'Tambahkan kunci Claude'), { size: 'sm', icon: 'settings', onClick: () => App.go('settings', { section: 'ai' }) })));
      }

      // insights
      const insBody = h('div');
      const insCard = card({ title: L('Smart AI observations', 'Pengamatan Smart AI'), icon: 'ai' }, insBody);
      function renderInsights() {
        const list = store.insights || [];
        put(insBody, list.length ? list.map((it) => h('div.insight',
          h('span.st.' + (it.level === 'warn' ? 'st-warn' : 'st-info'), icon(it.level === 'warn' ? 'alert' : it.level === 'tip' ? 'star' : 'info')),
          h('div.i-body', h('div.i-title', it.title), h('div.i-text', it.text), h('div.muted.small', fmt.rel(it.created))),
          it.node ? button(L('Ask', 'Tanya'), { size: 'sm', icon: 'ai', onClick: () => App.chat && App.chat.ask(it.node) }) : null))
          : App.empty(L('Nothing needs attention right now.', 'Tidak ada yang perlu diperhatikan saat ini.'), 'checkCircle'));
      }
      side.append(explorer(ctx), insCard, engCard);
      renderEngine();
      renderInsights();
      ctx.on('aiStatus', renderEngine);
      ctx.on('insights', renderInsights);
      App.refreshAIStatus();
    },
    params() {
      if (App.chat) App.chat.focus();
    },
  });
})();
