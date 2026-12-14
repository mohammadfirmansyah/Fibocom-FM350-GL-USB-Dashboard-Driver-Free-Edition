'use strict';
/* Statistics & tests: speed test (live progress, results, history), range-scoped
   throughput / latency / loss charts, automatic recovery log. */
(function () {
  const { h, put, icon, button, fmt, api, post, act, store, card, Charts, L } = App;
  const RANGES = () => [['live', L('Live', 'Langsung')], ['1h', L('1 h', '1 jam')], ['6h', L('6 h', '6 jam')], ['24h', L('24 h', '24 jam')], ['48h', L('48 h', '48 jam')], ['7d', L('7 days', '7 hari')], ['30d', L('30 days', '30 hari')], ['60d', L('60 days', '60 hari')]];
  const PHASE = () => ({ ping: L('Measuring latency', 'Mengukur latensi'), download: L('Measuring download', 'Mengukur unduhan'), upload: L('Measuring upload', 'Mengukur unggahan'), done: L('Done', 'Selesai'), error: L('Failed', 'Gagal') });
  const RANGE_IDS = ['live', '1h', '6h', '24h', '48h', '7d', '30d', '60d'];

  App.page('stats', {
    title: () => L('Statistics & Tests', 'Statistik & Uji'),
    mount(el, ctx) {
      // ------------------------------------------------ speed test
      let cost = { full: 0, light: 0 };
      let savedMode = 'full';
      try { savedMode = localStorage.getItem('fm350.speedMode') === 'light' ? 'light' : 'full'; } catch (e) { /* storage unavailable */ }
      const modeSel = App.select([['full', L('Full', 'Penuh')], ['light', L('Light', 'Ringan')]], savedMode, { 'aria-label': L('Test type', 'Jenis uji') });
      const startBtn = button(L('Start test', 'Mulai uji'), { kind: 'primary', size: 'lg', icon: 'zap' });
      const cancelBtn = button(L('Stop', 'Hentikan'), { icon: 'stop' });
      cancelBtn.hidden = true;
      const live = h('div.speed-live');
      const result = h('div');
      const costNote = h('div.hint');
      const speedCard = card({ title: L('Speed test', 'Uji kecepatan'), icon: 'zap', id: 'speed', sub: L("Measures the modem connection's download, upload and latency", 'Mengukur unduh, unggah dan latensi koneksi modem') },
        h('div.grid.g-2', { style: 'align-items:center' },
          h('div.col.g12', h('div.row.wrap', App.field(L('Test type', 'Jenis uji'), modeSel), h('div.row', { style: 'align-self:flex-end;gap:8px' }, startBtn, cancelBtn)), costNote, live),
          result));
      function setCostNote() {
        const full = modeSel.value === 'full';
        const bytes = fmt.bytes(full ? cost.full : cost.light);
        costNote.textContent = full ? L(`A full test uses about ${bytes} of your data plan (counted in your usage).`, `Uji penuh memakai ±${bytes} kuota (dihitung ke pemakaian).`)
          : L(`A light test uses about ${bytes} of your data plan (counted in your usage).`, `Uji ringan memakai ±${bytes} kuota (dihitung ke pemakaian).`);
      }
      modeSel.addEventListener('change', () => { try { localStorage.setItem('fm350.speedMode', modeSel.value); } catch (e) { /* storage unavailable */ } setCostNote(); });
      startBtn.addEventListener('click', async () => {
        const r = await act(startBtn, () => post('/api/speedtest', { mode: modeSel.value }), null, L('The speed test could not start', 'Uji kecepatan tidak dapat dimulai'));
        if (r.ok && r.data && r.data.finished) { loadTests(); }
      });
      cancelBtn.addEventListener('click', () => act(cancelBtn, () => post('/api/speedtest/cancel'), undefined, L('The speed test could not be stopped', 'Uji kecepatan tidak dapat dihentikan')));
      function renderLive(s) {
        const p = s.speedTest;
        const running = !!p && p.phase !== 'done' && p.phase !== 'error';
        startBtn.hidden = running;
        cancelBtn.hidden = !running;
        startBtn.disabled = s.state !== 'connected';
        startBtn.title = s.state !== 'connected' ? L('Connect the modem first', 'Sambungkan modem lebih dulu') : '';
        if (!running) { put(live); return; }
        put(live,
          h('div.muted.small', PHASE()[p.phase] || p.phase),
          h('div.big', p.phase === 'ping' ? fmt.num(p.pingMs || 0) : fmt.num(p.mbps || 0, (p.mbps || 0) < 10 ? 1 : 0), h('span.unit', p.phase === 'ping' ? 'ms' : 'Mbps')),
          h('div', { style: 'width:100%' }, App.meter(p.percent || 0, 'ok', { label: L('Test progress', 'Kemajuan uji') })),
          h('div.muted.small', [p.downMbps ? L('Download ', 'Unduh ') + fmt.mbps(p.downMbps) : '', p.upMbps ? L('Upload ', 'Unggah ') + fmt.mbps(p.upMbps) : '', p.server ? 'Server ' + p.server : ''].filter(Boolean).join(' · ')));
      }
      function renderResult(r) {
        if (!r) { put(result, App.empty(L('No test results yet. Press "Start test".', 'Belum ada hasil uji. Tekan "Mulai uji".'), 'zap')); return; }
        if (r.error) { put(result, h('div.banner.crit', icon('alert'), h('div.grow', h('div.b-title', L('The last test failed', 'Uji terakhir gagal')), h('div.small', r.error)))); return; }
        const t = (label, v, unit, foot) => h('div.kpi', h('div.kpi-label', label), h('div.kpi-value', v, h('span.unit', unit)), h('div.kpi-foot', foot || ''));
        put(result,
          h('div.grid.g-2', { style: 'gap:12px' },
            t(L('Download', 'Unduh'), fmt.num(r.downMbps, r.downMbps < 10 ? 2 : 1), 'Mbps', L('Peak ', 'Puncak ') + fmt.mbps(r.peakDownMbps)),
            t(L('Upload', 'Unggah'), fmt.num(r.upMbps, r.upMbps < 10 ? 2 : 1), 'Mbps', L('Peak ', 'Puncak ') + fmt.mbps(r.peakUpMbps)),
            t(L('Latency', 'Latensi'), fmt.num(r.pingMs, r.pingMs < 10 ? 1 : 0), 'ms', 'Jitter ' + fmt.ms(r.jitterMs)),
            t(L('Latency under load', 'Latensi saat sibuk'), r.loadedPingMs ? fmt.num(r.loadedPingMs) : '–', r.loadedPingMs ? 'ms' : '', r.loadedPingMs && r.pingMs ? (r.loadedPingMs > r.pingMs * 3 ? L('High bufferbloat', 'Bufferbloat tinggi') : L('Stable', 'Stabil')) : '')),
          h('div.small.muted.mt-12', [fmt.dateTime(r.time), r.operator, r.tech, r.ca || r.band, r.score ? L('signal score ', 'skor sinyal ') + r.score : '', r.server].filter(Boolean).join(' · ')),
          r.note ? h('div.hint.mt-8', icon('info', 'sm'), ' ', r.note) : null);
      }

      // ------------------------------------------------ range-scoped charts
      let range = '24h';
      try { const saved = sessionStorage.getItem('fm350.statRange'); if (RANGE_IDS.includes(saved)) range = saved; } catch (e) { /* storage unavailable */ }
      const rangeSeg = App.seg(RANGES(), range, (v) => { range = v; try { sessionStorage.setItem('fm350.statRange', v); } catch (e) { /* storage unavailable */ } loadHistory(true); }, L('Time range', 'Rentang waktu'));
      const cRate = Charts.line({ title: L('Speed', 'Kecepatan'), height: 220, yMin: 0, minSpan: 1, series: [{ key: 'rx', label: L('Download', 'Unduh'), color: 'var(--s1)' }, { key: 'tx', label: L('Upload', 'Unggah'), color: 'var(--s2)' }], yFormat: (v) => fmt.auto(v), tipFormat: fmt.mbps });
      const cPeak = Charts.line({ title: L('Peak speed', 'Kecepatan puncak'), height: 220, yMin: 0, minSpan: 1, series: [{ key: 'peakRx', label: L('Peak download', 'Puncak unduh'), color: 'var(--s1)' }, { key: 'peakTx', label: L('Peak upload', 'Puncak unggah'), color: 'var(--s2)' }], yFormat: (v) => fmt.auto(v), tipFormat: fmt.mbps, empty: L('Peaks are available for ranges of 1 hour or more.', 'Puncak tersedia untuk rentang 1 jam atau lebih.') });
      const cLat = Charts.line({ title: L('Latency', 'Latensi'), height: 200, yMin: 0, minSpan: 20, series: [{ key: 'ms', label: L('Latency', 'Latensi'), color: 'var(--s1)' }], yFormat: (v) => fmt.num(v), tipFormat: fmt.ms });
      const cLoss = Charts.line({ title: L('Failed internet checks', 'Pemeriksaan internet gagal'), height: 200, yMin: 0, minSpan: 10, series: [{ key: 'lossPct', label: L('Failed', 'Gagal'), color: 'var(--s1)' }], yFormat: (v) => fmt.num(v), tipFormat: (v) => fmt.pct(v, 0) });
      const charts = [cRate, cPeak, cLat, cLoss];
      const ccRate = Charts.card({ title: L('Average speed', 'Kecepatan rata-rata'), sub: 'Mbps', chart: cRate });
      const ccPeak = Charts.card({ title: L('Peak speed', 'Kecepatan puncak'), sub: L('Mbps · highest per period', 'Mbps · tertinggi per periode'), chart: cPeak });
      const ccLat = Charts.card({ title: L('Internet latency', 'Latensi internet'), sub: L('ms · regular checks to the ping servers', 'ms · pemeriksaan berkala ke server ping'), chart: cLat });
      const ccLoss = Charts.card({ title: L('Failed internet checks', 'Pemeriksaan internet gagal'), sub: L('% of checks without an answer', '% pemeriksaan tanpa jawaban'), chart: cLoss });
      const resNote = h('span.label');
      const histErr = h('div.err-text', { hidden: true, role: 'alert' });

      // ------------------------------------------------ tables
      const testsBody = h('div');
      const testsCard = card({ title: L('Speed test history', 'Riwayat uji kecepatan'), icon: 'list' }, testsBody);
      const recBody = h('div');
      const recCard = card({ title: L('Automatic recovery', 'Pemulihan otomatis'), icon: 'rotate', sub: L('What the connection watchdog did when the internet dropped', 'Tindakan pengawas koneksi saat internet putus') }, recBody);
      const resetCard = card({ title: L('Statistics data', 'Data statistik'), icon: 'stats' },
        h('div.small.muted', L('Signal, speed, latency, cell change and test statistics are kept for up to 60 days.', 'Statistik sinyal, kecepatan, latensi, perpindahan sel dan hasil uji disimpan hingga 60 hari.')),
        h('div.card-foot', button(L('Delete the statistics history', 'Hapus riwayat statistik'), { kind: 'danger', size: 'sm', icon: 'trash', onClick: async (e) => {
          const b = e.currentTarget;
          const ok = await App.confirmDialog({ title: L('Delete the statistics history?', 'Hapus riwayat statistik?'), text: [L('The signal/speed/latency charts, cell history, recoveries and speed tests are deleted. Data usage is not affected.', 'Grafik sinyal/kecepatan/latensi, riwayat sel, pemulihan dan uji kecepatan dihapus. Data pemakaian kuota tidak terpengaruh.')], okText: L('Delete', 'Hapus'), danger: true });
          if (ok) { const r = await act(b, () => post('/api/stats/reset'), undefined, L('The statistics were not deleted', 'Statistik tidak dihapus')); if (r.ok) { loadHistory(true); loadTests(); loadRecoveries(); } }
        } })));

      el.append(speedCard,
        h('div.filter-row', h('span.label', L('Range', 'Rentang')), rangeSeg, resNote),
        histErr,
        h('div.grid.g-2', ccRate.el, ccPeak.el, ccLat.el, ccLoss.el),
        h('div.grid.g-2', testsCard, recCard),
        resetCard);

      // ------------------------------------------------ loaders
      let loading = false;
      async function loadHistory(changed) {
        if (loading) return;
        loading = true;
        if (changed) charts.forEach((c) => c.loading(true));
        try {
          const hst = await api('/api/history?range=' + range);
          resNote.textContent = { raw: L('per second', 'per detik'), minute: L('average per minute', 'rata-rata per menit'), hour: L('average per hour', 'rata-rata per jam') }[hst.resolution] || '';
          showHistErr('');
          const now = Date.now() / 1000;
          const dom = range === 'live' ? [now - 600, now] : null;
          const mb = (v) => (v == null ? null : (v * 8) / 1e6);
          const rate = (hst.rate || []).map((p) => ({ t: p.t, rx: mb(p.rx), tx: mb(p.tx), peakRx: p.peakRx ? mb(p.peakRx) : null, peakTx: p.peakTx ? mb(p.peakTx) : null }));
          const lat = (hst.latency || []).map((p) => ({ t: p.t, ms: p.ms > 0 ? p.ms : null, lossPct: p.loss != null ? p.loss * 100 : null }));
          const opts = { resolution: hst.resolution, domain: dom };
          cRate.update(rate, opts); cPeak.update(range === 'live' ? [] : rate, opts); cLat.update(lat, opts); cLoss.update(lat, opts);
        } catch (e) {
          charts.forEach((c) => c.loading(false));
          showHistErr(L('The history could not be loaded: ', 'Riwayat tidak dapat dimuat: ') + App.errorText(e));
        } finally { loading = false; }
      }
      function showHistErr(msg) { histErr.textContent = msg; histErr.hidden = !msg; }
      async function loadTests() {
        try {
          const list = (await api('/api/speedtests?n=50')) || [];
          renderResult(list[0]);
          put(testsBody, list.length ? Charts.table(list, [
            { label: L('Time', 'Waktu'), get: (r) => r.time, fmt: (v) => fmt.dateTime(v) },
            { label: L('Download', 'Unduh'), get: (r) => r.downMbps, num: true, fmt: (v, r) => (r.error ? '–' : fmt.mbps(v)) },
            { label: L('Upload', 'Unggah'), get: (r) => r.upMbps, num: true, fmt: (v, r) => (r.error ? '–' : fmt.mbps(v)) },
            { label: L('Latency', 'Latensi'), get: (r) => r.pingMs, num: true, fmt: (v, r) => (r.error ? '–' : fmt.ms(v)) },
            { label: L('Network', 'Jaringan'), get: (r) => [r.tech, r.ca || r.band].filter(Boolean).join(' · ') || '–' },
            { label: L('Type', 'Jenis'), get: (r) => (r.error ? L('Failed: ', 'Gagal: ') + r.error : r.mode === 'light' ? L('Light', 'Ringan') : L('Full', 'Penuh')) },
          ], { newestFirst: false }) : App.empty(L('No speed tests yet.', 'Belum ada uji kecepatan.')));
        } catch (e) { put(testsBody, h('p.err-text', { role: 'alert' }, App.errorText(e))); }
      }
      async function loadRecoveries() {
        try {
          const list = (await api('/api/recoveries?n=100')) || [];
          put(recBody, list.length ? Charts.table(list, [
            { label: L('Time', 'Waktu'), get: (r) => r.time, fmt: (v) => fmt.dateTime(v) },
            { label: L('Action', 'Tindakan'), get: (r) => App.tx(r.action) || '–' },
            { label: L('Result', 'Hasil'), get: (r) => r.ok, fmt: (v) => (v ? L('Worked', 'Berhasil') : L('Did not work', 'Belum berhasil')) },
          ], { newestFirst: false }) : App.empty(L('No recovery has been needed. The connection is stable.', 'Belum pernah diperlukan pemulihan. Koneksi stabil.'), 'checkCircle'));
        } catch (e) { put(recBody, h('p.err-text', { role: 'alert' }, App.errorText(e))); }
      }
      api('/api/usage?days=7&sessions=1').then((u) => { cost = u.speedTestCost || cost; setCostNote(); }).catch(() => setCostNote());
      setCostNote();
      renderLive(store.snap || {});
      loadHistory(true);
      loadTests();
      loadRecoveries();
      let wasRunning = false;
      ctx.on('snap', (s) => {
        renderLive(s);
        const running = !!s.speedTest && s.speedTest.phase !== 'done' && s.speedTest.phase !== 'error';
        if (wasRunning && !running) loadTests();
        wasRunning = running;
      });
      ctx.on('event', (ev) => { if (ev.type === 'speedtest') loadTests(); if (ev.type === 'recovery') loadRecoveries(); });
      ctx.every(3000, () => { if (range === 'live') loadHistory(false); });
      ctx.every(60000, () => { if (range !== 'live') loadHistory(false); });
      if (ctx.params.get('speedtest') === '1') setTimeout(() => { speedCard.scrollIntoView({ behavior: 'smooth', block: 'start' }); startBtn.focus(); }, 100);
    },
    params(p, ctx) {
      if (p.get('speedtest') === '1') { const c = document.getElementById('speed'); if (c) c.scrollIntoView({ behavior: 'smooth' }); }
    },
  });
})();
