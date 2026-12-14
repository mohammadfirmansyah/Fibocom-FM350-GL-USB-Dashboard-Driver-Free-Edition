'use strict';
/* Settings: every section saves only its own keys (merge patch), secrets
   are write-only (empty = unchanged, explicit clear flags), and the service
   applies network changes to the modem and to Windows immediately. */
(function () {
  const { h, put, icon, button, fmt, api, post, act, store, card, kv, field, select, switchRow, L } = App;

  const SECTIONS = () => [
    { id: 'connection', label: L('Connection & APN', 'Koneksi & APN'), icon: 'power' },
    { id: 'network', label: L('Windows network', 'Jaringan Windows'), icon: 'monitor' },
    { id: 'watchdog', label: L('Watchdog & recovery', 'Pemantau & pemulihan'), icon: 'shield' },
    { id: 'notify', label: L('Notifications & tray', 'Notifikasi & tray'), icon: 'bell' },
    { id: 'schedules', label: L('Schedules', 'Jadwal'), icon: 'clock' },
    { id: 'ai', label: 'Smart AI', icon: 'ai' },
    { id: 'sim', label: 'SIM', icon: 'sim' },
    { id: 'sms', label: 'SMS', icon: 'sms' },
    { id: 'appearance', label: L('Language & theme', 'Bahasa & tema'), icon: 'moon' },
    { id: 'advanced', label: L('Advanced', 'Lanjutan'), icon: 'wrench' },
    { id: 'app', label: L('App', 'Aplikasi'), icon: 'info' },
  ];
  const SECTION_IDS = ['connection', 'network', 'watchdog', 'notify', 'schedules', 'ai', 'sim', 'sms', 'appearance', 'advanced', 'app'];
  const MODEL_DEFAULT = 'claude-opus-5-5';
  const MODELS = () => [
    ['claude-opus-5-5', L('Claude Opus 5.5 (recommended)', 'Claude Opus 5.5 (disarankan)')],
    ['claude-sonnet-5-5', L('Claude Sonnet 5.5 (cheaper)', 'Claude Sonnet 5.5 (lebih hemat)')],
    ['claude-haiku-5-5', L('Claude Haiku 5.5 (fastest)', 'Claude Haiku 5.5 (paling cepat)')],
    ['claude-fable-5-2', 'Claude Fable 5.2'],
  ];
  const EFFORTS = () => [
    ['low', L('Low — fast & cheap', 'Rendah — cepat & hemat')], ['medium', L('Medium (default)', 'Sedang (bawaan)')],
    ['high', L('High', 'Tinggi')], ['xhigh', L('Very high', 'Sangat tinggi')], ['max', L('Maximum — most thorough', 'Maksimal — paling teliti')],
  ];
  // schedule actions (the same list and names as the service)
  const ACTIONS = () => [
    ['reconnect', L('Reconnect', 'Sambung ulang')],
    ['connect', L('Connect', 'Hubungkan')],
    ['disconnect', L('Disconnect', 'Putuskan')],
    ['airplane_on', L('Airplane mode on', 'Mode pesawat aktif')],
    ['airplane_off', L('Airplane mode off', 'Mode pesawat mati')],
    ['restart_radio', L('Restart radio', 'Mulai ulang radio')],
    ['reboot_modem', L('Reboot modem', 'Mulai ulang modem')],
    ['speedtest', L('Quick speed test', 'Uji kecepatan cepat')],
    ['operator_query', L('Check balance via operator', 'Cek pulsa lewat operator')],
    ['sync_clock', L('Sync modem clock', 'Sinkronkan jam modem')],
  ];
  // actions that drop the connection or reset the modem ask before "Run now"
  const DISRUPTIVE = new Set(['disconnect', 'reconnect', 'airplane_on', 'restart_radio', 'reboot_modem']);
  const MAX_SCHEDULES = 24;
  const WEEK = [1, 2, 3, 4, 5, 6, 0]; // Monday first
  const IPV4 = /^(25[0-5]|2[0-4]\d|1?\d?\d)(\.(25[0-5]|2[0-4]\d|1?\d?\d)){3}$/;
  const CLOCK = /^([01]\d|2[0-3]):[0-5]\d$/;

  /** Splits "1.1.1.1, 8.8.8.8 9.9.9.9" into a clean list. */
  const list = (s) => String(s || '').split(/[\s,;]+/).map((x) => x.trim()).filter(Boolean);
  const num = (attrs) => h('input', Object.assign({ type: 'number', inputmode: 'numeric' }, attrs));
  const actionName = (a) => (ACTIONS().find((x) => x[0] === a) || [a, a])[1];

  /** Form footer: Save (+ optional extra buttons), disabled until changed. */
  function saveBar(onSave, extra) {
    const btn = button(L('Save', 'Simpan'), { kind: 'primary', icon: 'check', disabled: true });
    btn.addEventListener('click', () => onSave(btn));
    return { btn, el: h('div.card-foot', btn, extra || null), dirty(on) { btn.disabled = !on; } };
  }
  function errorLine() { return h('div.err-text', { hidden: true, role: 'alert' }); }
  function showErr(el, msg) { el.textContent = msg || ''; el.hidden = !msg; return !msg; }

  /** Co-pilot notes beside each section: why the settings matter, with
      the Smart AI lessons that go deeper (information topics only). */
  const NOTES = () => ({
    connection: {
      tips: [
        L('Auto-connect starts the data session when Windows starts and whenever the modem is plugged in, so you never have to press Connect.', 'Sambung otomatis memulai sesi data saat Windows menyala dan setiap modem dicolokkan, jadi Anda tidak perlu menekan Sambungkan.'),
        L('The APN is the name of the operator\'s internet gateway. Automatic picks it from the SIM\'s operator; type one only for special or corporate plans.', 'APN adalah nama gerbang internet operator. Otomatis memilihnya dari operator SIM; isi manual hanya untuk paket khusus atau korporat.'),
        L('Data on other operators\' networks (roaming) can be expensive — keep it off unless you travel.', 'Data di jaringan operator lain (roaming) bisa mahal — biarkan mati kecuali sedang bepergian.'),
      ],
      ask: [['learn.apn', L('What is an APN?', 'Apa itu APN?')], ['conn.auto', L('How auto-connect works', 'Cara kerja sambung otomatis')]],
    },
    network: {
      tips: [
        L('DNS turns names like example.com into addresses. The operator\'s DNS is closest; a public DNS can answer faster or get around a broken one.', 'DNS mengubah nama seperti example.com menjadi alamat. DNS operator paling dekat; DNS publik bisa menjawab lebih cepat atau melewati DNS yang bermasalah.'),
        L('Route priority decides which adapter Windows uses first when Wi-Fi or Ethernet is connected too.', 'Prioritas rute menentukan adaptor yang dipakai Windows lebih dulu bila Wi-Fi atau Ethernet juga tersambung.'),
        L('MTU is the largest packet size. Keep the default; lower it (e.g. 1400) only when some sites stall while loading.', 'MTU adalah ukuran paket jaringan terbesar. Biarkan bawaan; turunkan (mis. 1400) hanya bila beberapa situs macet saat dimuat.'),
      ],
      ask: [['net.dns', L('Which DNS is best?', 'DNS mana yang terbaik?')], ['conn.route', L('Modem or Wi-Fi first?', 'Modem atau Wi-Fi dulu?')]],
    },
    watchdog: {
      tips: [
        L('The watchdog checks the internet at the interval you set. When checks fail it repairs step by step: reactivate the data context, register again, restart the radio and, if you allow it, reset the USB device.', 'Pemantau memeriksa internet sesuai interval yang Anda atur. Bila gagal, ia memperbaiki bertahap: aktifkan ulang konteks data, daftar ulang, restart radio dan, bila diizinkan, reset perangkat USB.'),
        L('A shorter interval notices a drop sooner; each check costs only a few bytes.', 'Interval lebih pendek lebih cepat menyadari putus; tiap pemeriksaan hanya memakai beberapa byte.'),
      ],
      ask: [['fix.drops', L('Why does it keep dropping?', 'Kenapa sering putus?')], ['conn.history', L('Connection history', 'Riwayat koneksi')]],
    },
    notify: {
      tips: [
        L('Notifications appear as Windows toasts; the tray icon shows the state next to the clock and opens a quick menu.', 'Notifikasi muncul sebagai toast Windows; ikon tray menampilkan status di samping jam dan membuka menu cepat.'),
        L('Switching a notification off hides only the pop-up: the event is still recorded in the history.', 'Mematikan notifikasi hanya menyembunyikan pop-up: peristiwanya tetap tercatat di riwayat.'),
      ],
      ask: [['app.service', L('What does the service do?', 'Apa tugas layanan?')]],
    },
    schedules: {
      tips: [
        L('A schedule runs an action at set times even when the dashboard is closed — e.g. reconnect at 03:00 for a fresh session, or a quick speed test every morning.', 'Jadwal menjalankan tindakan pada waktu tertentu meski dasbor ditutup — mis. sambung ulang pukul 03.00 untuk sesi baru, atau uji kecepatan singkat tiap pagi.'),
        L('Actions that drop the connection ask before "Run now".', 'Tindakan yang memutus koneksi meminta konfirmasi sebelum "Jalankan sekarang".'),
      ],
      ask: [['net.schedule', L('Ideas for schedules', 'Ide jadwal')]],
    },
    ai: {
      tips: [
        L('The built-in Smart AI works offline from live modem data — free, with no account.', 'Smart AI bawaan bekerja offline dari data modem langsung — gratis, tanpa akun.'),
        L('A Claude API key is optional and adds deeper answers. The IMEI, ICCID, IMSI and phone number are masked before anything is sent.', 'Kunci API Claude bersifat opsional dan menambah jawaban yang lebih dalam. IMEI, ICCID, IMSI dan nomor HP disamarkan sebelum apa pun dikirim.'),
      ],
      ask: [['app.claude', L('What does Claude add?', 'Apa tambahan dari Claude?')], ['app.privacy', L('What stays private?', 'Apa yang tetap privat?')]],
    },
    sim: {
      tips: [
        L('The PIN protects the SIM if the modem is lost. Three wrong PINs lock it; then only the PUK from the operator opens it.', 'PIN melindungi SIM bila modem hilang. Tiga kali PIN salah menguncinya; setelah itu hanya PUK dari operator yang bisa membukanya.'),
        L('Each slot is identified by the card it holds — a removable eSIM card is still a card.', 'Setiap slot dikenali dari kartu yang dipegangnya — kartu eSIM yang bisa dilepas tetap terhitung kartu.'),
      ],
      ask: [['sim.pin', L('PIN and PUK explained', 'Penjelasan PIN dan PUK')], ['sim.slot.kinds', L('How slots are identified', 'Cara slot dikenali')]],
    },
    sms: {
      tips: [
        L('The modem holds only a few dozen messages, so the app archives them and frees the modem memory.', 'Modem hanya menampung beberapa puluh pesan, jadi aplikasi mengarsipkannya dan mengosongkan memori modem.'),
        L('Where the network carries no USSD, the operator\'s SMS services still check balance and quota.', 'Bila jaringan tidak membawa USSD, layanan SMS operator tetap bisa mengecek pulsa dan kuota.'),
      ],
      ask: [['msg.storage', L('Where are my messages?', 'Di mana pesan saya?')], ['msg.balance', L('Check balance', 'Cek pulsa')]],
    },
    appearance: {
      tips: [
        L('The language changes every text, including Smart AI answers, the tray menu and notifications.', 'Bahasa mengubah semua teks, termasuk jawaban Smart AI, menu tray dan notifikasi.'),
        L('The window draws its animations on the graphics card; laptops with two GPUs use the faster one by default.', 'Jendela menggambar animasinya di kartu grafis; laptop dengan dua GPU memakai yang lebih cepat secara bawaan.'),
      ],
      ask: [['app.lang', L('Change the language', 'Ganti bahasa')], ['app.gpu', L('Which graphics card?', 'Kartu grafis mana?')]],
    },
    advanced: {
      tips: [
        L('These options change how the service finds and talks to the modem; the defaults fit the FM350-GL.', 'Opsi ini mengubah cara layanan menemukan dan berbicara dengan modem; nilai bawaan cocok untuk FM350-GL.'),
        L('If something stops working after a change, the Diagnostics zone shows what is wrong and how to fix it.', 'Bila ada yang berhenti bekerja setelah diubah, zona Diagnostik menunjukkan masalahnya dan cara memperbaikinya.'),
      ],
      ask: [['app.limits', L('What the app cannot do', 'Yang tidak bisa dilakukan aplikasi')]],
    },
    app: {
      tips: [
        L('To update, replace the exe with the new one: settings, history and the archive stay in the data folder.', 'Untuk memperbarui, ganti exe dengan yang baru: pengaturan, riwayat dan arsip tetap di folder data.'),
        L('The exe is neither packed nor obfuscated. If an antivirus flags it, report it to the vendor as a false positive.', 'Exe ini tidak dikemas (packed) maupun dikaburkan (obfuscated). Bila antivirus menandainya, laporkan ke vendor sebagai positif palsu.'),
      ],
      ask: [['app.update', L('How to update', 'Cara memperbarui')], ['app.av', L('Antivirus warnings', 'Peringatan antivirus')]],
    },
  });

  // ---------------------------------------------------------------- graphics
  /** The adapter WebGL reports: the one Chromium draws this page with. */
  function webglRenderer() {
    try {
      const cv = document.createElement('canvas');
      const gl = cv.getContext('webgl2') || cv.getContext('webgl');
      if (!gl) return '';
      const ext = gl.getExtension('WEBGL_debug_renderer_info');
      const r = String((ext ? gl.getParameter(ext.UNMASKED_RENDERER_WEBGL) : gl.getParameter(gl.RENDERER)) || '');
      const lose = gl.getExtension('WEBGL_lose_context');
      if (lose) lose.loseContext();
      // "ANGLE (Intel, Intel(R) UHD Graphics 620 (0x00005917) Direct3D11 vs_5_0 ps_5_0, D3D11)"
      const m = /^ANGLE \((.+?), (.+?)(?: \(0x[0-9A-Fa-f]+\))?(?: Direct3D[^,]*)?, ([^,]+)\)$/.exec(r);
      return m ? m[2].trim() : r;
    } catch (e) { return ''; }
  }
  const gpuKey = (s) => String(s || '').toLowerCase().replace(/\((r|tm)\)/g, '').replace(/[^a-z0-9]+/g, ' ').trim();
  /** Which graphics adapter draws the window: the fastest by default. */
  function graphicsCard() {
    const body = h('div.col.g12', h('div.row.muted', App.spinner(), L('Reading the graphics adapters…', 'Membaca adaptor grafis…')));
    const now = webglRenderer();
    const nowKey = gpuKey(now);
    const render = (g) => {
      const many = g.adapters.length > 1;
      const seg = App.seg([['high', L('Fastest', 'Tercepat')], ['power', L('Power saving', 'Hemat daya')], ['system', L('Follow Windows', 'Ikuti Windows')]], g.mode, async (v) => {
        try { render(await App.native.call('fm350_setGPU', v)); } catch (e) { App.showError(e, L('Graphics choice not saved', 'Pilihan grafis tidak disimpan')); }
      }, L('Graphics adapter', 'Adaptor grafis'));
      if (!many || g.custom) for (const b of seg.querySelectorAll('button')) b.disabled = true;
      const list = h('div.gpu-list', g.adapters.map((a) => {
        const using = !!nowKey && gpuKey(a.name) === nowKey;
        return h('div.gpu' + (using ? '.on' : ''),
          h('span.gpu-ic', { 'aria-hidden': 'true' }, icon('cpu', 'sm')),
          h('div.gpu-txt', h('div.gpu-name', a.name), h('div.gpu-sub', [a.vendor, a.vramMB ? fmt.bytes(a.vramMB * 1048576) + ' VRAM' : L('shared memory', 'memori bersama')].join(' · '))),
          h('div.gpu-tags',
            using ? App.pill('good', L('Drawing now', 'Sedang dipakai')) : null,
            a.fast ? App.pill('info', L('Fastest', 'Tercepat')) : null,
            a.saver ? App.pill('idle', L('Power saving', 'Hemat daya')) : null));
      }));
      const pending = many && !g.custom && g.mode !== g.started;
      put(body,
        h('div.field', h('div.field-label', L('Draw the window with', 'Gambar jendela dengan')), seg,
          h('div.hint', !many ? L('This PC has one graphics adapter, so it is always the one used.', 'PC ini punya satu adaptor grafis, jadi selalu itu yang dipakai.')
            : g.custom ? L('Set on this PC by the WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS variable, which wins.', 'Disetel di PC ini oleh variabel WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS, yang lebih diutamakan.')
              : L('The fastest adapter keeps the animations smooth; power saving helps the battery. Only this app is affected.', 'Adaptor tercepat menjaga animasi tetap mulus; hemat daya membantu baterai. Hanya aplikasi ini yang terpengaruh.'))),
        g.adapters.length ? list : h('p.muted', g.error ? App.errorText(g.error) : L('Windows reported no graphics adapter.', 'Windows tidak melaporkan adaptor grafis.')),
        pending ? h('div.banner.info', icon('info'), h('div.grow', L('The new choice applies when the window opens again.', 'Pilihan baru berlaku saat jendela dibuka lagi.')),
          button(L('Restart the window', 'Mulai ulang jendela'), { size: 'sm', kind: 'primary', icon: 'refresh', onClick: (e) => act(e.currentTarget, () => App.native.call('fm350_restart', 'settings?section=appearance'), null, L('The window did not restart', 'Jendela tidak dimulai ulang')) })) : null);
    };
    if (App.native.has('fm350_gpu')) {
      App.native.call('fm350_gpu').then(render).catch((e) => put(body, h('p.muted', App.errorText(e))));
    } else {
      put(body, kv([[L('Drawing now', 'Sedang dipakai'), now || '–']]),
        h('p.muted.small', L('In a web browser, the browser chooses the graphics adapter. The app window uses the fastest one by default.', 'Di browser web, browser yang memilih adaptor grafis. Jendela aplikasi memakai yang tercepat secara bawaan.')));
    }
    return card({ title: L('Graphics', 'Grafis'), icon: 'cpu', sub: L('The adapter that draws this window', 'Adaptor yang menggambar jendela ini') }, body);
  }

  App.page('settings', {
    title: () => L('Settings', 'Pengaturan'),
    mount(el, ctx) {
      // section tabs stay on one row: full labels, then icons only (the
      // active one keeps its label), then the last ones fold into "More"
      const nav = h('nav.settings-nav', { 'aria-label': L('Settings sections', 'Bagian pengaturan') });
      const navTrack = h('div.snav-track');
      const moreBtn = h('button.snav-more', { type: 'button', hidden: true, 'aria-haspopup': 'menu', 'aria-expanded': 'false', title: L('More sections', 'Bagian lainnya') },
        icon('list', 'sm'), h('span.sn-label', L('More', 'Lainnya')));
      const moreMenu = h('div.more-menu', { role: 'menu', hidden: true, 'aria-label': L('More sections', 'Bagian lainnya') });
      nav.append(navTrack, moreBtn, moreMenu);
      const body = h('div.settings-body');
      const notes = h('aside.settings-notes', { 'aria-label': L('Co-pilot notes', 'Catatan kopilot') });
      el.append(h('div.settings', nav, h('div.settings-split', body, notes)));
      let section = SECTION_IDS.includes(ctx.params.get('section')) ? ctx.params.get('section') : 'connection';
      const navBtns = {};
      for (const s of SECTIONS()) {
        const b = h('button', { type: 'button', title: s.label, 'aria-label': s.label, 'aria-current': s.id === section ? 'page' : null }, icon(s.icon, 'sm'), h('span.sn-label', s.label));
        b._sec = s;
        b.addEventListener('click', () => show(s.id, true));
        navBtns[s.id] = b;
        navTrack.appendChild(b);
      }
      let folded = [];
      function setMenu(open, focusFirst) {
        open = !!open && folded.length > 0;
        moreMenu.hidden = !open;
        moreBtn.setAttribute('aria-expanded', String(open));
        moreBtn.classList.toggle('open', open);
        if (open && focusFirst) { const f = moreMenu.querySelector('button'); if (f) f.focus(); }
      }
      function fitNav() {
        if (!nav.isConnected || !nav.clientWidth) return;
        const btns = Object.values(navBtns);
        const over = () => navTrack.scrollWidth > navTrack.clientWidth + 1;
        nav.classList.remove('compact');
        for (const b of btns) b.hidden = false;
        moreBtn.hidden = true;
        if (over()) nav.classList.add('compact');
        folded = [];
        if (over()) {
          moreBtn.hidden = false;
          for (let i = btns.length - 1; i >= 0 && over(); i--) {
            if (btns[i].hasAttribute('aria-current')) continue;
            btns[i].hidden = true;
            folded.unshift(btns[i]);
          }
        }
        put(moreMenu, folded.map((b) => {
          const it = h('button.more-item', { type: 'button', role: 'menuitem', tabindex: '-1' }, icon(b._sec.icon), h('span.grow', b._sec.label));
          it.addEventListener('click', () => { setMenu(false); show(b._sec.id, true); moreBtn.focus(); });
          return it;
        }));
        if (!folded.length) setMenu(false);
      }
      moreBtn.addEventListener('click', (e) => { e.stopPropagation(); setMenu(moreMenu.hidden, e.detail === 0); });
      moreMenu.addEventListener('keydown', (e) => {
        const items = [...moreMenu.querySelectorAll('button')];
        const i = items.indexOf(document.activeElement);
        if (e.key === 'ArrowDown') { e.preventDefault(); (items[i + 1] || items[0]).focus(); }
        if (e.key === 'ArrowUp') { e.preventDefault(); (items[i - 1] || items[items.length - 1]).focus(); }
        if (e.key === 'Escape') { e.stopPropagation(); setMenu(false); moreBtn.focus(); }
        if (e.key === 'Tab') setMenu(false);
      });
      const onDoc = (e) => { if (!nav.contains(e.target)) setMenu(false); };
      document.addEventListener('click', onDoc);
      let fitRaf = 0;
      const ro = new ResizeObserver(() => { cancelAnimationFrame(fitRaf); fitRaf = requestAnimationFrame(fitNav); });
      ro.observe(nav);
      ctx.onDestroy(() => { ro.disconnect(); cancelAnimationFrame(fitRaf); document.removeEventListener('click', onDoc); });
      if (document.fonts && document.fonts.ready) document.fonts.ready.then(() => { if (ctx.alive) fitNav(); });
      function renderNotes() {
        const n = NOTES()[section];
        notes.hidden = !n;
        if (!n) return;
        put(notes,
          h('div.sn-head', h('span.ai-orb', icon('ai', 'sm')), h('div', h('div.sn-kicker', L('Co-pilot notes', 'Catatan kopilot')), h('div.sn-sub', L('Why these settings matter', 'Mengapa setelan ini penting')))),
          h('ul.sn-list', n.tips.map((t) => h('li', t))),
          h('div.sn-acts', n.ask.map(([node, label]) => button(label, { size: 'sm', kind: 'learn', icon: 'ai', onClick: () => App.askAI(node) }))));
      }
      let cleanup = [];
      function show(id, push) {
        section = id;
        for (const k in navBtns) { if (k === id) navBtns[k].setAttribute('aria-current', 'page'); else navBtns[k].removeAttribute('aria-current'); }
        if (push) history.replaceState(null, '', '#/settings?section=' + id);
        fitNav();
        render();
        if (push && window.matchMedia('(max-width: 900px)').matches) body.scrollIntoView({ block: 'start' });
      }
      ctx.show = show;
      function render() {
        for (const f of cleanup) { try { f(); } catch (e) { /* ignore */ } }
        cleanup = [];
        renderNotes();
        const c = store.config;
        if (!c) { put(body, h('div.row.muted', App.spinner(), L('Loading the settings…', 'Memuat pengaturan…'))); return; }
        const fn = RENDER[section];
        put(body, fn(c, (f) => cleanup.push(f)));
        // the active tab already names the section: a card with the same
        // title keeps only its subtitle (or no header at all)
        const label = (SECTIONS().find((x) => x.id === section) || {}).label;
        for (const t of body.querySelectorAll('.card-title')) {
          if (t.textContent !== label) continue;
          t.hidden = true;
          const head = t.closest('.card-head');
          if (head && !head.querySelector('.card-sub') && !head.querySelector('.row')) head.hidden = true;
        }
        const first = body.querySelector('.card');
        if (first) first.scrollTop = 0;
      }
      // Re-render only when the config changed elsewhere (tray, Smart AI,
      // other window) and the visible form has no unsaved edits.
      ctx.on('config', () => { if (!body.querySelector('[data-dirty="1"]')) render(); });
      ctx.onDestroy(() => { for (const f of cleanup) { try { f(); } catch (e) { /* ignore */ } } });
      render();
    },
    params(p, ctx) {
      const s = p.get('section');
      if (s && SECTION_IDS.includes(s) && ctx.show) ctx.show(s, false);
    },
  });

  /** Tracks edits on a form: marks it dirty and enables the save button. */
  function track(form, bar) {
    const mark = () => { form.dataset.dirty = '1'; bar.dirty(true); };
    form.addEventListener('input', mark);
    form.addEventListener('change', mark);
    return () => { delete form.dataset.dirty; bar.dirty(false); };
  }

  const RENDER = {
    // ------------------------------------------------------------ connection
    connection(c) {
      const s = store.snap || {};
      const op = s.operator || {};
      const auto = h('input', { type: 'radio', name: 'apnmode', value: 'auto', checked: !c.apn });
      const manual = h('input', { type: 'radio', name: 'apnmode', value: 'manual', checked: !!c.apn });
      const apn = h('input', { type: 'text', value: c.apn || '', placeholder: op.apn || 'internet', maxlength: 100, autocomplete: 'off', spellcheck: 'false' });
      const user = h('input', { type: 'text', value: c.apnUser || '', autocomplete: 'off', spellcheck: 'false' });
      const pass = h('input', { type: 'password', value: '', placeholder: c.apnPasswordSet ? L('•••••• (saved — leave empty to keep it)', '•••••• (tersimpan — kosongkan agar tidak berubah)') : '', autocomplete: 'new-password' });
      let clearPass = false;
      const clearBtn = c.apnPasswordSet ? button(L('Remove password', 'Hapus kata sandi'), { kind: 'ghost', size: 'sm', icon: 'trash', onClick: () => { clearPass = true; pass.value = ''; pass.placeholder = L('Removed when you save', 'Akan dihapus saat disimpan'); form.dispatchEvent(new Event('change')); } }) : null;
      const auth = select([['none', L('No authentication', 'Tanpa autentikasi')], ['pap', 'PAP'], ['chap', 'CHAP']], c.apnAuth || 'none');
      const pdp = select([['IPV4V6', L('IPv4 + IPv6 (default)', 'IPv4 + IPv6 (bawaan)')], ['IP', L('IPv4 only', 'IPv4 saja')], ['IPV6', L('IPv6 only', 'IPv6 saja')]], c.pdpType || 'IPV4V6');
      const manualBox = h('div.form-grid',
        field(L('APN name', 'Nama APN'), apn, op.apn && op.apnAuto ? L('Detected for this SIM: ', 'Terdeteksi untuk SIM ini: ') + op.apn : null),
        field(L('Authentication', 'Autentikasi'), auth),
        field(L('Username', 'Nama pengguna'), user, L('Leave empty unless the operator asks for one', 'Kosongkan bila operator tidak meminta')),
        h('div.field', h('label', L('Password', 'Kata sandi')), h('div.input-group', pass, clearBtn)));
      const syncMode = () => { manualBox.hidden = !manual.checked; };
      auto.addEventListener('change', syncMode); manual.addEventListener('change', syncMode);
      syncMode();
      const err = errorLine();
      const sw = {
        autoConnect: switchRow(L('Connect automatically', 'Sambung otomatis'), L('Connects when Windows starts and when the modem is plugged in', 'Menyambung saat Windows mulai dan saat modem dicolokkan'), c.autoConnect),
        autoReconnect: switchRow(L('Reconnect automatically', 'Sambung ulang otomatis'), L('Connects again when the connection drops', 'Menyambung kembali bila koneksi terputus'), c.autoReconnect),
        roaming: switchRow(L('Data while roaming', 'Data saat roaming'), L("Allow data on other operators' networks (can be expensive)", 'Izinkan koneksi data di jaringan operator lain (bisa mahal)'), c.roaming),
      };
      const pd = s.pdp || {}, netApn = pd.netApn && pd.netApn !== op.apn ? L(' (network: ', ' (jaringan: ') + pd.netApn + ')' : '';
      const kept = pd.active && pd.apn && op.apn && pd.apn.toLowerCase() !== op.apn.toLowerCase();
      const autoApn = !op.apn || !op.apnAuto ? L("Picked from the operator database using the SIM's IMSI", 'Dipilih dari basis data operator berdasarkan IMSI SIM')
        : kept ? L(`Next connection: ${op.apn}. The session running now still uses ${pd.apn}.`, `Koneksi berikutnya: ${op.apn}. Sesi yang berjalan sekarang masih memakai ${pd.apn}.`)
          : L('Now: ', 'Saat ini: ') + op.apn + netApn;
      const form = h('div.form',
        sw.autoConnect, sw.autoReconnect, sw.roaming,
        h('div.divider'),
        h('div.field-label', 'APN'),
        h('div.radio-list',
          h('label.radio-card' + (!c.apn ? '.on' : ''), auto, h('div', h('div.strong', L('Automatic from the SIM', 'Otomatis dari SIM')),
            h('div.small.muted', autoApn))),
          h('label.radio-card' + (c.apn ? '.on' : ''), manual, h('div', h('div.strong', 'Manual'),
            h('div.small.muted', L('For special/corporate plans. Remembered per SIM — other cards stay automatic.', 'Untuk paket khusus/korporat. Diingat per SIM — kartu lain tetap otomatis.'))))),
        manualBox,
        field(L('PDP type', 'Jenis PDP'), pdp, L('Switch to "IPv4 only" if the operator has trouble with IPv6', 'Ubah ke "IPv4 saja" bila operator bermasalah dengan IPv6')),
        err);
      for (const r of [auto, manual]) r.addEventListener('change', () => { for (const l of form.querySelectorAll('.radio-card')) l.classList.toggle('on', l.querySelector('input').checked); });
      const bar = saveBar(async (btn) => {
        const isManual = manual.checked;
        const name = apn.value.trim();
        if (isManual && !name) return showErr(err, L('Enter the APN name, or choose Automatic.', 'Isi nama APN, atau pilih Otomatis.'));
        if (isManual && /[\s"]/.test(name)) return showErr(err, L('The APN name must not contain spaces or quotes.', 'Nama APN tidak boleh mengandung spasi atau tanda kutip.'));
        if (isManual && /["\r\n]/.test(user.value + pass.value)) return showErr(err, L('The username/password must not contain quotes.', 'Nama pengguna/kata sandi tidak boleh mengandung tanda kutip.'));
        showErr(err, '');
        const patch = {
          autoConnect: sw.autoConnect.input.checked, autoReconnect: sw.autoReconnect.input.checked, roaming: sw.roaming.input.checked,
          apn: isManual ? name : '', apnUser: isManual ? user.value.trim() : '', apnAuth: isManual ? auth.value : 'none', pdpType: pdp.value,
        };
        if (isManual && pass.value) patch.apnPassword = pass.value;
        if (!isManual || clearPass) patch.clearApnPassword = !isManual ? !!c.apnPasswordSet : true;
        const apnChanged = patch.apn !== (c.apn || '') || patch.pdpType !== c.pdpType || patch.apnUser !== (c.apnUser || '') || patch.apnAuth !== (c.apnAuth || 'none') || !!patch.apnPassword || !!patch.clearApnPassword;
        if (apnChanged && s.state === 'connected') {
          const ok = await App.confirmDialog({ title: L('Apply the new APN?', 'Terapkan APN baru?'), text: L('The connection is re-established with the new APN settings (a few seconds).', 'Koneksi akan disambung ulang dengan pengaturan APN yang baru (beberapa detik).'), okText: L('Save & reconnect', 'Simpan & sambung ulang') });
          if (!ok) return;
        }
        const r = await App.saveConfig(patch, btn, apnChanged ? L('Saved — APN applied to the modem', 'Disimpan — APN diterapkan ke modem') : undefined);
        if (r) done();
      });
      const done = track(form, bar);
      return card({ title: L('Connection & APN', 'Koneksi & APN'), icon: 'power', sub: L('Changes are applied to the modem right away', 'Perubahan langsung diterapkan ke modem') }, form, bar.el);
    },

    // ------------------------------------------------------------ Windows network
    network(c) {
      const s = store.snap || {};
      const n = s.net || {};
      const dnsMode = h('div.radio-list');
      const modeModem = h('input', { type: 'radio', name: 'dnsmode', value: 'modem', checked: c.dnsMode !== 'custom' });
      const modeCustom = h('input', { type: 'radio', name: 'dnsmode', value: 'custom', checked: c.dnsMode === 'custom' });
      const dns = h('input', { type: 'text', value: (c.customDns || []).join(', '), placeholder: '1.1.1.1, 8.8.8.8', spellcheck: 'false' });
      const presets = h('div.suggestions', [['Cloudflare', '1.1.1.1, 1.0.0.1'], ['Google', '8.8.8.8, 8.8.4.4'], ['Quad9', '9.9.9.9, 149.112.112.112'], ['AdGuard', '94.140.14.14, 94.140.15.15']].map(([n2, v]) => {
        const b = h('button.chip', { type: 'button' }, n2);
        b.addEventListener('click', () => { dns.value = v; modeCustom.checked = true; sync(); form.dispatchEvent(new Event('change')); });
        return b;
      }));
      const customBox = h('div.col.g12', field(L('DNS addresses (IPv4, separated by commas)', 'Alamat DNS (IPv4, pisahkan dengan koma)'), dns), presets);
      dnsMode.append(
        h('label.radio-card', modeModem, h('div', h('div.strong', L("Operator's DNS", 'DNS dari operator')),
          h('div.small.muted', (s.pdp && (s.pdp.dns || []).length) ? L('Now: ', 'Saat ini: ') + s.pdp.dns.join(', ') : L('Given by the network when connected', 'Diberikan jaringan saat tersambung')))),
        h('label.radio-card', modeCustom, h('div', h('div.strong', L('Custom DNS', 'DNS kustom')), h('div.small.muted', L("Set on the modem's adapter in Windows", 'Dipasang pada adaptor modem di Windows')))));
      const sync = () => { customBox.hidden = !modeCustom.checked; for (const l of dnsMode.children) l.classList.toggle('on', l.querySelector('input').checked); };
      modeModem.addEventListener('change', sync); modeCustom.addEventListener('change', sync);
      sync();
      const route = select([['auto', L('Automatic — Windows decides', 'Otomatis — Windows memilih')], ['modem', L('Prefer the modem', 'Utamakan modem')], ['other', L('Prefer Wi-Fi/Ethernet (the modem is the backup)', 'Utamakan Wi-Fi/Ethernet (modem jadi cadangan)')]], c.routePriority);
      const mtu = num({ min: 0, max: 1500, value: c.mtu || 0, step: 1 });
      const err = errorLine();
      const form = h('div.form',
        h('div.field-label', 'DNS'), dnsMode, customBox,
        h('div.divider'),
        h('div.form-grid',
          field(L('Internet route priority', 'Prioritas rute internet'), route, n.fallback ? L('Other network available: ', 'Jaringan lain tersedia: ') + n.fallback : L('Sets the Windows interface metrics', 'Mengatur metrik antarmuka Windows')),
          field('MTU', mtu, L('0 = default (usually 1500). Try 1400–1460 if some sites do not open.', '0 = bawaan (biasanya 1500). Coba 1400–1460 bila situs tertentu tidak terbuka.'))),
        err);
      const bar = saveBar(async (btn) => {
        const d = list(dns.value);
        if (modeCustom.checked) {
          if (!d.length) return showErr(err, L('Enter at least one DNS address.', 'Isi minimal satu alamat DNS.'));
          const bad = d.find((x) => !IPV4.test(x));
          if (bad) return showErr(err, L('Invalid DNS address: ', 'Alamat DNS tidak valid: ') + bad);
        }
        const m = parseInt(mtu.value, 10) || 0;
        if (m !== 0 && (m < 576 || m > 1500)) return showErr(err, L('The MTU must be 576–1500, or 0 for the default.', 'MTU harus 576–1500, atau 0 untuk bawaan.'));
        showErr(err, '');
        const r = await App.saveConfig({ dnsMode: modeCustom.checked ? 'custom' : 'modem', customDns: modeCustom.checked ? d : (c.customDns || []), routePriority: route.value, mtu: m }, btn, L('Saved — applied to the Windows adapter', 'Disimpan — diterapkan ke adaptor Windows'));
        if (r) done();
      });
      const done = track(form, bar);
      const status = card({ title: L('Adapter status', 'Status adaptor'), icon: 'monitor' }, kv([
        [L('Adapter', 'Adaptor'), n.alias || '–'], ['IP', n.ip || null], [L('Active DNS', 'DNS aktif'), (n.dns || []).join(', ') || null],
        [L('Default route', 'Rute default'), n.defaultVia ? n.defaultVia + (n.viaModem ? ' (modem)' : '') : null], [L('Backup', 'Cadangan'), n.fallback || null],
      ]), s.elevated === false ? h('div.banner.warn.mt-12', icon('alert'), h('div.grow', L('The service is not running with administrator rights, so DNS/MTU/route cannot be changed. Reinstall the app so the service runs as SYSTEM.', 'Layanan tidak berjalan dengan hak administrator, jadi DNS/MTU/rute tidak dapat diubah. Pasang ulang aplikasi agar layanan berjalan sebagai SYSTEM.'))) : null);
      const reset = card({ title: L('Restore defaults', 'Kembalikan bawaan'), icon: 'rotate' }, h('p.muted.small', L('Restores DNS, route priority, MTU, network mode, band lock and operator choice to the defaults.', 'Mengembalikan DNS, prioritas rute, MTU, mode jaringan, kunci band dan pilihan operator ke bawaan.')),
        h('div.card-foot', button(L('Restore network defaults', 'Kembalikan bawaan jaringan'), { icon: 'rotate', onClick: (e) => resetSection('network', e.currentTarget, L('DNS, route, MTU, network mode, bands and operator go back to automatic.', 'DNS, rute, MTU, mode jaringan, band dan operator kembali otomatis.')) })));
      return h('div.col.g16', card({ title: L('Windows network', 'Jaringan Windows'), icon: 'globe', sub: L("DNS, route and MTU for the modem's adapter", 'DNS, rute dan MTU untuk adaptor modem') }, form, bar.el), status, reset);
    },

    // ------------------------------------------------------------ watchdog
    watchdog(c) {
      const sw = {
        recoveryEnabled: switchRow(L('Automatic recovery', 'Pemulihan otomatis'), L('When the internet stops answering: reconnect → re-register on the network → restart the radio → reset USB', 'Bila internet tidak merespons: sambung ulang → daftar ulang jaringan → restart radio → reset USB'), c.recoveryEnabled),
        usbResetAllowed: switchRow(L('Allow USB reset', 'Izinkan reset USB'), L("Last recovery step: disconnects and reconnects the modem's USB device", 'Langkah terakhir pemulihan: memutus & menyambung perangkat USB milik modem'), c.usbResetAllowed),
      };
      const targets = h('input', { type: 'text', value: (c.pingTargets || []).join(', '), spellcheck: 'false' });
      const wd = num({ min: 5, max: 600, value: c.watchdogSeconds });
      const poll = num({ min: 1, max: 60, value: c.pollSeconds });
      const temp = num({ min: 40, max: 110, value: c.tempWarnCelsius, step: 1 });
      const sig = num({ min: 0, max: 100, value: c.signalWarnScore });
      const err = errorLine();
      const form = h('div.form', sw.recoveryEnabled, sw.usbResetAllowed, h('div.divider'),
        h('div.form-grid',
          field(L('Internet check interval (seconds)', 'Interval pemeriksaan internet (detik)'), wd, L('5–600, default 20', '5–600, bawaan 20')),
          field(L('Modem read interval (seconds)', 'Interval baca modem (detik)'), poll, L('1–60, default 3', '1–60, bawaan 3')),
          h('div.full', field(L('Check targets (IP or host name)', 'Target pemeriksaan (IP atau nama host)'), targets, L('Comma separated. The internet counts as down when every target fails.', 'Dipisah koma. Internet dianggap putus bila semua target gagal.'))),
          field(L('Temperature warning (°C)', 'Peringatan suhu (°C)'), temp, L('40–110, default 70', '40–110, bawaan 70')),
          field(L('Weak signal warning (score 0–100)', 'Peringatan sinyal lemah (skor 0–100)'), sig, L('0 = off, default 25', '0 = matikan, bawaan 25'))),
        err);
      const bar = saveBar(async (btn) => {
        const t = list(targets.value);
        const v = { wd: +wd.value, poll: +poll.value, temp: +temp.value, sig: +sig.value };
        if (!t.length) return showErr(err, L('Enter at least one check target.', 'Isi minimal satu target pemeriksaan.'));
        if (t.some((x) => /[\s/\\:@]/.test(x) && !IPV4.test(x))) return showErr(err, L('A check target must be an IP address or a host name.', 'Target pemeriksaan harus berupa IP atau nama host.'));
        if (!(v.wd >= 5 && v.wd <= 600)) return showErr(err, L('The check interval must be 5–600 seconds.', 'Interval pemeriksaan harus 5–600 detik.'));
        if (!(v.poll >= 1 && v.poll <= 60)) return showErr(err, L('The modem read interval must be 1–60 seconds.', 'Interval baca modem harus 1–60 detik.'));
        if (!(v.temp >= 40 && v.temp <= 110)) return showErr(err, L('The temperature limit must be 40–110 °C.', 'Batas suhu harus 40–110 °C.'));
        if (!(v.sig >= 0 && v.sig <= 100)) return showErr(err, L('The signal score must be 0–100.', 'Skor sinyal harus 0–100.'));
        showErr(err, '');
        const r = await App.saveConfig({ recoveryEnabled: sw.recoveryEnabled.input.checked, usbResetAllowed: sw.usbResetAllowed.input.checked, pingTargets: t, watchdogSeconds: Math.round(v.wd), pollSeconds: Math.round(v.poll), tempWarnCelsius: v.temp, signalWarnScore: Math.round(v.sig) }, btn);
        if (r) done();
      }, button(L('Restore defaults', 'Kembalikan bawaan'), { kind: 'ghost', icon: 'rotate', onClick: (e) => resetSection('watchdog', e.currentTarget) }));
      const done = track(form, bar);
      return card({ title: L('Watchdog & recovery', 'Pemantau & pemulihan'), icon: 'shield', sub: L('Keeps the connection alive without you stepping in', 'Menjaga koneksi tetap hidup tanpa campur tangan') }, form, bar.el);
    },

    // ------------------------------------------------------------ notifications
    notify(c) {
      const n = c.notify || {};
      const rows = [
        ['connection', L('Connection', 'Koneksi'), L('Connected, dropped, and successful recovery', 'Tersambung, terputus, dan pemulihan berhasil')],
        ['sms', L('New SMS', 'SMS baru'), L('Messages from the operator or contacts', 'Pesan masuk dari operator atau kontak')],
        ['quota', L('Data quota', 'Kuota'), L('Usage percentage warnings and limit reached', 'Peringatan persentase pemakaian dan batas tercapai')],
        ['signal', L('Weak signal', 'Sinyal lemah'), L('The signal score drops below the warning level', 'Skor sinyal turun di bawah batas peringatan')],
        ['recovery', L('Recovery', 'Pemulihan'), L('Automatic recovery steps that were run', 'Langkah pemulihan otomatis yang dijalankan')],
        ['temperature', L('Modem temperature', 'Suhu modem'), L('The modem goes over the temperature limit', 'Modem melewati batas suhu')],
      ];
      const sws = rows.map(([k, t, d]) => switchRow(t, d, n[k], async (v, input) => {
        const r = await App.saveConfig({ notify: { [k]: v } }, null, null);
        if (!r) input.checked = !v;
      }));
      const trayBody = h('div');
      const trayCard = card({ title: L('Tray icon', 'Ikon tray'), icon: 'monitor', sub: L('The icon next to the Windows clock, for status and a quick menu', 'Ikon di samping jam Windows untuk status dan menu cepat') }, trayBody);
      if (App.native.has('fm350_trayAutostart')) {
        put(trayBody, h('div.row.muted', App.spinner(), L('Checking…', 'Memeriksa…')));
        App.native.call('fm350_trayAutostart', null).then((on) => {
          put(trayBody, switchRow(L('Show the tray icon when Windows starts', 'Tampilkan ikon tray saat masuk Windows'), L('Desktop notifications are shown through the tray icon', 'Notifikasi desktop ditampilkan melalui ikon tray'), on, async (v, input) => {
            try {
              const r = await App.native.call('fm350_trayAutostart', v);
              input.checked = !!r;
              App.toast('success', r ? L('Tray icon on', 'Ikon tray aktif') : L('Tray icon off', 'Ikon tray dimatikan'));
            } catch (e) { input.checked = !v; App.showError(e, L('Tray setting failed', 'Pengaturan tray gagal')); }
          }));
        }).catch((e) => put(trayBody, h('p.muted', App.errorText(e))));
      } else {
        put(trayBody, h('p.muted.small', L('Change it from the app window or the tray icon menu.', 'Atur dari jendela aplikasi atau menu ikon tray.')));
      }
      return h('div.col.g16',
        card({ title: L('Desktop notifications', 'Notifikasi desktop'), icon: 'bell', sub: L('Saved as soon as you change them', 'Tersimpan otomatis saat diubah'), actions: [button(L('Defaults', 'Bawaan'), { kind: 'ghost', size: 'sm', icon: 'rotate', onClick: (e) => resetSection('notify', e.currentTarget) })] }, h('div.form', sws)),
        trayCard);
    },

    // ------------------------------------------------------------ schedules
    schedules(c, onCleanup) {
      const items = (c.schedules || []).map((x) => Object.assign({}, x, { days: (x.days || []).slice() }));
      const listBody = h('div.list');
      const save = async (next, btn, okMsg) => {
        const r = await App.saveConfig({ schedules: next }, btn, okMsg);
        return !!r;
      };
      const daysText = (days) => {
        if (!days || !days.length || days.length === 7) return L('Every day', 'Setiap hari');
        const set = new Set(days);
        if (set.size === 5 && [1, 2, 3, 4, 5].every((d) => set.has(d))) return L('Weekdays (Mon–Fri)', 'Hari kerja (Sen–Jum)');
        if (set.size === 2 && set.has(0) && set.has(6)) return L('Weekends', 'Akhir pekan');
        return WEEK.filter((d) => set.has(d)).map((d) => fmt.DAYS[d]).join(', ');
      };
      for (const it of items) {
        const idx = items.indexOf(it);
        const on = h('input', { type: 'checkbox', checked: !!it.enabled, 'aria-label': L('Schedule active', 'Jadwal aktif') });
        on.addEventListener('change', async () => {
          const next = items.map((x, i) => (i === idx ? Object.assign({}, x, { enabled: on.checked }) : x));
          if (!(await save(next, null, on.checked ? L('Schedule on', 'Jadwal aktif') : L('Schedule paused', 'Jadwal dijeda')))) on.checked = !on.checked;
        });
        const runBtn = button('', { kind: 'ghost', size: 'sm', icon: 'play', aria: L('Run now', 'Jalankan sekarang'), onClick: async (e) => {
          const b = e.currentTarget;
          if (DISRUPTIVE.has(it.action)) {
            const ok = await App.confirmDialog({ title: L('Run "', 'Jalankan "') + actionName(it.action) + L('" now?', '" sekarang?'), text: L('This interrupts the connection for a moment.', 'Tindakan ini memutus koneksi sebentar.'), okText: L('Run now', 'Jalankan sekarang') });
            if (!ok) return;
          }
          await act(b, () => post('/api/schedules/run', { id: it.id }), undefined, L('The schedule did not start', 'Jadwal tidak dijalankan'));
        } });
        const editBtn = button('', { kind: 'ghost', size: 'sm', icon: 'edit', aria: L('Edit', 'Ubah'), onClick: () => editSchedule(it, idx) });
        const delBtn = button('', { kind: 'ghost', size: 'sm', icon: 'trash', aria: L('Delete', 'Hapus'), onClick: async (e) => {
          const b = e.currentTarget;
          const ok = await App.confirmDialog({ title: L('Delete this schedule?', 'Hapus jadwal ini?'), text: it.time + ' · ' + actionName(it.action), okText: L('Delete', 'Hapus'), danger: true });
          if (ok) await save(items.filter((_, i) => i !== idx), b, L('Schedule deleted', 'Jadwal dihapus'));
        } });
        listBody.appendChild(h('div.list-item',
          h('span.li-icon' + (it.enabled ? '.info' : ''), icon('clock', 'sm')),
          h('div.li-body',
            h('div.li-title', it.time + ' · ' + actionName(it.action)),
            h('div.li-text', daysText(it.days) + (it.note ? ' · ' + it.note : ''))),
          h('div.row', h('label.switch', on, h('span.track')), runBtn, editBtn, delBtn)));
      }
      if (!items.length) listBody.appendChild(App.empty(L('No schedules yet. Add one to reconnect every night, check your balance every morning, and more.', 'Belum ada jadwal. Tambahkan untuk sambung ulang tiap malam, cek pulsa tiap pagi, dan lainnya.'), 'calendar'));

      // add / edit dialog
      function editSchedule(it, idx) {
        const isNew = idx < 0;
        const cur = it || { enabled: true, action: 'reconnect', time: '03:00', days: [], note: '' };
        const action = select(ACTIONS(), cur.action);
        const time = h('input', { type: 'time', value: cur.time, required: true, step: 60 });
        const dayBox = h('div.chip-select.weekdays', { role: 'group', 'aria-label': L('Days', 'Hari') },
          WEEK.map((d) => h('label', h('input', { type: 'checkbox', value: d, checked: (cur.days || []).includes(d) }), fmt.DAYS_SHORT[d])));
        const note = h('input', { type: 'text', value: cur.note || '', maxlength: 60, placeholder: L('Optional, e.g. "nightly refresh"', 'Opsional, mis. "segarkan tiap malam"') });
        const err = errorLine();
        const body = h('div.form',
          field(L('Action', 'Tindakan'), action),
          field(L('Time', 'Waktu'), time, L("24-hour clock, the computer's local time", 'Format 24 jam, waktu lokal komputer')),
          h('div.field', h('div.field-label', L('Days', 'Hari')), dayBox, h('div.hint', L('None selected = every day', 'Tidak dipilih = setiap hari'))),
          field(L('Note', 'Catatan'), note),
          err);
        App.modal({
          title: isNew ? L('New schedule', 'Jadwal baru') : L('Edit schedule', 'Ubah jadwal'), icon: 'calendar', body,
          actions: [
            { label: L('Cancel', 'Batal'), value: null },
            { label: L('Save', 'Simpan'), kind: 'primary', onClick: async (btn) => {
              const t = (time.value || '').slice(0, 5);
              if (!CLOCK.test(t)) { showErr(err, L('Enter a valid time (HH:MM).', 'Isi waktu yang valid (JJ:MM).')); return false; }
              const days = [...dayBox.querySelectorAll('input:checked')].map((x) => Number(x.value)).sort((a, b) => a - b);
              const entry = { id: cur.id || 's' + Date.now().toString(36), enabled: isNew ? true : !!cur.enabled, action: action.value, time: t, days: days.length === 7 ? [] : days, note: note.value.trim().slice(0, 60) };
              const clash = items.some((x, i) => i !== idx && x.time === entry.time && x.action === entry.action && JSON.stringify(x.days || []) === JSON.stringify(entry.days));
              if (clash) { showErr(err, L('The same schedule already exists.', 'Jadwal yang sama sudah ada.')); return false; }
              showErr(err, '');
              const next = isNew ? items.concat([entry]) : items.map((x, i) => (i === idx ? entry : x));
              return save(next, btn, isNew ? L('Schedule added', 'Jadwal ditambahkan') : L('Schedule saved', 'Jadwal disimpan'));
            } },
          ],
        });
      }
      const addBtn = button(L('Add schedule', 'Tambah jadwal'), { kind: 'primary', icon: 'plus', disabled: items.length >= MAX_SCHEDULES, onClick: () => editSchedule(null, -1) });
      const mainCard = card({ title: L('Scheduled actions', 'Tindakan terjadwal'), icon: 'clock', sub: L('Runs actions automatically at set times, even when the dashboard is closed', 'Menjalankan tindakan otomatis pada waktu tertentu, walau dasbor ditutup') },
        listBody,
        h('div.card-foot', addBtn, items.length >= MAX_SCHEDULES ? h('span.small.muted', L('Maximum ', 'Maksimal ') + MAX_SCHEDULES) : null));

      // recent runs
      const runsBody = h('div.list', h('div.row.muted', App.spinner(), L('Loading…', 'Memuat…')));
      const loadRuns = () => api('/api/schedules/runs').then((runs) => {
        put(runsBody, runs && runs.length ? runs.slice(0, 15).map((r) => h('div.list-item',
          h('span.li-icon.' + (r.ok ? 'good' : 'crit'), icon(r.ok ? 'check' : 'x', 'sm')),
          h('div.li-body', h('div.li-title', actionName(r.action) + (r.manual ? L(' (manual)', ' (manual)') : '')),
            h('div.li-text', r.ok ? L('Done', 'Selesai') : (r.error || L('Failed', 'Gagal')))),
          h('span.li-time', { title: fmt.day(r.time) + ' ' + fmt.time(r.time, true) }, fmt.rel(r.time))))
          : App.empty(L('Nothing has run since the service started.', 'Belum ada yang dijalankan sejak layanan dimulai.'), 'clock'));
      }).catch((e) => put(runsBody, h('p.err-text', { role: 'alert' }, App.errorText(e))));
      loadRuns();
      onCleanup(App.bus.on('event', (ev) => { if (ev && ev.type === 'schedule') loadRuns(); }));
      const runsCard = card({ title: L('Recent runs', 'Riwayat eksekusi'), icon: 'list', actions: [button('', { kind: 'ghost', size: 'sm', icon: 'refresh', aria: L('Refresh', 'Muat ulang'), onClick: loadRuns })] }, runsBody);
      return h('div.col.g16', mainCard, runsCard);
    },

    // ------------------------------------------------------------ Smart AI
    ai(c) {
      const a = c.ai || {};
      const st = store.aiStatus || {};
      const sw = {
        enabled: switchRow(L('Smart AI on', 'Smart AI aktif'), L('Assistant, automatic insights and self-repair', 'Asisten, wawasan otomatis dan perbaikan mandiri'), a.enabled),
        cloudEnabled: switchRow(L('Use Claude (cloud)', 'Gunakan Claude (cloud)'), L('Smarter answers through Claude when an API key is set; without a key the local assistant keeps working', 'Jawaban lebih cerdas melalui Claude bila kunci API diisi; tanpa kunci, asisten lokal tetap bekerja'), a.cloudEnabled),
        autoHeal: switchRow(L('Self-repair', 'Perbaikan mandiri'), L('Smart AI runs safe recovery steps automatically', 'Smart AI menjalankan langkah pemulihan aman secara otomatis'), a.autoHeal),
        bandOptimizer: switchRow(L('Automatic band optimisation', 'Optimasi band otomatis'), L('Tries the best band combination and rolls back if the result is worse', 'Mencoba kombinasi band terbaik dan mengembalikan bila hasilnya lebih buruk'), a.bandOptimizer),
        allowActions: switchRow(L('Allow actions from the chat', 'Izinkan tindakan dari obrolan'), L('Smart AI may propose actions (always with your confirmation)', 'Smart AI boleh mengusulkan tindakan (selalu meminta konfirmasi Anda)'), a.allowActions),
      };
      const key = h('input.mono', { type: 'password', value: '', placeholder: c.apiKeySet ? L('•••••••• (saved — leave empty to keep it)', '•••••••• (tersimpan — kosongkan agar tidak berubah)') : 'sk-ant-…', autocomplete: 'off', spellcheck: 'false' });
      // Everything here follows the Claude API for this key: the models (new
      // ones appear, retired ones disappear), "always the newest" of each
      // line, the effort levels each model accepts (also levels added after
      // this version of the app) and its limits. A model the list does not
      // show yet can be entered by its id.
      const CUSTOM = '__custom';
      const model = h('select', { id: 'f-ai-model' });
      const customId = h('input.mono', { type: 'text', placeholder: 'claude-…', spellcheck: 'false', autocomplete: 'off', 'aria-label': L('Model ID', 'ID model'), hidden: true });
      const effort = h('select', { id: 'f-ai-effort' });
      const modelInfo = h('div.hint', { role: 'status' });
      const effortHint = h('div.hint');
      let catalog = { models: [], auto: [], default: MODEL_DEFAULT };
      const lineName = (l) => (l ? l.charAt(0).toUpperCase() + l.slice(1) : '');
      const tokensText = (n) => (n >= 1e6 ? fmt.num(n / 1e6, n % 1e6 ? 1 : 0) + 'M' : n >= 1000 ? fmt.num(Math.round(n / 1000)) + 'K' : String(n));
      const modelById = (id) => catalog.models.find((m) => m.id === id) || null;
      const autoById = (id) => (catalog.auto || []).find((x) => x.id === id) || null;
      const VALID_ID = /^[a-z0-9][a-z0-9.:@_-]{1,99}$/;
      /** The saved choice: a model id, "auto:<line>" or a typed id. */
      const choice = () => (model.value === CUSTOM ? customId.value.trim() : model.value);
      const chosen = () => { const v = choice(); const au = autoById(v); return modelById(au ? au.resolved : v); };
      function renderModelInfo() {
        customId.hidden = model.value !== CUSTOM;
        const v = choice(), au = autoById(v), m = chosen(), bits = [];
        if (au) bits.push(L(`Switches by itself to the newest ${lineName(au.line)} model your key can use — now ${au.name}.`, `Beralih sendiri ke model ${lineName(au.line)} terbaru yang bisa dipakai kunci Anda — kini ${au.name}.`));
        if (m) {
          bits.push([
            m.created && !String(m.created).startsWith('0001') ? L('Released ', 'Rilis ') + fmt.date(m.created) : '',
            m.maxInput ? L('context ', 'konteks ') + tokensText(m.maxInput) + L(' tokens', ' token') : '',
            m.maxOutput ? L('answers up to ', 'jawaban hingga ') + tokensText(m.maxOutput) + L(' tokens', ' token') : '',
            m.thinking === 'adaptive' ? L('adaptive thinking', 'berpikir adaptif') : m.thinking === 'budget' ? L('thinking budget', 'anggaran berpikir') : L('no extended thinking', 'tanpa berpikir panjang'),
          ].filter(Boolean).join(' · ') + '.');
          if (m.lifecycle === 'deprecated') bits.push(L('Retiring', 'Akan dipensiunkan') + (m.retiresAt ? ' ' + fmt.date(m.retiresAt) : '') + L(' — an "always the newest" choice avoids this.', ' — pilihan "selalu yang terbaru" menghindari hal ini.'));
          if (m.lifecycle === 'retired') bits.push(L('Retired — Smart AI uses the newest model of its line instead.', 'Sudah dipensiunkan — Smart AI memakai model terbaru dari lininya.'));
        } else if (model.value === CUSTOM) {
          bits.push(v && !VALID_ID.test(v) ? L('A model ID looks like claude-…: lowercase letters, digits, dots and dashes.', 'ID model berbentuk claude-…: huruf kecil, angka, titik dan tanda hubung.')
            : L('For a model the list does not show yet: Test key checks that your key can use it.', 'Untuk model yang belum tampil di daftar: Uji kunci memeriksa bahwa kunci Anda bisa memakainya.'));
        } else if (catalog.models.length && !au) {
          bits.push(L('Not offered for this API key — Smart AI uses the recommended model instead.', 'Tidak tersedia untuk kunci API ini — Smart AI memakai model yang disarankan.'));
        }
        if (!catalog.models.length) {
          bits.push(c.apiKeySet || key.value.trim()
            ? L('The list comes from your Claude account: press Refresh list or Test key.', 'Daftar diambil dari akun Claude Anda: tekan Muat ulang daftar atau Uji kunci.')
            : L('With an API key, this list shows exactly the models your account can use — new ones included, as soon as they are released.', 'Dengan kunci API, daftar ini menampilkan persis model yang bisa dipakai akun Anda — termasuk model baru, begitu dirilis.'));
        } else if (catalog.fetchedAt) bits.push(L('List from the Claude API, ', 'Daftar dari API Claude, ') + fmt.dateTime(catalog.fetchedAt) + L(' (it refreshes by itself).', ' (diperbarui sendiri).'));
        if (catalog.error) bits.push('⚠ ' + catalog.error);
        modelInfo.textContent = bits.join(' ');
      }
      /** The levels the chosen model accepts, as the API lists them. */
      function effortOptions(m) {
        const known = EFFORTS();
        if (!m || !m.efforts || !m.efforts.length) return known;
        return m.efforts.map((lv) => known.find((k) => k[0] === lv) || [lv, lineName(lv) + L(' (new level)', ' (tingkat baru)')]);
      }
      function renderEfforts() {
        const m = chosen();
        const cur = effort.value || a.effort || 'medium';
        const opts = effortOptions(m);
        put(effort, opts.map(([v, label]) => h('option', { value: v }, label)));
        if (!opts.some((o) => o[0] === cur)) {
          const k = EFFORTS().find((x) => x[0] === cur);
          effort.appendChild(h('option', { value: cur }, (k ? k[1] : lineName(cur)) + L(' — not offered by this model', ' — tidak tersedia di model ini')));
        }
        effort.value = cur;
        if (m && (!m.efforts || !m.efforts.length)) {
          effort.disabled = m.thinking !== 'budget';
          effortHint.textContent = m.thinking === 'budget'
            ? L('This model has no effort levels: High and above give it a thinking budget (more thorough, slower).', 'Model ini tidak punya tingkat penalaran: Tinggi ke atas memberinya anggaran berpikir (lebih teliti, lebih lambat).')
            : L('This model has no effort setting: it answers directly.', 'Model ini tidak punya tingkat penalaran: ia menjawab langsung.');
          return;
        }
        effort.disabled = false;
        effortHint.textContent = m && !m.efforts.includes(cur)
          ? L('This model does not offer this level; the nearest one it offers is used.', 'Model ini tidak menyediakan tingkat ini; tingkat terdekat yang tersedia yang dipakai.')
          : m ? L('The levels this model offers, from the Claude API. Higher = more thorough, slower and more expensive.', 'Tingkat yang ditawarkan model ini, dari API Claude. Lebih tinggi = lebih teliti, lebih lambat dan lebih mahal.')
            : L('Higher = more thorough but slower and more expensive', 'Lebih tinggi = lebih teliti tetapi lebih lambat dan lebih mahal');
      }
      function fillModels(cat) {
        if (cat && Array.isArray(cat.models)) catalog = cat;
        const cur = choice() || a.model || MODEL_DEFAULT;
        const live = catalog.models.filter((m) => m.lifecycle !== 'retired');
        const groups = [];
        if (catalog.auto && catalog.auto.length) {
          groups.push(h('optgroup', { label: L('Always the newest (automatic)', 'Selalu yang terbaru (otomatis)') },
            catalog.auto.map((au) => h('option', { value: au.id }, L(`Newest ${lineName(au.line)} — ${au.name}`, `${lineName(au.line)} terbaru — ${au.name}`)))));
        }
        if (live.length) {
          groups.push(h('optgroup', { label: L('Available to your API key', 'Tersedia untuk kunci API Anda') },
            live.map((m) => h('option', { value: m.id }, m.name + (m.id === catalog.default ? L(' (recommended)', ' (disarankan)') : '') + (m.lifecycle === 'deprecated' ? L(' — retiring', ' — akan pensiun') : '')))));
        } else {
          groups.push(h('optgroup', { label: L('Defaults until the list is loaded', 'Bawaan sampai daftar dimuat') }, MODELS().map(([id, label]) => h('option', { value: id }, label))));
        }
        groups.push(h('optgroup', { label: L('Other', 'Lainnya') }, h('option', { value: CUSTOM }, L('Custom model ID…', 'ID model kustom…'))));
        put(model, groups);
        model.value = cur;
        if (model.value !== cur) { // not in the list: keep it as a typed id
          model.value = CUSTOM;
          customId.value = cur;
        }
        renderModelInfo();
        renderEfforts();
      }
      model.addEventListener('change', () => { if (model.value === CUSTOM) setTimeout(() => customId.focus(), 0); renderModelInfo(); renderEfforts(); });
      customId.addEventListener('input', () => { renderModelInfo(); renderEfforts(); });
      effort.addEventListener('change', renderEfforts);
      const refreshBtn = button(L('Refresh list', 'Muat ulang daftar'), { kind: 'ghost', size: 'sm', icon: 'refresh', onClick: async (e) => {
        const r = await act(e.currentTarget, () => post('/api/ai/models', { apiKey: key.value.trim() }), null, L('The model list could not be loaded', 'Daftar model tidak dapat dimuat'));
        if (r.ok) fillModels(r.data);
      } });
      fillModels(null);
      api('/api/ai/models').then(fillModels).catch(() => {});
      const keyMsg = h('div.hint', { role: 'status' });
      const err = errorLine();
      const testBtn = button(L('Test key', 'Uji kunci'), { icon: 'zap', onClick: async () => {
        const k = key.value.trim();
        if (!k && !c.apiKeySet) { showErr(err, L('Paste an API key first.', 'Tempel kunci API terlebih dahulu.')); return; }
        if (k && (k.length < 20 || /[\s"']/.test(k))) { showErr(err, L('Invalid API key — copy it again from the Claude Console (it starts with "sk-ant-").', 'Kunci API tidak valid — salin ulang dari Claude Console (diawali "sk-ant-").')); return; }
        showErr(err, '');
        keyMsg.textContent = '';
        keyMsg.className = 'hint';
        const r = await act(testBtn, () => post('/api/ai/test', { apiKey: k, model: choice() }), null, L('The API key cannot be used', 'Kunci API tidak dapat dipakai'));
        if (r.ok) { keyMsg.textContent = '✓ ' + r.data.message; keyMsg.className = 'hint good-text'; if (r.data.models) fillModels(r.data.models); }
        else { keyMsg.textContent = '✗ ' + App.errorText(r.error); keyMsg.className = 'hint err-text'; }
      } });
      const clearBtn = c.apiKeySet ? button(L('Remove key', 'Hapus kunci'), { kind: 'ghost', icon: 'trash', onClick: async (e) => {
        const b = e.currentTarget;
        const ok = await App.confirmDialog({ title: L('Remove the Claude API key?', 'Hapus kunci API Claude?'), text: L('Smart AI goes back to the local assistant until a new key is entered.', 'Smart AI kembali memakai asisten lokal sampai kunci baru diisi.'), okText: L('Remove key', 'Hapus kunci'), danger: true });
        if (ok) await App.saveConfig({ clearApiKey: true }, b, L('API key removed', 'Kunci API dihapus'));
      } }) : null;
      const form = h('div.form',
        sw.enabled, sw.cloudEnabled,
        h('div.divider'),
        h('div.field', h('label', L('Claude API key', 'Kunci API Claude')), h('div.input-group', key, testBtn, clearBtn), keyMsg,
          h('div.hint', L('Stored encrypted (Windows DPAPI) and used only by the service on this computer. ', 'Disimpan terenkripsi (Windows DPAPI) dan hanya dipakai oleh layanan di komputer ini. '),
            h('a', { href: '#', onclick: (e) => { e.preventDefault(); App.openExternal('https://console.anthropic.com/settings/keys'); } }, L('Create a key in the Claude Console → API Keys', 'Buat kunci di Claude Console → API Keys')), '.')),
        h('div.form-grid',
          h('div.field', h('label', { for: 'f-ai-model' }, L('Claude model', 'Model Claude')), h('div.input-group', model, refreshBtn), customId, modelInfo),
          h('div.field', h('label', { for: 'f-ai-effort' }, L('Reasoning effort', 'Tingkat penalaran')), effort, effortHint)),
        h('div.divider'),
        sw.autoHeal, sw.bandOptimizer, sw.allowActions,
        err);
      const bar = saveBar(async (btn) => {
        const k = key.value.trim();
        if (k && (k.length < 20 || /[\s"']/.test(k))) return showErr(err, L('Invalid API key — copy it again from the Claude Console (it starts with "sk-ant-").', 'Kunci API tidak valid — salin ulang dari Claude Console (diawali "sk-ant-").'));
        if (!VALID_ID.test(choice())) return showErr(err, L('Enter a model ID such as claude-opus-5-5, or pick a model from the list.', 'Isi ID model seperti claude-opus-5-5, atau pilih model dari daftar.'));
        showErr(err, '');
        const patch = { ai: { enabled: sw.enabled.input.checked, cloudEnabled: sw.cloudEnabled.input.checked, model: choice(), effort: effort.value, autoHeal: sw.autoHeal.input.checked, bandOptimizer: sw.bandOptimizer.input.checked, allowActions: sw.allowActions.input.checked } };
        if (k) patch.ai.apiKey = k;
        const r = await App.saveConfig(patch, btn, !k ? undefined : patch.ai.cloudEnabled ? L('API key saved — Smart AI uses Claude', 'Kunci API disimpan — Smart AI memakai Claude')
          : L('API key saved — turn on "Use Claude (cloud)" to chat with Claude', 'Kunci API disimpan — nyalakan "Gunakan Claude (cloud)" untuk mengobrol dengan Claude'));
        if (r) { key.value = ''; done(); }
      }, button(L('Restore defaults', 'Kembalikan bawaan'), { kind: 'ghost', icon: 'rotate', onClick: (e) => resetSection('ai', e.currentTarget, L('The API key stays saved.', 'Kunci API tetap tersimpan.')) }));
      const done = track(form, bar);
      const engineCard = card({ title: L('Engine status', 'Status mesin'), icon: 'cpu' },
        kv([
          [L('Active engine', 'Mesin aktif'), !st.enabled ? L('Off', 'Nonaktif') : st.cloudEnabled && st.cloudReady ? 'Claude · ' + (st.modelName || st.model || a.model) : L('Local assistant', 'Asisten lokal')],
          [L('Model choice', 'Pilihan model'), String(st.model || a.model || '').startsWith('auto:') ? L('Always the newest — now ', 'Selalu yang terbaru — kini ') + (st.modelName || st.modelId) : null],
          [L('Typed chat', 'Obrolan ketik'), st.cloudChat ? L('On — type questions in the Smart AI chat', 'Aktif — ketik pertanyaan di obrolan Smart AI') : L('Off — turn on Claude to type questions', 'Nonaktif — nyalakan Claude untuk mengetik pertanyaan')],
          [L('API key', 'Kunci API'), c.apiKeySet ? L('Saved', 'Tersimpan') : L('Not set', 'Belum diisi')],
          [L('Reasoning', 'Penalaran'), (EFFORTS().find((e) => e[0] === (st.effort || a.effort)) || [0, st.effort])[1]],
          [L('Server-side fallback', 'Fallback sisi server'), st.serverSideFallbacks ? L('On — a request the model declines is answered by the fallback model Anthropic recommends', 'Aktif — permintaan yang ditolak model dijawab oleh model cadangan yang disarankan Anthropic') : st.cloudReady ? L('Not offered for this model', 'Tidak tersedia untuk model ini') : null],
          [L('Last error', 'Galat terakhir'), st.lastError || null],
        ]),
        h('div.hint.mt-12', L('Without an API key the local assistant still answers common questions and runs diagnostics and repairs. Claude adds natural-language understanding and deeper analysis.', 'Tanpa kunci API, asisten lokal tetap menjawab pertanyaan umum, menjalankan diagnosa dan perbaikan. Claude menambah pemahaman bahasa alami dan analisis yang lebih dalam.')));
      return h('div.col.g16', card({ title: 'Smart AI', icon: 'ai', sub: L('A smart assistant for your modem and connection', 'Asisten pintar untuk modem dan koneksi Anda') }, form, bar.el), engineCard);
    },

    // ------------------------------------------------------------ SIM
    sim(c) {
      const s = store.snap || {};
      const pin = h('input', { type: 'password', inputmode: 'numeric', maxlength: 8, value: '', placeholder: c.simPinSet ? L('•••• (saved)', '•••• (tersimpan)') : L('4–8 digits', '4–8 digit'), autocomplete: 'off' });
      const sw = switchRow(L('Unlock the SIM PIN automatically', 'Buka PIN SIM otomatis'), L('Enters the saved PIN when the modem powers up, so the automatic connection keeps working', 'Memasukkan PIN tersimpan saat modem menyala, agar sambung otomatis tetap berjalan'), c.autoUnlockPin);
      const err = errorLine();
      const form = h('div.form', sw, field(L('SIM PIN', 'PIN SIM'), pin, L('Stored encrypted. Three wrong PINs lock the SIM (PUK needed) — the PIN is tried at most once per power-up.', 'Disimpan terenkripsi. Salah PIN 3× akan mengunci SIM (perlu PUK) — PIN dicoba paling banyak sekali per penyalaan.')), err);
      const bar = saveBar(async (btn) => {
        const p = pin.value.trim();
        if (p && !/^\d{4,8}$/.test(p)) return showErr(err, L('The PIN must be 4–8 digits.', 'PIN harus 4–8 digit angka.'));
        if (sw.input.checked && !p && !c.simPinSet) return showErr(err, L('Enter the PIN to unlock automatically.', 'Isi PIN untuk membuka otomatis.'));
        showErr(err, '');
        const patch = { autoUnlockPin: sw.input.checked };
        if (p) patch.simPin = p;
        const r = await App.saveConfig(patch, btn);
        if (r) { pin.value = ''; done(); }
      }, c.simPinSet ? button(L('Forget PIN', 'Lupakan PIN'), { kind: 'ghost', icon: 'trash', onClick: (e) => App.saveConfig({ clearSimPin: true }, e.currentTarget, L('Saved PIN removed', 'PIN tersimpan dihapus')) }) : null);
      const done = track(form, bar);
      return h('div.col.g16',
        card({ title: L('SIM PIN', 'PIN SIM'), icon: 'lock', sub: (s.sim && s.sim.status) ? L('SIM status: ', 'Status SIM: ') + s.sim.status : null }, form, bar.el),
        card({ title: L('Cards, slots & eSIM', 'Kartu, slot & eSIM'), icon: 'sim' }, h('p.muted.small', L('Lock/change the PIN, unlock with the PUK, choose the physical SIM/eSIM slot, download and manage eSIM profiles.', 'Kunci/ganti PIN, buka PUK, pilih slot SIM fisik/eSIM, unduh dan kelola profil eSIM.')),
          h('div.card-foot', button(L('Open SIM & eSIM', 'Buka SIM & eSIM'), { kind: 'primary', icon: 'chevronRight', onClick: () => App.go('sim') }))));
    },

    // ------------------------------------------------------------ SMS
    sms(c) {
      const sw = {
        smsArchive: switchRow(L('Archive SMS on this computer', 'Arsipkan SMS di komputer'), L("Every message is copied to the app's archive so nothing is lost when the SIM memory is full", 'Semua pesan disalin ke arsip aplikasi agar tidak hilang saat memori SIM penuh'), c.smsArchive),
        smsDeleteAfterArchive: switchRow(L('Empty the SIM memory after archiving', 'Kosongkan memori SIM setelah diarsipkan'), L('Messages already safe in the archive are deleted from the SIM/modem', 'Pesan yang sudah aman di arsip dihapus dari SIM/modem'), c.smsDeleteAfterArchive, null, { disabled: !c.smsArchive }),
      };
      sw.smsArchive.input.addEventListener('change', () => { sw.smsDeleteAfterArchive.input.disabled = !sw.smsArchive.input.checked; if (!sw.smsArchive.input.checked) sw.smsDeleteAfterArchive.input.checked = false; });
      const form = h('div.form', sw.smsArchive, sw.smsDeleteAfterArchive);
      const bar = saveBar(async (btn) => {
        const r = await App.saveConfig({ smsArchive: sw.smsArchive.input.checked, smsDeleteAfterArchive: sw.smsArchive.input.checked && sw.smsDeleteAfterArchive.input.checked }, btn);
        if (r) done();
      });
      const done = track(form, bar);
      return card({ title: 'SMS', icon: 'sms' }, form, bar.el, h('div.card-foot', button(L('Open SMS & USSD', 'Buka SMS & USSD'), { kind: 'ghost', icon: 'chevronRight', onClick: () => App.go('sms') })));
    },

    // ------------------------------------------------------------ language & theme
    appearance(c) {
      const langSeg = App.seg([['en', 'English'], ['id', 'Bahasa Indonesia']], App.lang(), (v) => App.chooseLang(v), L('Language', 'Bahasa'));
      const choose = (v) => {
        App.applyTheme(v);
        App.saveConfig({ theme: v }, null, null);
      };
      const themeSeg = App.seg([['system', L('Follow Windows', 'Ikuti Windows')], ['light', L('Light', 'Terang')], ['dark', L('Dark', 'Gelap')]], c.theme || 'system', choose, L('Theme', 'Tema'));
      return h('div.col.g16', card({ title: L('Language & theme', 'Bahasa & tema'), icon: 'moon' },
        h('div.form',
          h('div.field', h('div.field-label', L('Language', 'Bahasa')), langSeg,
            h('div.hint', L('Used by the dashboard, the tray icon, notifications and Smart AI. Also on the EN/ID switch at the top right.', 'Dipakai dasbor, ikon tray, notifikasi dan Smart AI. Juga bisa lewat tombol EN/ID di kanan atas.'))),
          h('div.field', h('div.field-label', L('Theme', 'Tema')), themeSeg, h('div.hint', L('Also on the theme button at the top right.', 'Juga bisa diganti dari tombol tema di kanan atas.'))))),
      graphicsCard());
    },

    // ------------------------------------------------------------ advanced
    advanced(c) {
      const s = store.snap || {};
      const server = h('input', { type: 'url', value: c.speedTestServer || '', placeholder: L('Automatic (Cloudflare)', 'Otomatis (Cloudflare)'), spellcheck: 'false' });
      const pattern = h('input.mono', { type: 'text', value: c.portPattern || '', placeholder: '*MD AT*', spellcheck: 'false' });
      const override = h('input.mono', { type: 'text', value: c.portOverride || '', placeholder: L('Automatic (e.g. COM9)', 'Otomatis (mis. COM9)'), spellcheck: 'false' });
      const err = errorLine();
      const form = h('div.form',
        field(L('Speed test server', 'Server uji kecepatan'), server, L('Leave empty for automatic. An http(s) URL of a large download file if you want to use your own server.', 'Kosongkan untuk otomatis. URL http(s) berkas unduhan besar bila ingin memakai server sendiri.')),
        h('div.form-grid',
          field(L('AT port name pattern', 'Pola nama port AT'), pattern, L('Device name pattern in Device Manager. Default: *MD AT*', 'Pola nama perangkat di Device Manager. Bawaan: *MD AT*')),
          field(L('Force AT port', 'Paksa port AT'), override, s.port ? L('Detected: ', 'Terdeteksi: ') + s.port : L('Fill in only if automatic detection fails', 'Isi hanya bila deteksi otomatis gagal'))),
        err);
      const bar = saveBar(async (btn) => {
        const u = server.value.trim();
        if (u && !/^https?:\/\/\S+$/i.test(u)) return showErr(err, L('The speed test server must be an http(s) URL.', 'Server uji kecepatan harus berupa URL http(s).'));
        const o = override.value.trim().toUpperCase();
        if (o && !/^COM\d{1,3}$/.test(o)) return showErr(err, L('The port must look like COMn, e.g. COM9.', 'Port harus berformat COMn, mis. COM9.'));
        const pt = pattern.value.trim();
        if (pt.length > 64) return showErr(err, L('The port name pattern is too long (64 characters at most).', 'Pola nama port terlalu panjang (maksimal 64 karakter).'));
        showErr(err, '');
        const r = await App.saveConfig({ speedTestServer: u, portPattern: pt || '*MD AT*', portOverride: o }, btn);
        if (r) done();
      });
      const done = track(form, bar);

      // modem clock (used for SMS times and scheduled actions)
      const clockBody = h('div', h('div.row.muted', App.spinner(), L('Reading the modem clock…', 'Membaca jam modem…')));
      const stamp = (v) => fmt.date(v) + ' ' + fmt.time(v, true);
      const showClock = (ci) => {
        const d = Math.round(ci.driftSeconds || 0);
        const drift = d === 0 ? L('in step', 'sama persis') : (d > 0 ? '+' : '−') + fmt.dur(Math.abs(d)) + (d > 0 ? L(' ahead', ' lebih cepat') : L(' behind', ' lebih lambat'));
        put(clockBody, kv([
          [L('Modem clock', 'Jam modem'), stamp(ci.modem)],
          [L('Windows clock', 'Jam Windows'), stamp(ci.pc)],
          [L('Difference', 'Selisih'), h('span', App.statusIcon(ci.ok ? 'ok' : 'warn'), ' ', drift)],
        ]));
      };
      const readClock = (btn) => act(btn, () => api('/api/modem/clock'), null, L('The modem clock cannot be read', 'Jam modem tidak dapat dibaca')).then((r) => {
        if (r.ok) showClock(r.data); else put(clockBody, h('p.err-text', { role: 'alert' }, App.errorText(r.error)));
      });
      // the first read is quiet: an error is shown in the card, not as a toast
      api('/api/modem/clock').then(showClock).catch((e) => put(clockBody, h('p.muted', App.errorText(e))));
      const syncBtn = button(L('Set to the Windows time', 'Samakan dengan jam Windows'), { icon: 'clock', onClick: async (e) => {
        const r = await act(e.currentTarget, () => post('/api/modem/clock/sync'), undefined, L('The modem clock was not changed', 'Jam modem tidak diubah'));
        if (r.ok && r.data && r.data.clock) showClock(r.data.clock);
      } });
      const clockCard = card({ title: L('Modem clock', 'Jam modem'), icon: 'clock', sub: L('Used for SMS times and network time stamps', 'Dipakai untuk waktu SMS dan cap waktu jaringan'),
        actions: [button('', { kind: 'ghost', size: 'sm', icon: 'refresh', aria: L('Read again', 'Baca ulang'), onClick: (e) => readClock(e.currentTarget) })] },
      clockBody, h('div.card-foot', syncBtn));
      return h('div.col.g16', card({ title: L('Advanced', 'Lanjutan'), icon: 'wrench', sub: L('Usually nothing to change here', 'Biasanya tidak perlu diubah') }, form, bar.el), clockCard);
    },

    // ------------------------------------------------------------ app
    app() {
      const info = store.info || {};
      const verBody = h('div', kv([[L('Version', 'Versi'), info.version || '–']]));
      api('/api/info').then((i) => {
        store.info = i;
        put(verBody, kv([
          [L('Product', 'Produk'), i.product], [L('Version', 'Versi'), i.version + (i.buildTime ? ' (' + i.buildTime + ')' : '')],
          [L('Service', 'Layanan'), (i.mode === 'service' ? L('Windows service', 'Layanan Windows') : i.mode) + (i.localSystem ? ' · SYSTEM' : i.elevated ? ' · Administrator' : '')],
          [L('Running since', 'Berjalan sejak'), fmt.dateTime(i.started) + ' (' + fmt.dur(i.uptimeSec) + ')'],
          [L('Installed in', 'Terpasang di'), i.installedExe || null], [L('Data', 'Data'), i.dataDir], [L('Included driver', 'Driver disertakan'), i.driverVersion || null], ['Windows', i.windows],
          [L('Distributor', 'Distributor'), '© ' + App.DISTRIBUTOR.year + ' ' + App.DISTRIBUTOR.name],
          [L('Project page', 'Halaman proyek'), h('a', { href: App.DISTRIBUTOR.url, onclick: (e) => { e.preventDefault(); App.openExternal(App.DISTRIBUTOR.url); } }, App.DISTRIBUTOR.url.replace(/^https:\/\//, ''))],
        ]));
      }).catch((e) => verBody.appendChild(h('p.muted.small', App.errorText(e))));
      const winBody = h('div');
      if (App.native.has('fm350_info')) {
        App.native.call('fm350_info').then((w) => put(winBody, kv([[L('Window', 'Jendela'), w.version + (w.installed ? L(' · installed', ' · terpasang') : L(' · portable copy', ' · salinan portabel'))], [L('File', 'Berkas'), w.exe]]))).catch(() => {});
      }
      const folders = App.native.has('fm350_openFolder') ? h('div.card-foot',
        button(L('Program folder', 'Folder program'), { size: 'sm', icon: 'folder', onClick: () => App.openFolder('program') }),
        button(L('Data folder', 'Folder data'), { size: 'sm', icon: 'folder', onClick: () => App.openFolder('data') }),
        button(L('Log folder', 'Folder log'), { size: 'sm', icon: 'folder', onClick: () => App.openFolder('logs') })) : null;
      const about = card({ title: L('About the app', 'Tentang aplikasi'), icon: 'info' }, verBody, winBody, folders);
      const reset = card({ title: L('Restore all settings', 'Kembalikan semua pengaturan'), icon: 'rotate', sub: L('The Claude API key, per-SIM APNs and the SIM slot choice are kept', 'Kunci API Claude, APN per SIM dan pilihan slot SIM tetap disimpan') },
        h('div.card-foot', { style: 'margin-top:0' }, button(L('Restore everything to the defaults', 'Kembalikan semua ke bawaan'), { kind: 'danger', icon: 'rotate', onClick: (e) => resetSection('all', e.currentTarget, L('The manual APN, data plan, notifications, watchdog, network, schedules and theme go back to the defaults.', 'APN manual, paket data, notifikasi, pemantau, jaringan, jadwal dan tema kembali ke bawaan.')) })));
      const un = App.native.has('fm350_uninstall') ? card({ title: L('Uninstall', 'Copot pemasangan'), icon: 'trash', sub: L('Removes the service; the driver stays installed', 'Menghapus layanan, driver tetap terpasang') },
        h('p.muted.small', L('The Windows service, shortcuts and tray icon are removed. Usage data and the SMS archive are kept unless you choose to delete them in the uninstall window.', 'Layanan Windows, pintasan dan ikon tray dihapus. Data pemakaian dan arsip SMS disimpan kecuali Anda memilih menghapusnya di jendela pencopotan.')),
        h('div.card-foot', button(L('Uninstall the app…', 'Copot aplikasi…'), { kind: 'danger', icon: 'trash', onClick: async (e) => {
          const b = e.currentTarget;
          const ok = await App.confirmDialog({ title: L('Uninstall Dashboard Fibocom FM350 GL?', 'Copot Dashboard Fibocom FM350 GL?'), text: [L('The modem is disconnected cleanly, and nothing connects it again until you install the app again. Other networks, such as Wi-Fi, keep working.', 'Modem diputus dengan rapi, dan tidak ada yang menyambungkannya lagi sampai Anda memasang aplikasi ini kembali. Jaringan lain, seperti Wi-Fi, tetap berjalan.'), L('Windows will ask for administrator permission.', 'Windows akan meminta izin administrator.')], okText: L('Uninstall', 'Copot'), danger: true });
          if (ok) act(b, () => App.native.call('fm350_uninstall'), null, L('The uninstaller did not start', 'Pencopotan tidak dimulai'));
        } }))) : null;
      return h('div.col.g16', about, reset, un);
    },
  };

  async function resetSection(section, btn, note) {
    const names = {
      network: L('the network settings', 'pengaturan jaringan'), watchdog: L('the watchdog settings', 'pengaturan pemantau'),
      notify: L('the notification settings', 'pengaturan notifikasi'), ai: L('the Smart AI settings', 'pengaturan Smart AI'), all: L('all settings', 'semua pengaturan'),
    };
    const ok = await App.confirmDialog({ title: L('Restore ', 'Kembalikan ') + names[section] + L(' to the defaults?', ' ke bawaan?'), text: note ? [note] : [], okText: L('Restore', 'Kembalikan'), danger: section === 'all' });
    if (!ok) return;
    const r = await act(btn, () => post('/api/config/defaults', { section }), L('Settings restored to the defaults', 'Pengaturan dikembalikan ke bawaan'), L('Could not restore the defaults', 'Gagal mengembalikan'));
    if (r.ok) {
      App.setConfig(r.data);
      if (section === 'ai' || section === 'all') App.refreshAIStatus();
    }
  }
})();
