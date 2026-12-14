'use strict';
/* Data & usage: cycle status, charts (daily/hourly/monthly), data plan,
   correction against the operator's figure, sessions, reset. */
(function () {
  const { h, put, icon, button, fmt, api, post, act, card, kv, meter, L } = App;
  const Charts = () => App.Charts;
  const GB = 1073741824;
  const toGB = (b) => (b ? +(b / GB).toFixed(2) : '');
  const parseGB = (v) => { const n = parseFloat(String(v).replace(',', '.')); return isFinite(n) && n >= 0 ? Math.round(n * GB) : null; };
  const sum = (b) => (b ? (b.rx || 0) + (b.tx || 0) : 0);
  const days = (n) => fmt.num(n, n < 10 ? 1 : 0) + L(' days', ' hari');

  function tile(label, ic) {
    const v = h('div.kpi-value', '–');
    const f = h('div.kpi-foot', '');
    return { el: h('section.card.kpi', h('div.kpi-label', icon(ic, 'sm'), label), v, f), set(val, foot) { const p = fmt.bytesParts(val); put(v, p.value, p.unit ? h('span.unit', p.unit) : null); put(f, foot || ''); } };
  }

  App.page('usage', {
    title: () => L('Data & usage', 'Kuota & Pemakaian'),
    mount(el, ctx) {
      const C = Charts();
      let data = null;
      let view = sessionStorage.getItem('fm350.usageView') || 'daily';

      const tUsed = tile(L('Used this cycle', 'Terpakai siklus ini'), 'usage'), tLeft = tile(L('Data left', 'Sisa kuota'), 'gauge'), tToday = tile(L('Today', 'Hari ini'), 'calendar'), tAvg = tile(L('Average per day', 'Rata-rata per hari'), 'stats');
      const cycleBody = h('div.col.g12');
      const cycleCard = card({ title: L('Plan cycle', 'Siklus paket'), icon: 'calendar', actions: [button('', { kind: 'ghost', size: 'sm', icon: 'ai', aria: L('Ask Smart AI', 'Tanya Smart AI'), onClick: () => App.askAI('data.forecast') })] }, cycleBody);

      // chart with view switch
      const series = [{ key: 'rx', label: L('Download', 'Unduh'), color: 'var(--s1)' }, { key: 'tx', label: L('Upload', 'Unggah'), color: 'var(--s2)' }];
      const chart = C.columns({ title: L('Data usage', 'Pemakaian data'), height: 240, series, bytes: true, yFormat: fmt.bytesAxis, empty: L('No usage in this period yet.', 'Belum ada pemakaian pada periode ini.') });
      const viewSeg = App.seg([['daily', L('Daily', 'Harian')], ['hourly', L('Hourly', 'Per jam')], ['monthly', L('Monthly', 'Bulanan')]], view, (v) => { view = v; sessionStorage.setItem('fm350.usageView', v); renderChart(); }, L('Usage view', 'Tampilan pemakaian'));
      const cc = C.card({ title: L('Data usage', 'Pemakaian data'), sub: '', chart, actions: [viewSeg] });

      const planBody = h('div');
      const planCard = card({ title: L('Data plan', 'Paket data'), icon: 'usage', sub: L('Limit, cycle and what happens when the data runs out', 'Batas, siklus dan tindakan saat kuota habis'), id: 'plan' }, planBody);
      const corrBody = h('div');
      const corrCard = card({ title: L('Match the operator', 'Samakan dengan operator'), icon: 'refresh', sub: L('Correct the counter with the operator\'s official figure', 'Koreksi penghitung memakai angka resmi operator') }, corrBody);
      const sesBody = h('div');
      const sesCard = card({ title: L('Connection sessions', 'Sesi koneksi'), icon: 'list' }, sesBody);
      const totBody = h('div');
      const totCard = card({ title: L('Summary', 'Ringkasan'), icon: 'stats' }, totBody);

      el.append(
        h('div.grid.g-4', tUsed.el, tLeft.el, tToday.el, tAvg.el),
        h('div.grid.g-main', cc.el, cycleCard),
        h('div.grid.g-2', planCard, h('div.col.g16', corrCard, totCard)),
        sesCard);

      // ------------------------------------------------ renderers
      function renderTiles() {
        const st = data.status || {};
        tUsed.set(st.usedCounted, st.limit > 0 ? L('of ', 'dari ') + fmt.bytes(st.limit) + ' (' + fmt.pct(st.percent) + ')' : L('No plan limit', 'Tanpa batas paket'));
        if (st.limit > 0) tLeft.set(Math.max(0, st.remaining), st.remaining <= 0 ? h('span.crit-ink', L('Data used up', 'Kuota habis')) : days(st.daysLeft) + L(' left', ' tersisa'));
        else { put(tLeft.el.querySelector('.kpi-value'), '∞'); put(tLeft.el.querySelector('.kpi-foot'), L('Set a limit below', 'Atur batas di bawah')); }
        tToday.set(sum(st.today), st.dailyLimit > 0 ? L('daily limit ', 'batas harian ') + fmt.bytes(st.dailyLimit) : L('This month ', 'Bulan ini ') + fmt.bytes(sum(st.month)));
        tAvg.set(st.avgPerDay, st.limit > 0 && st.dailyBudget > 0 ? L('Budget ', 'Anggaran ') + fmt.bytes(st.dailyBudget) + L('/day', '/hari') : L('Projected ', 'Perkiraan ') + fmt.bytes(st.projected));
      }
      function renderCycle() {
        const st = data.status || {};
        const c = st.cycle || {};
        const start = App.toDate(c.start), end = App.toDate(c.end);
        const endIncl = end ? new Date(end.getTime() - 1000) : null;
        const items = [];
        if (st.limit > 0) {
          items.push(h('div.row.between', h('span.strong', fmt.bytes(st.usedCounted) + ' / ' + fmt.bytes(st.limit)), h('span.muted', fmt.pct(st.percent, 1))));
          items.push(meter(st.percent, st.level, { lg: true, label: L('Data used', 'Kuota terpakai'), mark: st.elapsedPercent, markTitle: L('Cycle elapsed ', 'Siklus berjalan ') + fmt.pct(st.elapsedPercent) }));
          items.push(h('div.hint', L(`The thin line marks how far the cycle has run (${fmt.pct(st.elapsedPercent)}). When the fill passes it, you are using data faster than average.`,
            `Garis tipis menandai seberapa jauh siklus sudah berjalan (${fmt.pct(st.elapsedPercent)}). Bila isian melewatinya, pemakaian lebih cepat dari rata-rata.`)));
        }
        items.push(kv([
          [L('Period', 'Periode'), start && endIncl ? fmt.date(start) + ' – ' + fmt.date(endIncl) : '–'],
          [L('Time left', 'Sisa waktu'), days(st.daysLeft)],
          [L('Average/day', 'Rata-rata/hari'), fmt.bytes(st.avgPerDay)],
          [L('Projected at cycle end', 'Perkiraan akhir siklus'), st.projected > 0 ? fmt.bytes(st.projected) : '–'],
          st.limit > 0 ? [L('Budget per day', 'Anggaran per hari'), st.dailyBudget > 0 ? fmt.bytes(st.dailyBudget) : '–'] : null,
          st.exhaustAt ? [L('Expected to run out', 'Perkiraan habis'), fmt.date(st.exhaustAt)] : null,
          [L('Upload counted', 'Unggah dihitung'), (data.plan && data.plan.countUpload) ? L('Yes (like the operator)', 'Ya (seperti operator)') : L('No', 'Tidak')],
        ]));
        if (st.dailyLimit > 0) {
          items.push(h('div.col', { style: 'gap:4px' }, h('div.row.between.small', h('span.muted', L('Daily limit', 'Batas harian')), h('span', fmt.pct(st.dailyPercent) + L(' of ', ' dari ') + fmt.bytes(st.dailyLimit))),
            meter(st.dailyPercent, st.dailyPercent >= 100 ? 'crit' : st.dailyPercent >= 80 ? 'warn' : 'ok', { label: L('Daily limit', 'Batas harian') })));
        }
        if (st.message) items.push(h('div.banner.' + (st.level === 'ok' ? 'info' : st.level === 'warn' ? 'warn' : 'crit'), icon(st.level === 'ok' ? 'info' : 'alert'), h('div.grow.small', st.message)));
        if (st.blocked) items.push(button(L('Stay connected this cycle', 'Lanjutkan tersambung siklus ini'), { kind: 'primary', icon: 'power', onClick: (e) => act(e.currentTarget, () => post('/api/usage/override')).then(load) }));
        else if (st.overridden) items.push(h('div.small.muted', L('You chose to stay connected past the limit for this cycle.', 'Anda memilih tetap tersambung melewati batas untuk siklus ini.')));
        put(cycleBody, items);
      }
      const pad = (n) => String(n).padStart(2, '0');
      function renderChart() {
        if (!data) return;
        if (view === 'hourly') {
          const rows = (data.hourly || []).map((p) => ({ ...p, d: new Date(p.label.replace(' ', 'T')) }));
          chart.update(rows, {
            label: (r) => pad(r.d.getHours()),
            tipTitle: (r) => fmt.dateShort(r.d) + ' ' + pad(r.d.getHours()) + ':00–' + pad((r.d.getHours() + 1) % 24) + ':00',
            tableLabel: L('Hour', 'Jam'),
          });
          cc.setSub(L('Last 48 hours · hourly', '48 jam terakhir · per jam'));
        } else if (view === 'monthly') {
          const rows = data.monthly || [];
          chart.update(rows, {
            label: (r) => fmt.monthLabel(r.label).split(' ')[0],
            tipTitle: (r) => fmt.monthLabel(r.label),
            tableLabel: L('Month', 'Bulan'),
          });
          cc.setSub(L('Last 12 months · per calendar month', '12 bulan terakhir · per bulan kalender'));
        } else {
          const rows = (data.daily || []).map((p) => ({ ...p, d: new Date(p.label + 'T00:00:00') }));
          chart.update(rows, {
            label: (r) => String(r.d.getDate()),
            tipTitle: (r) => fmt.day(r.d),
            tableLabel: L('Date', 'Tanggal'),
          });
          cc.setSub(L('Last 31 days · daily', '31 hari terakhir · per hari'));
        }
      }
      function renderPlan() {
        const p = Object.assign({}, data.plan || {});
        const enabled = App.switchRow(L('Watch the plan limit', 'Pantau batas paket'), L('Warnings and automatic actions as the data nears or reaches the limit.', 'Peringatan dan tindakan otomatis saat kuota mendekati/mencapai batas.'), p.enabled);
        const name = h('input', { type: 'text', value: p.name || '', placeholder: L('e.g. 50 GB plan', 'mis. Paket 50 GB'), maxlength: 60 });
        const limit = h('input', { type: 'number', min: 0, step: 0.5, value: toGB(p.limitBytes), placeholder: L('0 = no limit', '0 = tanpa batas') });
        const period = App.select([['monthly', L('Monthly', 'Bulanan')], ['weekly', L('Weekly', 'Mingguan')], ['daily', L('Daily', 'Harian')], ['custom', L('Custom (validity period)', 'Kustom (masa aktif)')]], p.period || 'monthly');
        const startDay = h('input', { type: 'number', min: 1, max: 28, value: p.cycleStartDay || 1 });
        const weekDay = App.select(fmt.DAYS.map((d, i) => [i, d]), p.weekStartDay != null ? p.weekStartDay : 1);
        const customStart = h('input', { type: 'date', value: p.customStart || '' });
        const customDays = h('input', { type: 'number', min: 1, max: 366, value: p.customDays || 30 });
        const fStart = App.field(L('Cycle start date', 'Tanggal mulai siklus'), startDay, L('Day 1 to 28 of every month', 'Hari ke-1 sampai 28 setiap bulan'));
        const fWeek = App.field(L('Week starts on', 'Hari mulai minggu'), weekDay);
        const fCStart = App.field(L('Start date', 'Tanggal mulai'), customStart);
        const fCDays = App.field(L('Validity (days)', 'Masa aktif (hari)'), customDays);
        const syncPeriod = () => {
          const v = period.value;
          fStart.hidden = v !== 'monthly'; fWeek.hidden = v !== 'weekly'; fCStart.hidden = v !== 'custom'; fCDays.hidden = v !== 'custom';
        };
        period.addEventListener('change', syncPeriod);
        syncPeriod();
        const warns = new Set(p.warnPercents || []);
        const warnBox = h('div.chip-select', { role: 'group', 'aria-label': L('Warn at these percentages', 'Peringatan pada persentase') },
          [50, 70, 80, 90, 95].map((w) => h('label', h('input', { type: 'checkbox', value: w, checked: warns.has(w) }), w + '%')));
        const action = App.select([['notify', L('Just notify me', 'Beri tahu saja')], ['disconnect', L('Disconnect automatically', 'Putuskan koneksi otomatis')]], p.action || 'notify');
        const daily = h('input', { type: 'number', min: 0, step: 0.1, value: toGB(p.dailyLimitBytes), placeholder: L('0 = no limit', '0 = tanpa batas') });
        const dailyAction = App.select([['notify', L('Just notify me', 'Beri tahu saja')], ['disconnect', L('Disconnect until tomorrow', 'Putuskan sampai besok')]], p.dailyAction || 'notify');
        const countUp = App.switchRow(L('Count uploads', 'Hitung unggahan'), L('Operators count download + upload. Turn off if your plan only counts downloads.', 'Operator menghitung unduh + unggah. Matikan bila paket hanya menghitung unduhan.'), p.countUpload !== false);
        const save = button(L('Save plan', 'Simpan paket'), { kind: 'primary', icon: 'check' });
        save.addEventListener('click', async () => {
          const lb = parseGB(limit.value || 0), db = parseGB(daily.value || 0);
          if (lb == null || db == null) { App.toast('warn', L('Invalid data amount', 'Angka kuota tidak valid')); return; }
          if (period.value === 'custom' && !customStart.value) { App.toast('warn', L('Fill in the validity start date', 'Isi tanggal mulai masa aktif')); customStart.focus(); return; }
          const plan = {
            enabled: enabled.input.checked, name: name.value.trim(), limitBytes: lb, period: period.value,
            cycleStartDay: Math.max(1, Math.min(28, parseInt(startDay.value, 10) || 1)), weekStartDay: parseInt(weekDay.value, 10) || 0,
            customStart: customStart.value || '', customDays: Math.max(1, Math.min(366, parseInt(customDays.value, 10) || 30)),
            warnPercents: [...warnBox.querySelectorAll('input:checked')].map((x) => +x.value).sort((a, b) => a - b),
            action: action.value, dailyLimitBytes: db, dailyAction: dailyAction.value, countUpload: countUp.input.checked,
          };
          if (plan.enabled && !plan.limitBytes && !plan.dailyLimitBytes) { App.toast('warn', L('Enter the data limit', 'Isi batas kuota'), L('Enter the plan size (GB) so the limit can be watched.', 'Masukkan besar kuota (GB) agar batas dapat dipantau.')); limit.focus(); return; }
          const r = await App.saveConfig({ plan }, save, L('Data plan saved', 'Paket data disimpan'));
          if (r) load();
        });
        put(planBody, h('div.form',
          enabled,
          h('div.form-grid',
            App.field(L('Plan name (optional)', 'Nama paket (opsional)'), name),
            App.field(L('Data (GB)', 'Kuota (GB)'), limit, L('1 GB = 1024 MB, as operators count', '1 GB = 1024 MB, seperti hitungan operator')),
            App.field(L('Period', 'Periode'), period), fStart, fWeek, fCStart, fCDays,
            h('div.full', h('div.field', h('span.field-label', L('Warn at', 'Peringatan pada')), warnBox)),
            App.field(L('When the data runs out', 'Saat kuota habis'), action),
            App.field(L('Daily limit (GB)', 'Batas harian (GB)'), daily),
            App.field(L('When the daily limit is reached', 'Saat batas harian tercapai'), dailyAction)),
          countUp,
          h('div.row.wrap', save, button(L('Let Smart AI set it up', 'Minta Smart AI mengatur'), { kind: 'ghost', icon: 'ai', onClick: () => App.askAI('data.plan') }))));
      }
      function renderCorrection() {
        const p = data.plan || {};
        const st = data.status || {};
        let which = p.limitBytes > 0 ? 'remaining' : 'used';
        const mode = App.seg([['remaining', L('Data left', 'Sisa kuota')], ['used', L('Data used', 'Kuota terpakai')]], which, (v) => { which = v; }, L('Kind of operator figure', 'Jenis angka operator'));
        const val = h('input', { type: 'number', min: 0, step: 0.01, placeholder: L('GB according to the operator', 'GB menurut operator'), 'aria-label': L('GB according to the operator', 'GB menurut operator') });
        const apply = button(L('Apply', 'Terapkan'), { kind: 'primary', icon: 'check' });
        apply.addEventListener('click', async () => {
          const b = parseGB(val.value);
          if (b == null || val.value === '') { App.toast('warn', L('Enter a figure in GB', 'Masukkan angka dalam GB')); val.focus(); return; }
          const body = which === 'remaining' ? { remainingBytes: b } : { usedBytes: b };
          const r = await act(apply, () => post('/api/usage/correct', body), L('Counter adjusted', 'Penghitung disesuaikan'));
          if (r.ok) { val.value = ''; load(); App.reloadConfig(); }
        });
        const active = p.offsetBytes && p.offsetCycle && st.cycle && p.offsetCycle === st.cycle.id;
        put(corrBody, h('div.form',
          h('div.small.muted', L('Ask for your remaining data by SMS/USSD or in the operator\'s app, then enter the figure. This cycle\'s counter is adjusted; later usage is still counted automatically.',
            'Tanyakan sisa kuota lewat SMS/USSD atau aplikasi operator, lalu masukkan angkanya. Penghitung siklus ini disesuaikan; pemakaian berikutnya tetap dihitung otomatis.')),
          mode,
          h('div.input-group', val, apply),
          active ? h('div.row.between.wrap', h('span.small', L('Correction active: ', 'Koreksi aktif: ') + (p.offsetBytes > 0 ? '+' : '') + fmt.bytes(p.offsetBytes)),
            button(L('Remove correction', 'Hapus koreksi'), { size: 'sm', onClick: (e) => act(e.currentTarget, () => post('/api/usage/correct', { clear: true }), L('Correction removed', 'Koreksi dihapus')).then((r) => { if (r.ok) { load(); App.reloadConfig(); } }) })) : null,
          h('div.row.wrap', button(L('Check remaining data (SMS & USSD)', 'Cek sisa kuota (SMS & USSD)'), { size: 'sm', icon: 'hash', onClick: () => App.go('sms', { tab: 'ussd' }) }),
            button(L('Ask Smart AI', 'Tanya Smart AI'), { size: 'sm', kind: 'ghost', icon: 'ai', onClick: () => App.askAI('msg.balance') }))));
      }
      function renderTotals() {
        const st = data.status || {};
        const cost = data.speedTestCost || {};
        put(totBody, kv([
          [L('This calendar month', 'Bulan kalender ini'), fmt.bytes(sum(st.month)) + ' (↓ ' + fmt.bytes((st.month || {}).rx) + ' · ↑ ' + fmt.bytes((st.month || {}).tx) + ')'],
          [L('Total since recording began', 'Total sejak dicatat'), fmt.bytes(sum(st.total))],
          [L('Recorded since', 'Dicatat sejak'), st.since ? fmt.date(st.since) : '–'],
          [L('A speed test uses', 'Uji kecepatan memakai'), '±' + fmt.bytesAxis(cost.full) + L(' (full) · ±', ' (penuh) · ±') + fmt.bytesAxis(cost.light) + L(' (light)', ' (ringan)')],
        ]), h('div.card-foot', button(L('Delete all usage data', 'Hapus semua data pemakaian'), { kind: 'danger', size: 'sm', icon: 'trash', onClick: async (e) => {
          const ok = await App.confirmDialog({ title: L('Delete all usage data?', 'Hapus semua data pemakaian?'), text: [L('Hourly, daily and monthly history, totals and sessions are deleted permanently. The plan settings stay.', 'Riwayat per jam, harian, bulanan, total dan sesi dihapus permanen. Pengaturan paket tetap.')], okText: L('Delete permanently', 'Hapus permanen'), danger: true });
          if (ok) { const r = await act(e.currentTarget, () => post('/api/usage/reset', { confirm: true })); if (r.ok) load(); }
        } })));
      }
      function renderSessions() {
        const list = (data.sessions || []).slice().sort((a, b) => (App.toDate(b.start) || 0) - (App.toDate(a.start) || 0));
        const cur = data.current;
        put(sesBody, list.length ? C.table(list, [
          { label: L('Start', 'Mulai'), get: (r) => r.start, fmt: (v) => fmt.dateTime(v) },
          { label: L('Duration', 'Durasi'), get: (r) => r, fmt: (r) => { const s = App.toDate(r.start), e = App.toDate(r.end); const live = cur && cur.id === r.id; return s ? fmt.dur(((e && !live ? e : new Date()) - s) / 1000) + (live ? L(' (active)', ' (aktif)') : '') : '–'; } },
          { label: L('Network', 'Jaringan'), get: (r) => [r.operator, r.tech].filter(Boolean).join(' · ') || '–' },
          { label: L('Download', 'Unduh'), get: (r) => r.rx, num: true, fmt: fmt.bytes },
          { label: L('Upload', 'Unggah'), get: (r) => r.tx, num: true, fmt: fmt.bytes },
          { label: L('Ended because', 'Berakhir karena'), get: (r) => (cur && cur.id === r.id ? L('Still connected', 'Masih tersambung') : App.tx(r.reason) || '–') },
        ], { newestFirst: false, max: 100 }) : App.empty(L('No sessions recorded yet.', 'Belum ada sesi tercatat.')));
      }
      function renderAll() {
        if (!data) return;
        renderTiles(); renderCycle(); renderChart(); renderTotals(); renderSessions();
      }
      let formsRendered = false;
      async function load() {
        try {
          data = await api('/api/usage?days=31&sessions=100');
          if (!ctx.alive) return;
          renderAll();
          if (!formsRendered || !planCard.contains(document.activeElement)) { renderPlan(); }
          if (!formsRendered || !corrCard.contains(document.activeElement)) { renderCorrection(); }
          formsRendered = true;
          if (ctx.params.get('plan') === '1') { ctx.params.delete('plan'); planCard.scrollIntoView({ behavior: 'smooth', block: 'start' }); }
        } catch (e) {
          if (!data) put(cycleBody, App.empty(App.errorText(e)));
        }
      }
      load();
      ctx.every(30000, load);
      ctx.on('config', () => { if (!planCard.contains(document.activeElement)) load(); });
      ctx.on('event', (ev) => { if (ev.type === 'quota') load(); });
    },
    params(p, ctx) { if (p.get('plan') === '1') { const c = document.getElementById('plan'); if (c) c.scrollIntoView({ behavior: 'smooth' }); } },
  });
})();
