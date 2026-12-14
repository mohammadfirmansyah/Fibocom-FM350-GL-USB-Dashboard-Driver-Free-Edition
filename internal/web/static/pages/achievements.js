'use strict';
/* Achievements: the player level, every achievement by group (secret ones
   stay hidden until earned), the track record (personal bests and totals)
   and the history timeline. Everything is earned from real modem activity —
   nothing is granted for opening a page. */
(function () {
  const { h, put, icon, button, fmt, api, card, meter, L } = App;

  const GROUPS = () => [
    ['connection', L('Connection', 'Koneksi'), 'power'],
    ['signal', L('Signal', 'Sinyal'), 'signal'],
    ['speed', L('Speed', 'Kecepatan'), 'zap'],
    ['data', L('Data', 'Data'), 'database'],
    ['messages', L('Messages & operator', 'Pesan & operator'), 'sms'],
    ['care', L('Care & recovery', 'Perawatan & pemulihan'), 'heart'],
    ['sim', 'SIM & eSIM', 'sim'],
    ['ai', 'Smart AI', 'ai'],
  ];
  const TIER = () => ({ bronze: L('Bronze', 'Perunggu'), silver: L('Silver', 'Perak'), gold: L('Gold', 'Emas'), platinum: L('Platinum', 'Platinum') });

  App.page('achievements', {
    title: () => L('Achievements', 'Pencapaian'),
    mount(el, ctx) {
      const heroBody = h('div.ach-hero');
      const filterBox = h('div');
      const gridBox = h('div.col.g16');
      const recBody = h('div');
      const tlBody = h('div');
      el.append(
        h('section.card.ach-hero-card', heroBody),
        card({ title: L('Achievements', 'Pencapaian'), icon: 'trophy', actions: [filterBox] }, gridBox),
        h('div.grid.g-2',
          card({ title: L('Track record', 'Rekam jejak'), sub: L('Personal bests and totals', 'Rekor pribadi dan total'), icon: 'medal' }, recBody),
          card({ title: L('History', 'Riwayat'), sub: L('Achievements, levels and milestones', 'Pencapaian, level dan tonggak'), icon: 'clock' }, tlBody)));

      let data = null, filter = 'all';
      const seg = App.seg([['all', L('All', 'Semua')], ['open', L('In progress', 'Berjalan')], ['done', L('Unlocked', 'Terbuka')]], filter, (v) => { filter = v; renderGrid(); }, L('Filter', 'Saring'));
      filterBox.appendChild(seg);

      function renderHero() {
        const lv = data.level || {};
        const span = Math.max(1, (lv.nextXp || 0) - (lv.levelXp || 0));
        const pct = (((lv.xp || 0) - (lv.levelXp || 0)) / span) * 100;
        const since = App.toDate(data.records && data.records.since);
        put(heroBody,
          h('div.ach-lvl', h('span.lvl-badge.xl', String(lv.level || 1)), h('div.muted.small', L('LEVEL', 'LEVEL'))),
          h('div.grow',
            h('div.ach-rank', lv.rank || ''),
            meter(pct, 'good', { lg: true, label: 'XP' }),
            h('div.row.wrap.small', { style: 'gap:14px;margin-top:6px' },
              h('span', h('b', String(lv.xp || 0)), ' XP'),
              h('span.muted', L(`${(lv.nextXp || 0) - (lv.xp || 0)} XP to level ${(lv.level || 1) + 1}`, `${(lv.nextXp || 0) - (lv.xp || 0)} XP lagi ke level ${(lv.level || 1) + 1}`)),
              h('span', h('b', `${lv.unlocked || 0}/${lv.total || 0}`), L(' unlocked', ' terbuka')),
              since ? h('span.muted', L('Playing since ', 'Bermain sejak ') + fmt.date(since)) : null)),
          button(L('Ask Smart AI', 'Tanya Smart AI'), { size: 'sm', icon: 'ai', onClick: () => App.askAI('ach.next') }));
      }
      function badge(a) {
        const hidden = a.secret && !a.unlocked;
        const tier = TIER()[a.tier] || a.tier;
        return h('div.ach' + (a.unlocked ? '.unlocked' : '.locked') + '.tier-' + a.tier, { title: hidden ? L('Secret achievement', 'Pencapaian rahasia') : a.desc },
          h('div.ach-medal', icon(hidden ? 'help' : a.icon), h('span.ach-tier', tier)),
          h('div.ach-body',
            h('div.ach-title', hidden ? L('Secret', 'Rahasia') : a.title),
            h('div.ach-desc', hidden ? L('Keep using the modem to reveal it.', 'Terus pakai modem untuk membukanya.') : a.desc),
            !a.unlocked && a.goal > 0 && !hidden ? h('div.q-prog', meter((a.progress || 0) * 100, '', { label: a.title }), h('span.muted.small', fmt.num(Math.min(a.value, a.goal), a.goal < 10 && a.value % 1 ? 1 : 0) + ' / ' + fmt.num(a.goal) + (a.unit ? ' ' + a.unit : ''))) : null,
            h('div.ach-foot', h('span.q-xp', '+' + a.xp + ' XP'), a.unlocked ? h('span.good-ink.small', icon('check', 'sm'), ' ', fmt.date(a.unlockedAt)) : null)));
      }
      function renderGrid() {
        const list = (data.achievements || []).filter((a) => filter === 'all' || (filter === 'done' ? a.unlocked : !a.unlocked));
        const out = [];
        for (const [g, label, ic] of GROUPS()) {
          const items = list.filter((a) => a.group === g);
          if (!items.length) continue;
          const all = (data.achievements || []).filter((a) => a.group === g);
          out.push(h('div.ach-group',
            h('div.section-title', icon(ic, 'sm'), ' ', label, h('span.muted.small', ` · ${all.filter((a) => a.unlocked).length}/${all.length}`)),
            h('div.ach-grid', items.map(badge))));
        }
        put(gridBox, out.length ? out : App.empty(filter === 'done' ? L('Nothing unlocked yet — your first connection unlocks one.', 'Belum ada yang terbuka — koneksi pertama Anda membuka satu.') : L('Everything is unlocked. Legendary!', 'Semua sudah terbuka. Legendaris!'), 'trophy'));
      }
      function renderRecords() {
        const r = data.records || {};
        const rows = [
          ['signal', L('Best signal', 'Sinyal terbaik'), r.bestSignal ? r.bestSignal + '/100' : '–', r.bestSignalAt],
          ['download', L('Fastest download', 'Unduhan tercepat'), r.bestDownMbps ? fmt.mbps(r.bestDownMbps) : '–', r.bestDownAt],
          ['upload', L('Fastest upload', 'Unggahan tercepat'), r.bestUpMbps ? fmt.mbps(r.bestUpMbps) : '–'],
          ['target', L('Best ping', 'Ping terbaik'), r.bestPingMs ? fmt.ms(r.bestPingMs) : '–'],
          ['layers', L('Most aggregated carriers', 'Carrier gabungan terbanyak'), r.bestCarriers ? String(r.bestCarriers) : '–'],
          ['clock', L('Longest session', 'Sesi terlama'), r.longestSessionSeconds ? fmt.dur(r.longestSessionSeconds) : '–', r.longestSessionAt],
          ['calendar', L('Busiest day', 'Hari tersibuk'), r.bestDayBytes ? fmt.bytes(r.bestDayBytes) + (r.bestDay ? ' · ' + fmt.date(r.bestDay + 'T12:00:00') : '') : '–'],
          ['database', L('Total data', 'Total data'), fmt.bytes(r.totalBytes || 0)],
          ['power', L('Active days · sessions', 'Hari aktif · sesi'), `${r.activeDays || 0} · ${r.sessions || 0}`],
          ['zap', L('Speed tests', 'Uji kecepatan'), String(r.speedTests || 0)],
          ['heart', L('Automatic recoveries', 'Pemulihan otomatis'), String(r.recoveries || 0)],
          ['sms', L('SMS received · sent', 'SMS diterima · dikirim'), `${r.smsIn || 0} · ${r.smsOut || 0}`],
          ['ai', L('Smart AI questions', 'Pertanyaan Smart AI'), String(r.aiQuestions || 0)],
        ];
        put(recBody, h('div.records', rows.map(([ic, k, v, at]) => h('div.record', h('span.r-ic', icon(ic, 'sm')), h('div.grow', h('div.r-k', k), at && App.toDate(at) ? h('div.muted.small', fmt.dateTime(at)) : null), h('div.r-v', v)))));
      }
      function renderTimeline() {
        const list = (data.timeline || []).slice().sort((a, b) => new Date(b.time) - new Date(a.time)).slice(0, 60);
        put(tlBody, list.length ? h('div.timeline', list.map((t) => h('div.tl.' + t.kind + (t.tier ? '.tier-' + t.tier : ''),
          h('span.tl-dot', icon(t.kind === 'level' ? 'star' : t.icon || 'trophy', 'sm')),
          h('div.grow', h('div.tl-title', t.title, t.xp ? h('span.q-xp', '+' + t.xp + ' XP') : null), t.detail ? h('div.muted.small', t.detail) : null),
          h('span.li-time', { title: fmt.day(t.time) + ' ' + fmt.time(t.time, true) }, fmt.rel(t.time)))))
          : App.empty(L('Your history starts with the first connection.', 'Riwayat Anda dimulai dari koneksi pertama.'), 'clock'));
      }
      async function load() {
        try { data = await api('/api/achievements'); } catch (e) { if (!data) put(gridBox, App.empty(App.errorText(e))); return; }
        if (!ctx.alive) return;
        renderHero(); renderGrid(); renderRecords(); renderTimeline();
      }
      put(gridBox, h('div.row.muted', App.spinner(), L('Loading…', 'Memuat…')));
      load();
      ctx.on('achievement', load);
      ctx.every(60000, load);
    },
  });
})();
