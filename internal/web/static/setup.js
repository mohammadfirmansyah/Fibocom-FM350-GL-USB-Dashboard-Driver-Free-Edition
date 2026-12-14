'use strict';
/* Setup screen: the installation is a mission briefing with Smart AI. The
   conversation is driven by answer buttons (no typing): each button sends a
   fixed choice id to the setup server (no admin rights), which answers,
   reports the preflight checks and launches the elevated installer; this
   page follows its progress and switches the window to the dashboard.
   The EN/ID switch changes this screen, the server's answers and the
   installer it launches. */
(function () {
  const { h, put, icon, button, fmt, api, post, L } = App;

  const STEPS = () => [
    ['elevate', L('Administrator approval (UAC)', 'Persetujuan administrator (UAC)')],
    ['prepare', L('Preparing the data folders', 'Menyiapkan folder data')],
    ['legacy', L('Stopping old scripts', 'Menghentikan skrip lama'), 'legacy'],
    ['service-stop', L('Stopping the previous version', 'Menghentikan versi sebelumnya'), 'upgrade'],
    ['copy', L('Copying the app', 'Menyalin aplikasi')],
    ['driver', L('Installing the modem driver', 'Memasang driver modem')],
    ['service', L('Setting up the Windows service', 'Menyiapkan layanan Windows')],
    ['shortcuts', L('Shortcuts, tray icon & Apps entry', 'Pintasan, ikon tray & Apps')],
    ['start', L('Starting the service', 'Memulai layanan')],
    ['verify', L('Making sure the service is ready', 'Memastikan layanan siap')],
  ];
  const VERB = (mode) => ({
    install: L('Install now', 'Pasang sekarang'), upgrade: L('Update now', 'Perbarui sekarang'),
    reinstall: L('Reinstall', 'Pasang ulang'), downgrade: L('Install this version', 'Pasang versi ini'),
  })[mode] || L('Install now', 'Pasang sekarang');
  // replies made on this screen (errors, results) offer these choices; their
  // labels are computed when shown, so they follow a language switch
  const LOCAL = {
    install: () => ({ id: 'install', label: VERB(rep && rep.mode), primary: true }),
    recheck: () => ({ id: 'recheck', label: L('Check my computer again', 'Periksa ulang komputer') }),
    admin: () => ({ id: 'admin', label: L('Why are administrator rights needed?', 'Kenapa perlu izin administrator?') }),
    whyNot: () => ({ id: 'why_not', label: L("Why can't it be installed yet?", 'Kenapa belum bisa dipasang?') }),
  };
  const ACTIONS = new Set(['install', 'start_service']);

  let rep = null;          // last preflight report
  let installing = false;
  let finished = false;
  let lastProgress = null; // last progress shown (re-rendered after a language switch)
  let progTitleKey = 'installing';
  let asking = false;
  // the answer buttons on offer: the server's follow-ups (or local ones) and
  // the complete question menu; lastChoice re-labels them after a switch
  const dlg = { choices: [], local: null, menu: [], open: false, lastChoice: '' };
  const ui = {};

  // ------------------------------------------------------------ conversation
  function scrollEnd() { requestAnimationFrame(() => { ui.log.scrollTop = ui.log.scrollHeight; }); }
  function addUser(text) {
    ui.log.appendChild(h('div.msg.user', h('div.bubble', text), h('div.msg-meta', L('You · ', 'Anda · ') + fmt.time(new Date()))));
    scrollEnd();
  }
  function aiShell() {
    const bubble = h('div.bubble', h('span.typing', { 'aria-label': L('Smart AI is typing', 'Smart AI sedang menulis') }, h('i'), h('i'), h('i')));
    const el = h('div.msg.ai', h('div.msg-meta', icon('ai', 'sm'), 'Smart AI · ', fmt.time(new Date())), bubble);
    ui.log.appendChild(el);
    scrollEnd();
    return { el, bubble };
  }
  /** Shows an answer; local is a list of LOCAL keys (or null to keep the
      server's choices), extra an optional element under the bubble. */
  function fillAI(shell, text, local, extra) {
    put(shell.bubble, App.markdown(text));
    if (extra) shell.el.appendChild(extra);
    if (local) { dlg.local = local; dlg.open = false; }
    renderOptions();
    scrollEnd();
  }
  function addAI(text, local, extra) { const s = aiShell(); fillAI(s, text, local || [], extra); return s; }

  /** Sends one answer button to the setup assistant. */
  async function choose(c) {
    if (asking) return;
    if (c.id && c.label) addUser(c.label);
    asking = true;
    renderOptions();
    const shell = aiShell();
    try {
      const r = await post('/api/setup/chat', { choice: c.id || '' });
      dlg.lastChoice = c.id || '';
      dlg.menu = r.menu || [];
      if (c.id === 'recheck') loadStatus();
      if (r.action === 'install' && (installing || finished)) {
        asking = false;
        fillAI(shell, installing ? L('The installation is running — follow its progress in the mission panel.', 'Pemasangan sedang berjalan — lihat kemajuannya di panel misi.') : L('The app is already installed.', 'Aplikasi sudah terpasang.'), []);
        return;
      }
      dlg.choices = r.choices || [];
      dlg.local = null;
      dlg.open = false;
      asking = false;
      fillAI(shell, r.text);
      if (r.action === 'install') install();
      else if (r.action === 'start_service') startService();
    } catch (e) {
      asking = false;
      fillAI(shell, L('Sorry, something went wrong: ', 'Maaf, terjadi galat: ') + App.errorText(e), ['recheck']);
    }
  }
  /** After a language switch: the same choices, labelled in the new language. */
  async function relabelOptions() {
    try {
      const r = await post('/api/setup/chat', { choice: ACTIONS.has(dlg.lastChoice) ? '' : dlg.lastChoice });
      dlg.menu = r.menu || [];
      if (!dlg.local) dlg.choices = r.choices || [];
      // nothing asked yet: the greeting itself is said in the new language
      const said = ui.log.querySelectorAll('.msg');
      if (said.length === 1 && !dlg.lastChoice && !installing && !finished && r.text) put(said[0].querySelector('.bubble'), App.markdown(r.text));
    } catch (e) { /* keep the old labels */ }
    renderOptions();
  }

  // ------------------------------------------------------------ answer buttons
  function currentOptions() {
    const base = dlg.open ? dlg.menu : dlg.local ? dlg.local.map((k) => LOCAL[k]()) : dlg.choices;
    // the install action is not offered while it runs or once it is done
    return base.filter((c) => !(ACTIONS.has(c.id) && (installing || finished)) && !(c.id === 'install' && rep && !rep.ready));
  }
  function renderOptions() {
    if (!ui.options) return;
    const opts = currentOptions().slice(0, dlg.open ? 30 : 6);
    const list = h('div.dlg-list', { role: 'group', 'aria-label': dlg.open ? L('All questions', 'Semua pertanyaan') : L('Suggested replies', 'Balasan yang disarankan') });
    opts.forEach((c, i) => {
      const b = h('button.dlg-opt' + (c.primary ? '.primary' : ''), { type: 'button', disabled: asking, dataset: { id: c.id } },
        h('span.dlg-num', { 'aria-hidden': 'true' }, i < 9 ? String(i + 1) : '·'),
        h('span.dlg-label', c.label),
        icon(c.primary ? 'zap' : 'chevronRight', 'sm'));
      b.addEventListener('click', () => choose(c));
      list.appendChild(b);
    });
    const more = dlg.menu.length ? button(dlg.open ? L('Back to the suggested replies', 'Kembali ke balasan yang disarankan') : L(`All questions (${dlg.menu.length})`, `Semua pertanyaan (${dlg.menu.length})`),
      { kind: 'ghost', size: 'sm', icon: dlg.open ? 'chevronLeft' : 'list', disabled: asking, onClick: () => { dlg.open = !dlg.open; renderOptions(); } }) : null;
    put(ui.options,
      h('div.dlg-head', h('span.dlg-title', dlg.open ? L('All questions', 'Semua pertanyaan') : L('Choose a reply', 'Pilih balasan')), h('span.grow'), more),
      opts.length ? list : h('div.dlg-empty', asking ? L('Smart AI is answering…', 'Smart AI sedang menjawab…') : L('Choose “All questions” to ask something else.', 'Pilih “Semua pertanyaan” untuk bertanya hal lain.')));
  }
  function onKey(e) {
    if (e.ctrlKey || e.metaKey || e.altKey || !/^[1-9]$/.test(e.key)) return;
    const t = e.target;
    if (t && (t.closest('input, textarea, select, [contenteditable]') || t.closest('.modal-back'))) return;
    const b = ui.options && ui.options.querySelectorAll('button.dlg-opt')[Number(e.key) - 1];
    if (b && !b.disabled) { e.preventDefault(); b.click(); }
  }

  // ------------------------------------------------------------ preflight
  async function loadStatus() {
    put(ui.checks, h('div.row.muted', App.spinner(), L('Scanning the computer…', 'Memindai komputer…')));
    try {
      rep = await api('/api/setup/status');
      renderStatus();
    } catch (e) {
      put(ui.checks, h('p.err-text', { role: 'alert' }, App.errorText(e)),
        h('div.row', button(L('Scan again', 'Pindai ulang'), { size: 'sm', icon: 'refresh', onClick: loadStatus })));
    }
  }
  function renderStatus() {
    if (!rep) return;
    const checks = rep.checks || [];
    const okN = checks.filter((c) => c.status === 'ok').length;
    put(ui.checks,
      h('div.scan-sum', App.meter(checks.length ? (okN / checks.length) * 100 : 0, rep.ready ? 'good' : 'crit', { label: L('Checks passed', 'Pemeriksaan lolos') }),
        h('span.small.muted.tnum', L(`${okN}/${checks.length} OK`, `${okN}/${checks.length} OK`))),
      h('div.list', checks.map((c) => h('div.list-item',
        App.statusIcon(c.status),
        h('div.li-body', h('div.li-title', c.title), h('div.li-text', c.detail))))));
    ui.installLabel.textContent = VERB(rep.mode);
    ui.installBtn.disabled = !rep.ready || installing || finished;
    ui.installHint.textContent = !rep.ready ? L('Cannot be installed yet — see the failed checks in the system scan.', 'Belum bisa dipasang — lihat pemeriksaan yang gagal di pemindaian sistem.')
      : rep.mode === 'downgrade' ? L('The installed version is newer than this file. Install only if you really want to go back to this version.', 'Versi terpasang lebih baru dari berkas ini. Pasang hanya bila Anda memang ingin kembali ke versi ini.')
        : L('Windows asks for administrator permission once. No internet needed.', 'Windows akan meminta izin administrator satu kali. Tidak perlu internet.');
    const st = rep.state || {};
    put(ui.extra,
      st.installed && st.serviceExists && !st.serviceRunning ? button(L('Start the installed service', 'Jalankan layanan yang terpasang'), { icon: 'play', block: true, onClick: () => choose({ id: 'start_service', label: L('Start the installed service', 'Jalankan layanan yang terpasang') }) }) : null,
      st.apiAlive && App.native.has('fm350_switchToService') ? button(rep.mode === 'upgrade' ? L('Open the dashboard without updating', 'Buka dasbor tanpa memperbarui') : L('Open the dashboard without reinstalling', 'Buka dasbor tanpa memasang ulang'), { icon: 'chevronRight', block: true, onClick: () => switchToService(true) }) : null);
    renderOptions();
  }

  // ------------------------------------------------------------ install
  function stepList(cur, ok) {
    const want = (s) => !s[2] || (s[2] === 'legacy' ? rep && (rep.legacy || []).length : rep && (rep.mode === 'upgrade' || rep.mode === 'reinstall' || rep.mode === 'downgrade')) || s[0] === cur;
    const steps = STEPS().filter(want);
    const idx = steps.findIndex((s) => s[0] === cur);
    return h('div.progress-steps', steps.map((s, i) => {
      const state = ok || (idx >= 0 && i < idx) ? 'done' : i === idx ? 'current' : '';
      return h('div.ps' + (state ? '.' + state : ''), state === 'done' ? icon('checkCircle', 'sm') : state === 'current' ? App.spinner('sm') : icon('dot', 'sm'), s[1]);
    }));
  }
  function setProgTitle(key) {
    progTitleKey = key;
    ui.progTitle.textContent = key === 'done' ? L('Mission complete', 'Misi selesai') : key === 'failed' ? L('Installation failed', 'Pemasangan gagal') : L('Installing…', 'Memasang…');
  }
  function showProgress(p) {
    lastProgress = p;
    ui.progCard.hidden = false;
    const pct = Math.max(1, Math.min(100, p.percent || 0));
    put(ui.progBody,
      App.meter(p.done ? 100 : pct, p.done && !p.ok ? 'crit' : 'good', { lg: true, label: L('Installation progress', 'Kemajuan pemasangan') }),
      h('div.row.mt-8', h('span.strong.tnum', (p.done ? 100 : pct) + '%'), h('span.muted.grow', p.message || '')),
      h('div.mt-12', stepList(p.step, p.done && p.ok)),
      (p.log || []).length ? h('details.mt-12', h('summary.small.muted', L('Technical details (', 'Rincian teknis (') + p.log.length + L(' lines)', ' baris)')), h('div.terminal', { style: 'height:180px' }, p.log.join('\n'))) : null);
  }
  function hideProgress() { ui.progCard.hidden = true; lastProgress = null; }
  async function install() {
    if (installing || finished) return;
    if (rep && !rep.ready) { addAI(L('The installation cannot continue yet — check the failed items in the system scan.', 'Pemasangan belum bisa dilanjutkan — periksa item yang gagal di pemindaian sistem.'), ['whyNot', 'recheck']); return; }
    installing = true;
    App.busy(ui.installBtn, true);
    ui.installBtn.disabled = true;
    renderOptions();
    setProgTitle('installing');
    showProgress({ step: 'elevate', percent: 1, message: L('Waiting for administrator approval (UAC)…', 'Menunggu persetujuan administrator (UAC)…') });
    try {
      await post('/api/setup/install', { desktop: ui.optDesktop.checked, tray: ui.optTray.checked });
    } catch (e) {
      installing = false;
      App.busy(ui.installBtn, false);
      hideProgress();
      renderStatus();
      const verb = VERB(rep && rep.mode);
      if (e.code === 'elevation_cancelled') {
        addAI(L('The administrator prompt was cancelled, so nothing was changed on your computer. When you are ready, choose **', 'Persetujuan administrator dibatalkan, jadi belum ada yang diubah di komputer Anda. Bila sudah siap, pilih **') + verb +
          L('** and answer **Yes** in the Windows prompt.', '** lalu jawab **Ya** pada jendela Windows.'), ['install', 'admin']);
      } else {
        addAI(L('The installer could not start: ', 'Pemasang tidak dapat dimulai: ') + App.errorText(e), ['install', 'recheck']);
      }
      return;
    }
    poll(Date.now(), 0);
  }
  async function poll(started, misses) {
    let p;
    try {
      p = await api('/api/setup/progress');
    } catch (e) {
      // a short hiccup (busy disk, sleep) is retried before giving up
      if (misses < 5) { setTimeout(() => poll(started, misses + 1), 1000); return; }
      return failed({ error: App.errorText(e), step: '' });
    }
    if (p && p.running === false) {
      // nothing running: the window was reloaded after the installer ended
      if (Date.now() - started < 4000) { setTimeout(() => poll(started, 0), 600); return; }
      installing = false;
      App.busy(ui.installBtn, false);
      hideProgress();
      loadStatus();
      return;
    }
    showProgress(p);
    if (!p.done) { setTimeout(() => poll(started, 0), 500); return; }
    installing = false;
    App.busy(ui.installBtn, false);
    if (p.ok) succeeded(p); else failed(p);
  }
  function succeeded(p) {
    finished = true;
    ui.installBtn.disabled = true;
    setProgTitle('done');
    const warn = (p.warnings || []).length ? L('\n\nNotes:\n', '\n\nCatatan:\n') + p.warnings.map((w) => '- ' + w).join('\n') : '';
    const native = App.native.has('fm350_switchToService');
    addAI(L('Mission complete! **Dashboard Fibocom FM350 GL ', 'Misi selesai! **Dashboard Fibocom FM350 GL ') + (p.version || '') +
      L('** is installed and its service is running. From now on the modem connects automatically every time Windows starts, your data usage is counted, and the connection repairs itself when it drops.',
        '** sudah terpasang dan layanannya berjalan. Mulai sekarang modem tersambung otomatis setiap Windows menyala, pemakaian data dihitung, dan koneksi dipulihkan sendiri bila putus.') + warn +
      (native ? L('\n\nOpening the dashboard now…', '\n\nSaya buka dasbor sekarang…') : L('\n\nOpen **Dashboard Fibocom FM350 GL** from the Start menu to continue.', '\n\nBuka **Dashboard Fibocom FM350 GL** dari menu Start untuk melanjutkan.')), []);
    if (native) setTimeout(() => switchToService(false), 1800);
  }
  function failed(p) {
    installing = false;
    App.busy(ui.installBtn, false);
    setProgTitle('failed');
    if (p.percent != null) showProgress(Object.assign({}, p, { done: true, ok: false }));
    const label = (STEPS().find((s) => s[0] === p.step) || [0, ''])[1];
    const extra = App.native.has('fm350_openFolder') ? h('div.row', button(L('Open the log folder', 'Buka folder log'), { size: 'sm', icon: 'folder', onClick: () => App.openFolder('logs') })) : null;
    addAI(L('The installation stopped', 'Pemasangan berhenti') + (label ? L(' at the step **', ' pada langkah **') + label + '**' : '') + ': ' + (p.error || L('unknown error', 'galat tidak diketahui')) +
      L('\n\nYou can try again. If the error keeps coming back, unplug and replug the modem or restart the computer, then try again.',
        '\n\nAnda bisa mencoba lagi. Bila galat berulang, cabut lalu colokkan kembali modem, atau mulai ulang komputer, lalu coba lagi.'), ['install', 'recheck'], extra);
    renderStatus();
  }
  async function startService() {
    const shell = aiShell();
    try {
      await post('/api/setup/start-service');
      finished = true;
      fillAI(shell, L('The service is running again. ', 'Layanan berjalan kembali. ') + (App.native.has('fm350_switchToService') ? L('Opening the dashboard…', 'Membuka dasbor…') : L('Open the dashboard from the Start menu.', 'Buka dasbor dari menu Start.')), []);
      if (App.native.has('fm350_switchToService')) setTimeout(() => switchToService(false), 800);
    } catch (e) {
      const verb = rep ? VERB(rep.mode) : L('Reinstall', 'Pasang ulang');
      fillAI(shell, L('The service could not be started: ', 'Layanan tidak dapat dijalankan: ') + App.errorText(e) + L('\n\nChoose **', '\n\nPilih **') + verb + L('** to repair it.', '** untuk memperbaikinya.'), ['install', 'recheck']);
    }
  }
  async function switchToService(manual, attempt) {
    attempt = attempt || 0;
    try {
      await App.native.call('fm350_switchToService');
    } catch (e) {
      if (!manual && attempt < 10) { setTimeout(() => switchToService(false, attempt + 1), 2000); return; }
      addAI(L('The dashboard cannot be opened yet: ', 'Dasbor belum bisa dibuka: ') + App.errorText(e), [], h('div.row', button(L('Try to open the dashboard', 'Coba buka dasbor'), { kind: 'primary', size: 'sm', icon: 'chevronRight', onClick: () => switchToService(true) })));
    }
  }

  // ------------------------------------------------------------ language
  async function chooseLang(l) {
    l = l === 'id' ? 'id' : 'en';
    if (l === App.lang()) return;
    // the setup server switches first, so its next answers (and the installer) follow
    try { await post('/api/setup/lang', { lang: l }); } catch (e) { App.toast('error', L('Language not saved', 'Bahasa tidak disimpan'), App.errorText(e)); }
    App.setLang(l, { user: true });
  }

  // ------------------------------------------------------------ layout
  function build() {
    const root = document.getElementById('app');
    document.title = L('Setup', 'Pemasangan') + ' — Dashboard Fibocom FM350 GL';
    const boot = window.__FM350 || {};
    // the conversation survives a language switch
    if (!ui.log) ui.log = h('div.chat-log', { role: 'log', 'aria-live': 'polite' });
    ui.log.setAttribute('aria-label', L('Setup conversation', 'Percakapan pemasangan'));
    ui.options = h('div.dialogue');
    const guide = h('section.panel.setup-guide', { 'aria-label': 'Smart AI' },
      h('div.panel-head', h('span.ai-orb', icon('ai')), h('div.grow', h('div.panel-title', 'Smart AI'), h('div.small.muted', L('Setup guide · works without internet', 'Pemandu pemasangan · bekerja tanpa internet'))),
        h('span.tag.accent', L('Briefing', 'Pengarahan'))),
      ui.log, ui.options);

    ui.checks = h('div');
    const checksCard = App.card({ title: L('System scan', 'Pemindaian sistem'), icon: 'radar', actions: [button('', { kind: 'ghost', size: 'sm', icon: 'refresh', aria: L('Scan again', 'Pindai ulang'), onClick: loadStatus })] }, ui.checks);

    const desktopOn = ui.optDesktop ? ui.optDesktop.checked : true;
    const trayOn = ui.optTray ? ui.optTray.checked : true;
    ui.optDesktop = h('input', { type: 'checkbox', checked: desktopOn });
    ui.optTray = h('input', { type: 'checkbox', checked: trayOn });
    ui.installBtn = button(VERB(rep && rep.mode), { kind: 'primary', size: 'lg', icon: 'download', disabled: true });
    ui.installBtn.classList.add('block');
    ui.installLabel = ui.installBtn.querySelector('.label');
    ui.installBtn.addEventListener('click', () => { addUser(ui.installLabel.textContent); install(); });
    ui.installHint = h('div.hint');
    ui.extra = h('div.col', { style: 'gap:8px' });
    const optCard = App.card({ title: L('Mission: install', 'Misi: pemasangan'), icon: 'rocket', cls: 'mission' },
      h('div.col', { style: 'gap:10px' },
        h('label.check', ui.optDesktop, L('Desktop shortcut', 'Pintasan di desktop')),
        h('label.check', ui.optTray, L('Tray icon when Windows starts (notifications & quick menu)', 'Ikon tray saat masuk Windows (notifikasi & menu cepat)')),
        ui.installBtn, ui.installHint, ui.extra));

    ui.progTitle = h('div.card-title');
    ui.progBody = h('div');
    ui.progCard = h('section.card.progress-card', { hidden: true, 'aria-live': 'polite' }, h('div.card-head', h('span.icon-box', icon('download')), h('div.grow', ui.progTitle)), ui.progBody);
    setProgTitle(progTitleKey);

    const langSeg = App.seg([['en', 'EN'], ['id', 'ID']], App.lang(), chooseLang, L('Language', 'Bahasa'));
    langSeg.classList.add('lang-seg');
    langSeg.title = L('Language: English / Bahasa Indonesia', 'Bahasa: English / Bahasa Indonesia');

    put(root, h('div.setup',
      h('div.backdrop', { 'aria-hidden': 'true' }, h('i.b1'), h('i.b2'), h('i.grid')),
      h('header.setup-top',
        h('img', { src: 'icon.png', alt: '' }),
        h('div.grow', h('div.t1', 'Dashboard Fibocom FM350 GL'), h('div.t2', L('Setup guided by Smart AI', 'Pemasangan dipandu Smart AI') + (boot.version ? L(' · version ', ' · versi ') + boot.version : ''))),
        langSeg,
        App.native.has('fm350_close') ? button(L('Close', 'Tutup'), { kind: 'ghost', icon: 'x', onClick: async () => {
          if (installing) { App.toast('warn', L('The installation is running', 'Pemasangan sedang berjalan'), L('Wait until it finishes before closing the window.', 'Tunggu sampai selesai sebelum menutup jendela.')); return; }
          App.native.call('fm350_close');
        } }) : null),
      h('main.setup-main', guide, h('aside.setup-side', ui.progCard, optCard, checksCard)),
      App.footer()));
    // restore the state shown before a rebuild
    if (rep) renderStatus();
    if (installing) { App.busy(ui.installBtn, true); ui.installBtn.disabled = true; }
    if (lastProgress) showProgress(lastProgress);
    renderOptions();
  }

  App.Setup = {
    async start() {
      // the setup server knows the language last used on this computer
      try {
        const info = await api('/api/info');
        if (info && info.lang && info.lang !== App.lang()) App.setLang(info.lang);
      } catch (e) { /* keep the local choice */ }
      App.bus.on('lang', () => { build(); loadStatus(); relabelOptions(); });
      document.addEventListener('keydown', onKey);
      build();
      await loadStatus();
      // the window may have been reloaded while the installer runs
      try {
        const p = await api('/api/setup/progress');
        if (p && p.running !== false && !p.done) {
          installing = true;
          App.busy(ui.installBtn, true);
          ui.installBtn.disabled = true;
          addAI(L('The installation is running — I am following its progress in the mission panel.', 'Pemasangan sedang berjalan — saya pantau kemajuannya di panel misi.'), []);
          relabelOptions();
          poll(Date.now(), 0);
          return;
        }
      } catch (e) { /* not running */ }
      await choose({ id: '' });
      const first = ui.options.querySelector('button.dlg-opt');
      if (first) first.focus();
    },
  };
})();
