'use strict';
/* SMS & operator: conversations and threads, compose with live encoding/part
   counter and delivery reports, storage & SMSC, the operator's self-service
   by SMS (balance check when USSD is not carried) and interactive USSD. */
(function () {
  const { h, put, icon, button, fmt, api, post, act, store, card, kv, L } = App;

  const convKey = (addr) => {
    const d = String(addr || '').replace(/\D/g, '');
    return d ? (d.length > 8 ? d.slice(-8) : d) : String(addr || '').toLowerCase();
  };
  const canReply = (addr) => /^\+?\d{3,20}$/.test(String(addr || '').replace(/[\s-]/g, ''));
  const STATUS = () => ({
    sent: [L('Sent', 'Terkirim'), 'check'], delivered: [L('Delivered', 'Diterima penerima'), 'checkCircle'], pending: [L('Waiting for the recipient', 'Menunggu penerima'), 'clock'], failed: [L('Failed', 'Gagal'), 'xCircle'],
  });

  App.page('sms', {
    title: () => L('SMS & operator', 'SMS & Operator'),
    mount(el, ctx) {
      let tab = ctx.params.get('tab') === 'ussd' ? 'ussd' : 'sms';
      const tabsEl = App.tabs([{ id: 'sms', label: L('Messages', 'Pesan'), icon: 'sms' }, { id: 'ussd', label: L('Balance & USSD', 'Pulsa & USSD'), icon: 'hash' }], tab, (v) => { tab = v; show(); });
      const smsPane = h('div.col.g16');
      const ussdPane = h('div.col.g16');
      el.append(tabsEl, smsPane, ussdPane);
      function show() { smsPane.hidden = tab !== 'sms'; ussdPane.hidden = tab !== 'ussd'; if (tab === 'ussd') loadUssd(); }

      // =============================================== messages
      let items = [], selected = null, composeNew = false, filter = '';
      const search = h('input', { type: 'search', placeholder: L('Search messages or numbers', 'Cari pesan atau nomor'), 'aria-label': L('Search SMS', 'Cari SMS') });
      const newBtn = button(L('New', 'Baru'), { kind: 'primary', size: 'sm', icon: 'edit' });
      const convBox = h('div.sms-convs', { role: 'listbox', 'aria-label': L('Conversations', 'Percakapan') });
      const threadHead = h('div.thread-head');
      const threadLog = h('div.thread-log', { role: 'log', 'aria-live': 'polite' });
      const number = h('input', { type: 'tel', placeholder: L('Recipient, e.g. 0812xxxx or +62812xxxx', 'Nomor tujuan, mis. 0812xxxx atau +62812xxxx'), 'aria-label': L('Recipient number', 'Nomor tujuan'), maxlength: 20 });
      const text = h('textarea', { rows: 2, placeholder: L('Write a message…', 'Tulis pesan…'), 'aria-label': L('Message text', 'Isi pesan'), maxlength: 1600 });
      const counter = h('span.muted.small', '');
      const report = h('label.check.small', h('input', { type: 'checkbox' }), L('Request a delivery report', 'Minta laporan terkirim'));
      const sendBtn = button(L('Send', 'Kirim'), { kind: 'primary', icon: 'send' });
      const replyNote = h('div.small.muted', { hidden: true }, L('This sender uses a name (not a number), so it cannot be answered.', 'Pengirim ini memakai nama (bukan nomor), sehingga tidak dapat dibalas.'));
      const compose = h('div.compose', replyNote, h('div.box', text, sendBtn), h('div.row.between.wrap', counter, report));
      const thread = h('div.thread', threadHead, threadLog, compose);
      const listPane = h('div.sms-list', h('div.search', search, newBtn), convBox);
      const layout = h('section.card.flush', { 'aria-label': L('SMS messages', 'Pesan SMS') }, h('div.sms-layout', listPane, thread));

      const infoBody = h('div');
      const infoCard = card({ title: L('Storage & SMS centre', 'Penyimpanan & pusat SMS'), icon: 'inbox', actions: [button('', { kind: 'ghost', size: 'sm', icon: 'ai', aria: L('Ask Smart AI', 'Tanya Smart AI'), onClick: () => App.askAI('msg.storage') })] }, infoBody);
      smsPane.append(layout, infoCard);

      search.addEventListener('input', () => { filter = search.value.trim().toLowerCase(); renderConvs(); });
      newBtn.addEventListener('click', () => { selected = null; composeNew = true; renderConvs(); renderThread(); number.focus(); });

      // counter (encoding & parts) — debounced
      let anaT = null;
      text.addEventListener('input', () => {
        clearTimeout(anaT);
        if (!text.value) { counter.textContent = ''; return; }
        anaT = setTimeout(async () => {
          try {
            const a = await post('/api/sms/analyze', { text: text.value });
            const left = a.parts * a.perPart - a.units;
            const enc = a.encoding === 'UCS2' ? L('Unicode (emoji/special letters)', 'Unicode (emoji/aksara khusus)') : 'GSM 7-bit';
            counter.textContent = L(`${enc} · ${a.parts} part${a.parts > 1 ? 's' : ''} · ${left} characters left${a.parts > 1 ? ' in the last part' : ''}`,
              `${enc} · ${a.parts} bagian · sisa ${left} karakter${a.parts > 1 ? ' di bagian terakhir' : ''}`);
            counter.className = 'small ' + (a.parts > 10 ? 'crit-ink' : 'muted');
          } catch (e) { counter.textContent = ''; }
        }, 250);
      });
      text.addEventListener('keydown', (e) => { if (e.key === 'Enter' && (e.ctrlKey || e.metaKey)) { e.preventDefault(); send(); } });
      sendBtn.addEventListener('click', send);
      async function send() {
        const to = composeNew ? number.value.trim() : selected;
        const body = text.value;
        if (!to) { App.toast('warn', L('Enter the recipient number', 'Isi nomor tujuan')); number.focus(); return; }
        if (!body.trim()) { text.focus(); return; }
        const r = await act(sendBtn, () => post('/api/sms/send', { number: to, text: body, report: report.querySelector('input').checked }), null, L('SMS not sent', 'SMS tidak terkirim'));
        if (r.ok) {
          text.value = ''; counter.textContent = '';
          if (composeNew) { composeNew = false; selected = r.data.item.address || to; }
          await load();
        } else if (r.error) await load(); // failed messages are kept with their error
      }

      function groupItems() {
        const map = new Map();
        for (const it of items) {
          const k = convKey(it.address);
          let c = map.get(k);
          if (!c) { c = { key: k, address: it.address, items: [], unread: 0, last: it }; map.set(k, c); }
          c.items.push(it);
          if (it.unread) c.unread++;
          if ((App.toDate(it.time) || 0) > (App.toDate(c.last.time) || 0)) c.last = it;
        }
        const convs = [...map.values()];
        for (const c of convs) {
          // name the conversation like the sender writes it (latest received message)
          let best = null;
          for (const it of c.items) if (it.box === 'inbox' && (!best || (App.toDate(it.time) || 0) > (App.toDate(best.time) || 0))) best = it;
          c.address = (best || c.last).address;
        }
        return convs.sort((a, b) => (App.toDate(b.last.time) || 0) - (App.toDate(a.last.time) || 0));
      }
      function avatar(addr) {
        const a = String(addr || '').trim();
        return h('span.avatar', { 'aria-hidden': 'true' }, /^[+\d\s-]+$/.test(a) ? icon('user', 'sm') : (a[0] || '?').toUpperCase());
      }
      function renderConvs() {
        const convs = groupItems().filter((c) => !filter || c.address.toLowerCase().includes(filter) || c.items.some((i) => (i.text || '').toLowerCase().includes(filter)));
        if (!convs.length) { put(convBox, App.empty(items.length ? L('Nothing matches.', 'Tidak ada yang cocok.') : L('No SMS yet.', 'Belum ada SMS.'), 'sms')); return; }
        put(convBox, convs.map((c) => {
          const b = h('button.conv' + (c.unread ? '.unread' : ''), { type: 'button', role: 'option', 'aria-selected': String(!composeNew && selected && convKey(selected) === c.key) },
            avatar(c.address),
            h('div.c-body', h('div.c-top', h('span.c-name', c.address || L('No number', 'Tanpa nomor')), h('span.c-time', fmt.rel(c.last.time))),
              h('div.c-text', (c.last.box === 'sent' ? L('You: ', 'Anda: ') : '') + (c.last.text || '').replace(/\s+/g, ' '))),
            c.unread ? h('span.badge', String(c.unread)) : null);
          b.addEventListener('click', () => { composeNew = false; selected = c.address; renderConvs(); renderThread(true); });
          return b;
        }));
      }
      function statusLine(it) {
        if (it.box !== 'sent') return null;
        const ST = STATUS();
        const st = ST[it.status] || ST.sent;
        const got = it.deliveredRefs ? it.deliveredRefs.length : 0;
        const parts = it.parts > 1 ? L(` · ${got}/${it.parts} parts delivered`, ` · ${got}/${it.parts} bagian diterima`) : '';
        return h('span.row', { style: 'gap:4px' }, icon(st[1], 'sm'), st[0] + (it.status === 'delivered' || it.status === 'pending' ? parts : '') + (it.error ? ': ' + it.error : ''));
      }
      /** Shown while no conversation is open: what this zone is for, with
          tips about SMS (the list and the New button sit right beside it). */
      function lab() {
        const tips = [
          ['signal', L('SMS does not use your data quota: it travels on the network\'s signalling, so it still works when the data plan has run out (with SIM credit).', 'SMS tidak memakai kuota data: ia lewat pensinyalan jaringan, jadi tetap jalan saat paket data habis (asal ada pulsa).')],
          ['edit', L('One SMS holds 160 plain characters, or 70 with emoji; longer texts go out in parts that the phone joins again.', 'Satu SMS memuat 160 karakter biasa, atau 70 bila ada emoji; teks lebih panjang dikirim per bagian lalu disatukan lagi oleh HP.')],
          ['checkCircle', L('Tick "Request a delivery report" before sending to see when the recipient\'s phone got it.', 'Centang "Minta laporan terkirim" sebelum mengirim untuk melihat kapan HP penerima menerimanya.')],
        ];
        return h('div.sms-lab',
          h('div.lab-head', h('span.lab-ic', icon('sms', 'lg')),
            h('div', h('div.lab-t', items.length ? L('Pick a conversation', 'Pilih percakapan') : L('Your inbox is ready', 'Kotak masuk siap')),
              h('div.lab-s', items.length ? L('Or press New to start one.', 'Atau tekan Baru untuk memulai.') : L('Messages the SIM receives land here automatically.', 'Pesan yang diterima SIM otomatis masuk ke sini.')))),
          h('div.lab-tips', tips.map(([ic, t]) => h('div.lab-tip', icon(ic, 'sm'), h('span', t)))));
      }
      function renderThread(markRead) {
        const nameOrNew = composeNew ? null : selected;
        number.hidden = !composeNew;
        threadHead.hidden = !composeNew && !nameOrNew;
        layout.classList.toggle('is-empty', !items.length && !composeNew);
        if (composeNew) {
          put(threadHead, h('div.grow.field', h('label', { for: 'sms-to' }, L('To', 'Kepada')), number));
          number.id = 'sms-to';
          put(threadLog, App.empty(L('Write the new message below.', 'Tulis pesan baru di bawah.'), 'edit'));
          compose.hidden = false; replyNote.hidden = true; text.disabled = false; sendBtn.disabled = false;
          return;
        }
        if (!nameOrNew) {
          put(threadHead);
          put(threadLog, lab());
          compose.hidden = true;
          return;
        }
        const key = convKey(nameOrNew);
        const msgs = items.filter((i) => convKey(i.address) === key).sort((a, b) => (App.toDate(a.time) || 0) - (App.toDate(b.time) || 0));
        const delConv = button('', { kind: 'ghost', size: 'sm', icon: 'trash', aria: L('Delete conversation', 'Hapus percakapan'), onClick: async (e) => {
          const ok = await App.confirmDialog({ title: L('Delete the conversation?', 'Hapus percakapan?'), text: [L(`${msgs.length} messages with ${nameOrNew} are deleted from the archive and the modem memory.`, `${msgs.length} pesan dengan ${nameOrNew} dihapus dari arsip dan memori modem.`)], okText: L('Delete', 'Hapus'), danger: true });
          if (!ok) return;
          const r = await act(e.currentTarget, () => post('/api/sms/delete', { ids: msgs.map((m) => m.id) }), L('Conversation deleted', 'Percakapan dihapus'));
          if (r.ok || r.error) { selected = null; load(); }
        } });
        const copyBtn = canReply(nameOrNew) ? button('', { kind: 'ghost', size: 'sm', icon: 'copy', aria: L('Copy number', 'Salin nomor'), onClick: () => App.copyText(nameOrNew, L('Number', 'Nomor')) }) : null;
        put(threadHead, avatar(nameOrNew), h('div.grow', h('div.strong', nameOrNew), h('div.muted.small', msgs.length + L(' messages', ' pesan'))), copyBtn, delConv);
        const out = [];
        let lastDay = '';
        for (const m of msgs) {
          const d = App.toDate(m.time);
          const day = d ? d.toDateString() : '';
          if (day !== lastDay) { out.push(h('div.sms-day', d ? fmt.day(d) : L('No date', 'Tanpa tanggal'))); lastDay = day; }
          const outgoing = m.box === 'sent';
          const del = button('', { kind: 'ghost', size: 'sm', icon: 'trash', aria: L('Delete this message', 'Hapus pesan ini') });
          del.addEventListener('click', async () => {
            const ok = await App.confirmDialog({ title: L('Delete this message?', 'Hapus pesan ini?'), okText: L('Delete', 'Hapus'), danger: true });
            if (ok) { const r = await act(del, () => post('/api/sms/delete', { ids: [m.id] }), L('Message deleted', 'Pesan dihapus')); if (r.ok || r.error) load(); }
          });
          out.push(h('div.sms-bubble.' + (outgoing ? 'out' : 'in'), m.text || ''));
          out.push(h('div.sms-meta' + (outgoing ? '.out' : ''),
            fmt.time(m.time),
            m.class === 0 ? h('span.tag.warn', 'Flash') : null,
            !m.complete ? h('span.tag', L('Parts missing', 'Bagian belum lengkap')) : null,
            m.parts > 1 ? h('span', m.parts + L(' parts', ' bagian')) : null,
            statusLine(m), del));
        }
        put(threadLog, out);
        threadLog.scrollTop = threadLog.scrollHeight;
        const reply = canReply(nameOrNew);
        compose.hidden = false;
        replyNote.hidden = reply;
        text.disabled = !reply; sendBtn.disabled = !reply;
        if (markRead) {
          const unread = msgs.filter((m) => m.unread).map((m) => m.id);
          if (unread.length) post('/api/sms/read', { ids: unread }).then(() => { for (const m of msgs) m.unread = false; renderConvs(); }).catch(() => {});
          if (reply) text.focus();
        }
      }
      function renderInfo() {
        const s = store.snap || {};
        const st = s.smsStorage;
        const smsc = (s.sim && s.sim.smsc) || '';
        put(infoBody,
          kv([
            [L('Modem memory', 'Memori modem'), st ? L(`${st.used} of ${st.total} used (${st.memory})`, `${st.used} dari ${st.total} terpakai (${st.memory})`) : '–'],
            [L('App archive', 'Arsip aplikasi'), items.length + L(' messages', ' pesan') + ((store.config || {}).smsArchive ? L(' · older messages move off the modem so its memory never fills up', ' · pesan lama dipindah dari modem agar memori tidak penuh') : '')],
            [L('SMS centre (SMSC)', 'Pusat SMS (SMSC)'), smsc || '–'],
          ]),
          st ? h('div.mt-8', App.meter(st.total ? (st.used / st.total) * 100 : 0, st.used >= st.total ? 'crit' : st.used / st.total > 0.8 ? 'warn' : 'ok', { label: L('Modem SMS memory', 'Memori SMS modem') })) : null,
          h('div.card-foot',
            button(L('Reload from the modem', 'Muat ulang dari modem'), { size: 'sm', icon: 'refresh', onClick: (e) => act(e.currentTarget, () => post('/api/sms/refresh')).then(load) }),
            button(L('Change SMSC', 'Ubah SMSC'), { size: 'sm', icon: 'edit', onClick: async (e) => {
              const v = await App.promptDialog({ title: L('SMS centre number (SMSC)', 'Nomor pusat SMS (SMSC)'), label: L('SMSC number', 'Nomor SMSC'), value: smsc.replace(/^"|"$/g, ''), hint: L('Usually set automatically by the SIM. Change it only when the operator asks (international format, e.g. +62811000000).', 'Biasanya diatur otomatis oleh SIM. Ubah hanya bila operator meminta (format internasional, mis. +62811000000).'), inputmode: 'tel', validate: (x) => (/^\+?\d{5,20}$/.test(x) ? '' : L('Invalid number format', 'Format nomor tidak valid')) });
              if (v) act(e.currentTarget, () => post('/api/sms/center', { number: v }));
            } }),
            button(L('Mark all read', 'Tandai semua dibaca'), { size: 'sm', icon: 'check', disabled: !s.unreadSms, onClick: (e) => act(e.currentTarget, () => post('/api/sms/read', { ids: [] }), L('All messages marked read', 'Semua pesan ditandai dibaca')).then(load) }),
            button(L('Delete all messages', 'Hapus semua pesan'), { size: 'sm', kind: 'danger', icon: 'trash', onClick: async (e) => {
              const ok = await App.confirmDialog({ title: L('Delete all SMS?', 'Hapus semua SMS?'), text: [L('Every received and sent message is deleted from the app archive and the modem memory. This cannot be undone.', 'Seluruh pesan masuk dan terkirim dihapus dari arsip aplikasi dan memori modem. Tindakan ini tidak bisa dibatalkan.')], okText: L('Delete all', 'Hapus semua'), danger: true });
              if (ok) { await act(e.currentTarget, () => post('/api/sms/delete-all', { box: '', confirm: true })); selected = null; load(); }
            } })));
      }

      let loadingSms = false;
      async function load() {
        if (loadingSms) return;
        loadingSms = true;
        try {
          items = await api('/api/sms?limit=3000');
          if (!ctx.alive) return;
          renderConvs();
          if (!thread.contains(document.activeElement) || document.activeElement === document.body) renderThread(false);
          else if (!composeNew && selected) { const keepText = text.value; renderThread(false); text.value = keepText; }
          renderInfo();
        } catch (e) {
          put(convBox, App.empty(App.errorText(e)));
        } finally { loadingSms = false; }
      }

      // =============================================== operator services by SMS
      const svcBody = h('div.col.g12');
      const svcCard = card({ title: L('Operator services by SMS', 'Layanan operator lewat SMS'), icon: 'receipt', sub: L('Balance and quota checks that work even when the network carries no USSD', 'Cek pulsa dan kuota yang tetap jalan meski jaringan tidak membawa USSD'),
        actions: [button('', { kind: 'ghost', size: 'sm', icon: 'ai', aria: L('Ask Smart AI', 'Tanya Smart AI'), onClick: () => App.askAI('msg.balance') })] }, svcBody);
      const svcResult = h('div.col', { style: 'gap:6px' });
      let services = [];
      function renderServices() {
        if (!services.length) {
          put(svcBody, h('div.muted.small', L('No SMS service is known for this SIM\'s operator yet. Use the USSD codes below or the operator\'s app.', 'Belum ada layanan SMS yang dikenal untuk operator SIM ini. Pakai kode USSD di bawah atau aplikasi operator.')), svcResult);
          return;
        }
        put(svcBody, h('div.list', services.map((sv) => {
          const go = button(L('Send', 'Kirim'), { kind: 'primary', size: 'sm', icon: 'send' });
          go.addEventListener('click', () => runService(sv, go));
          return h('div.list-item',
            h('span.li-icon.info', icon('receipt', 'sm')),
            h('div.li-body',
              h('div.li-title', App.tx(sv.label)),
              h('div.li-text', L(`SMS "${sv.text}" to ${sv.to}`, `SMS "${sv.text}" ke ${sv.to}`) + (sv.replaces ? L(` · stands in for ${sv.replaces}`, ` · pengganti ${sv.replaces}`) : '')),
              h('div.row.wrap', { style: 'gap:6px;margin-top:4px' }, sv.free ? h('span.tag.good', L('Free (per the operator)', 'Gratis (menurut operator)')) : h('span.tag.warn', L('May be charged', 'Mungkin berbayar')),
                sv.verified ? h('span.tag', { title: sv.verified }, icon('check', 'sm'), L('Verified on this modem', 'Teruji di modem ini')) : null)),
            go);
        })), svcResult);
      }
      async function runService(sv, btn) {
        const ok = await App.confirmDialog({ title: L('Send the operator SMS?', 'Kirim SMS operator?'),
          text: [L(`The app sends "${sv.text}" to ${sv.to} and waits for the reply (usually seconds, at most 3 minutes).`, `Aplikasi mengirim "${sv.text}" ke ${sv.to} lalu menunggu balasan (biasanya beberapa detik, paling lama 3 menit).`),
            sv.free ? L('The operator documents this service as free of charge.', 'Operator menyatakan layanan ini gratis.') : L('The operator may charge a regular SMS fee.', 'Operator mungkin mengenakan tarif SMS biasa.')],
          okText: L('Send', 'Kirim'), icon: 'send' });
        if (!ok) return;
        put(svcResult, h('div.row.muted', App.spinner(), L('Waiting for the operator\'s reply…', 'Menunggu balasan operator…')));
        const r = await act(btn, () => post('/api/ussd/sms', { id: sv.id }), null, L('No reply', 'Tidak ada balasan'));
        if (!r.ok) { put(svcResult); return; }
        const res = r.data || {};
        put(svcResult,
          h('div.sms-bubble.in', { style: 'max-width:100%' }, res.reply || L('(no text)', '(tanpa teks)')),
          h('div.sms-meta', L('From ', 'Dari ') + (res.from || sv.to), res.seconds ? ' · ' + fmt.num(res.seconds, 1) + L(' s', ' dtk') : '', h('span.tag', L('Numbers masked', 'Nomor disamarkan')),
            res.numberSaved ? h('span.tag.good', L("This SIM's number saved", 'Nomor SIM ini disimpan')) : null),
          h('div.row.wrap', button(L('Correct the data counter', 'Koreksi penghitung kuota'), { size: 'sm', icon: 'usage', onClick: () => App.go('usage') }),
            res.numberSaved ? button(L('Show the number', 'Lihat nomor'), { size: 'sm', kind: 'ghost', icon: 'phone', onClick: () => App.go('sim') }) : null));
        load();
      }

      // =============================================== USSD
      const codeIn = h('input', { type: 'text', placeholder: L('e.g. *888#', 'mis. *888#'), 'aria-label': L('USSD code', 'Kode USSD'), inputmode: 'tel', maxlength: 160 });
      const codeBtn = button(L('Send', 'Kirim'), { kind: 'primary', icon: 'send' });
      const quick = h('div.suggestions');
      const sessBox = h('div.col.g12');
      const histBody = h('div');
      const availBox = h('div');
      ussdPane.append(
        svcCard,
        card({ title: 'USSD', icon: 'hash', sub: L('Balance, quota and operator menus', 'Cek pulsa, kuota dan menu operator'), actions: [button('', { kind: 'ghost', size: 'sm', icon: 'ai', aria: L('Ask Smart AI', 'Tanya Smart AI'), onClick: () => App.askAI('msg.ussd') })] },
          h('div.col.g12', availBox, quick, h('div.input-group', codeIn, codeBtn), sessBox,
            h('div.hint', L('Tip: the figure your operator reports can correct the counter on the Data page.', 'Tip: angka dari operator bisa dipakai untuk menyamakan penghitung di halaman Kuota.')))),
        card({ title: L('USSD history', 'Riwayat USSD'), icon: 'list', actions: [button('', { kind: 'ghost', size: 'sm', icon: 'refresh', aria: L('Reload', 'Muat ulang'), onClick: loadUssd })] }, histBody));
      async function runUssd(code, btn) {
        code = String(code || '').trim();
        if (!code) { codeIn.focus(); return; }
        put(sessBox, h('div.row.muted', App.spinner(), L('Waiting for the operator\'s answer (up to 45 seconds)…', 'Menunggu jawaban operator (hingga 45 detik)…')));
        const r = await act(btn || codeBtn, () => post('/api/ussd', { code }), null, L('USSD failed', 'USSD gagal'));
        if (!r.ok) { put(sessBox); return; }
        const res = r.data || {};
        const replyIn = h('input', { type: 'text', placeholder: L('Type a menu choice, e.g. 1', 'Ketik pilihan menu, mis. 1'), 'aria-label': L('USSD menu reply', 'Balasan menu USSD'), inputmode: 'tel', maxlength: 160 });
        const replyBtn = button(L('Reply', 'Balas'), { kind: 'primary', size: 'sm', icon: 'send' });
        replyBtn.addEventListener('click', () => runUssd(replyIn.value, replyBtn));
        replyIn.addEventListener('keydown', (e) => { if (e.key === 'Enter') runUssd(replyIn.value, replyBtn); });
        put(sessBox,
          h('div.sms-bubble.in', { style: 'max-width:100%' }, res.text || L('(no text)', '(tanpa teks)')),
          h('div.sms-meta', res.statusText || '', res.session ? h('span.tag.accent', L('Menu waiting for a reply', 'Menu menunggu balasan')) : null),
          res.session ? h('div.input-group', replyIn, replyBtn, button(L('End session', 'Akhiri sesi'), { size: 'sm', onClick: (e) => act(e.currentTarget, () => post('/api/ussd/cancel')).then(() => put(sessBox)) })) : null);
        if (res.session) replyIn.focus();
        loadUssd();
      }
      codeBtn.addEventListener('click', () => runUssd(codeIn.value));
      codeIn.addEventListener('keydown', (e) => { if (e.key === 'Enter') runUssd(codeIn.value); });
      function renderQuick() {
        const codes = ((store.snap || {}).operator || {}).ussd || [];
        put(quick, codes.length ? codes.map((c) => {
          const b = h('button.chip', { type: 'button', title: c.code }, icon('hash', 'sm'), App.tx(c.label) + ' (' + c.code + ')');
          b.addEventListener('click', () => { codeIn.value = c.code; runUssd(c.code); });
          return b;
        }) : h('span.muted.small', L('Quick codes appear automatically for the SIM\'s operator.', 'Kode cepat muncul otomatis sesuai operator SIM.')));
      }
      async function loadUssd() {
        // the network may not carry USSD at all (data/SMS-only registration
        // without IMS): say so before the user waits for a timeout, and point
        // at the operator's SMS service instead
        api('/api/ussd/availability').then((a) => {
          if (!ctx.alive) return;
          services = (a && a.smsServices) || [];
          renderServices();
          put(availBox, a && a.available === false ? h('div.banner.warn', icon('alert'), h('div.grow', h('div', a.reason),
            services.length ? h('div.small', L('Use "Operator services by SMS" above instead.', 'Pakai "Layanan operator lewat SMS" di atas sebagai gantinya.')) : null)) : null);
        }).catch(() => { /* offline */ });
        try {
          const list = (await api('/api/ussd/history')) || [];
          put(histBody, list.length ? h('div.list', list.slice().reverse().map((e) => h('div.list-item',
            h('span.li-icon.' + (e.error ? 'crit' : 'info'), icon('hash', 'sm')),
            h('div.li-body', h('div.li-title', e.request), h('div.li-text', { style: 'white-space:pre-wrap' }, e.error ? L('Error: ', 'Galat: ') + e.error : e.reply || L('(no text)', '(tanpa teks)'))),
            h('span.li-time', fmt.dateTime(e.time))))) : App.empty(L('No history since the service started.', 'Belum ada riwayat sejak layanan dimulai.')));
        } catch (e) { /* offline */ }
      }

      renderServices();
      show();
      renderThread(false);
      renderQuick();
      load();
      ctx.on('event', (ev) => { if (ev.type === 'sms' || ev.type === 'sms_sync') load(); });
      let lastQuick = '', lastInfo = '';
      ctx.on('snap', (s) => {
        const k = JSON.stringify((s.operator || {}).ussd || []);
        if (k !== lastQuick) { lastQuick = k; renderQuick(); }
        const ik = JSON.stringify([s.smsStorage, s.unreadSms, s.sim && s.sim.smsc]);
        if (ik !== lastInfo && !infoCard.contains(document.activeElement)) { lastInfo = ik; renderInfo(); }
      });
      ctx.every(30000, load);
    },
    params(p, ctx) {
      const t = p.get('tab') === 'ussd' ? 'ussd' : 'sms';
      const tabsEl = ctx.el.querySelector('.tabs');
      if (tabsEl) { const b = tabsEl.querySelector(`[data-v="${t}"]`); if (b) b.click(); }
    },
  });
})();
