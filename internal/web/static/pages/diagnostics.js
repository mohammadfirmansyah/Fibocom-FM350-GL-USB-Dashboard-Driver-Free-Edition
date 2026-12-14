'use strict';
/* Diagnostics: the check-up with one-click fixes, quick repairs, everything
   the modem reports (read-only AT inventory, identifiers masked), device /
   Windows network / data session details, the AT terminal (risky commands
   need confirmation) beside the dictionary of all AT commands, logs and the
   support report (identifiers and addresses masked, messages left out). */
(function () {
  const { h, put, icon, button, fmt, api, post, act, store, card, kv, L } = App;

  // action id → [label, icon, run, confirm text, page]; built per call so
  // the labels follow the language
  const ACTIONS = () => ({
    install_driver: [L('Install the driver', 'Pasang driver'), 'cpu', () => post('/api/driver/install')],
    reset_usb: [L('Reset USB', 'Reset USB'), 'usb', () => post('/api/modem/reset-usb'), L("Windows disconnects and reconnects the modem's USB device.", 'Windows memutus dan menyambungkan ulang perangkat USB milik modem.')],
    stop_legacy: [L('Stop the old scripts', 'Hentikan skrip lama'), 'terminal', () => post('/api/legacy/stop').then((r) => ({ message: r && r.stopped ? L(`${r.stopped} old script(s) stopped`, `${r.stopped} skrip lama dihentikan`) : L('No old script is running', 'Tidak ada skrip lama yang berjalan') }))],
    restart_radio: [L('Restart the radio', 'Mulai ulang radio'), 'refresh', () => post('/api/radio/restart')],
    connect: [L('Connect', 'Sambungkan'), 'power', () => post('/api/connect')],
    reconnect: [L('Reconnect', 'Sambung ulang'), 'refresh', () => post('/api/reconnect')],
    esim_notifications: [L('Send notifications', 'Kirim notifikasi'), 'send', () => post('/api/esim/notifications/process').then((r) => ({
      message: (r && r.sent ? L(`${r.sent} notification(s) sent`, `${r.sent} notifikasi terkirim`) : L('No notification sent', 'Tidak ada notifikasi terkirim')) + (r && r.failed ? L(`, ${r.failed} failed`, `, ${r.failed} gagal`) : ''),
    }))],
    usage_override: [L('Stay connected', 'Lanjutkan tersambung'), 'power', () => post('/api/usage/override')],
    install: [L('Install the app', 'Pasang aplikasi'), 'download', null],
    unlock_pin: [L('Unlock the SIM', 'Buka SIM'), 'unlock', null, null, 'sim'],
    enter_puk: [L('Enter the PUK', 'Masukkan PUK'), 'key', null, null, 'sim'],
    sim_menu: [L('SIM & eSIM', 'SIM & eSIM'), 'sim', null, null, 'sim'],
  });

  async function runAction(id, btn, after) {
    const a = ACTIONS()[id];
    if (!a) return;
    if (id === 'install') {
      App.modal({ title: L('Install as a Windows service', 'Pasang sebagai layanan Windows'), icon: 'download', body: [
        h('p', L('To connect automatically from Windows start and to apply network settings, the app must be installed as a Windows service.', 'Agar modem tersambung otomatis sejak Windows menyala dan pengaturan jaringan dapat diterapkan, aplikasi perlu dipasang sebagai layanan Windows.')),
        h('p.muted', L('Close this window and run "Dashboard Fibocom FM350 GL.exe" — Smart AI guides the installation (administrator approval is asked once).', 'Tutup jendela ini, lalu jalankan berkas "Dashboard Fibocom FM350 GL.exe" — Smart AI akan memandu pemasangan (persetujuan administrator diminta sekali).')),
      ], actions: [{ label: L('Got it', 'Mengerti'), kind: 'primary' }] });
      return;
    }
    if (a[4]) { App.go(a[4]); return; }
    if (a[3]) {
      const ok = await App.confirmDialog({ title: a[0] + '?', text: [a[3], L('The connection drops briefly.', 'Koneksi terputus sebentar.')], okText: a[0], danger: true });
      if (!ok) return;
    }
    const r = await act(btn, a[2]);
    if (r.ok && after) after();
  }

  const STATUS = () => ({
    ok: ['good', L('answered', 'terjawab')],
    empty: ['', L('empty', 'kosong')],
    unsupported: ['warn', L('not offered', 'tidak tersedia')],
    error: ['crit', L('error', 'galat')],
  });

  App.page('diagnostics', {
    title: () => L('Diagnostics', 'Diagnostik'),
    mount(el, ctx) {
      // ------------------------------------------------ check-up
      const runBtn = button(L('Run the check-up', 'Jalankan pemeriksaan'), { kind: 'primary', icon: 'diagnostics' });
      const diagBody = h('div');
      const diagCard = card({ title: L('Full check-up', 'Pemeriksaan menyeluruh'), icon: 'diagnostics', sub: L('USB, driver, SIM, network, Windows and internet', 'USB, driver, SIM, jaringan, Windows dan internet'), actions: [runBtn] }, diagBody);
      function renderDiag(d) {
        topGrid.classList.toggle('done', !!d);
        if (!d) { put(diagBody, App.empty(L('No check-up yet. Press "Run the check-up" (about 30 seconds).', 'Belum ada pemeriksaan. Tekan "Jalankan pemeriksaan" (±30 detik).'), 'diagnostics')); return; }
        const order = { fail: 0, warn: 1, info: 2, ok: 3, skip: 4 };
        const checks = (d.checks || []).slice().sort((a, b) => (order[a.status] ?? 5) - (order[b.status] ?? 5));
        const acts = ACTIONS();
        put(diagBody,
          h('div.banner.' + (d.status === 'fail' ? 'crit' : d.status === 'warn' ? 'warn' : 'info'), App.statusIcon(d.status === 'fail' ? 'fail' : d.status === 'warn' ? 'warn' : 'ok'),
            h('div.grow', h('div.b-title', d.summary || L('Check-up finished', 'Pemeriksaan selesai')), h('div.small', L('Checked ', 'Diperiksa ') + fmt.dateTime(d.time))),
            d.status !== 'ok' ? button(L('Ask Smart AI', 'Tanya Smart AI'), { size: 'sm', icon: 'ai', onClick: () => App.askAI('fix.diagnose') }) : null),
          h('div.list.mt-8.diag-checks', checks.map((c) => h('div.list-item',
            App.statusIcon(c.status),
            h('div.li-body', h('div.li-title', c.title), h('div.li-text', c.detail), c.fix ? h('div.li-text', h('strong', L('Advice: ', 'Saran: ')), c.fix) : null),
            c.action && c.status !== 'ok' ? button((acts[c.action] || [L('Fix', 'Perbaiki')])[0], { size: 'sm', icon: (acts[c.action] || [0, 'wrench'])[1], onClick: (e) => runAction(c.action, e.currentTarget, () => setTimeout(runDiag, 3000)) }) : null))));
      }
      async function runDiag() {
        put(diagBody, h('div.row.muted', App.spinner(), L('Checking the modem, SIM, network and Windows…', 'Memeriksa modem, SIM, jaringan dan Windows…')));
        const r = await act(runBtn, () => post('/api/diagnose'), null, L('Check-up failed', 'Pemeriksaan gagal'));
        if (!ctx.alive) return;
        renderDiag(r.ok ? r.data : null);
      }
      runBtn.addEventListener('click', runDiag);

      // ------------------------------------------------ quick fixes
      const fixBody = h('div.col.diag-fixes');
      const fixCard = card({ title: L('Quick fixes', 'Perbaikan cepat'), icon: 'wrench' }, fixBody);
      const topGrid = h('div.grid.g-main.diag-top', diagCard, fixCard);
      function renderFixes(s) {
        const present = s.device && s.device.present;
        put(fixBody,
          button(L('Reconnect', 'Sambung ulang'), { icon: 'refresh', disabled: !present, onClick: (e) => runAction('reconnect', e.currentTarget) }),
          button(L('Restart the radio', 'Mulai ulang radio'), { icon: 'signal', disabled: !present, onClick: (e) => runAction('restart_radio', e.currentTarget) }),
          button(L('Reboot the modem', 'Nyalakan ulang modem'), { icon: 'rotate', disabled: !present, onClick: async (e) => {
            const b = e.currentTarget;
            const ok = await App.confirmDialog({ title: L('Reboot the modem?', 'Nyalakan ulang modem?'), text: [L('The modem switches off and on again (about 30 seconds).', 'Modem dimatikan dan dinyalakan kembali (±30 detik).')], okText: L('Reboot', 'Nyalakan ulang'), danger: true });
            if (ok) act(b, () => post('/api/modem/reboot'));
          } }),
          button(L('Reset the USB device', 'Reset perangkat USB'), { icon: 'usb', onClick: (e) => runAction('reset_usb', e.currentTarget) }),
          button(L('Reinstall the driver', 'Pasang ulang driver'), { icon: 'cpu', onClick: (e) => runAction('install_driver', e.currentTarget) }),
          s.legacy && s.legacy.length ? button(L(`Stop ${s.legacy.length} old script(s)`, `Hentikan ${s.legacy.length} skrip lama`), { icon: 'terminal', onClick: (e) => runAction('stop_legacy', e.currentTarget) }) : null,
          button(L('Let Smart AI find the fix', 'Minta Smart AI mencari perbaikan'), { kind: 'primary', icon: 'ai', onClick: () => App.askAI('fix') }));
      }

      // ------------------------------------------------ everything the modem reports
      const invBtn = button(L('Read everything now', 'Baca semua sekarang'), { icon: 'refresh' });
      const invCopy = button('', { kind: 'ghost', size: 'sm', icon: 'copy', aria: L('Copy the list (masked)', 'Salin daftar (tersamar)') });
      const invAsk = button('', { kind: 'ghost', size: 'sm', icon: 'ai', aria: L('Ask Smart AI about the modem data', 'Tanya Smart AI tentang data modem'), onClick: () => App.askAI('fix.inventory') });
      const invFilter = h('input', { type: 'search', placeholder: L('Filter: name, value or AT command', 'Saring: nama, nilai atau perintah AT'), 'aria-label': L('Filter the modem data', 'Saring data modem'), style: 'max-width:280px' });
      const invOnlyProblems = h('label.check.small', h('input', { type: 'checkbox' }), L('Only empty / not offered / errors', 'Hanya kosong / tidak tersedia / galat'));
      const invHead = h('div');
      const invList = h('div.inv-list');
      const invCard = card({
        title: L('Everything the modem reports', 'Semua data modem'), icon: 'list',
        sub: L('Read-only AT commands — nothing is changed; identifiers are masked', 'Perintah AT baca-saja — tidak ada yang diubah; identitas disamarkan'),
        actions: [invBtn, invCopy, invAsk],
      }, h('div.col.g12', invHead, h('div.filter-row', invFilter, invOnlyProblems), invList));
      let inv = null, invOpen = new Set(['device', 'sim']);
      function factsBySection(list) {
        const by = {};
        for (const f of list) (by[f.section] = by[f.section] || []).push(f);
        return by;
      }
      function renderInv() {
        if (!inv || !(inv.facts || []).length) {
          put(invHead);
          put(invList, App.empty(L('Not read yet. "Read everything now" asks the modem about 50 read-only questions (5–15 seconds).', 'Belum dibaca. "Baca semua sekarang" menanyakan ±50 pertanyaan baca-saja ke modem (5–15 detik).'), 'list'));
          return;
        }
        const st = STATUS();
        const c = inv.counts || {};
        put(invHead, h('div.inv-sum',
          h('span.tag.good', (c.ok || 0) + ' ' + st.ok[1]),
          h('span.tag', (c.empty || 0) + ' ' + st.empty[1]),
          h('span.tag.warn', (c.unsupported || 0) + ' ' + st.unsupported[1]),
          c.error ? h('span.tag.crit', c.error + ' ' + st.error[1]) : null,
          h('span.small.muted', L(`${inv.commands || 0} AT commands · ${fmt.num(inv.seconds || 0, 1)} s · read ${fmt.rel(inv.time)}`, `${inv.commands || 0} perintah AT · ${fmt.num(inv.seconds || 0, 1)} dtk · dibaca ${fmt.rel(inv.time)}`))));
        const q = invFilter.value.trim().toLowerCase();
        const onlyProblems = invOnlyProblems.querySelector('input').checked;
        const facts = (inv.facts || []).filter((f) => {
          if (onlyProblems && f.status === 'ok') return false;
          if (!q) return true;
          return (App.tx(f.label) + ' ' + App.tx(f.value) + ' ' + (f.command || '')).toLowerCase().includes(q);
        });
        const by = factsBySection(facts);
        const secs = (inv.sections || []).filter((s) => (by[s.id] || []).length);
        if (!secs.length) { put(invList, App.empty(L('Nothing matches the filter.', 'Tidak ada yang cocok dengan saringan.'))); return; }
        put(invList, secs.map((s) => {
          const list = by[s.id];
          const problems = list.filter((f) => f.status !== 'ok').length;
          const d = h('details.inv-sec', { open: q || onlyProblems || invOpen.has(s.id) },
            h('summary', icon(s.icon || 'list', 'sm'), h('span.grow', App.tx(s.title)), h('span.br-num', list.length + (problems ? ' · ' + problems + ' ' + L('to note', 'catatan') : ''))),
            h('div.inv-rows', list.map((f) => {
              const [cls, word] = st[f.status] || ['', f.status];
              const raw = (f.raw || []).length ? h('details.inv-raw', h('summary', L('modem reply', 'jawaban modem')), h('pre.mono', f.raw.join('\n'))) : null;
              return h('div.inv-row',
                h('div.inv-label', App.tx(f.label), f.masked ? h('span.tag', { title: L('Identifier masked', 'Identitas disamarkan') }, icon('lock', 'sm')) : null),
                h('div.inv-value', App.tx(f.value) || '–', raw),
                h('div.inv-meta', h('span.tag' + (cls ? '.' + cls : ''), word), f.command ? h('span.inv-cmd', f.command) : null));
            })));
          d.addEventListener('toggle', () => { if (d.open) invOpen.add(s.id); else invOpen.delete(s.id); });
          return d;
        }));
      }
      async function loadInv(fresh) {
        if (fresh) put(invList, h('div.row.muted', App.spinner(), L('Asking the modem… (5–15 seconds)', 'Bertanya ke modem… (5–15 detik)')));
        const r = fresh ? await act(invBtn, () => post('/api/modem/inventory'), null, L('The modem could not be read', 'Modem tidak dapat dibaca'))
          : await api('/api/modem/inventory?cached=1').then((d) => ({ ok: true, data: d })).catch(() => ({ ok: false }));
        if (!ctx.alive) return;
        if (r.ok) inv = r.data;
        renderInv();
      }
      // a copied list is often pasted into a forum: addresses keep only their first part
      const noAddress = (f, t) => (f.key === 'address' || f.key === 'dynamic' ? t.replace(/\b(\d+)(?:\.\d+){3,}/g, '$1.•') : t);
      function invText() {
        if (!inv) return '';
        const by = factsBySection(inv.facts || []);
        const st = STATUS();
        const out = [L('FM350 modem data', 'Data modem FM350') + ' — ' + fmt.dateTime(inv.time), ''];
        for (const s of inv.sections || []) {
          if (!(by[s.id] || []).length) continue;
          out.push('## ' + App.tx(s.title));
          for (const f of by[s.id]) out.push(`- ${App.tx(f.label)}: ${noAddress(f, App.tx(f.value)) || '–'} [${(st[f.status] || [0, f.status])[1]}]${f.command ? ' (' + f.command + ')' : ''}`);
          out.push('');
        }
        return out.join('\n');
      }
      invBtn.addEventListener('click', () => loadInv(true));
      invCopy.addEventListener('click', () => { if (inv) App.copyText(invText(), L('Modem data', 'Data modem')); else App.toast('info', L('Read the modem first', 'Baca modem lebih dulu')); });
      invFilter.addEventListener('input', renderInv);
      invOnlyProblems.querySelector('input').addEventListener('change', renderInv);

      // ------------------------------------------------ details
      const devBody = h('div'), netBody = h('div'), pdpBody = h('div'), appBody = h('div');
      const devCard = card({ title: L('Modem & USB', 'Modem & USB'), icon: 'cpu' }, devBody);
      const netCard = card({ title: L('Windows network', 'Jaringan Windows'), icon: 'monitor' }, netBody);
      const pdpCard = card({ title: L('Data session (PDP)', 'Sesi data (PDP)'), icon: 'globe', actions: [button('', { kind: 'ghost', size: 'sm', icon: 'ai', aria: L('Why did the last connection fail?', 'Kenapa koneksi terakhir gagal?'), onClick: () => App.askAI('fix.lastfail') })] }, pdpBody);
      const appCard = card({ title: L('App & service', 'Aplikasi & layanan'), icon: 'shield' }, appBody);
      let lastDevKey = '', lastFail = null;
      function renderDevice(s) {
        const d = s.device || {}, m = s.modem || {};
        const key = JSON.stringify([App.lang(), d.present, d.usbId, d.atPort, d.adapterName, d.netMode, d.driverVersion, d.driverOk, (d.problems || []).length, m, s.port]);
        if (key === lastDevKey) return;
        lastDevKey = key;
        put(devBody,
          kv([
            ['Modem', m.model ? `${m.manufacturer || ''} ${m.model}`.trim() + (m.isGL16 ? ' (GL-16)' : '') : d.present ? L('Detected, not read yet', 'Terdeteksi, belum terbaca') : L('Not detected', 'Tidak terdeteksi')],
            ['Firmware', m.firmware || null],
            [L('Revision', 'Revisi'), m.revision || null],
            ['IMEI', m.imei ? App.secretValue(m.imei, 'IMEI') : null],
            [L('Serial number', 'Nomor seri'), m.serial ? App.secretValue(m.serial, L('serial number', 'nomor seri')) : null],
            ['USB', d.usbId || null],
            [L('USB network mode', 'Mode jaringan USB'), d.netMode || null],
            [L('AT port', 'Port AT'), s.port ? s.port + (d.atPortName ? ' · ' + d.atPortName : '') : null],
            [L('Network adapter', 'Adaptor jaringan'), d.adapterName || null],
            ['Driver', d.present ? (d.driverOk ? L('Working', 'Berfungsi') : L('Has a problem', 'Bermasalah')) + (d.driverVersion ? L(' · version ', ' · versi ') + d.driverVersion : '') : null],
          ]),
          (d.problems || []).length ? h('div.mt-12', h('div.section-title', L('Device problems', 'Masalah perangkat')), h('div.list.mt-8', d.problems.map((p) => h('div.list-item', App.statusIcon('warn'), h('div.li-body', h('div.li-title', p.name || p.instanceId), h('div.li-text', p.problemText || L('Problem code ', 'Kode masalah ') + p.problem)))))) : null,
          (d.notes || []).length ? h('div.hint.mt-8', d.notes.join(' · ')) : null);
      }
      function renderNet(s) {
        const n = s.net || {};
        put(netBody, kv([
          [L('Adapter', 'Adaptor'), n.alias ? n.alias + (n.ifIndex ? ' (#' + n.ifIndex + ')' : '') : '–'],
          [L('IP address', 'Alamat IP'), n.ip || null],
          ['Gateway', n.gateway || null],
          ['DNS', (n.dns || []).join(', ') || null],
          ['MAC', n.mac || null],
          [L('Link speed', 'Kecepatan tautan'), n.linkSpeedMbps ? fmt.num(n.linkSpeedMbps) + ' Mbps' : null],
          [L('Windows default route', 'Rute default Windows'), n.defaultVia ? n.defaultVia + (n.viaModem ? L(' (modem)', ' (modem)') : '') : null],
          [L('Backup network', 'Jaringan cadangan'), n.fallback || null],
          ['Internet', App.toDate(n.lastCheck) ? (n.internet ? L('Available', 'Tersedia') + (n.latencyMs ? ' · ' + fmt.ms(n.latencyMs) : '') : L('Not answering', 'Tidak merespons')) + ' · ' + fmt.rel(n.lastCheck) : null],
          [L('How it was checked', 'Cara pemeriksaan'), {
            modem: L('Directly through the modem', 'Langsung lewat modem'),
            dns: L("Through the operator's DNS — a VPN/firewall blocks the direct test", 'Lewat DNS operator — VPN/firewall memblokir uji langsung'),
            system: L("Through Windows' route — a VPN/firewall blocks the direct test", 'Lewat rute Windows — VPN/firewall memblokir uji langsung'),
          }[n.checkVia] || null],
        ]));
      }
      function renderPdp(s) {
        const p = s.pdp || {};
        put(pdpBody, kv([
          ['Status', p.active ? L('Active', 'Aktif') : L('Not active', 'Tidak aktif')],
          ['IPv4', p.ip || null],
          ['IPv6', p.ipv6 || null],
          [L('Operator DNS', 'DNS operator'), (p.dns || []).join(', ') || null],
          ['APN', p.apn ? p.apn + (p.netApn && p.netApn !== p.apn ? L(' (network: ', ' (jaringan: ') + p.netApn + ')' : '') : null],
          [L('PDP type', 'Jenis PDP'), p.pdpType || null],
          [L('Recoveries', 'Pemulihan'), s.recovery ? L(`${s.recovery.total || 0} successful since the service started`, `${s.recovery.total || 0} berhasil sejak layanan mulai`) + (s.recovery.failures ? L(` · ${s.recovery.failures} failed in a row`, ` · ${s.recovery.failures} gagal beruntun`) : '') : null],
          [L('Last network failure', 'Kegagalan jaringan terakhir'), lastFail],
        ]));
      }
      function renderApp(i) {
        if (!i) return;
        put(appBody, kv([
          [L('Version', 'Versi'), i.version + (i.buildTime ? ' · ' + i.buildTime : '') + (i.commit ? ' · ' + i.commit : '')],
          ['Mode', i.mode === 'service' ? L('Windows service', 'Layanan Windows') : i.mode],
          [L('Rights', 'Hak'), i.localSystem ? L('SYSTEM (service)', 'SYSTEM (layanan)') : i.elevated ? L('Administrator', 'Administrator') : L('Standard user', 'Pengguna biasa')],
          ['Windows', i.windows],
          [L('Running for', 'Berjalan'), fmt.dur(i.uptimeSec) + ' · PID ' + i.pid],
          [L('Local port', 'Port lokal'), '127.0.0.1:' + i.port],
          [L('Data', 'Data'), i.dataDir],
          ['Log', i.logFile],
          [L('Bundled driver', 'Driver disertakan'), i.driverVersion],
        ]), h('div.card-foot',
          App.native.has('fm350_openFolder') ? button(L('Log folder', 'Folder log'), { size: 'sm', icon: 'folder', onClick: () => App.openFolder('logs') }) : null,
          App.native.has('fm350_openFolder') ? button(L('Data folder', 'Folder data'), { size: 'sm', icon: 'folder', onClick: () => App.openFolder('data') }) : null));
      }

      // ------------------------------------------------ AT terminal
      const term = h('div.terminal', { role: 'log', 'aria-live': 'polite', 'aria-label': L('AT terminal output', 'Keluaran terminal AT'), tabindex: 0 });
      const atIn = h('input.mono', { type: 'text', placeholder: 'AT+CSQ', 'aria-label': L('AT command', 'Perintah AT'), autocomplete: 'off', spellcheck: 'false', maxlength: 512 });
      const atBtn = button(L('Send', 'Kirim'), { kind: 'primary', icon: 'send' });
      const hist = [];
      let hi = -1;
      const tline = (cls, t) => { term.appendChild(h('div' + (cls ? '.' + cls : ''), t)); while (term.childNodes.length > 600) term.firstChild.remove(); term.scrollTop = term.scrollHeight; };
      tline('dim', L('AT terminal straight to the modem. Risky commands (erasing its settings, changing the USB mode, …) ask for confirmation; changing the IMEI is always refused.', 'Terminal AT langsung ke modem. Perintah berisiko (menghapus pengaturannya, mengubah mode USB, dll.) meminta konfirmasi; mengubah IMEI selalu ditolak.'));
      async function sendAT(cmd, confirmed) {
        cmd = String(cmd || '').trim();
        if (!cmd) return;
        lastAT = cmd;
        if (!confirmed) { hist.unshift(cmd); if (hist.length > 50) hist.pop(); hi = -1; tline('cmd', '> ' + cmd); }
        explain();
        App.busy(atBtn, true);
        try {
          const r = await post('/api/at', { command: cmd, confirmed: !!confirmed });
          for (const l of r.lines || []) tline('', l);
          tline(r.ok ? 'ok' : 'err', (r.final || (r.ok ? 'OK' : 'ERROR')) + '  (' + r.durationMs + ' ms)' + (r.error && !r.ok ? ' — ' + r.error : ''));
        } catch (e) {
          if (e.code === 'needs_confirm') {
            const said = App.terms.commandLine(cmd).map((c) => h('p', h('b.mono', c.t.name), ' — ' + c.t.core));
            const ok = await App.confirmDialog({ title: L('Run a risky command?', 'Jalankan perintah berisiko?'), text: [h('code.mono', cmd), ...said, e.message], okText: L('Run', 'Jalankan'), danger: true });
            App.busy(atBtn, false);
            if (ok) return sendAT(cmd, true);
            tline('dim', L('Cancelled.', 'Dibatalkan.'));
            return;
          }
          tline('err', L('Error: ', 'Galat: ') + App.errorText(e));
        } finally { App.busy(atBtn, false); }
      }
      // what a command means, before it is sent: the AT dictionary speaks about
      // the button pointed at, the text being typed or the last command sent
      let lastAT = '';
      const atHelp = h('div.at-help', { role: 'note', 'aria-live': 'polite' });
      const dictList = h('div.table-wrap.at-dict');
      const atList = h('div.at-list', { hidden: true });
      const atBox = h('div.at-box', atList, h('div.input-group', atIn, atBtn));
      function explain(cmd) {
        const c = cmd && cmd.t ? cmd : App.terms.commandLine(cmd || atIn.value || lastAT).pop(); // of several, the one being typed
        atHelp.classList.toggle('empty', !c);
        for (const r of dictList.querySelectorAll('.at-row')) r.classList.toggle('on', !!c && r.dataset.id === c.t.id);
        put(atHelp, c ? App.terms.commandCard(c) : h('span.muted.small', L('Type a command or point at a button: its meaning appears here before you send it.', 'Ketik perintah atau arahkan ke sebuah tombol: artinya muncul di sini sebelum dikirim.')));
      }
      function suggest() {
        const typed = atIn.value.trim();
        const list = typed.length >= 3 && !/[=?]/.test(typed) ? App.terms.commands(typed).slice(0, 6) : [];
        atList.hidden = !list.length;
        put(atList, list.map((o) => {
          const b = h('button.at-opt', { type: 'button' }, h('b.mono', o.name), h('span', o.t.full));
          b.addEventListener('click', () => useAT(o.send));
          b.addEventListener('pointerenter', () => explain(o.send));
          return b;
        }));
      }
      /** Brings the explanation and the input into view (in a narrow window
          the dictionary stands below them). */
      function showAT() {
        const a = atHelp.getBoundingClientRect(), b = atBox.getBoundingClientRect();
        if (a.top < 90 || b.bottom > window.innerHeight - 44) atHelp.scrollIntoView({ block: 'center', behavior: 'smooth' });
      }
      /** Puts a command into the input, explained and ready to send. */
      function useAT(cmd) { atIn.value = cmd; atList.hidden = true; explain(); atIn.focus({ preventScroll: true }); showAT(); }
      const submitAT = () => { const c = atIn.value; atIn.value = ''; atList.hidden = true; sendAT(c); };
      atBtn.addEventListener('click', submitAT);
      atIn.addEventListener('input', () => { explain(); suggest(); });
      atIn.addEventListener('keydown', (e) => {
        if (e.key === 'Enter') { e.preventDefault(); submitAT(); }
        else if (e.key === 'ArrowUp' && hist.length) { e.preventDefault(); hi = Math.min(hist.length - 1, hi + 1); atIn.value = hist[hi]; explain(); }
        else if (e.key === 'ArrowDown') { e.preventDefault(); hi = Math.max(-1, hi - 1); atIn.value = hi >= 0 ? hist[hi] : ''; explain(); }
        else if (e.key === 'Escape') atList.hidden = true;
      });
      atBox.addEventListener('focusout', (e) => { if (!atBox.contains(e.relatedTarget)) atList.hidden = true; });
      const quickAT = ['ATI', 'AT+CSQ', 'AT+COPS?', 'AT+CEREG?', 'AT+CGDCONT?', 'AT+CGPADDR=1', 'AT+CGEQOSRDP=1', 'AT+GTCCINFO?', 'AT+CPIN?', 'AT+CIREG?', 'AT+GTSENRDTEMP=1']
        .map((c) => {
          const b = h('button.chip.mono', { type: 'button' }, c);
          b.addEventListener('click', () => sendAT(c));
          for (const ev of ['pointerenter', 'focus']) b.addEventListener(ev, () => explain(c));
          for (const ev of ['pointerleave', 'blur']) b.addEventListener(ev, () => explain());
          return b;
        });
      const termCard = card({ title: L('AT terminal', 'Terminal AT'), icon: 'terminal', actions: [button('', { kind: 'ghost', size: 'sm', icon: 'trash', aria: L('Clear the terminal', 'Bersihkan terminal'), onClick: () => put(term) })] },
        h('div.col.g12', h('div.suggestions', quickAT), term, atHelp, atBox));
      explain();

      // ------------------------------------------------ the AT dictionary
      // every command, explained in one line; a tap puts it into the terminal
      const dictFind = h('input', { type: 'search', placeholder: L('Search: signal, PIN, AT+CSQ …', 'Cari: sinyal, PIN, AT+CSQ …'), 'aria-label': L('Search the AT commands', 'Cari perintah AT') });
      const dictCount = h('span.pg-prog');
      function renderDict() {
        const q = dictFind.value.trim().toLowerCase(), groups = App.terms.dictionary();
        const all = groups.flatMap((g) => g.list);
        put(dictCount, all.length ? [h('b', all.filter((t) => t.learned).length + '/' + all.length), ' ', L('learned', 'dipelajari')] : null);
        const hit = (t) => !q || App.terms.aboutCommand(t).includes(q);
        const rows = groups.map((g) => [g, g.list.filter(hit)]).filter(([, l]) => l.length);
        put(dictList, rows.map(([g, l]) => h('div.at-group', h('div.at-ghead', icon(g.icon, 'sm'), g.name, h('span.pg-chap-n', String(l.length))),
          l.map((t) => {
            const typed = /^(report|absent|family)$/.test(t.use) ? '' : t.try || t.name.split(' / ')[0];
            const b = h('button.at-row' + (t.learned ? '.learned' : ''), { type: 'button', title: t.full, dataset: { id: t.id } }, h('span.at-name', t.name), h('span.at-core', t.core), t.learned ? icon('check', 'sm') : null);
            b.addEventListener('click', () => { if (typed) useAT(typed); else { explain({ t, form: 'run' }); showAT(); } });
            return b;
          }))));
        if (!rows.length) put(dictList, App.empty(all.length ? L('No such command. Try another word.', 'Perintah ini tidak ada. Coba kata lain.') : L('Loading the dictionary…', 'Memuat kamus…'), 'book'));
      }
      dictFind.addEventListener('input', renderDict);
      ctx.on('terms', () => { renderDict(); explain(); });
      const dictCard = card({ title: L('AT dictionary', 'Kamus perintah AT'), icon: 'book', cls: 'at-dict-card', sub: L('Every command, explained. Tap one to put it into the terminal.', 'Setiap perintah, dijelaskan. Ketuk satu untuk memasukkannya ke terminal.'), actions: [dictCount] },
        dictFind, dictList);
      renderDict();
      ctx.useAT = (cmd) => {
        if (!cmd || !/^AT/i.test(cmd)) return;
        history.replaceState(null, '', '#/diagnostics'); // the same link works again
        useAT(cmd.slice(0, 120));
      };

      // ------------------------------------------------ logs
      const logLevel = App.select([['all', L('All', 'Semua')], ['info', L('Info and above', 'Info ke atas')], ['warn', L('Warnings & errors', 'Peringatan & galat')], ['error', L('Errors only', 'Galat saja')]], 'info', { 'aria-label': L('Log level', 'Tingkat log'), style: 'width:auto' });
      const logSearch = h('input', { type: 'search', placeholder: L('Search the log', 'Cari di log'), 'aria-label': L('Search the log', 'Cari di log'), style: 'max-width:260px' });
      const logAuto = h('label.check.small', h('input', { type: 'checkbox', checked: true }), L('Update automatically', 'Perbarui otomatis'));
      const logBox = h('div.table-wrap.tall.log-list');
      let logs = [];
      const rank = { debug: 0, info: 1, warn: 2, error: 3 };
      function renderLogs() {
        const min = { all: 0, info: 1, warn: 2, error: 3 }[logLevel.value];
        const q = logSearch.value.trim().toLowerCase();
        const list = logs.filter((e) => (rank[e.level] ?? 1) >= min && (!q || (e.message + ' ' + e.source).toLowerCase().includes(q))).slice(-800).reverse();
        put(logBox, list.length ? list.map((e) => h('div.log-row', h('span.muted', fmt.dateShort(e.time) + ' ' + fmt.time(e.time, true)), h('span.lv-' + e.level, e.level.toUpperCase()), h('span.ellipsis', e.source), h('span', { style: 'overflow-wrap:anywhere' }, e.message))) : App.empty(L('No matching entries.', 'Tidak ada entri yang cocok.')));
      }
      async function loadLogs() {
        try { const r = await api('/api/logs?n=1500'); logs = r.entries || []; if (ctx.alive) renderLogs(); } catch (e) { /* offline */ }
      }
      logLevel.addEventListener('change', renderLogs);
      logSearch.addEventListener('input', renderLogs);
      const logCard = card({ title: L('Service log', 'Log layanan'), icon: 'file', actions: [
        App.native.has('fm350_openFolder') ? button(L('Log folder', 'Folder log'), { kind: 'ghost', size: 'sm', icon: 'folder', onClick: () => App.openFolder('logs') }) : null,
        button('', { kind: 'ghost', size: 'sm', icon: 'refresh', aria: L('Reload the log', 'Muat ulang log'), onClick: loadLogs })] },
        h('div.filter-row', { style: 'margin-bottom:10px' }, logLevel, logSearch, logAuto), logBox);

      // ------------------------------------------------ support report
      async function fetchReport() {
        const res = await fetch('/api/report', { headers: { Authorization: 'Bearer ' + App.token }, cache: 'no-store' });
        if (!res.ok) throw new Error(L('The report could not be made (HTTP ', 'Laporan gagal dibuat (HTTP ') + res.status + ')');
        const cd = res.headers.get('Content-Disposition') || '';
        const m = /filename="([^"]+)"/.exec(cd);
        return { text: await res.text(), name: m ? m[1] : 'fm350-report.txt' };
      }
      const repCard = card({ title: L('Support report', 'Laporan dukungan'), icon: 'file', sub: L('Status, settings, events and log in one file — IMEI, ICCID, phone numbers and IP addresses masked, messages left out', 'Status, pengaturan, peristiwa dan log dalam satu berkas — IMEI, ICCID, nomor telepon dan alamat IP disamarkan, isi pesan tidak disertakan'), cls: 'rep-card', actions: [
          button(L('Download report', 'Unduh laporan'), { kind: 'primary', icon: 'download', onClick: (e) => act(e.currentTarget, async () => {
            const r = await fetchReport();
            const url = URL.createObjectURL(new Blob([r.text], { type: 'text/plain;charset=utf-8' }));
            const a = h('a', { href: url, download: r.name });
            document.body.appendChild(a); a.click(); a.remove();
            setTimeout(() => URL.revokeObjectURL(url), 15000);
            return { message: L('Report saved to the Downloads folder (', 'Laporan disimpan ke folder Unduhan (') + r.name + ')' };
          }) }),
          button(L('View & copy', 'Lihat & salin'), { icon: 'eye', onClick: (e) => act(e.currentTarget, async () => {
            const r = await fetchReport();
            const pre = h('pre.terminal', { style: 'height:50vh' }, r.text);
            App.modal({ title: L('Support report', 'Laporan dukungan'), wide: true, icon: 'file', body: pre, actions: [{ label: L('Copy', 'Salin'), icon: 'copy', onClick: () => { App.copyText(r.text, L('Report', 'Laporan')); return false; } }, { label: L('Close', 'Tutup'), kind: 'primary' }] });
          }, null) })] });

      el.append(
        topGrid,
        invCard,
        h('div.grid.g-2', devCard, netCard),
        h('div.grid.g-2', pdpCard, appCard),
        h('div.grid.g-2', termCard, dictCard),
        repCard, logCard);

      // ------------------------------------------------ live
      let lastFixKey = '';
      function onSnap() {
        const s = store.snap;
        if (!s) return;
        renderDevice(s); renderNet(s); renderPdp(s);
        const fk = JSON.stringify([App.lang(), s.device && s.device.present, s.legacy ? s.legacy.length : 0]);
        if (fk !== lastFixKey) { lastFixKey = fk; renderFixes(s); }
      }
      function loadFailure() {
        api('/api/modem/failure').then((r) => {
          const rep = (r && r.report) || '';
          lastFail = !rep || /NONE/i.test(rep) ? L('none — the last attempt ended normally', 'tidak ada — percobaan terakhir berakhir normal') : rep;
          if (ctx.alive && store.snap) renderPdp(store.snap);
        }).catch(() => {});
      }
      onSnap();
      renderApp(store.info);
      if (ctx.params.get('at')) setTimeout(() => { if (ctx.alive) ctx.useAT(ctx.params.get('at')); }, 200);
      api('/api/info').then((i) => { store.info = i; if (ctx.alive) renderApp(i); }).catch(() => {});
      // a check-up made in the other language is run again, so its texts match
      api('/api/diagnose/last').then((d) => { if (!ctx.alive) return; if (d && d.lang && d.lang !== App.lang()) runDiag(); else renderDiag(d); }).catch(() => renderDiag(null));
      loadInv(false);
      loadLogs();
      loadFailure();
      ctx.on('snap', onSnap);
      ctx.on('event', (ev) => { if (ev.type === 'inventory' && ev.level === 'success') loadInv(false); else if (ev.type === 'connection' || ev.type === 'recovery') loadFailure(); });
      ctx.every(5000, () => { if (logAuto.querySelector('input').checked && !logBox.matches(':hover')) loadLogs(); });
      ctx.every(60000, () => api('/api/info').then((i) => { if (ctx.alive) renderApp(i); }).catch(() => {}));
    },
    // "Into the terminal" in an explanation, or a lesson of Smart AI
    params(p, ctx) { if (p.get('at') && ctx.useAT) ctx.useAT(p.get('at')); },
  });
})();
