'use strict';
/* Signal & network: range-scoped signal charts, serving cell / 5G / CA,
   neighbours, the radio link (RRC, 5G option, attach APN), network mode &
   band lock, operator selection and radio controls. */
(function () {
  const { h, put, icon, button, fmt, api, post, act, store, card, kv, L } = App;
  const Charts = () => App.Charts;

  const RANGES = () => [['live', L('Live', 'Langsung')], ['1h', L('1 h', '1 jam')], ['6h', L('6 h', '6 jam')], ['24h', L('24 h', '24 jam')], ['48h', L('48 h', '48 jam')], ['7d', L('7 d', '7 hari')], ['30d', L('30 d', '30 hari')], ['60d', L('60 d', '60 hari')]];
  const RES_TEXT = () => ({ raw: L('per second', 'per detik'), minute: L('per-minute average', 'rata-rata per menit'), hour: L('hourly average', 'rata-rata per jam') });
  const FIVEG = () => [
    ['auto', L('5G SA + NSA (automatic, recommended)', '5G SA + NSA (otomatis, disarankan)'), L('Uses whichever 5G the operator offers.', 'Memakai 5G apa pun yang ditawarkan operator.')],
    ['nsa', L('5G NSA only (LTE anchor)', 'Hanya 5G NSA (jangkar LTE)'), L('The common 5G in Indonesia: 5G rides on an LTE anchor.', '5G yang umum di Indonesia: 5G menumpang jangkar LTE.')],
    ['sa', L('5G SA preferred (standalone)', 'Utamakan 5G SA (standalone)'), L('Only where the operator runs a standalone 5G core.', 'Hanya bila operator punya inti 5G standalone.')],
    ['lte', L('No 5G (LTE only)', 'Tanpa 5G (hanya LTE)'), L('Saves power and avoids weak 5G edges.', 'Hemat daya dan menghindari tepi 5G yang lemah.')],
  ];
  const dbm = (v) => fmt.db(v, 'dBm');

  function tile(label) {
    const v = h('div.kpi-value', '–');
    const f = h('div.kpi-foot', '');
    return { el: h('section.card.kpi', h('div.kpi-label', label), v, f), set(val, unit, foot) { put(v, val, unit ? h('span.unit', unit) : null); put(f, foot || ''); } };
  }

  App.page('signal', {
    title: () => L('Signal & network', 'Sinyal & Jaringan'),
    mount(el, ctx) {
      const C = Charts();
      let range = sessionStorage.getItem('fm350.sigRange') || 'live';
      // -------------------------------------------- filter row (scopes every chart below)
      const rangeSeg = App.seg(RANGES(), range, (v) => { range = v; sessionStorage.setItem('fm350.sigRange', v); load(true); }, L('Time range', 'Rentang waktu'));
      const resNote = h('span.label', '');
      // -------------------------------------------- current values
      const tScore = tile(L('Signal score', 'Skor sinyal')), tRsrp = tile(L('RSRP (power)', 'RSRP (daya)')), tRsrq = tile(L('RSRQ (quality)', 'RSRQ (kualitas)')), tSinr = tile(L('SINR (noise)', 'SINR (derau)'));
      // -------------------------------------------- charts
      const cScore = C.line({ title: L('Signal score', 'Skor sinyal'), height: 190, yMin: 0, yMax: 100, empty: L('Raise it by placing the modem higher or near a window, away from metal and thick walls.', 'Naikkan dengan menaruh modem lebih tinggi atau dekat jendela, jauh dari logam dan dinding tebal.'), series: [{ key: 'score', label: L('Score', 'Skor'), color: 'var(--s1)' }], yFormat: (v) => fmt.num(v), tipFormat: (v) => fmt.num(v) + '/100' });
      const cRsrp = C.line({ title: 'RSRP', height: 190, minSpan: 10, area: false, empty: L('Distance and walls lower it: every 3 dB less is half the power from the tower.', 'Jarak dan dinding menurunkannya: setiap turun 3 dB berarti daya dari menara tinggal separuh.'), series: [{ key: 'rsrp', label: 'LTE', color: 'var(--s1)' }, { key: 'nrRsrp', label: '5G NR', color: 'var(--s2)' }], yFormat: (v) => fmt.num(v), tipFormat: dbm });
      const cSinr = C.line({ title: 'SINR', height: 190, minSpan: 6, area: false, empty: L('Interference from nearby towers lowers it; height and a clear view to the tower raise it.', 'Gangguan dari menara sekitar menurunkannya; posisi tinggi dan pandangan lepas ke menara menaikkannya.'), series: [{ key: 'sinr', label: 'LTE', color: 'var(--s1)' }, { key: 'nrSinr', label: '5G NR', color: 'var(--s2)' }], yFormat: (v) => fmt.num(v), tipFormat: (v) => fmt.db(v) });
      const cRsrq = C.line({ title: 'RSRQ', height: 190, minSpan: 6, empty: L('A busy cell lowers it, so it often dips during the evening peak.', 'Sel yang ramai menurunkannya, jadi sering turun saat jam sibuk malam.'), series: [{ key: 'rsrq', label: 'RSRQ', color: 'var(--s1)' }], yFormat: (v) => fmt.num(v), tipFormat: (v) => fmt.db(v) });
      const cTemp = C.line({ title: L('Modem temperature', 'Suhu modem'), height: 190, minSpan: 10, empty: L('Comfortable below 60 °C; above about 75 °C the modem slows down to cool off, so give it airflow.', 'Nyaman di bawah 60 °C; di atas sekitar 75 °C modem melambat untuk mendinginkan diri, jadi beri aliran udara.'), series: [{ key: 'temp', label: L('Temperature', 'Suhu'), color: 'var(--s1)' }], yFormat: (v) => fmt.num(v), tipFormat: (v) => fmt.num(v, 0) + ' °C' });
      const charts = [cScore, cRsrp, cSinr, cRsrq, cTemp];
      const ccScore = C.card({ title: L('Signal score', 'Skor sinyal'), sub: L('0–100, power and quality combined', '0–100, gabungan daya & kualitas'), chart: cScore });
      const ccRsrp = C.card({ title: 'RSRP', sub: L('dBm · closer to 0 is stronger', 'dBm · semakin mendekati 0 semakin kuat'), chart: cRsrp });
      const ccSinr = C.card({ title: 'SINR', sub: L('dB · higher is cleaner', 'dB · semakin tinggi semakin bersih'), chart: cSinr });
      const ccRsrq = C.card({ title: 'RSRQ', sub: L('dB · LTE reception quality', 'dB · kualitas penerimaan LTE'), chart: cRsrq });
      const ccTemp = C.card({ title: L('Modem temperature', 'Suhu modem'), sub: '°C', chart: cTemp });

      // -------------------------------------------- serving cell / CA / neighbours
      const servBody = h('div');
      const servCard = card({ title: L('Serving cell', 'Sel yang melayani'), icon: 'tower' }, servBody);
      const caBody = h('div');
      const caCard = card({ title: L('Carrier aggregation (CA)', 'Agregasi carrier (CA)'), icon: 'layers' }, caBody);
      const nbBody = h('div');
      const nbCard = card({ title: L('Neighbour cells', 'Sel tetangga'), icon: 'radar' }, nbBody);
      const logBody = h('div');
      const logCard = card({ title: L('Cell change history', 'Riwayat perpindahan sel'), icon: 'list', actions: [button('', { kind: 'ghost', size: 'sm', icon: 'refresh', aria: L('Reload', 'Muat ulang'), onClick: loadCells })] }, logBody);

      // -------------------------------------------- radio link, network mode & bands
      const linkBody = h('div.col.g12');
      const linkCard = card({ title: L('5G & radio link', '5G & tautan radio'), icon: 'zap', sub: L('RRC state, the 5G option and the attach APN', 'Status RRC, opsi 5G dan APN attach'),
        actions: [button('', { kind: 'ghost', size: 'sm', icon: 'refresh', aria: L('Read from the modem', 'Baca dari modem'), onClick: (e) => loadDetails(e.currentTarget) }),
          button('', { kind: 'ghost', size: 'sm', icon: 'ai', aria: L('Ask Smart AI', 'Tanya Smart AI'), onClick: () => App.askAI('sig.5g') })] }, linkBody);
      const modeBody = h('div.col.g12');
      const modeCard = card({ title: L('Network mode & bands', 'Mode jaringan & band'), icon: 'settings', sub: L('Applied to the modem and remembered every time it connects', 'Diterapkan ke modem dan diingat setiap modem tersambung') }, modeBody);
      const opBody = h('div.col.g12');
      const opCard = card({ title: L('Operator', 'Operator'), icon: 'globe' }, opBody);
      const radioBody = h('div.col.g12');
      const radioCard = card({ title: L('Radio controls', 'Kontrol radio'), icon: 'plane' }, radioBody);

      el.append(
        h('div.filter-row', h('span.label', L('Range', 'Rentang')), rangeSeg, resNote),
        h('div.grid.g-4', tScore.el, tRsrp.el, tRsrq.el, tSinr.el),
        h('div.grid.g-2', ccScore.el, ccRsrp.el, ccSinr.el, ccRsrq.el),
        h('div.grid.g-2', servCard, caCard),
        h('div.grid.g-2', nbCard, ccTemp.el),
        h('div.grid.g-2', linkCard, modeCard),
        h('div.grid.g-2', opCard, radioCard),
        logCard);

      // -------------------------------------------- loaders
      let loading = false;
      async function load(changed) {
        if (loading) return;
        loading = true;
        if (changed) charts.forEach((c) => c.loading(true));
        try {
          const hst = await api('/api/history?range=' + range);
          const res = hst.resolution;
          const any = (hst.signal || []).length > 0;
          resNote.textContent = any ? RES_TEXT()[res] || '' : L('No readings in this range yet — each empty chart shows a tip instead.', 'Belum ada bacaan di rentang ini — setiap grafik kosong menampilkan tips.');
          const now = Date.now() / 1000;
          const dom = range === 'live' ? [now - 600, now] : null;
          for (const c of charts) c.update(hst.signal || [], { resolution: res, domain: dom });
        } catch (e) {
          charts.forEach((c) => c.loading(false));
        } finally { loading = false; }
      }
      async function loadCells() {
        try {
          const list = await api('/api/cells?n=60');
          put(logBody, list && list.length ? C.table(list, [
            { label: L('Time', 'Waktu'), get: (r) => r.time, fmt: (v) => fmt.dateTime(v) },
            { label: L('Technology', 'Teknologi'), get: (r) => r.tech },
            { label: 'Band', get: (r) => r.ca || r.band },
            { label: 'PCI', get: (r) => r.pci, num: true },
            { label: 'ARFCN', get: (r) => r.arfcn, num: true },
            { label: 'eNB / Cell', get: (r) => r.enb ? r.enb + ' / ' + (r.cellId || '–') : (r.cellId || '–') },
            { label: 'RSRP', get: (r) => r.rsrp, num: true, fmt: (v) => (v == null ? '–' : dbm(v)) },
          ], { newestFirst: false, max: 60 }) : App.empty(L('No cell changes recorded yet.', 'Belum ada perpindahan sel tercatat.')));
        } catch (e) { /* offline */ }
      }

      // -------------------------------------------- renderers
      function renderNow(s) {
        const sig = s.signal || {};
        const c = sig.serving || {};
        if (!sig.score && !c.rsrp && !c.rscp) {
          tScore.set('–', '', L('Goal: 70 or more', 'Target: 70 ke atas'));
          tRsrp.set('–', '', L('Goal: −80 dBm or higher', 'Target: −80 dBm ke atas'));
          tRsrq.set('–', '', L('Goal: −10 dB or higher', 'Target: −10 dB ke atas'));
          tSinr.set('–', '', L('Goal: 20 dB or higher', 'Target: 20 dB ke atas'));
          return;
        }
        tScore.set(String(sig.score || 0), '/100', h('span.row', { style: 'gap:6px' }, App.bars(sig.bars), App.qualityWord(sig.score)));
        const one = (t, v, unit, kind) => t.set(v == null ? '–' : fmt.num(v, Number.isInteger(v) ? 0 : 1), v == null ? '' : unit, v == null ? L('Not available', 'Tidak tersedia') : App.metricLevel(kind, v));
        one(tRsrp, c.rsrp != null ? c.rsrp : c.rscp, 'dBm', c.rsrp != null ? 'rsrp' : 'rscp');
        one(tRsrq, c.rsrq != null ? c.rsrq : c.ecno, 'dB', c.rsrq != null ? 'rsrq' : 'ecno');
        one(tSinr, c.sinr, 'dB', 'sinr');
      }
      function regText(reg) {
        const m = { registered: L('Registered', 'Terdaftar'), searching: L('Searching for a network', 'Mencari jaringan'), denied: L('Rejected by the network', 'Ditolak jaringan'), not_registered: L('Not registered', 'Tidak terdaftar') };
        return (m[reg.state] || reg.state || '–') + (reg.roaming ? ' · roaming' : '');
      }
      function renderServing(s) {
        const sig = s.signal || {};
        const c = sig.serving;
        if (!c) { put(servBody, App.empty(L('The tower, band and cell IDs appear once the modem registers on a network.', 'Menara, band dan ID sel muncul setelah modem terdaftar di jaringan.'), 'tower')); return; }
        const reg = sig.registration || {};
        const rows = [
          [L('Operator', 'Operator'), (sig.operator || '–') + (sig.plmn ? ' (' + sig.plmn + ')' : '')],
          [L('Registration', 'Registrasi'), regText(reg)],
          [L('Technology', 'Teknologi'), sig.tech || c.rat],
          ['Band', c.band ? c.band + (c.bandwidthMHz ? ' · ' + fmt.num(c.bandwidthMHz) + ' MHz' : '') : null],
          ['ARFCN / PCI', (c.arfcn || '–') + ' / ' + (c.pci != null ? c.pci : '–')],
          [L('eNB / sector', 'eNB / sektor'), c.enb ? c.enb + ' / ' + (c.sector != null ? c.sector : '–') : null],
          ['Cell ID / TAC', c.cellId ? c.cellId + ' / ' + (c.tac || '–') : null],
          ['RSSI / CSQ', sig.rssi != null ? dbm(sig.rssi) + ' / ' + sig.csq : null],
        ];
        const nr = sig.nr;
        const nrBox = nr && (nr.rsrp != null || nr.band) ? h('div.mt-12', h('div.section-title', '5G NR (NSA)'), h('div.mt-8', kv([
          ['Band / PCI', (nr.band || '–') + ' / ' + (nr.pci || '–')],
          ['RSRP · RSRQ · SINR', [nr.rsrp != null ? dbm(nr.rsrp) : null, nr.rsrq != null ? fmt.db(nr.rsrq) : null, nr.sinr != null ? fmt.db(nr.sinr) : null].filter(Boolean).join(' · ')],
        ]))) : null;
        put(servBody, kv(rows), nrBox);
      }
      function renderCA(s) {
        const sig = s.signal || {};
        const ca = sig.ca || [];
        if (!ca.length) { put(caBody, App.empty(s.state === 'connected' ? L('No aggregation active (a single band).', 'Tidak ada agregasi aktif (satu band).') : L('Available while connected.', 'Tersedia saat tersambung.'))); return; }
        put(caBody,
          h('div.row.wrap', { style: 'margin-bottom:8px' }, sig.caBands ? h('span.tag.accent', sig.caBands) : null, sig.totalBandwidthMHz ? h('span.tag', L('Total ', 'Total ') + fmt.num(sig.totalBandwidthMHz) + ' MHz') : null, sig.ulBands ? h('span.tag', L('Upload: ', 'Unggah: ') + sig.ulBands) : null),
          C.table(ca, [
            { label: L('Cell', 'Sel'), get: (r) => r.name + (r.upload ? ' ↑' : '') },
            { label: 'Band', get: (r) => r.band },
            { label: 'PCI', get: (r) => r.pci, num: true },
            { label: L('DL width', 'Lebar DL'), get: (r) => r.dlBandwidthMHz, num: true, fmt: (v) => (v ? fmt.num(v) + ' MHz' : '–') },
            { label: 'MIMO', get: (r) => r.dlMimo, num: true, fmt: (v) => (v ? v + '×' : '–') },
            { label: L('Modulation', 'Modulasi'), get: (r) => r.dlModulation || '–' },
            { label: 'RSRP', get: (r) => r.rsrp, num: true, fmt: (v) => (v == null ? '–' : dbm(v)) },
          ], { newestFirst: false }));
      }
      function renderNeighbours(s) {
        const cells = ((s.signal || {}).cells || []).filter((c) => !c.serving);
        put(nbBody, cells.length ? C.table(cells, [
          { label: L('Type', 'Jenis'), get: (r) => r.rat },
          { label: 'Band', get: (r) => r.band || '–' },
          { label: 'ARFCN', get: (r) => r.arfcn, num: true },
          { label: 'PCI', get: (r) => r.pci, num: true },
          { label: 'RSRP/RSCP', get: (r) => (r.rsrp != null ? r.rsrp : r.rscp), num: true, fmt: (v) => (v == null ? '–' : dbm(v)) },
          { label: 'RSRQ', get: (r) => r.rsrq, num: true, fmt: (v) => (v == null ? '–' : fmt.db(v)) },
        ], { newestFirst: false }) : App.empty(L('The modem reports no neighbour cells right now.', 'Modem tidak melaporkan sel tetangga saat ini.')));
      }

      // -------------------------------------------- radio link: RRC, 5G option, attach APN
      let details = null; // last explicit read (GET /api/radio/details); the snapshot keeps it fresh afterwards
      let fiveSel = null;
      async function loadDetails(btn) {
        const r = await act(btn || null, () => api('/api/radio/details'), null);
        if (r.ok) { details = r.data; lastLinkKey = ''; renderLink(store.snap || {}); }
      }
      function rrcLine(rrc) {
        if (!rrc) return h('span.muted', L('Not reported yet', 'Belum dilaporkan'));
        const links = rrc.links || [];
        const word = (on) => (on ? L('Connected', 'Tersambung') : L('Idle', 'Siaga'));
        return h('div.col', { style: 'gap:4px' },
          h('div.row', h('span.pill' + (rrc.connected ? '.good' : ''), h('span.dot'), word(rrc.connected)),
            h('span.muted.small', rrc.connected ? L('data is flowing or just flowed', 'data sedang/baru saja mengalir') : L('attached to a cell; reconnects on demand', 'menempel di sel; tersambung lagi saat diperlukan'))),
          links.length ? h('div.row.wrap', links.map((k) => h('span.tag' + (k.connected ? '.good' : ''), (k.rat || '–') + (k.coreName ? ' · ' + k.coreName : '') + ' · ' + word(k.connected)))) : null);
      }
      let lastLinkKey = '';
      function renderLink(s) {
        const fg = (details && details.fiveG) || s.fiveG || null;
        const rrc = s.rrc || (details && details.rrc) || null;
        const pdp = s.pdpDefs || (details && details.pdpDefs) || []; // the snapshot is never older
        const key = JSON.stringify([fg, rrc && rrc.connected, rrc && (rrc.links || []).map((k) => k.connected + k.rat), pdp, s.device && s.device.present, App.lang()]);
        if (key === lastLinkKey || linkBody.contains(document.activeElement)) return;
        lastLinkKey = key;
        const present = s.device && s.device.present;
        const modes = FIVEG();
        if (fiveSel == null) fiveSel = fg && fg.mode !== 'custom' ? fg.mode : 'auto';
        const list = h('div.radio-list', { role: 'radiogroup', 'aria-label': L('5G option', 'Opsi 5G') });
        for (const [id, label, hint] of modes) {
          const input = h('input', { type: 'radio', name: 'fiveg', value: id, checked: id === fiveSel, disabled: !present });
          const lab = h('label.radio-card' + (id === fiveSel ? '.on' : ''), input, h('div', h('div.strong', label), h('div.hint', hint),
            fg && fg.mode === id ? h('span.tag.good', { style: 'margin-top:4px' }, L('On the modem', 'Di modem')) : null));
          input.addEventListener('change', () => { fiveSel = id; for (const x of list.children) x.classList.toggle('on', x.contains(input)); });
          list.appendChild(lab);
        }
        const apply = button(L('Apply 5G option', 'Terapkan opsi 5G'), { kind: 'primary', icon: 'check', disabled: !present });
        apply.addEventListener('click', async () => {
          const pick = modes.find((m) => m[0] === fiveSel);
          const ok = await App.confirmDialog({ title: L('Apply this 5G option?', 'Terapkan opsi 5G ini?'), text: [pick ? pick[1] : fiveSel, L('The modem saves it and registers again; the connection can drop for a few seconds.', 'Modem menyimpannya lalu mendaftar ulang; koneksi dapat terputus beberapa detik.')], okText: L('Apply', 'Terapkan'), icon: 'zap' });
          if (!ok) return;
          const r = await act(apply, () => post('/api/network/5g', { mode: fiveSel }));
          if (r.ok) { details = Object.assign({}, details || {}, { fiveG: r.data && r.data.fiveG }); lastLinkKey = ''; renderLink(store.snap || s); }
        });
        const pdpRows = pdp.length ? C.table(pdp, [
          { label: 'CID', get: (r) => r.cid, num: true },
          { label: L('Type', 'Jenis'), get: (r) => r.type || '–' },
          { label: 'APN', get: (r) => r.apn || L('(from the network)', '(dari jaringan)') },
          { label: L('Role', 'Peran'), get: (r) => (r.cid === 0 ? L('LTE attach', 'Attach LTE') : r.cid === 1 ? L('Data (default)', 'Data (bawaan)') : L('Extra', 'Tambahan')) },
        ], { newestFirst: false }) : h('div.muted.small', L('The contexts are read when the modem connects — press ⟳ to read them now.', 'Konteks dibaca saat modem tersambung — tekan ⟳ untuk membacanya sekarang.'));
        put(linkBody,
          kv([
            [L('Radio connection (RRC)', 'Koneksi radio (RRC)'), rrcLine(rrc)],
            [L('5G option on the modem', 'Opsi 5G di modem'), !fg ? L('Not read yet — press ⟳', 'Belum dibaca — tekan ⟳') : modes.some((m) => m[0] === fg.mode) ? null : L('Custom', 'Kustom') + ' (' + fg.value + ')'],
          ]),
          h('div.section-title', L('5G option', 'Opsi 5G')),
          list,
          h('div.row.between.wrap', h('span.hint', L('Stored in the modem itself (survives restarts).', 'Disimpan di modem itu sendiri (bertahan setelah restart).')), apply),
          h('div.section-title', L('Data contexts (PDP)', 'Konteks data (PDP)')),
          pdpRows);
      }

      // -------------------------------------------- network mode
      let modeData = null;
      async function loadModes() {
        try { modeData = await api('/api/network/modes'); renderModes(); } catch (e) { put(modeBody, App.empty(App.errorText(e))); }
      }
      function renderModes() {
        const d = modeData;
        if (!d) return;
        const conf = d.configured || {};
        let sel = conf.mode || 'auto';
        const list = h('div.radio-list', { role: 'radiogroup', 'aria-label': L('Network mode', 'Mode jaringan') });
        const name = 'netmode';
        for (const m of d.modes || []) {
          const input = h('input', { type: 'radio', name, value: m.id, checked: m.id === sel });
          const lab = h('label.radio-card' + (m.id === sel ? '.on' : ''), input, h('div', h('div.strong', m.label)));
          input.addEventListener('change', () => { sel = m.id; for (const x of list.children) x.classList.toggle('on', x.contains(input)); refreshBands(); });
          list.appendChild(lab);
        }
        const caps = d.caps || {};
        const bandBoxes = {};
        const bandWrap = h('div.col', { style: 'gap:10px' });
        const lockToggle = App.switchRow(L('Band lock (advanced)', 'Kunci band (lanjutan)'), L('Limit the modem to chosen bands. Leave empty for every band (recommended).', 'Batasi modem ke band tertentu. Kosongkan untuk semua band (disarankan).'), (conf.lte && conf.lte.length) || (conf.nr && conf.nr.length) || (conf.umts && conf.umts.length));
        const groups = [['lte', 'LTE (4G)', 'B', caps.lte], ['nr', '5G NR', 'n', caps.nr], ['umts', 'UMTS (3G)', 'B', caps.umts]];
        function refreshBands() {
          const mode = (d.modes || []).find((m) => m.id === sel) || {};
          put(bandWrap);
          if (!lockToggle.input.checked) return;
          for (const [key, title, prefix, avail] of groups) {
            if (!avail || !avail.length || !mode[key]) continue;
            const chosen = new Set(bandBoxes[key] ? [...bandBoxes[key].querySelectorAll('input:checked')].map((x) => +x.value) : conf[key] || []);
            const box = h('div.chip-select', { role: 'group', 'aria-label': 'Band ' + title });
            for (const b of avail) box.appendChild(h('label', h('input', { type: 'checkbox', value: b, checked: chosen.has(b) }), prefix + b));
            bandBoxes[key] = box;
            bandWrap.appendChild(h('div.col', { style: 'gap:6px' }, h('div.small.strong', title), box));
          }
        }
        lockToggle.input.addEventListener('change', refreshBands);
        refreshBands();
        const apply = button(L('Apply', 'Terapkan'), { kind: 'primary', icon: 'check' });
        apply.addEventListener('click', async () => {
          const pick = (k) => (lockToggle.input.checked && bandBoxes[k] && bandBoxes[k].isConnected ? [...bandBoxes[k].querySelectorAll('input:checked')].map((x) => +x.value) : []);
          const body = { mode: sel, umts: pick('umts'), lte: pick('lte'), nr: pick('nr') };
          const ok = await App.confirmDialog({ title: L('Apply the network mode?', 'Terapkan mode jaringan?'), text: [L('The modem registers again; the connection can drop for a few seconds. If the modem finds no signal with the new setting, switch back to "Automatic".', 'Modem mendaftar ulang ke jaringan; koneksi dapat terputus beberapa detik. Bila modem tidak mendapat sinyal dengan pengaturan baru, kembalikan ke "Otomatis".')], okText: L('Apply', 'Terapkan'), icon: 'signal' });
          if (!ok) return;
          const r = await act(apply, () => post('/api/network/mode', body));
          if (r.ok) loadModes();
        });
        const cur = d.current || {};
        const curMode = (d.modes || []).find((m) => m.rat === cur.rat);
        // the modem lists its bands one by one even when none is locked (and
        // leaves out download-only ones), so count them instead of judging
        const count = (o) => ['umts', 'lte', 'nr'].reduce((n, k) => n + (o[k] || []).length, 0);
        const locked = count(conf) > 0;
        const bands = cur.all !== false ? '' : locked ? L(' · bands locked', ' · band dikunci') : L(` · ${count(cur)} of ${count(caps)} bands allowed`, ` · ${count(cur)} dari ${count(caps)} band diizinkan`);
        put(modeBody, list, lockToggle, bandWrap,
          h('div.row.between.wrap', h('span.muted.small', L('On the modem: ', 'Di modem: ') + (curMode ? curMode.label : cur.raw ? cur.raw : '–') + bands), apply));
      }

      // -------------------------------------------- operators
      let scanResult = null;
      function renderOperator(s) {
        const conf = (store.config && store.config.operator) || '';
        const scanBtn = button(L('Scan networks', 'Pindai jaringan'), { icon: 'radar' });
        scanBtn.addEventListener('click', async () => {
          const ok = await App.confirmDialog({ title: L('Scan for operators?', 'Pindai operator?'), text: [L('A scan takes 1–3 minutes. Meanwhile the modem is busy and data can slow down or drop briefly.', 'Pemindaian memakan waktu 1–3 menit. Selama itu modem sibuk dan data bisa melambat atau terputus sebentar.')], okText: L('Scan', 'Pindai'), icon: 'radar' });
          if (!ok) return;
          const r = await act(scanBtn, () => post('/api/operators/scan'), null);
          if (r.ok) { scanResult = r.data || []; renderOperator(store.snap || s); }
        });
        const autoBtn = button(L('Automatic', 'Otomatis'), { size: 'sm', disabled: !conf, onClick: (e) => act(e.currentTarget, () => post('/api/operator', { plmn: '' })) });
        const items = [kv([
          [L('SIM operator', 'Operator SIM'), (s.operator && s.operator.home) || '–'],
          [L('Selection', 'Pemilihan'), conf ? L('Manual · ', 'Manual · ') + conf : L('Automatic', 'Otomatis')],
        ]), h('div.row.wrap', scanBtn, autoBtn)];
        if (scanResult) {
          const statusTag = (o) => o.status === 2 ? h('span.tag.good', L('In use', 'Dipakai')) : o.status === 3 ? h('span.tag.crit', L('Forbidden', 'Terlarang')) : o.status === 1 ? h('span.tag', L('Available', 'Tersedia')) : h('span.tag', L('Unknown', 'Tidak dikenal'));
          items.push(scanResult.length ? h('div.list', scanResult.map((o) => h('div.list-item',
            h('span.li-icon', icon('tower', 'sm')),
            h('div.li-body', h('div.li-title', (o.long || o.short || o.plmn) + ' · ' + (o.tech || '')), h('div.li-text', 'PLMN ' + o.plmn)),
            statusTag(o),
            o.status !== 3 && o.status !== 2 ? button(L('Choose', 'Pilih'), { size: 'sm', onClick: async (e) => {
              const ok = await App.confirmDialog({ title: L('Choose ', 'Pilih ') + (o.long || o.plmn) + '?', text: [L('The modem stays locked to this operator until you choose "Automatic". If the SIM is not allowed on that network, connecting fails.', 'Modem dikunci ke operator ini sampai Anda memilih "Otomatis". Bila SIM tidak diizinkan di jaringan tersebut, koneksi akan gagal.')], okText: L('Choose operator', 'Pilih operator') });
              if (ok) act(e.currentTarget, () => post('/api/operator', { plmn: o.plmn }));
            } }) : null))) : App.empty(L('No networks found.', 'Tidak ada jaringan ditemukan.')));
        }
        put(opBody, items);
      }

      // -------------------------------------------- radio
      function renderRadio(s) {
        const present = s.device && s.device.present;
        const air = App.switchRow(L('Airplane mode', 'Mode pesawat'), L('Turns the modem radio off (data, SMS and calls stop).', 'Matikan radio modem (data, SMS dan panggilan berhenti).'), s.radioOn === false && present, async (on, input) => {
          input.disabled = true;
          const r = await act(null, () => post('/api/radio/airplane', { on }));
          if (!r.ok) input.checked = !on;
          input.disabled = false;
        }, { disabled: !present });
        put(radioBody, air,
          h('div.col', { style: 'gap:8px' },
            button(L('Restart radio', 'Restart radio'), { icon: 'refresh', disabled: !present, onClick: (e) => act(e.currentTarget, () => post('/api/radio/restart')) }),
            button(L('Restart modem', 'Mulai ulang modem'), { icon: 'rotate', disabled: !present, onClick: async (e) => {
              const ok = await App.confirmDialog({ title: L('Restart the modem?', 'Mulai ulang modem?'), text: [L('The modem powers off and on again (about 30 seconds). The connection drops meanwhile.', 'Modem dimatikan dan dinyalakan kembali (±30 detik). Koneksi terputus selama proses.')], okText: L('Restart', 'Mulai ulang'), danger: true });
              if (ok) act(e.currentTarget, () => post('/api/modem/reboot'));
            } }),
            button(L('Reset USB device', 'Reset perangkat USB'), { icon: 'usb', disabled: !present, onClick: async (e) => {
              const ok = await App.confirmDialog({ title: L('Reset the USB device?', 'Reset perangkat USB?'), text: [L('Windows disconnects and reconnects the modem\'s USB device. Use it when the modem hangs.', 'Windows memutus dan menyambungkan ulang perangkat USB milik modem. Pakai bila modem macet.')], okText: L('Reset USB', 'Reset USB'), danger: true });
              if (ok) act(e.currentTarget, () => post('/api/modem/reset-usb'));
            } })),
          h('div.hint', L('Restarting the radio fixes most signal problems without dropping USB.', 'Restart radio memperbaiki sebagian besar masalah sinyal tanpa memutus USB.')));
      }

      let lastRadioKey = '', lastOpKey = '';
      function renderAll() {
        const s = store.snap;
        if (!s) return;
        renderNow(s); renderServing(s); renderCA(s); renderNeighbours(s); renderLink(s);
        const rk = [s.radioOn, s.device && s.device.present].join('|');
        if (rk !== lastRadioKey) { lastRadioKey = rk; renderRadio(s); }
        const ok = [s.signal && s.signal.operator, s.signal && s.signal.plmn, store.config && store.config.operator, s.operator && s.operator.home, scanResult ? scanResult.length : -1].join('|');
        if (ok !== lastOpKey && !opBody.contains(document.activeElement)) { lastOpKey = ok; renderOperator(s); }
      }
      renderAll();
      load(true);
      loadModes();
      loadCells();
      ctx.on('snap', renderAll);
      ctx.on('config', () => { lastOpKey = ''; renderAll(); });
      ctx.every(3000, () => { if (range === 'live') load(false); });
      ctx.every(60000, () => { if (range !== 'live') load(false); loadCells(); });
    },
  });
})();
