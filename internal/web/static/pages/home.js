'use strict';
/* Dashboard — the game screen "Mission: activate the modem".
   The mission track follows the eight stages from the USB plug to the
   internet, each with its live state and the fix when it fails. The reactor
   core holds the ACTIVATE button and the live link. The Smart AI co-pilot
   narrates the stage in progress and explains every automatic setting of the
   loadout. Below: live speed with the session totals, data, radio, quests
   and the event log. Every fact is shown in one place only.
   Original design — no third-party game art or names. */
(function () {
  const { h, svg, put, icon, button, fmt, api, post, act, store, meter, bars, L, Charts } = App;

  const TH = { rsrp: [-80, -90, -100], rsrq: [-10, -15, -20], sinr: [20, 13, 0] };
  const RANGE = { rsrp: [-125, -70], rsrq: [-25, -5], sinr: [-5, 30] };
  const MODE_SHORT = { auto: '5G/4G/3G', nr_lte: '5G + 4G', lte: '4G LTE', nr: '5G SA', lte_umts: '4G + 3G', umts: '3G' };
  function mlevel(kind, v) {
    const t = TH[kind];
    if (v == null || !t) return 'idle';
    return v >= t[0] ? 'good' : v >= t[1] ? 'ok' : v >= t[2] ? 'warn' : 'crit';
  }
  function panel(cls, title, ic, open) {
    const body = h('div.hp-body');
    const head = h('div.hp-head', h('span.hp-ic', icon(ic, 'sm')), h('h2.hp-title', title), h('span.grow'),
      open ? button('', { kind: 'ghost', size: 'sm', icon: 'chevronRight', aria: L('Open: ', 'Buka: ') + title, onClick: open }) : null);
    return { el: h('section.hud-panel.hp-' + cls, { 'aria-label': title }, head, body), body, head };
  }
  function ringArc(r, cls) { return svg('circle.' + cls, { cx: 150, cy: 150, r, transform: 'rotate(-90 150 150)' }); }
  function setArc(el, r, pct) {
    const c = 2 * Math.PI * r;
    el.setAttribute('stroke-dasharray', `${(c * Math.max(0, Math.min(100, pct || 0))) / 100} ${c}`);
  }

  // ---------------------------------------------------------------- the eight stages
  function stageMeta() {
    return {
      usb: { icon: 'usb', title: L('Modem on USB', 'Modem di USB'),
        about: L('The modem has to sit on a USB port first; every other stage builds on it.', 'Modem harus terpasang di port USB lebih dulu; semua tahap lain bergantung padanya.') },
      port: { icon: 'terminal', title: L('Control port', 'Port kendali'),
        about: L("The control port (AT) is the modem's command line: through it I read the SIM, the signal and the network, and send the dial command.", 'Port kendali (AT) adalah jalur perintah modem: lewat sana saya membaca SIM, sinyal dan jaringan, lalu mengirim perintah sambung.') },
      sim: { icon: 'sim', title: L('SIM card', 'Kartu SIM'),
        about: L('The SIM proves who you are to the operator and tells me which network and APN to use.', 'SIM membuktikan identitas Anda ke operator dan memberi tahu saya jaringan serta APN yang dipakai.') },
      net: { icon: 'tower', title: L('Mobile network', 'Jaringan seluler'),
        about: L("The modem must register on a tower of your operator before any data can flow.", 'Modem harus terdaftar di menara operator sebelum data bisa mengalir.') },
      auto: { icon: 'ai', title: L('Smart AI setup', 'Setelan Smart AI'),
        about: L('I choose the APN, network mode, bands, DNS and routing for you. Tap a loadout module to see why.', 'Saya memilih APN, mode jaringan, band, DNS dan rute untuk Anda. Ketuk modul loadout untuk melihat alasannya.') },
      data: { icon: 'power', title: L('Data session', 'Sesi data'),
        about: L('The data session is the "dial-up": the operator gives the modem an IP address and starts carrying traffic.', 'Sesi data adalah "panggilan" data: operator memberi modem alamat IP dan mulai membawa lalu lintas.') },
      route: { icon: 'monitor', title: L('Windows network', 'Jaringan Windows'),
        about: L("Windows has to take the modem's address and send its traffic that way; then every app can reach the internet.", 'Windows harus memakai alamat modem dan mengirim lalu lintasnya lewat sana; setelah itu semua aplikasi bisa mengakses internet.') },
      inet: { icon: 'globe', title: 'Internet',
        about: L('Last, I check that the internet really answers through the modem, and I keep checking.', 'Terakhir, saya memastikan internet benar-benar menjawab lewat modem, dan terus memeriksanya.') },
    };
  }
  const STAGE_ORDER = ['usb', 'port', 'sim', 'net', 'auto', 'data', 'route', 'inet'];
  const OK_STATES = ['done', 'info'];

  /** The APN of a session that was taken over, when it is not the chosen one. */
  function keptApn(s, chosen) {
    const used = s.pdp && s.pdp.active ? s.pdp.apn || '' : '';
    return used && chosen && used.toLowerCase() !== chosen.toLowerCase() ? used : '';
  }

  /** The automatic settings Smart AI manages: the loadout. */
  function loadoutOf(s, c) {
    const op = s.operator || {}, pdp = s.pdp || {}, plan = c.plan || {}, u = s.usage || {};
    const out = [];
    const apn = c.apn || op.apn || pdp.apn || '', kept = keptApn(s, apn);
    out.push({ id: 'apn', icon: 'key', name: 'APN', value: kept || apn || L('Network default', 'Bawaan jaringan'), mode: c.apn ? 'manual' : 'auto', node: 'sim.apn', go: ['settings', { section: 'connection' }],
      say: kept
        ? L(`This data session was already open with the APN "${kept}", so I kept it instead of cutting you off. The next new connection uses "${apn}", ${c.apn ? 'the one you entered' : "the one of your SIM's operator"}.`,
          `Sesi data ini sudah terbuka dengan APN "${kept}", jadi saya mempertahankannya agar koneksi Anda tidak terputus. Koneksi baru berikutnya memakai "${apn}", ${c.apn ? 'yang Anda isi sendiri' : 'milik operator SIM Anda'}.`)
        : c.apn
        ? L(`You entered the APN "${c.apn}" by hand; it is remembered for this SIM.`, `Anda mengisi APN "${c.apn}" secara manual; APN ini diingat untuk SIM ini.`)
        : L(`The APN is the operator's gateway name for internet. I read the operator from the SIM and chose ${apn ? '"' + apn + '"' : "the network's default"} for you; change the SIM and it follows.`,
          `APN adalah nama gerbang internet operator. Saya membaca operator dari SIM dan memilih ${apn ? '"' + apn + '"' : 'bawaan jaringan'} untuk Anda; ganti SIM, APN ikut menyesuaikan.`) });
    const mode = c.networkMode || 'auto';
    const modeName = MODE_SHORT[mode] || mode;
    out.push({ id: 'mode', icon: 'tower', name: L('Network mode', 'Mode jaringan'), value: modeName, mode: mode === 'auto' ? 'auto' : 'manual', node: 'net.mode', go: ['signal'],
      say: mode === 'auto'
        ? L('Automatic mode lets the modem choose 5G, 4G or 3G by itself, preferring the fastest one that stays stable here.', 'Mode otomatis membiarkan modem memilih 5G, 4G atau 3G sendiri, mengutamakan yang tercepat dan tetap stabil di sini.')
        : L(`The modem is locked to ${modeName}. That helps when another technology is unstable here; automatic is best when you move around.`, `Modem dikunci ke ${modeName}. Berguna bila teknologi lain tidak stabil di sini; mode otomatis paling baik bila Anda berpindah-pindah.`) });
    const bl = [].concat((c.bandsLte || []).map((b) => 'B' + b), (c.bandsNr || []).map((b) => 'n' + b), (c.bandsUmts || []).map((b) => 'U' + b));
    out.push({ id: 'bands', icon: 'layers', name: L('Bands', 'Band'), value: bl.length ? (bl.length <= 3 ? bl.join(' ') : L(`${bl.length} bands`, `${bl.length} band`)) : L('All', 'Semua'), mode: bl.length ? 'manual' : 'auto', node: 'net.bands', go: ['signal'],
      say: bl.length
        ? L('Only the bands you picked are allowed. Locking can dodge a crowded band, but it also limits carrier aggregation and moving between cells.', 'Hanya band pilihan Anda yang diizinkan. Mengunci band bisa menghindari band yang padat, tetapi membatasi carrier aggregation dan perpindahan antar sel.')
        : L('All bands are allowed, so the modem can combine several of them (carrier aggregation) and move to the cleanest one.', 'Semua band diizinkan, sehingga modem bisa menggabungkan beberapa band (carrier aggregation) dan pindah ke band yang paling bersih.') });
    out.push({ id: 'oper', icon: 'globe', name: L('Operator', 'Operator'), value: c.operator || L('Automatic', 'Otomatis'), mode: c.operator ? 'manual' : 'auto', node: 'net.operator', go: ['signal'],
      say: c.operator
        ? L(`Registration is locked to the network ${c.operator}.`, `Pendaftaran dikunci ke jaringan ${c.operator}.`)
        : L("The modem registers on your SIM's home network by itself, and on a partner network when you roam.", 'Modem mendaftar sendiri ke jaringan asal SIM, dan ke jaringan mitra saat roaming.') });
    const dns = c.dnsMode === 'custom' && (c.customDns || []).length ? c.customDns : null;
    out.push({ id: 'dns', icon: 'search', name: 'DNS', value: dns ? dns.join(', ') : L('Operator', 'Operator'), mode: dns ? 'manual' : 'auto', node: 'net.dns', go: ['settings', { section: 'network' }],
      say: dns
        ? L(`Name lookups use ${dns.join(' and ')}. Handy when the operator's DNS is slow or filtered.`, `Pencarian nama memakai ${dns.join(' dan ')}. Berguna bila DNS operator lambat atau terfilter.`)
        : L("Name lookups use the operator's DNS servers that come with the data session, usually the fastest inside its network.", 'Pencarian nama memakai server DNS operator yang datang bersama sesi data, biasanya yang tercepat di jaringannya.') });
    const rp = c.routePriority || 'auto';
    out.push({ id: 'route', icon: 'route', name: L('Route', 'Rute'), value: { auto: L('Automatic', 'Otomatis'), modem: L('Modem first', 'Modem dulu'), other: L('Backup', 'Cadangan') }[rp] || rp, mode: rp === 'auto' ? 'auto' : 'manual', node: 'conn.route', go: ['settings', { section: 'network' }],
      say: { auto: L('Windows chooses between the modem and other networks by its usual rules; with Wi-Fi or cable present, the modem may act as a backup.', 'Windows memilih antara modem dan jaringan lain dengan aturan biasanya; bila ada Wi-Fi atau kabel, modem bisa menjadi cadangan.'),
        modem: L('The modem is the main route, ahead of Wi-Fi or cable.', 'Modem menjadi rute utama, di depan Wi-Fi atau kabel.'),
        other: L('Wi-Fi or cable stays the main route and the modem is the backup.', 'Wi-Fi atau kabel tetap menjadi rute utama dan modem menjadi cadangan.') }[rp] || '' });
    out.push({ id: 'mtu', icon: 'gauge', name: 'MTU', value: c.mtu ? String(c.mtu) : L('Default', 'Bawaan'), mode: c.mtu ? 'manual' : 'auto', node: null, go: ['settings', { section: 'network' }],
      say: c.mtu
        ? L(`Packets are limited to ${c.mtu} bytes. A lower MTU can fix pages that hang while loading; otherwise the default is best.`, `Paket jaringan dibatasi ${c.mtu} byte. MTU lebih kecil bisa mengatasi halaman yang macet saat dimuat; selain itu bawaan paling baik.`)
        : L('MTU is the largest packet size. The default takes what the operator negotiates; lower it (for example to 1400) only if some pages hang while loading.', 'MTU adalah ukuran paket jaringan terbesar. Bawaan memakai nilai dari operator; turunkan (misalnya 1400) hanya bila beberapa halaman macet saat dimuat.') });
    const ac = c.autoConnect !== false, ar = c.autoReconnect !== false;
    out.push({ id: 'autoc', icon: 'power', name: L('Auto-connect', 'Sambung otomatis'), value: ac && ar ? L('Start + drops', 'Mulai + putus') : ac ? L('At start', 'Saat mulai') : ar ? L('After drops', 'Setelah putus') : L('Off', 'Mati'), mode: ac || ar ? 'on' : 'off', node: 'conn.auto', go: ['settings', { section: 'connection' }],
      say: ac || ar
        ? L(`${ac ? 'When Windows starts or the modem is plugged in, the service connects by itself' : 'The service does not connect at start'}${ar ? ', and it reconnects after a drop' : ''}. No button needed.`, `${ac ? 'Saat Windows menyala atau modem dicolokkan, layanan menyambung sendiri' : 'Layanan tidak menyambung saat mulai'}${ar ? ', dan menyambung ulang setelah putus' : ''}. Tanpa perlu menekan tombol.`)
        : L('Automatic connection is off: press ACTIVATE whenever you want to go online.', 'Sambung otomatis mati: tekan AKTIFKAN setiap kali ingin online.') });
    const wd = c.watchdogSeconds || 20;
    const heal = c.recoveryEnabled !== false;
    out.push({ id: 'heal', icon: 'shield', name: L('Self-repair', 'Perbaikan mandiri'), value: heal ? L(`Every ${wd} s`, `Tiap ${wd} dtk`) : L('Off', 'Mati'), mode: heal ? 'on' : 'off', node: 'fix.drops', go: ['settings', { section: 'watchdog' }],
      say: heal
        ? L(`Every ${wd} seconds I check that the internet answers. If it stops, I repair step by step: reactivate the data, re-register, restart the radio${c.usbResetAllowed !== false ? ' and, as a last resort, restart the USB device' : ''}.`,
          `Setiap ${wd} detik saya memeriksa apakah internet menjawab. Bila berhenti, saya memperbaiki bertahap: aktifkan ulang data, daftar ulang, mulai ulang radio${c.usbResetAllowed !== false ? ' dan, sebagai upaya terakhir, mulai ulang perangkat USB' : ''}.`)
        : L('Automatic repair is off: when the link drops, reconnect by hand.', 'Perbaikan otomatis mati: bila tautan putus, sambungkan ulang secara manual.') });
    const lim = u.limit > 0;
    const warns = (plan.warnPercents || []).filter((p) => p > 0).join('/');
    const stop = plan.action === 'disconnect';
    out.push({ id: 'guard', icon: 'usage', name: L('Data guard', 'Penjaga kuota'), value: lim ? (stop ? L('Stop at 100%', 'Stop di 100%') : warns ? L(`Warn ${warns}%`, `Ingatkan ${warns}%`) : L('Warn', 'Ingatkan')) : L('Count only', 'Hitung saja'), mode: lim ? 'on' : 'off', node: 'data.plan', go: ['usage', { plan: '1' }],
      say: lim
        ? L(`I warn you${warns ? ' at ' + warns + '% of your package' : ' before the package runs out'}${stop ? ' and stop the data at 100% so it never runs over' : ''}.`, `Saya mengingatkan Anda${warns ? ' di ' + warns + '% dari paket' : ' sebelum paket habis'}${stop ? ' dan menghentikan data di 100% agar tidak kebablasan' : ''}.`)
        : L('No package size is set, so I only count the data. Enter your package and I will warn you before it runs out.', 'Besar paket data belum diisi, jadi saya hanya menghitung pemakaian. Isilah, dan saya akan mengingatkan sebelum habis.') });
    return out;
  }

  /** Works out the state of every stage from the live snapshot. */
  function stagesOf(s, c, mods) {
    const st = s.state || 'starting', d = s.device || {}, sim = s.sim || {}, sig = s.signal || {}, reg = sig.registration || {};
    const pdp = s.pdp || {}, n = s.net || {}, op = s.operator || {};
    const portBusy = ['starting', 'no_device', 'driver', 'port_busy', 'port_error', 'initializing'];
    const present = !!d.present && st !== 'no_device';
    const portOk = present && !!s.port && !portBusy.includes(st);
    const simOk = portOk && !!sim.ready;
    const regOk = simOk && !!reg.registered;
    const pdpOk = regOk && !!pdp.active;
    const ipOk = pdpOk && !!(n.ip || n.configured);
    const checked = !!App.toDate(n.lastCheck);
    const model = (s.modem && s.modem.model) || 'FM350-GL';
    const legacy = (s.legacy || []).length;
    const checkup = { label: L('Check-up', 'Pemeriksaan'), icon: 'diagnostics', go: ['diagnostics'] };
    const S = {};

    // 1 — the modem on USB
    if (present) S.usb = { state: 'done', detail: model, node: 'fix.usb',
      say: L(`Stage 1 clear: the ${model} answers on USB. I notice at once if it is unplugged.`, `Tahap 1 beres: ${model} menjawab lewat USB. Saya langsung tahu bila modem dicabut.`) };
    else if (st === 'starting') S.usb = { state: 'active', detail: L('Scanning USB…', 'Memindai USB…'), node: 'fix.notfound',
      say: L('Scanning the USB ports for the FM350-GL…', 'Memindai port USB untuk mencari FM350-GL…') };
    else S.usb = { state: 'fail', detail: L('Waiting for the modem', 'Menunggu modem'), node: 'fix.notfound', fix: [checkup],
      say: L("I can't see the modem on USB yet. Plug the FM350-GL straight into the PC (a hub may not give it enough power). I'll detect it the moment it appears; no restart needed.",
        'Modem belum terlihat di USB. Colokkan FM350-GL langsung ke PC (hub bisa kurang daya). Saya akan mengenalinya begitu terpasang; tidak perlu restart.') };

    // 2 — the control (AT) port and its driver
    if (!present) S.port = { state: 'wait' };
    else if (st === 'driver') S.port = { state: 'fail', detail: L('Driver missing', 'Driver belum ada'), node: 'fix.driver',
      fix: [{ label: L('Install driver', 'Pasang driver'), icon: 'download', kind: 'primary', post: '/api/driver/install' }],
      say: L('The modem is on USB, but its control port has no working driver yet. Install the bundled driver (Windows asks for permission once) and this stage completes by itself.',
        'Modem ada di USB, tetapi port kendalinya belum memiliki driver. Pasang driver bawaan (Windows meminta izin sekali) dan tahap ini selesai dengan sendirinya.') };
    else if (st === 'port_busy' || legacy) S.port = { state: 'fail', detail: L('Used by another app', 'Dipakai aplikasi lain'), node: 'fix.busy',
      fix: legacy ? [{ label: L('Stop old scripts', 'Hentikan skrip lama'), icon: 'stop', kind: 'primary', post: '/api/legacy/stop' }] : [checkup],
      say: legacy
        ? L(`${legacy} old Fibocom Connect script(s) still hold the control port, so I can't talk to the modem. I can stop them for you.`, `${legacy} skrip Fibocom Connect lama masih memegang port kendali, jadi saya tidak bisa berbicara dengan modem. Saya bisa menghentikannya untuk Anda.`)
        : L('Another program holds the control port (another modem app or an old connection tool). Close it and I continue by myself.', 'Program lain memegang port kendali (aplikasi modem lain atau alat koneksi lama). Tutup program itu dan saya lanjut sendiri.') };
    else if (st === 'port_error') S.port = { state: 'fail', detail: L('Port error', 'Port bermasalah'), node: 'fix.usb', fix: [checkup],
      say: L('The control port reported an error', 'Port kendali melaporkan kesalahan') + (s.lastError ? ': ' + s.lastError : '') + '. ' +
        L('Re-plugging the modem usually clears it; the check-up shows the details.', 'Mencabut lalu memasang ulang modem biasanya mengatasinya; pemeriksaan menampilkan rinciannya.') };
    else if (!portOk) S.port = { state: 'active', detail: L('Waking the modem…', 'Membangunkan modem…'), node: 'fix.usb',
      say: L('Opening the control port and waking the modem up…', 'Membuka port kendali dan membangunkan modem…') };
    else S.port = { state: 'done', detail: s.port, node: 'fix.usb',
      say: L(`Control port ${s.port} is open. Through it I read the SIM, the signal and the network, and send the dial command.`, `Port kendali ${s.port} terbuka. Lewat sana saya membaca SIM, sinyal dan jaringan, lalu mengirim perintah sambung.`) };

    // 3 — the SIM
    const form = sim.type ? App.formLabel(sim.type) : '';
    if (!portOk) S.sim = { state: 'wait' };
    else if (sim.ready) S.sim = { state: 'done', detail: [op.home, form].filter(Boolean).join(' · ') || L('Ready', 'Siap'), node: 'sim.status',
      say: L(`SIM ready${op.home ? ': ' + op.home : ''}${form ? ' (' + form + ')' : ''}. The card tells me its operator, and that is how I pick the APN automatically.`,
        `SIM siap${op.home ? ': ' + op.home : ''}${form ? ' (' + form + ')' : ''}. Kartu memberi tahu operatornya, dan dari situ saya memilih APN otomatis.`) };
    else if (st === 'sim_error') {
      const stt = sim.status || '';
      const fix = [{ label: /PIN|PUK/.test(stt) ? L('Unlock SIM', 'Buka SIM') : 'SIM & eSIM', icon: 'sim', kind: 'primary', go: ['sim'] }];
      if (stt === 'SIM PIN') S.sim = { state: 'fail', detail: L('PIN locked', 'Terkunci PIN'), node: 'fix.sim', fix,
        say: L('The SIM is locked with a PIN. Enter it on the SIM page; you can let the app remember it, so the next starts unlock by themselves.', 'SIM terkunci PIN. Masukkan PIN di halaman SIM; Anda bisa meminta aplikasi mengingatnya agar saat mulai berikutnya terbuka sendiri.') };
      else if (stt === 'SIM PUK') S.sim = { state: 'fail', detail: L('PUK blocked', 'Terblokir PUK'), node: 'fix.sim', fix,
        say: L('The SIM is blocked after too many wrong PINs. You need the PUK code from the SIM packaging or from the operator.', 'SIM terblokir karena PIN salah terlalu sering. Anda memerlukan kode PUK dari kemasan SIM atau dari operator.') };
      else S.sim = { state: 'fail', detail: stt === 'NOT INSERTED' || !stt ? L('No SIM', 'Tidak ada SIM') : stt, node: 'fix.sim', fix,
        say: L('No usable SIM found. Insert a SIM card, or switch to the slot or eSIM profile that has one on the SIM & eSIM page.', 'Tidak ada SIM yang bisa dipakai. Pasang kartu SIM, atau pindah ke slot atau profil eSIM yang berisi di halaman SIM & eSIM.') };
    } else S.sim = { state: 'active', detail: L('Reading…', 'Membaca…'), node: 'sim.status',
      say: L('Reading the SIM card…', 'Membaca kartu SIM…') };

    // 4 — registration on the mobile network
    const opName = sig.operator || op.serving || op.home || '';
    if (!simOk) S.net = { state: 'wait' };
    else if (reg.registered) S.net = { state: 'done', detail: [opName, sig.tech, reg.roaming ? 'Roaming' : ''].filter(Boolean).join(' · '), node: 'sig.explain',
      say: L(`Registered on ${opName || 'the network'}${sig.tech ? ' with ' + sig.tech : ''}.`, `Terdaftar di ${opName || 'jaringan'}${sig.tech ? ' dengan ' + sig.tech : ''}.`) +
        ((c.networkMode || 'auto') === 'auto' ? ' ' + L('In automatic mode the modem picks the best of 5G, 4G and 3G at this spot.', 'Dalam mode otomatis modem memilih yang terbaik dari 5G, 4G dan 3G di lokasi ini.') : '') +
        (reg.roaming ? ' ' + (c.roaming ? L('You are roaming, and data roaming is allowed.', 'Anda sedang roaming, dan data roaming diizinkan.') : L('You are roaming and data roaming is off, so I will not start data.', 'Anda sedang roaming dan data roaming mati, jadi saya tidak memulai data.')) : '') };
    else if (reg.state === 'denied') S.net = { state: 'fail', detail: L('Registration denied', 'Pendaftaran ditolak'), node: 'net.operator',
      fix: [{ label: L('Network settings', 'Atur jaringan'), icon: 'signal', go: ['signal'] }],
      say: L('The network refused to register the SIM. It may be inactive, expired or barred; check with the operator, or try another network mode.', 'Jaringan menolak pendaftaran SIM. Kartu mungkin belum aktif, kedaluwarsa atau diblokir; tanyakan ke operator, atau coba mode jaringan lain.') };
    else S.net = { state: 'active', detail: L('Searching…', 'Mencari…'), node: 'sig.improve',
      say: L('Searching for a tower of your operator. Indoors this can take up to a minute; a spot near a window helps.', 'Mencari menara operator Anda. Di dalam ruangan bisa sampai satu menit; posisi dekat jendela membantu.') };

    // 5 — the automatic setup by Smart AI
    const apn = c.apn || op.apn || pdp.apn || '', named = apn && !keptApn(s, apn);
    const nAuto = mods.filter((m) => m.mode === 'auto').length, nMan = mods.filter((m) => m.mode === 'manual').length;
    const sum = L(`${nAuto} auto · ${nMan} manual`, `${nAuto} otomatis · ${nMan} manual`);
    if (!simOk) S.auto = { state: 'wait', detail: sum };
    else if (apn || pdpOk) S.auto = { state: 'done', detail: sum, node: 'conn.auto',
      say: L(`I set up ${nAuto} settings automatically${named ? ', including the APN "' + apn + '" for your operator' : ''}. Tap a loadout module to see why each one is set that way.`,
        `Saya menyetel ${nAuto} pengaturan secara otomatis${named ? ', termasuk APN "' + apn + '" untuk operator Anda' : ''}. Ketuk modul loadout untuk melihat alasan setiap pengaturan.`) };
    else S.auto = { state: 'info', detail: L('Network default APN', 'APN bawaan jaringan'), node: 'sim.apn',
      fix: [{ label: L('Set the APN', 'Atur APN'), icon: 'settings', go: ['settings', { section: 'connection' }] }],
      say: L("This operator is not in my APN list, so the modem uses the network's default APN. If data does not start, enter the APN by hand.", 'Operator ini tidak ada di daftar APN saya, jadi modem memakai APN bawaan jaringan. Bila data tidak mau mulai, isi APN secara manual.') };

    // 6 — the data session (PDP context)
    const fam = pdp.ip && pdp.ipv6 ? 'IPv4 + IPv6' : pdp.ipv6 ? 'IPv6' : 'IPv4';
    if (st === 'blocked') S.data = { state: 'fail', detail: L('Stopped: data limit', 'Dihentikan: batas kuota'), node: 'data.limit',
      fix: [{ label: L('Stay connected', 'Tetap tersambung'), icon: 'power', kind: 'primary', post: '/api/usage/override' }, { label: L('Data plan', 'Paket data'), icon: 'usage', go: ['usage'] }],
      say: L('Your data limit was reached, so I stopped the session as you asked. Continue for the rest of this cycle, or raise the limit.', 'Batas kuota tercapai, jadi saya menghentikan sesi sesuai pengaturan Anda. Lanjutkan untuk sisa siklus ini, atau naikkan batasnya.') };
    else if (!regOk) S.data = { state: 'wait' };
    else if (pdpOk) S.data = { state: 'done', detail: fam, node: 'conn.session',
      say: L(`Data session open: the operator gave the modem an ${fam} address. From here on the modem carries internet traffic.`, `Sesi data terbuka: operator memberi modem alamat ${fam}. Mulai sekarang modem membawa lalu lintas internet.`) };
    else if (['connecting', 'recovering', 'maintenance', 'disconnecting', 'connected'].includes(st)) S.data = { state: 'active', detail: L('Working…', 'Memproses…'), node: 'conn.status',
      say: st === 'recovering'
        ? L('The link dropped, so I am repairing it step by step', 'Tautan terputus, jadi saya memperbaikinya langkah demi langkah') + (s.recovery && s.recovery.lastAction ? ': ' + s.recovery.lastAction + '.' : '.')
        : (s.progress || L('Opening the data session with the operator…', 'Membuka sesi data dengan operator…')) };
    else S.data = { state: 'ready', detail: L('Press Activate', 'Tekan Aktifkan'), node: 'conn.status',
      say: L('Everything is prepared. Press ACTIVATE to open the data session', 'Semua sudah siap. Tekan AKTIFKAN untuk membuka sesi data') +
        (c.autoConnect !== false ? L('; auto-connect also does it for you when Windows starts.', '; sambung otomatis juga melakukannya saat Windows menyala.') : '.') };

    // 7 — the Windows adapter and route
    if (!pdpOk) S.route = { state: 'wait' };
    else if (!ipOk) S.route = { state: 'active', detail: L('Configuring…', 'Mengonfigurasi…'), node: 'conn.route',
      say: L("Giving the Windows network adapter the modem's address…", 'Memberikan alamat modem ke adaptor jaringan Windows…') };
    else if (n.defaultVia && !n.viaModem) S.route = { state: 'info', detail: L('Backup · main: ', 'Cadangan · utama: ') + n.defaultVia, node: 'conn.route',
      fix: [{ label: L('Route priority', 'Prioritas rute'), icon: 'route', go: ['settings', { section: 'network' }] }],
      say: L(`Windows has the modem's address, but ${n.defaultVia} is still its main route, so the modem acts as a backup. Choose "Prefer the modem" if you want it first.`, `Windows sudah memakai alamat modem, tetapi ${n.defaultVia} masih menjadi rute utama, sehingga modem menjadi cadangan. Pilih "Utamakan modem" bila ingin modem lebih dulu.`) };
    else S.route = { state: 'done', detail: n.ip ? 'IP ' + n.ip : L('Main route', 'Rute utama'), node: 'conn.route',
      say: L("Windows uses the modem's address and sends its internet traffic through it.", 'Windows memakai alamat modem dan mengirim lalu lintas internet lewat modem.') };

    // 8 — the internet answers
    const wd = c.watchdogSeconds || 20;
    if (!ipOk) S.inet = { state: 'wait' };
    else if (!checked) S.inet = { state: 'active', detail: L('Testing…', 'Menguji…'), node: 'conn.internet',
      say: L('Checking that the internet answers through the modem…', 'Memeriksa apakah internet menjawab lewat modem…') };
    else if (n.internet) S.inet = { state: 'done', detail: { modem: L('Verified via the modem', 'Terverifikasi lewat modem'), dns: L('Verified by DNS', 'Terverifikasi lewat DNS'), system: L('Verified by Windows', 'Terverifikasi lewat Windows') }[n.checkVia] || L('Verified', 'Terverifikasi'), node: 'conn.internet',
      say: L('Mission complete: you are online! ', 'Misi selesai: Anda online! ') + (c.recoveryEnabled !== false
        ? L(`I keep checking the link every ${wd} seconds and repair it by myself if it drops.`, `Saya terus memeriksa tautan setiap ${wd} detik dan memperbaikinya sendiri bila putus.`)
        : L('Automatic repair is off, so reconnect by hand if the link drops.', 'Perbaikan otomatis mati, jadi sambungkan ulang secara manual bila tautan putus.')) };
    else S.inet = { state: 'fail', detail: L('No answer', 'Tidak ada jawaban'), node: 'fix.noint',
      fix: [{ label: L('Check balance', 'Cek pulsa'), icon: 'hash', go: ['sms'] }],
      say: L("The data session is up, but the internet doesn't answer. Often the package is used up or not activated yet; check your balance with the operator's code.", 'Sesi data aktif, tetapi internet tidak menjawab. Sering kali paket habis atau belum aktif; cek pulsa/paket dengan kode operator.') };

    const meta = stageMeta();
    return STAGE_ORDER.map((id, i) => Object.assign({ id, n: i + 1 }, meta[id], S[id]));
  }

  App.page('home', {
    title: () => L('Dashboard', 'Dasbor'),
    noZone: true, // the mission screen is its own header
    mount(el, ctx) {
      const grid = h('div.mission-grid');

      // ---------------------------------------------------- mission track
      const mCount = h('div.ms-count', { 'aria-live': 'polite' });
      const mBeam = h('div.ms-beam', { 'aria-hidden': 'true' }, h('i'));
      const mList = h('ol.stages');
      const mission = h('section.hud-panel.hp-mission', { 'aria-label': L('Mission: activate the modem', 'Misi: aktifkan modem') },
        h('div.ms-head', h('span.hp-ic', icon('flag', 'sm')),
          h('div.grow', h('div.ms-kicker', L('Mission', 'Misi')), h('h2.ms-title', L('Activate the modem', 'Aktifkan modem'))), mCount),
        mBeam, mList);

      // ---------------------------------------------------- reactor core
      const R_SIG = 132, R_NET = 112;
      const sigArc = ringArc(R_SIG, 'c-sig'), netArc = ringArc(R_NET, 'c-net');
      const coreSvg = svg('svg.core-svg', { viewBox: '0 0 300 300', 'aria-hidden': 'true' },
        svg('defs',
          svg('linearGradient', { id: 'hudSig', x1: '0', y1: '0', x2: '1', y2: '1' }, svg('stop', { offset: '0%', style: 'stop-color:var(--hud-a)' }), svg('stop', { offset: '100%', style: 'stop-color:var(--hud-b)' })),
          svg('linearGradient', { id: 'hudNet', x1: '1', y1: '0', x2: '0', y2: '1' }, svg('stop', { offset: '0%', style: 'stop-color:var(--hud-c)' }), svg('stop', { offset: '100%', style: 'stop-color:var(--hud-a)' }))),
        svg('circle.c-ticks', { cx: 150, cy: 150, r: 146 }),
        svg('circle.c-track', { cx: 150, cy: 150, r: R_SIG }), sigArc,
        svg('circle.c-track', { cx: 150, cy: 150, r: R_NET }), netArc,
        svg('g.c-spin', svg('circle.c-orbit', { cx: 150, cy: 150, r: 94 }), svg('circle.c-sat', { cx: 150, cy: 56, r: 4.5 }), svg('circle.c-sat.s2', { cx: 244, cy: 150, r: 3 })),
        svg('circle.c-glow', { cx: 150, cy: 150, r: 80 }));
      const cState = h('div.core-state', '–');
      const cLine = h('div.core-line');
      const cRates = h('div.core-rates');
      const tagSig = h('div.core-tag.t-sig');
      const tagNet = h('div.core-tag.t-net');
      const core = h('div.core', { role: 'img' }, h('div.core-pulse', { 'aria-hidden': 'true' }), coreSvg, h('div.core-center', cState, cLine, cRates), tagSig, tagNet, h('div.core-burst', { 'aria-hidden': 'true' }));
      const mainBtn = button(L('Activate', 'Aktifkan'), { kind: 'primary', icon: 'power' });
      mainBtn.classList.add('hud-main');
      mainBtn.addEventListener('click', () => App.toggleConnection(mainBtn));
      const reBtn = button(L('Reconnect', 'Sambung ulang'), { size: 'sm', icon: 'refresh', onClick: (e) => act(e.currentTarget, () => post('/api/reconnect')) });
      const airBtn = button(L('Airplane mode', 'Mode pesawat'), { size: 'sm', icon: 'plane' });
      airBtn.addEventListener('click', () => {
        const s = store.snap;
        act(airBtn, () => post('/api/radio/airplane', { on: !(s && !s.radioOn) }));
      });
      const speedBtn = button(L('Speed test', 'Uji kecepatan'), { size: 'sm', icon: 'zap', onClick: () => App.go('stats', { speedtest: '1' }) });
      const corePanel = h('section.hud-core', { 'aria-label': L('Reactor core: the modem link', 'Inti reaktor: tautan modem') },
        core, h('div.core-actions', mainBtn, h('div.core-sub-actions', reBtn, airBtn, speedBtn)));

      // ---------------------------------------------------- Smart AI co-pilot
      const cpKick = h('div.cp-kicker');
      const cpSay = h('p.cp-say', { 'aria-live': 'polite' });
      const cpActs = h('div.cp-acts');
      const ldSum = h('span.ld-sum');
      const ldGrid = h('div.ld-grid', { role: 'group', 'aria-label': L('Automatic settings', 'Setelan otomatis') });
      const cpTips = h('div.cp-tips');
      const pCo = panel('copilot', L('Smart AI co-pilot', 'Co-pilot Smart AI'), 'ai', () => App.go('ai'));
      const speech = h('div.cp-speech', h('div.cp-top', h('span.cp-orb', { 'aria-hidden': 'true' }, h('i'), icon('ai', 'sm')), cpKick), cpSay, cpActs);
      pCo.body.append(speech, h('div.ld-head', h('span.ld-title', L('Loadout', 'Loadout')), ldSum), ldGrid, cpTips);

      // ---------------------------------------------------- lower panels
      const tChart = Charts.line({
        title: L('Live speed', 'Kecepatan langsung'), height: 170, resolution: 'raw', yMin: 0, minSpan: 1,
        series: [{ key: 'rx', label: L('Download', 'Unduh'), color: 'var(--s1)' }, { key: 'tx', label: L('Upload', 'Unggah'), color: 'var(--s2)' }],
        yFormat: (v) => fmt.auto(v), tipFormat: (v) => fmt.mbps(v),
        empty: L('The speed draws itself here once the data session is open (stage 6).', 'Kecepatan tergambar di sini begitu sesi data terbuka (tahap 6).'),
      });
      const sesFoot = h('div.ses-foot');
      const tCard = Charts.card({ title: L('Live speed', 'Kecepatan langsung'), sub: L('Last 10 minutes · Mbps', '10 menit terakhir · Mbps'), chart: tChart, cls: 'hp-speed', foot: sesFoot,
        actions: [button('', { kind: 'ghost', size: 'sm', icon: 'chevronRight', aria: L('Open: Stats', 'Buka: Statistik'), onClick: () => App.go('stats') })] });
      const pData = panel('data', L('Data', 'Kuota'), 'usage', () => App.go('usage'));
      const pRadio = panel('radio', L('Radio', 'Radio'), 'signal', () => App.go('signal'));
      const pQuest = panel('quests', L('Quests', 'Tantangan'), 'trophy', () => App.go('achievements'));
      const pEv = panel('events', L('Event log', 'Log peristiwa'), 'bell', null);

      grid.append(corePanel, mission, pCo.el, tCard.el, pData.el, pRadio.el, pQuest.el, pEv.el);
      el.append(h('h1.sr-only', L('Dashboard', 'Dasbor')), grid);

      // ---------------------------------------------------- state
      let mods = [], stages = [], prevStates = {}, firstPaint = true, wasComplete = null;
      let focus = null, lastCurrent = null, lastSaid = '', lastActsKey = '', lastStagesKey = '', lastModsKey = '';

      function currentStage() { return stages.find((x) => !OK_STATES.includes(x.state)) || null; }

      // ---------------------------------------------------- mission track
      function runFix(f, btn) {
        if (f.go) App.go(f.go[0], f.go[1]);
        else if (f.post) act(btn, () => post(f.post));
      }
      function renderMission() {
        const doneN = stages.filter((x) => OK_STATES.includes(x.state)).length;
        const cur = currentStage();
        const complete = !cur;
        const told = focus && focus.kind === 'stage' ? focus.id : cur ? cur.id : null;
        const key = JSON.stringify([App.lang(), told, stages.map((x) => [x.id, x.state, x.detail, (x.fix || []).map((f) => f.label)])]);
        mission.classList.toggle('complete', complete);
        mBeam.firstChild.style.width = ((doneN / stages.length) * 100).toFixed(1) + '%';
        put(mCount, h('b', String(doneN)), h('span', ' / ' + stages.length));
        mCount.setAttribute('aria-label', L(`${doneN} of ${stages.length} stages complete`, `${doneN} dari ${stages.length} tahap selesai`));
        if (key === lastStagesKey) return;
        lastStagesKey = key;
        const items = stages.map((x) => {
          const justDone = !firstPaint && OK_STATES.includes(x.state) && prevStates[x.id] && !OK_STATES.includes(prevStates[x.id]);
          const mark = x.state === 'done' ? icon('check', 'sm') : x.state === 'fail' ? icon('x', 'sm') : x.state === 'info' ? icon('info', 'sm') : h('span', String(x.n));
          const main = h('button.stg-main', { type: 'button', 'aria-pressed': String(told === x.id),
            'aria-label': `${L('Stage', 'Tahap')} ${x.n}: ${x.title}. ${stateWord(x.state)}${x.detail ? '. ' + x.detail : ''}` },
            h('span.stg-node', { 'aria-hidden': 'true' }, mark),
            h('span.stg-txt', { 'aria-hidden': 'true' }, h('span.stg-title', x.title), x.detail ? h('span.stg-detail', x.detail) : h('span.stg-detail.muted', stateWord(x.state))));
          main.addEventListener('click', () => { focus = { kind: 'stage', id: x.id }; renderMission(); narrate(true); revealSpeech(); });
          const fixes = (x.fix || []).length && ['fail', 'info'].includes(x.state)
            ? h('div.stg-fix', x.fix.map((f) => { const b = button(f.label, { kind: f.kind || '', size: 'sm', icon: f.icon }); b.addEventListener('click', () => runFix(f, b)); return b; }))
            : null;
          return h('li.mstage.s-' + x.state + (justDone ? '.just-done' : '') + (told === x.id ? '.is-told' : ''), { dataset: { stage: x.id } }, main, fixes);
        });
        put(mList, items);
        for (const x of stages) prevStates[x.id] = x.state;
        if (wasComplete === false && complete) celebrate();
        wasComplete = complete;
        firstPaint = false;
      }
      function stateWord(st) {
        return { done: L('Complete', 'Selesai'), info: L('Complete, with a note', 'Selesai, dengan catatan'), active: L('In progress', 'Berjalan'), ready: L('Your move', 'Giliran Anda'), fail: L('Needs a fix', 'Perlu diperbaiki'), wait: L('Locked', 'Terkunci') }[st] || '';
      }
      function celebrate() {
        grid.classList.remove('celebrate');
        void grid.offsetWidth; // restart the animation
        grid.classList.add('celebrate');
        ctx.later(2600, () => grid.classList.remove('celebrate'));
      }

      // ---------------------------------------------------- co-pilot
      function revealSpeech() {
        const r = speech.getBoundingClientRect();
        if (r.top < 0 || r.bottom > window.innerHeight) speech.scrollIntoView({ block: 'nearest', behavior: 'smooth' });
      }
      function narrate(force) {
        const cur = currentStage();
        const curId = cur ? cur.id : 'complete';
        if (curId !== lastCurrent) {
          if (lastCurrent !== null) focus = null; // the mission moved on: follow it again
          lastCurrent = curId;
        }
        let kicker, text, tone, node = null, change = null;
        if (focus && focus.kind === 'mod') {
          const m = mods.find((x) => x.id === focus.id);
          if (!m) { focus = null; return narrate(force); }
          kicker = 'Loadout';
          text = m.say; node = m.node; change = m.go; tone = 'mod';
        } else {
          const x = focus ? stages.find((y) => y.id === focus.id) : cur || stages[stages.length - 1];
          if (!x) return;
          kicker = cur || focus ? L('Stage ', 'Tahap ') + x.n + ' / ' + stages.length : L('Mission complete', 'Misi selesai');
          text = x.state === 'wait' ? L('Up next: ', 'Berikutnya: ') + x.about : x.say || x.about;
          node = x.node; tone = x.state;
        }
        cpKick.textContent = kicker;
        speech.dataset.tone = tone;
        if (force || text !== lastSaid) { lastSaid = text; App.typeText(cpSay, text); }
        const aKey = JSON.stringify([App.lang(), node, change, !!focus]);
        if (aKey !== lastActsKey) {
          lastActsKey = aKey;
          put(cpActs,
            node ? button(L('Ask Smart AI', 'Tanya Smart AI'), { size: 'sm', kind: 'learn', icon: 'ai', onClick: () => App.askAI(node) }) : null,
            change ? button(L('Change', 'Ubah'), { size: 'sm', icon: 'settings', onClick: () => App.go(change[0], change[1]) }) : null,
            focus ? button(L('Follow the mission', 'Ikuti misi'), { size: 'sm', kind: 'ghost', icon: 'flag', onClick: () => { focus = null; renderMission(); renderLoadout(); narrate(true); } }) : null);
        }
      }
      function renderLoadout() {
        const nAuto = mods.filter((m) => m.mode === 'auto').length;
        const sel = focus && focus.kind === 'mod' ? focus.id : null;
        const key = JSON.stringify([App.lang(), sel, mods.map((m) => [m.id, m.value, m.mode])]);
        ldSum.textContent = L(`${nAuto} of ${mods.length} automatic`, `${nAuto} dari ${mods.length} otomatis`);
        if (key === lastModsKey) return;
        lastModsKey = key;
        const badge = { auto: 'AUTO', manual: 'MANUAL', on: L('ON', 'AKTIF'), off: L('OFF', 'MATI') };
        put(ldGrid, mods.map((m) => {
          const b = h('button.mod.m-' + m.mode, { type: 'button', 'aria-pressed': String(sel === m.id), title: m.name + ': ' + m.value },
            h('span.mod-ic', { 'aria-hidden': 'true' }, icon(m.icon, 'sm')),
            h('span.mod-txt', h('span.mod-name', m.name), h('span.mod-val', m.value)),
            h('span.mod-badge', badge[m.mode]));
          b.addEventListener('click', () => { focus = { kind: 'mod', id: m.id }; renderLoadout(); renderMission(); narrate(true); revealSpeech(); });
          return b;
        }));
      }
      let lastTips = '';
      function renderTips() {
        // the stage being fixed already explains its own problem
        const cur = currentStage();
        const list = (store.insights || []).filter((it) => !(cur && it.node && it.node === cur.node)).slice(0, 2);
        const key = JSON.stringify([App.lang(), list.map((it) => [it.id, it.title, it.text])]);
        if (key === lastTips) return;
        lastTips = key;
        put(cpTips, list.length ? [h('div.ld-head', h('span.ld-title', L('Tips', 'Saran'))), list.map((it) => h('div.tip.' + (it.level === 'warn' ? 'warn' : 'info'),
          icon(it.level === 'warn' ? 'alert' : it.level === 'tip' ? 'star' : 'info', 'sm'),
          h('div.grow', h('div.tip-t', it.title), it.text ? h('div.tip-x', it.text) : null),
          it.node ? button(L('Ask', 'Tanya'), { size: 'sm', kind: 'ghost', onClick: () => App.askAI(it.node) }) : null))] : null);
      }

      // ---------------------------------------------------- core
      function internetPct(s) {
        const n = s.net || {};
        if (s.state !== 'connected') return 0;
        if (!App.toDate(n.lastCheck)) return 30;
        if (!n.internet) return 8;
        const ms = n.latencyMs || 0;
        if (ms <= 0 || ms <= 40) return 100;
        if (ms >= 300) return 30;
        return 100 - ((ms - 40) / 260) * 60;
      }
      function tickUptime() {
        const s = store.snap;
        if (!s || s.state !== 'connected') return;
        const since = App.toDate(s.since);
        const txt = since ? L('Online for ', 'Online selama ') + fmt.dur((Date.now() - since) / 1000) : '';
        if (cLine.textContent !== txt) cLine.textContent = txt;
      }
      function renderCore(s) {
        const si = App.stateInfo(s);
        const sig = s.signal || {};
        const n = s.net || {};
        const on = s.state === 'connected';
        grid.dataset.level = si.level;
        grid.dataset.state = s.state || 'starting';
        let word;
        if (s.state === 'no_device') word = L('NO MODEM', 'TANPA MODEM');
        else if (on) word = n.internet === false && App.toDate(n.lastCheck) ? L('NO INTERNET', 'TANPA INTERNET') : 'ONLINE';
        else if (s.state === 'disconnected') word = 'OFFLINE';
        else word = (s.stateText || s.state || '').toUpperCase();
        cState.textContent = word;
        if (on) {
          tickUptime();
          const d = fmt.rateParts(s.rate && s.rate.rxBps), u = fmt.rateParts(s.rate && s.rate.txBps);
          put(cRates, h('span.r-down', { title: L('Download now', 'Unduh saat ini') }, icon('down', 'sm'), d.value, h('small', d.unit)),
            h('span.r-up', { title: L('Upload now', 'Unggah saat ini') }, icon('up', 'sm'), u.value, h('small', u.unit)));
        } else {
          cLine.textContent = '';
          put(cRates);
        }
        const score = s.state === 'no_device' ? 0 : sig.score || 0;
        setArc(sigArc, R_SIG, score);
        const ip = internetPct(s);
        setArc(netArc, R_NET, ip);
        netArc.classList.toggle('bad', on && ip <= 10);
        put(tagSig, h('b', score ? String(score) : '–'), h('span', L('SIGNAL', 'SINYAL')));
        put(tagNet, h('b', on && n.internet && n.latencyMs > 0 ? fmt.ms(n.latencyMs) : on && n.internet ? 'OK' : on ? '…' : '–'), h('span', 'PING'));
        tagSig.title = L('Signal score out of 100', 'Skor sinyal dari 100');
        tagNet.title = L('Internet round trip', 'Waktu bolak-balik internet');
        core.setAttribute('aria-label', [word, cLine.textContent, L('signal ', 'sinyal ') + score + '/100'].filter(Boolean).join(', '));
        // buttons
        const dis = App.canDisconnect(s);
        const ml = mainBtn.querySelector('.label');
        const want = dis ? (['connecting', 'recovering'].includes(s.state) ? L('Stop', 'Hentikan') : L('Disconnect', 'Putuskan')) : L('Activate', 'Aktifkan');
        if (ml && ml.textContent !== want) ml.textContent = want;
        mainBtn.classList.toggle('primary', !dis);
        mainBtn.classList.toggle('danger', dis);
        mainBtn.disabled = !(dis || App.canConnect(s));
        mainBtn.classList.toggle('cta', !mainBtn.disabled && !dis && stages.some((x) => x.id === 'data' && x.state === 'ready'));
        reBtn.disabled = !s.device || !s.device.present || ['no_device', 'driver', 'sim_error', 'maintenance'].includes(s.state);
        const airOn = s.state !== 'no_device' && s.radioOn === false;
        const al = airBtn.querySelector('.label');
        const aw = airOn ? L('Airplane mode off', 'Matikan mode pesawat') : L('Airplane mode', 'Mode pesawat');
        if (al && al.textContent !== aw) al.textContent = aw;
        airBtn.setAttribute('aria-pressed', String(airOn));
        airBtn.disabled = !s.device || !s.device.present || s.state === 'maintenance';
        speedBtn.disabled = !on;
      }

      // ---------------------------------------------------- lower panels
      let lastDataKey = null;
      function renderData(s) {
        const u = s.usage || {};
        const plan = (store.config && store.config.plan) || {};
        const key = JSON.stringify([App.lang(), u.limit, u.percent, u.remaining, u.daysLeft, u.message, u.level, u.today, u.month, u.total, u.dailyLimit, u.dailyPercent, plan.name]);
        if (key === lastDataKey) return;
        lastDataKey = key;
        const out = [];
        const tot = (x) => ((x || {}).rx || 0) + ((x || {}).tx || 0);
        if (u.limit > 0) {
          const lv = u.level || 'ok';
          const r = App.ring(u.percent, { size: 96, stroke: 9, cls: 'lv-' + lv, label: L('Data used ', 'Kuota terpakai ') + fmt.pct(u.percent) });
          out.push(h('div.data-top', h('div.ring-wrap', r, h('div.ring-num', fmt.pct(u.percent))),
            h('div.grow', h('div.big-num', fmt.bytes(u.remaining > 0 ? u.remaining : 0)), h('div.muted.small', L('left of ', 'sisa dari ') + fmt.bytes(u.limit) + (plan.name ? ' · ' + plan.name : '')),
              u.daysLeft != null ? h('div.muted.small', L(`${fmt.num(u.daysLeft, u.daysLeft < 10 ? 1 : 0)} days left`, `${fmt.num(u.daysLeft, u.daysLeft < 10 ? 1 : 0)} hari lagi`) + (u.dailyBudget > 0 ? ' · ' + fmt.bytes(u.dailyBudget) + L('/day', '/hari') : '')) : null)));
          if (u.message) out.push(h('div.small' + (lv === 'ok' ? '.muted' : lv === 'warn' ? '.warn-ink' : '.crit-ink'), u.message));
        } else {
          out.push(h('div.stat3',
            h('div', h('div.big-num.sm', fmt.bytes(tot(u.today))), h('div.muted.small', L('today', 'hari ini'))),
            h('div', h('div.big-num.sm', fmt.bytes(tot(u.month))), h('div.muted.small', L('this month', 'bulan ini'))),
            h('div', h('div.big-num.sm', fmt.bytes(tot(u.total))), h('div.muted.small', L('all time', 'sepanjang waktu')))));
          out.push(h('p.small.muted', L('Enter your package size and Smart AI forecasts when it runs out.', 'Isi besar paket data Anda dan Smart AI memperkirakan kapan habis.')));
          out.push(h('div.row.wrap', button(L('Set up the data plan', 'Atur paket data'), { kind: 'primary', size: 'sm', icon: 'usage', onClick: () => App.go('usage', { plan: '1' }) })));
        }
        if (u.dailyLimit > 0) {
          const td = u.today || {};
          const dayUsed = (td.rx || 0) + (plan.countUpload !== false ? td.tx || 0 : 0);
          out.push(h('div.col', { style: 'gap:4px' }, h('div.row.between.small', h('span.muted', L('Daily limit', 'Batas harian')), h('span', fmt.bytes(dayUsed) + ' / ' + fmt.bytes(u.dailyLimit))),
            meter(u.dailyPercent, u.dailyPercent >= 100 ? 'crit' : u.dailyPercent >= 80 ? 'warn' : 'ok', { label: L('Daily limit', 'Batas harian') })));
        }
        put(pData.body, out);
      }
      let lastRadioKey = null;
      function renderRadio(s) {
        const sig = s.signal || {};
        const reg = sig.registration || {};
        const live = s.device && s.device.present && s.state !== 'no_device' && (reg.registered || sig.score > 0);
        const c = sig.serving || {};
        const key = JSON.stringify([App.lang(), live, sig.bars, sig.score, c.rsrp, c.rsrq, c.sinr, sig.nr && sig.nr.rsrp, sig.nr && sig.nr.sinr, sig.caBands, c.band, sig.temperature]);
        if (key === lastRadioKey) return;
        lastRadioKey = key;
        const row = (label, kind, v, unit, hint) => {
          const r = RANGE[kind];
          const pct = v == null ? 0 : Math.max(0, Math.min(100, ((v - r[0]) / (r[1] - r[0])) * 100));
          return h('div.mrow', { title: hint }, h('span.m-l', label), h('span.m-bar', h('i.' + mlevel(kind, v), { style: { width: pct + '%' } })), h('span.m-v', v == null ? '–' : fmt.db(v, unit)));
        };
        const hints = {
          rsrp: L('RSRP — how strong the tower reaches you', 'RSRP — seberapa kuat menara menjangkau Anda'),
          rsrq: L('RSRQ — how busy and clean the cell is', 'RSRQ — seberapa padat dan bersih sel'),
          sinr: L('SINR — signal over noise: it decides the speed', 'SINR — sinyal dibanding derau: penentu kecepatan'),
        };
        if (!live) {
          put(pRadio.body, h('div.locked', h('div.lk-top', icon('lock', 'sm'), h('span', L('Live readings unlock at stage 4', 'Pembacaan langsung terbuka di tahap 4'))),
            h('ul.lk-list', [['RSRP', hints.rsrp], ['RSRQ', hints.rsrq], ['SINR', hints.sinr]].map(([k, v]) => h('li', h('b', k), h('span', v.replace(/^[A-Z]+ — /, ''))))),
            button(L('Learn the signal', 'Pelajari sinyal'), { size: 'sm', kind: 'learn', icon: 'book', onClick: () => App.askAI('sig.explain') })));
          return;
        }
        const extra = [];
        if (sig.nr && sig.nr.rsrp != null) extra.push(h('div.hp-line', h('span.tag.esim', '5G NR'), ' ', fmt.db(sig.nr.rsrp, 'dBm') + (sig.nr.sinr != null ? ' · SINR ' + fmt.db(sig.nr.sinr) : '')));
        if (sig.caBands || c.band) extra.push(h('div.hp-line.muted.small', icon('layers', 'sm'), ' ', sig.caBands || c.band));
        if (sig.temperature > 0) extra.push(h('div.hp-line.muted.small', icon('thermometer', 'sm'), ' ', L('Modem ', 'Modem ') + fmt.temp(sig.temperature)));
        put(pRadio.body,
          h('div.sig-top', bars(sig.bars, true), h('div', h('div.big-num.sm', App.qualityWord(sig.score)), h('div.muted.small', L('signal quality', 'kualitas sinyal')))),
          h('div.mrows', row('RSRP', 'rsrp', c.rsrp, 'dBm', hints.rsrp), row('RSRQ', 'rsrq', c.rsrq, 'dB', hints.rsrq), row('SINR', 'sinr', c.sinr, 'dB', hints.sinr)),
          extra);
      }
      let lastSesKey = null;
      function renderSession(s) {
        const on = s.state === 'connected';
        const ses = s.session;
        const r = s.rate || {};
        const key = JSON.stringify([App.lang(), on, ses && ses.rx, ses && ses.tx, r.peakRxBps, r.peakTxBps]);
        if (key === lastSesKey) return;
        lastSesKey = key;
        sesFoot.hidden = !on || !ses;
        if (sesFoot.hidden) return;
        put(sesFoot,
          h('div.ses', h('span.ses-k', L('Session ↓', 'Sesi ↓')), h('b', fmt.bytes(ses.rx))),
          h('div.ses', h('span.ses-k', L('Session ↑', 'Sesi ↑')), h('b', fmt.bytes(ses.tx))),
          h('div.ses', h('span.ses-k', L('Peak ↓', 'Puncak ↓')), h('b', fmt.rate(r.peakRxBps))),
          h('div.ses', h('span.ses-k', L('Peak ↑', 'Puncak ↑')), h('b', fmt.rate(r.peakTxBps))));
      }
      // quests: the locked achievements closest to completion
      let ach = null;
      async function loadQuests() {
        try { ach = await api('/api/achievements'); } catch (e) { ach = ach || null; }
        if (ctx.alive) renderQuests();
      }
      function renderQuests() {
        if (!ach) { put(pQuest.body, h('div.skeleton-list', h('i'), h('i'), h('i'))); return; }
        const open = (ach.achievements || []).filter((a) => !a.unlocked && !a.secret).sort((a, b) => (b.progress || 0) - (a.progress || 0) || a.xp - b.xp).slice(0, 3);
        put(pQuest.body, open.length ? h('div.quests', open.map((a) => h('div.quest.tier-' + a.tier,
          h('span.q-ic', icon(a.icon, 'sm')),
          h('div.grow', h('div.q-title', a.title, h('span.q-xp', '+' + a.xp + ' XP')), h('div.q-desc', a.desc),
            a.goal > 0 ? h('div.q-prog', meter((a.progress || 0) * 100, '', { label: a.title }), h('span.muted.small', fmt.num(Math.min(a.value, a.goal), a.goal < 10 && a.value % 1 ? 1 : 0) + ' / ' + fmt.num(a.goal) + (a.unit ? ' ' + a.unit : ''))) : null))))
          : h('div.locked', h('div.lk-top', icon('trophy', 'sm'), h('span', L('Every visible quest is complete', 'Semua misi yang terlihat selesai'))),
            h('p.small.muted', L('Secret medals remain: keep exploring the zones to find them.', 'Masih ada medali rahasia: terus jelajahi zona untuk menemukannya.'))));
      }
      function renderEvents() {
        const list = (store.events || []).filter((e) => e.type !== 'config').slice(0, 5);
        put(pEv.body, list.length ? h('div.list', list.map(App.eventItem))
          : h('div.locked', h('div.lk-top', icon('bell', 'sm'), h('span', L('The log fills as things happen', 'Log terisi saat ada kejadian'))),
            h('p.small.muted', L('Connections, SMS, data alerts, repairs and medals are recorded here.', 'Koneksi, SMS, peringatan kuota, perbaikan dan medali dicatat di sini.'))));
      }

      function renderAll() {
        const s = store.snap || { state: 'starting' };
        const c = store.config || {};
        mods = loadoutOf(s, c);
        stages = stagesOf(s, c, mods);
        renderMission();
        renderLoadout();
        renderCore(s);
        narrate(false);
        renderTips();
        renderData(s);
        renderRadio(s);
        renderSession(s);
      }

      // ---------------------------------------------------- live history
      async function loadLive() {
        try {
          const hst = await api('/api/history?range=live');
          const now = Date.now() / 1000;
          const rate = (hst.rate || []).map((p) => ({ t: p.t, rx: (p.rx * 8) / 1e6, tx: (p.tx * 8) / 1e6 }));
          if (ctx.alive) tChart.update(rate, { domain: [now - 600, now] });
        } catch (e) { /* offline: keep the last frame */ }
      }

      renderAll();
      renderEvents();
      renderQuests();
      loadQuests();
      loadLive();
      ctx.on('snap', renderAll);
      ctx.on('config', () => { lastDataKey = null; renderAll(); });
      ctx.on('insights', renderTips);
      ctx.on('event', renderEvents);
      ctx.on('events', renderEvents);
      ctx.on('achievement', loadQuests);
      ctx.every(1000, tickUptime);
      ctx.every(3000, loadLive);
      ctx.every(30000, renderEvents); // relative times
      ctx.every(60000, loadQuests);
    },
  });
})();
