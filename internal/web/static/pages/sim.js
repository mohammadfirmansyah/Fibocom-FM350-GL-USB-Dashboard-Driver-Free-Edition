'use strict';
/* SIM & eSIM: the active line, its phone number (from the SIM, the
   operator's reply or the user; one per card and eSIM profile) and its
   identifiers, PIN/PUK with attempts left, PIN lock &
   change, SIM slots (each identified as a card — a removable eSIM card is
   still a card — with the user's "built-in eSIM chip" mark), verified slot
   switching with rollback, eSIM profiles (the digital SIMs: enable, disable,
   rename, delete, download), notifications, SM-DP+/SM-DS and the SIM
   phonebook. */
(function () {
  const { h, put, icon, button, fmt, api, post, act, store, card, kv, L } = App;
  const pinOK = (v) => (/^\d{4,8}$/.test(v) ? '' : L('A PIN has 4–8 digits', 'PIN terdiri dari 4–8 angka'));
  const MARKABLE = (kind) => kind === 'esim_card' || kind === 'esim_chip' || !kind;

  App.page('sim', {
    title: 'SIM & eSIM',
    mount(el, ctx) {
      const progress = h('div.banner.info', { hidden: true, role: 'status' });
      const simMain = h('div');
      const numBody = h('div.numline');
      const simBody = h('div', simMain, numBody);
      const simCard = card({ title: L('Active line', 'Jalur aktif'), icon: 'sim', actions: [button('', { kind: 'ghost', size: 'sm', icon: 'ai', aria: L('Ask Smart AI about the SIM', 'Tanya Smart AI tentang SIM'), onClick: () => App.askAI('sim.status') })] }, simBody);
      const unlockBody = h('div');
      const unlockCard = card({ title: L('Unlock the SIM', 'Buka kunci SIM'), icon: 'unlock' }, unlockBody);
      unlockCard.hidden = true;
      const pinBody = h('div');
      const pinCard = card({ title: L('PIN security', 'Keamanan PIN'), icon: 'lock' }, pinBody);
      const slotBody = h('div');
      const slotCard = card({
        title: L('SIM slots', 'Slot SIM'), icon: 'layers', sub: L('Each slot is identified by the card it holds', 'Setiap slot dikenali dari kartu yang dipegangnya'),
        actions: [button('', { kind: 'ghost', size: 'sm', icon: 'help', aria: L('How slots are identified', 'Cara slot dikenali'), onClick: () => App.askAI('sim.slot.kinds') })],
      }, slotBody);
      const esimBody = h('div.col.g16');
      const esimCard = card({ title: L('eSIM profiles (digital SIMs)', 'Profil eSIM (SIM digital)'), icon: 'qr', actions: [button(L('Reload from the card', 'Muat ulang dari kartu'), { kind: 'ghost', size: 'sm', icon: 'refresh', onClick: (e) => loadESIM(true, e.currentTarget) })] }, esimBody);
      const dlBody = h('div');
      const dlCard = card({ title: L('Add an eSIM profile', 'Tambah profil eSIM'), icon: 'download', sub: L('Download a profile from the operator with its activation code (QR)', 'Unduh profil dari operator memakai kode aktivasi (QR)') }, dlBody);
      const notifBody = h('div');
      const notifCard = card({ title: L('eSIM notifications', 'Notifikasi eSIM'), icon: 'bell', sub: L('Reports to the operator after a profile is installed, enabled or deleted', 'Laporan ke operator setelah profil dipasang/diaktifkan/dihapus') }, notifBody);
      const pbBody = h('div');
      const pbStorage = App.select([['SM', L('SIM contacts', 'Kontak SIM')], ['ON', L('Own numbers', 'Nomor sendiri')], ['FD', L('Fixed dialling (FDN)', 'Panggilan tetap (FDN)')], ['ME', L('Modem memory', 'Memori modem')]], 'SM', { 'aria-label': L('Phonebook storage', 'Penyimpanan buku telepon'), class: 'sm' });
      const pbBtn = button(L('Read', 'Baca'), { size: 'sm', icon: 'refresh' });
      const pbCard = card({ title: L('SIM phonebook', 'Buku telepon SIM'), icon: 'contacts', sub: L('Contacts stored on the card — numbers are masked', 'Kontak yang tersimpan di kartu — nomor disamarkan'), actions: [pbStorage, pbBtn] }, pbBody);

      // without the modem nothing here can be read: one lock panel instead
      // of the same "not available" line on seven cards
      const lock = App.zoneLock({
        icon: 'sim',
        title: L('Plug in the modem to unlock SIM & eSIM', 'Colokkan modem untuk membuka SIM & eSIM'),
        text: L('Everything in this zone is read from the SIM through the modem, and it opens as soon as the modem is detected.', 'Semua isi zona ini dibaca dari SIM lewat modem, dan terbuka begitu modem terdeteksi.'),
        modules: [['sim', L('Active line & phone number', 'Jalur aktif & nomor HP')], ['layers', L('SIM slots', 'Slot SIM')], ['lock', L('PIN security', 'Keamanan PIN')],
          ['qr', L('eSIM profiles', 'Profil eSIM')], ['bell', L('eSIM notifications', 'Notifikasi eSIM')], ['contacts', L('SIM phonebook', 'Buku telepon SIM')]],
        actions: [button(L('Open the mission', 'Buka misi'), { kind: 'primary', size: 'sm', icon: 'flag', onClick: () => App.go('home') }),
          button(L('What is an eSIM?', 'Apa itu eSIM?'), { kind: 'learn', size: 'sm', icon: 'ai', onClick: () => App.askAI('learn.esim') })],
      });
      lock.hidden = true;
      const main = h('div.col.g16', unlockCard,
        h('div.grid.g-2', simCard, h('div.col.g16', slotCard, pinCard)),
        esimCard,
        h('div.grid.g-2', dlCard, notifCard),
        pbCard);
      el.append(progress, lock, main);

      // ------------------------------------------------ active line
      let lastSimKey = '';
      function renderSim(s) {
        const sim = s.sim || {};
        const sl = slotInfo && !slotInfo.error ? slotInfo : s.slots;
        const key = JSON.stringify([App.lang(), Object.assign({}, sim, { lastChecked: '' }), s.operator && s.operator.home, s.operator && s.operator.roaming, sl && [sl.current, sl.kind, sl.form], s.esim && s.esim.active, s.state === 'no_device']);
        if (key === lastSimKey) return; // unchanged: keep reveal/copy controls usable
        lastSimKey = key;
        const ready = sim.ready;
        const form = sim.type || (sl && sl.form) || '';
        const lineArt = h('div.line-art.' + (form || 'unknown'),
          icon(form === 'esim' ? 'qr' : 'sim', 'lg'),
          h('div', h('div.la-t1', form ? App.formLabel(form) : L('Line type not identified yet', 'Jenis jalur belum dikenali')),
            h('div.la-t2', sl ? L('Slot ', 'Slot ') + ((sl.current || 0) + 1) + ' — ' + App.slotKindLabel(sl.kind) : L('Reading the slots…', 'Membaca slot…'))));
        put(simMain,
          h('div.row', { style: 'margin-bottom:12px' }, App.pill(ready ? 'good' : s.state === 'no_device' ? 'idle' : 'crit', ready ? L('SIM ready', 'SIM siap') : sim.status || (s.state === 'no_device' ? L('Modem not detected', 'Modem tidak terdeteksi') : L('Checking…', 'Memeriksa…')), true)),
          lineArt,
          kv([
            ['Operator', (s.operator && s.operator.home) || sim.homeName || '–'],
            [L('eSIM profile in use', 'Profil eSIM terpakai'), form === 'esim' && s.esim && s.esim.active ? s.esim.active : null],
            ['MCC / MNC', sim.mcc ? sim.mcc + ' / ' + sim.mnc : null],
            ['ICCID', App.secretValue(sim.iccid, 'ICCID')],
            ['IMSI', App.secretValue(sim.imsi, 'IMSI')],
            [L('PIN lock', 'Kunci PIN'), sim.pinEnabled == null ? '–' : sim.pinEnabled ? L('On', 'Aktif') : L('Off', 'Nonaktif')],
            [L('Attempts left', 'Sisa percobaan'), sim.pinRetries != null && sim.pukRetries != null
              ? h('span', 'PIN ', h('b' + (sim.pinRetries < 3 ? '.warn-ink' : ''), String(sim.pinRetries)), ' · PUK ', h('b' + (sim.pukRetries < 10 ? '.warn-ink' : ''), String(sim.pukRetries))) : null],
            ['Roaming', s.operator && s.operator.roaming ? L('Yes', 'Ya') : L('No', 'Tidak')],
            [L('SMS centre', 'Pusat SMS'), sim.smsc || null],
          ]),
          h('div.hint.mt-12', L('ICCID, IMSI and the phone number are personal: masked on screen, and Smart AI and the cloud only ever see them masked.', 'ICCID, IMSI dan nomor HP bersifat pribadi: disamarkan di layar, dan Smart AI maupun cloud hanya melihatnya tersamar.')));
      }

      // ------------------------------------------------ phone number of the line
      let numView = null, lastNumKey = '';
      const SOURCE = () => ({ sim: L('stored on the SIM', 'tersimpan di SIM'), operator: L("from the operator's reply", 'dari balasan operator'), user: L('entered by you', 'diisi oleh Anda') });
      const digits = (v) => String(v || '').replace(/\D/g, '').length;
      const numberOK = (v) => (/^\+?[\d\s().-]+$/.test(v.trim()) && digits(v) >= 6 && digits(v) <= 15 ? '' : L('Enter 6–15 digits, optionally starting with +', 'Isi 6–15 angka, boleh diawali +'));
      async function loadNumber() {
        try { numView = await api('/api/sim/number'); } catch (e) { numView = null; }
        if (!ctx.alive) return;
        lastNumKey = '';
        renderNumber(store.snap || {});
      }
      function useView(r) { if (r.ok && r.data) { numView = r.data; lastNumKey = ''; renderNumber(store.snap || {}); } }
      async function editNumber(btn, current) {
        const v = await App.promptDialog({
          title: L('Phone number of this SIM', 'Nomor HP SIM ini'), label: L('Number', 'Nomor'), value: current || '', type: 'tel', inputmode: 'tel', icon: 'phone', okText: L('Save', 'Simpan'),
          hint: L('As on the package or bill, e.g. 0881… or +62881…. Saved for this SIM only — each card and eSIM profile keeps its own number.', 'Seperti di kemasan atau tagihan, mis. 0881… atau +62881…. Disimpan khusus untuk SIM ini — tiap kartu dan profil eSIM menyimpan nomornya sendiri.'),
          validate: numberOK,
        });
        if (v == null) return;
        useView(await act(btn, () => post('/api/sim/number', { number: v.trim() }), L('Phone number saved', 'Nomor HP disimpan')));
      }
      async function forgetNumber(btn) {
        const ok = await App.confirmDialog({ title: L('Forget this number?', 'Lupakan nomor ini?'), icon: 'trash', text: [L('Only the copy saved by the app is removed; the SIM and the operator are not changed.', 'Hanya salinan yang disimpan aplikasi yang dihapus; SIM dan operator tidak berubah.')], okText: L('Forget', 'Lupakan') });
        if (ok) useView(await act(btn, () => post('/api/sim/number', { number: '' }), L('Phone number removed', 'Nomor HP dihapus')));
      }
      async function askOperator(btn, sv) {
        const ok = await App.confirmDialog({
          title: L("Ask the operator for this SIM's number?", 'Tanya nomor SIM ini ke operator?'), icon: 'send', okText: L('Send', 'Kirim'),
          text: [L(`The modem sends “${sv.text}” to ${sv.to}${sv.free ? ' (free of charge)' : ''} and waits up to 90 seconds for the reply.`, `Modem mengirim “${sv.text}” ke ${sv.to}${sv.free ? ' (gratis)' : ''} dan menunggu balasan hingga 90 detik.`),
            L('The reply names the number of the SIM that sent it, and the app saves it for this SIM.', 'Balasan menyebut nomor SIM pengirim, dan aplikasi menyimpannya untuk SIM ini.')],
        });
        if (!ok) return;
        const r = await act(btn, () => post('/api/ussd/sms', { id: sv.id }), null, L('No reply yet', 'Belum ada balasan'));
        if (!r.ok) return;
        if (r.data && r.data.numberSaved) App.toast('success', L('Phone number found', 'Nomor HP ditemukan'), L('Saved for this SIM.', 'Disimpan untuk SIM ini.'));
        else App.toast('info', L('The operator replied', 'Operator membalas'), L('The reply names no phone number — it is in the SMS inbox.', 'Balasan tidak menyebut nomor telepon — ada di kotak masuk SMS.'));
        loadNumber();
      }
      function renderNumber(s) {
        const sim = s.sim || {};
        const v = numView || {};
        const key = JSON.stringify([App.lang(), sim.ready, sim.number, sim.numberSource, v.suggestion, (v.services || []).map((x) => x.id), s.state === 'maintenance']);
        if (key === lastNumKey) return;
        lastNumKey = key;
        if (!sim.ready) { put(numBody); return; }
        const number = sim.number || v.number || '';
        const source = sim.numberSource || v.source || '';
        const services = v.services || [];
        const busy = s.state === 'maintenance';
        const actions = [];
        if (services.length && source !== 'sim') {
          const sv = services[0];
          actions.push(button(number ? L('Check with the operator', 'Cek ke operator') : L('Ask the operator (free SMS)', 'Tanya operator (SMS gratis)'), { size: 'sm', kind: number ? 'ghost' : 'primary', icon: 'send', disabled: busy, onClick: (e) => askOperator(e.currentTarget, sv) }));
        }
        if (source !== 'sim') actions.push(button(number ? L('Edit', 'Ubah') : L('Enter it', 'Isi nomor'), { size: 'sm', kind: 'ghost', icon: 'edit', onClick: (e) => editNumber(e.currentTarget, number) }));
        if (number && source !== 'sim') actions.push(button(L('Forget', 'Lupakan'), { size: 'sm', kind: 'ghost', icon: 'trash', onClick: (e) => forgetNumber(e.currentTarget) }));
        actions.push(button(L('Read from the SIM', 'Baca dari SIM'), { size: 'sm', kind: 'ghost', icon: 'refresh', disabled: busy, onClick: async (e) => useView(await act(e.currentTarget, () => post('/api/sim/number/refresh'), null, L('SIM not read', 'SIM tidak terbaca'))) }));
        actions.push(button('', { size: 'sm', kind: 'ghost', icon: 'ai', aria: L('Ask Smart AI about the phone number', 'Tanya Smart AI tentang nomor HP'), onClick: () => App.askAI('sim.number') }));
        const sg = v.suggestion;
        put(numBody,
          h('div.numline-head', icon('phone', 'sm'), h('span', L('Phone number', 'Nomor HP')), source ? h('span.tag' + (source === 'user' ? '' : '.good'), SOURCE()[source] || source) : null),
          number ? h('div.numline-value', App.secretValue(number, L('phone number', 'nomor HP'), fmt.maskPhone))
            : h('div.small.muted', L('This SIM does not store its own number — normal for prepaid SIMs.', 'SIM ini tidak menyimpan nomornya sendiri — wajar untuk kartu prabayar.') + ' '
              + (services.length ? L('Ask the operator: the reply names it and the app saves it for this SIM.', 'Tanyakan ke operator: balasannya menyebut nomor dan aplikasi menyimpannya untuk SIM ini.') : L('Enter it once; the app remembers it for this SIM.', 'Isi sekali; aplikasi mengingatnya untuk SIM ini.'))),
          sg ? h('div.banner.info.mt-8', icon('info'), h('div.grow.small',
            L(`An earlier reply from ${sg.from} (${fmt.rel(sg.at)}) names ${fmt.maskPhone(sg.number)}. Use it if this SIM received that reply.`, `Balasan sebelumnya dari ${sg.from} (${fmt.rel(sg.at)}) menyebut ${fmt.maskPhone(sg.number)}. Pakai bila SIM inilah yang menerimanya.`)),
          button(L('Use this number', 'Pakai nomor ini'), { size: 'sm', onClick: async (e) => useView(await act(e.currentTarget, () => post('/api/sim/number/use-reply'), L('Phone number saved', 'Nomor HP disimpan'))) })) : null,
          h('div.row.wrap.mt-8', actions));
      }

      // ------------------------------------------------ unlock (PIN / PUK)
      let lastUnlock = '';
      function renderUnlock(s) {
        const st = ((s.sim || {}).status || '').toUpperCase();
        const key = st.includes('PUK') ? 'puk' : st.includes('PIN') ? 'pin' : '';
        unlockCard.hidden = !key;
        if (key === lastUnlock) return;
        lastUnlock = key;
        if (key === 'pin') {
          const pin = h('input', { type: 'password', inputmode: 'numeric', maxlength: 8, autocomplete: 'off', placeholder: L('4–8 digits', '4–8 angka') });
          const remember = h('label.check', h('input', { type: 'checkbox' }), L('Remember the PIN to unlock automatically (encrypted by Windows)', 'Ingat PIN untuk membuka otomatis (dienkripsi Windows)'));
          const go = button(L('Unlock SIM', 'Buka SIM'), { kind: 'primary', icon: 'unlock' });
          const run = async () => {
            const m = pinOK(pin.value.trim());
            if (m) { App.toast('warn', m); pin.focus(); return; }
            const r = await act(go, () => post('/api/sim/pin', { pin: pin.value.trim(), remember: remember.querySelector('input').checked }));
            if (r.ok) pin.value = '';
          };
          go.addEventListener('click', run);
          pin.addEventListener('keydown', (e) => { if (e.key === 'Enter') run(); });
          put(unlockBody, h('div.form',
            h('div.banner.warn', icon('alert'), h('div.grow.small', L('The SIM asks for its PIN. Careful: 3 wrong attempts block the SIM (it then needs the PUK from the operator).', 'SIM meminta PIN. Hati-hati: 3 kali salah memblokir SIM (perlu kode PUK dari operator).'))),
            h('div.form-grid', App.field(L('SIM PIN', 'PIN SIM'), pin), h('div.field', h('span.field-label', ' '), remember)), h('div', go)));
          setTimeout(() => pin.focus(), 50);
        } else if (key === 'puk') {
          const puk = h('input', { type: 'password', inputmode: 'numeric', maxlength: 8, autocomplete: 'off', placeholder: L('8 digits from the operator', '8 angka dari operator') });
          const np = h('input', { type: 'password', inputmode: 'numeric', maxlength: 8, autocomplete: 'off', placeholder: L('New PIN, 4–8 digits', 'PIN baru 4–8 angka') });
          const go = button(L('Unlock with PUK', 'Buka dengan PUK'), { kind: 'primary', icon: 'key' });
          go.addEventListener('click', async () => {
            if (!/^\d{8}$/.test(puk.value.trim())) { App.toast('warn', L('A PUK has 8 digits', 'PUK terdiri dari 8 angka')); puk.focus(); return; }
            const m = pinOK(np.value.trim());
            if (m) { App.toast('warn', m); np.focus(); return; }
            const ok = await App.confirmDialog({
              title: L('Unlock the SIM with the PUK?', 'Buka SIM dengan PUK?'),
              text: [L('Entering a wrong PUK 10 times destroys the SIM permanently. Make sure the PUK is right (usually printed on the SIM holder card, or ask the operator).', 'Salah memasukkan PUK 10 kali akan merusak SIM secara permanen. Pastikan kode PUK benar (biasanya tercetak di kartu induk SIM atau tanyakan ke operator).')],
              okText: L('Unlock SIM', 'Buka SIM'), danger: true,
            });
            if (ok) act(go, () => post('/api/sim/puk', { puk: puk.value.trim(), newPin: np.value.trim() }));
          });
          put(unlockBody, h('div.form',
            h('div.banner.crit', icon('alert'), h('div.grow.small', L('The SIM is blocked and asks for the PUK. Enter the PUK and a new PIN.', 'SIM terblokir dan meminta PUK. Masukkan PUK dan PIN baru.'))),
            h('div.form-grid', App.field(L('PUK code', 'Kode PUK'), puk), App.field(L('New PIN', 'PIN baru'), np)), h('div', go)));
        } else put(unlockBody);
      }

      // ------------------------------------------------ PIN management
      let lastPinKey = '';
      function renderPin(s) {
        const sim = s.sim || {};
        const cfg = store.config || {};
        const key = JSON.stringify([App.lang(), sim.ready, sim.pinEnabled, cfg.simPinSet, cfg.autoUnlockPin]);
        if (key === lastPinKey && pinBody.childNodes.length) return;
        lastPinKey = key;
        if (!sim.ready) { put(pinBody, App.empty(L('Available when the SIM is ready.', 'Tersedia saat SIM siap.'))); return; }
        const enabled = !!sim.pinEnabled;
        const toggle = button(enabled ? L('Turn off the PIN lock', 'Matikan kunci PIN') : L('Turn on the PIN lock', 'Aktifkan kunci PIN'), {
          icon: enabled ? 'unlock' : 'lock', onClick: async (e) => {
            const b = e.currentTarget;
            const pin = await App.promptDialog({ title: enabled ? L('Turn off the PIN lock', 'Matikan kunci PIN') : L('Turn on the PIN lock', 'Aktifkan kunci PIN'), label: L('Current SIM PIN', 'PIN SIM saat ini'), type: 'password', inputmode: 'numeric', okText: L('Continue', 'Lanjutkan'), icon: 'lock', hint: L('3 wrong attempts block the SIM.', '3 kali salah memblokir SIM.'), validate: pinOK });
            if (pin) act(b, () => post('/api/sim/pin-lock', { enable: !enabled, pin }));
          },
        });
        const change = button(L('Change PIN', 'Ganti PIN'), {
          icon: 'key', disabled: !enabled, title: enabled ? '' : L('Turn on the PIN lock first', 'Aktifkan kunci PIN lebih dulu'), onClick: async (e) => {
            const b = e.currentTarget;
            const t = L('Change PIN', 'Ganti PIN');
            const oldPin = await App.promptDialog({ title: t, label: L('Old PIN', 'PIN lama'), type: 'password', inputmode: 'numeric', okText: L('Next', 'Lanjut'), icon: 'key', validate: pinOK });
            if (!oldPin) return;
            const newPin = await App.promptDialog({ title: t, label: L('New PIN (4–8 digits)', 'PIN baru (4–8 angka)'), type: 'password', inputmode: 'numeric', okText: L('Next', 'Lanjut'), icon: 'key', validate: pinOK });
            if (!newPin) return;
            const again = await App.promptDialog({ title: t, label: L('Repeat the new PIN', 'Ulangi PIN baru'), type: 'password', inputmode: 'numeric', okText: t, icon: 'key', validate: (v) => (v === newPin ? '' : L('The new PINs differ', 'PIN baru tidak sama')) });
            if (again) act(b, () => post('/api/sim/pin-change', { oldPin, newPin }));
          },
        });
        const remembered = cfg.simPinSet;
        put(pinBody,
          kv([[L('PIN lock', 'Kunci PIN'), enabled ? L('On — the PIN is asked every time the modem starts', 'Aktif — PIN diminta setiap modem menyala') : L('Off', 'Nonaktif')],
            [L('Saved PIN', 'PIN tersimpan'), remembered ? (cfg.autoUnlockPin ? L('Yes, used to unlock automatically', 'Ya, dipakai untuk membuka otomatis') : L('Yes (auto-unlock off)', 'Ya (buka otomatis mati)')) : L('No', 'Tidak')]]),
          h('div.card-foot', toggle, change,
            remembered ? button(L('Forget the saved PIN', 'Lupakan PIN tersimpan'), { kind: 'ghost', size: 'sm', icon: 'trash', onClick: (e) => App.saveConfig({ clearSimPin: true }, e.currentTarget, L('Saved PIN removed', 'PIN tersimpan dihapus')) }) : null));
      }

      // ------------------------------------------------ slots
      let slotInfo = null, lastSlotKey = '';
      async function loadSlots() {
        try { slotInfo = await api('/api/sim/slots'); } catch (e) { slotInfo = slotInfo && !slotInfo.error ? slotInfo : { error: App.errorText(e) }; }
        lastSlotKey = '';
        lastSimKey = '';
        renderSlots(store.snap || {});
        renderSim(store.snap || {});
      }
      function slotList(si) {
        if (si.list && si.list.length) return si.list;
        const idx = si.slots && si.slots.length ? si.slots : [si.current || 0];
        return idx.map((i) => ({ index: i, kind: i === si.current ? si.kind || '' : '', active: i === si.current, live: false, marked: false }));
      }
      function slotSub(it, si) {
        let t;
        if (it.active) t = it.live ? L('In use · identified just now', 'Sedang dipakai · baru saja dikenali') : L('In use · remembered from an earlier check', 'Sedang dipakai · diingat dari pemeriksaan sebelumnya');
        else t = it.kind ? L('Not active · seen the last time it was active', 'Tidak aktif · terlihat saat terakhir aktif') : L('Not active · switch to this slot once so the app can identify it', 'Tidak aktif · pindah ke slot ini sekali agar aplikasi dapat mengenalinya');
        if (it.active && si.sysMode) t += ' · ' + si.sysMode;
        if (it.marked) t += L(' · marked as built-in by you', ' · ditandai tertanam oleh Anda');
        return t;
      }
      async function setMark(it, chip, input) {
        input.disabled = true;
        const r = await act(null, () => post('/api/sim/slot-mark', { slot: it.index, chip }),
          chip ? L(`Slot ${it.index + 1} marked as a built-in eSIM chip`, `Slot ${it.index + 1} ditandai sebagai chip eSIM tertanam`) : L(`Slot ${it.index + 1} is treated as a card again`, `Slot ${it.index + 1} kembali dianggap kartu`));
        input.disabled = false;
        if (r.ok && r.data) { slotInfo = r.data; lastSlotKey = ''; lastSimKey = ''; renderSlots(store.snap || {}); renderSim(store.snap || {}); }
        else input.checked = !chip;
      }
      function renderSlots(s) {
        const si = slotInfo && !slotInfo.error ? slotInfo : s.slots || slotInfo;
        const key = JSON.stringify([App.lang(), si, s.state]);
        if (key === lastSlotKey) return;
        lastSlotKey = key;
        if (!si) { put(slotBody, h('div.row.muted', App.spinner(), L('Reading the slots…', 'Membaca slot…'))); return; }
        if (si.error) { put(slotBody, App.empty(si.error)); return; }
        const busy = s.state === 'maintenance';
        const items = slotList(si).map((it) => {
          const kind = it.kind || '';
          const esimish = kind === 'esim_card' || kind === 'esim_chip';
          let mark = null;
          if (MARKABLE(kind)) {
            const sw = App.switchRow(L('Built-in eSIM chip', 'Chip eSIM tertanam'), L('Only you can tell: the modem sees a removable eSIM card and a soldered chip the same way.', 'Hanya Anda yang tahu: modem melihat kartu eSIM lepasan dan chip tertanam dengan cara yang sama.'), kind === 'esim_chip', (on, input) => setMark(it, on, input), { disabled: busy });
            sw.classList.add('slot-mark');
            mark = sw;
          }
          const sw = it.active ? h('span.tag.good', L('Active', 'Aktif')) : button(L('Use slot ', 'Pakai slot ') + (it.index + 1), {
            size: 'sm', disabled: !si.switchable || busy, onClick: async (e) => {
              const ok = await App.confirmDialog({
                title: L(`Switch to slot ${it.index + 1}?`, `Pindah ke slot ${it.index + 1}?`), icon: 'layers',
                text: [L('The connection drops for about a minute while the modem changes SIM.', 'Koneksi terputus sekitar 1 menit selama modem berganti SIM.'),
                  L('If the SIM in the target slot cannot be used (empty, locked or no signal), the modem returns to the current slot automatically.', 'Bila SIM di slot tujuan tidak bisa dipakai (kosong, terkunci, atau tidak ada sinyal), modem otomatis kembali ke slot sekarang.')],
                okText: L('Switch slot', 'Pindah slot'),
              });
              if (!ok) return;
              const r = await act(e.currentTarget, () => post('/api/sim/slot', { slot: it.index }));
              loadSlots();
              if (r.ok) setTimeout(() => loadESIM(false), 1500);
            },
          });
          return h('div.slot' + (it.active ? '.active' : '') + (kind === 'empty' ? '.empty' : ''),
            h('div.slot-art.k-' + (kind || 'unknown'), icon(kind === 'esim_chip' ? 'chip' : 'sim', 'lg'), esimish ? h('span.slot-badge', 'eSIM') : null),
            h('div.slot-body',
              h('div.slot-title', L('Slot ', 'Slot ') + (it.index + 1) + ' — ' + App.slotKindLabel(kind)),
              h('div.slot-sub', slotSub(it, si)),
              mark),
            h('div.slot-actions', sw));
        });
        put(slotBody,
          h('div.slots', items),
          h('details.slot-legend',
            h('summary', icon('info', 'sm'), L('How slots are identified', 'Cara slot dikenali')),
            h('ul',
              h('li', h('b', L('SIM card', 'Kartu SIM')), ' — ', L('a classic card in the slot; its line is a physical SIM.', 'kartu biasa di slot; jalurnya SIM fisik.')),
              h('li', h('b', L('SIM card · eSIM card (eUICC)', 'Kartu SIM · kartu eSIM (eUICC)')), ' — ', L('a removable card that stores eSIM profiles. The slot is still a card; the line it serves is an eSIM (digital profile).', 'kartu lepasan yang menyimpan profil eSIM. Slotnya tetap kartu; jalur yang dilayani adalah eSIM (profil digital).')),
              h('li', h('b', L('eSIM · built-in chip', 'eSIM · chip tertanam')), ' — ', L('an eSIM soldered into the device. Shown only when you mark it, because the modem cannot tell it apart from an eSIM card.', 'eSIM yang tertanam di perangkat. Ditampilkan hanya bila Anda menandainya, karena modem tidak bisa membedakannya dari kartu eSIM.')),
              h('li', h('b', L('eSIM (digital profile)', 'eSIM (profil digital)')), ' — ', L('an operator profile downloaded onto an eSIM card or chip; manage them below.', 'profil operator yang diunduh ke kartu atau chip eSIM; kelola di bawah.')))),
          !si.switchable ? h('div.hint.mt-8', L('This modem firmware does not report slot selection, or only one slot is available.', 'Firmware modem ini tidak melaporkan pemilihan slot, atau hanya satu slot tersedia.'))
            : h('div.hint.mt-8', L('Every switch is verified; a manual APN is remembered per SIM.', 'Setiap perpindahan diverifikasi; APN manual diingat per SIM.')));
      }

      // ------------------------------------------------ eSIM
      let esim = null, esimErr = null, esimCode = '';
      async function loadESIM(refresh, btn) {
        if (btn) App.busy(btn, true);
        try {
          esim = await api('/api/esim' + (refresh ? '?refresh=1' : ''));
          esimErr = null; esimCode = '';
        } catch (e) {
          esim = null; esimErr = App.errorText(e); esimCode = e.code || '';
        } finally { if (btn) App.busy(btn, false); }
        if (!ctx.alive) return;
        renderESIM(); renderNotifs(); renderDownload();
      }
      function profileName(p) { return p.nickname || p.name || p.provider || L('Profile ', 'Profil ') + fmt.mask(p.iccid); }
      function renderESIM() {
        const s = store.snap || {};
        if (!esim) {
          if (esimCode === 'not_euicc') {
            const si = slotInfo || s.slots || {};
            put(esimBody, h('div.banner.info', icon('info', 'lg'), h('div.grow', h('div.b-title', L('The active slot holds a classic SIM card', 'Slot aktif berisi kartu SIM biasa')),
              h('div.small', L('eSIM profiles live on an eSIM card (eUICC) or a built-in eSIM chip.', 'Profil eSIM tersimpan di kartu eSIM (eUICC) atau chip eSIM tertanam.') + (si.switchable ? L(' Switch slots in "SIM slots" to manage them.', ' Pindah slot di kartu "Slot SIM" untuk mengelolanya.') : ''))),
              si.switchable ? button(L('To SIM slots', 'Ke slot SIM'), { size: 'sm', onClick: () => slotCard.scrollIntoView({ behavior: 'smooth' }) }) : null));
          } else if (esimErr) put(esimBody, App.empty(esimErr));
          else put(esimBody, h('div.row.muted', App.spinner(), L('Reading the eSIM…', 'Membaca eSIM…')));
          return;
        }
        const busy = s.state === 'maintenance';
        const info = kv([
          ['EID', App.secretValue(esim.eid, 'EID')],
          [L('Default SM-DP+', 'SM-DP+ bawaan'), h('span.row', { style: 'gap:6px' }, esim.defaultSmdp || '–', button('', {
            kind: 'ghost', size: 'sm', icon: 'edit', aria: L('Change the default SM-DP+', 'Ubah SM-DP+ bawaan'), onClick: async (e) => {
              const v = await App.promptDialog({ title: L('Default SM-DP+ address', 'Alamat SM-DP+ bawaan'), label: L('Address (without https://)', 'Alamat (tanpa https://)'), value: esim.defaultSmdp || '', hint: L('Used when an activation code names no server. Leave empty to remove it.', 'Dipakai bila kode aktivasi tidak menyebutkan server. Kosongkan untuk menghapus.'), validate: (x) => (!x || /^[a-z0-9.-]+(:\d+)?$/i.test(x) ? '' : L('Invalid address', 'Alamat tidak valid')) });
              if (v != null) { const r = await act(e.currentTarget, () => post('/api/esim/smdp', { address: v })); if (r.ok) loadESIM(true); }
            },
          }))],
          ['SM-DS', esim.rootSmds || null],
          [L('Free memory', 'Memori bebas'), esim.freeNvmBytes >= 0 ? fmt.bytes(esim.freeNvmBytes) : null],
          [L('SGP.22 version', 'Versi SGP.22'), esim.sgp22Version || null],
          [L('Updated', 'Diperbarui'), fmt.rel(esim.updated)],
        ], 'wide');
        const profiles = esim.profiles || [];
        const list = profiles.length ? h('div.col', { style: 'gap:10px' }, profiles.map((p) => {
          const actions = [];
          if (!p.enabled) actions.push(button(L('Enable', 'Aktifkan'), {
            size: 'sm', kind: 'primary', disabled: busy, onClick: async (e) => {
              const ok = await App.confirmDialog({ title: L('Enable ', 'Aktifkan ') + profileName(p) + '?', text: [L('The profile in use now is disabled and the modem changes network (about a minute without a connection).', 'Profil yang aktif sekarang dinonaktifkan dan modem berpindah jaringan (±1 menit tanpa koneksi).'), L('If the new profile cannot connect, the previous profile is restored automatically.', 'Bila profil baru tidak bisa tersambung, profil sebelumnya dikembalikan otomatis.')], okText: L('Enable', 'Aktifkan') });
              if (ok) { await act(e.currentTarget, () => post('/api/esim/enable', { iccid: p.iccid })); loadESIM(false); }
            },
          }));
          else if (!p.disableNotAllowed) actions.push(button(L('Disable', 'Nonaktifkan'), {
            size: 'sm', disabled: busy, onClick: async (e) => {
              const ok = await App.confirmDialog({ title: L('Disable ', 'Nonaktifkan ') + profileName(p) + '?', text: [L('The modem has no active SIM until another profile is enabled — the internet stops.', 'Modem tidak punya SIM aktif sampai profil lain diaktifkan — internet terputus.')], okText: L('Disable', 'Nonaktifkan'), danger: true });
              if (ok) { await act(e.currentTarget, () => post('/api/esim/disable', { iccid: p.iccid })); loadESIM(false); }
            },
          }));
          actions.push(button('', {
            size: 'sm', kind: 'ghost', icon: 'edit', aria: L('Rename the profile', 'Ganti nama profil'), disabled: busy, onClick: async (e) => {
              const v = await App.promptDialog({ title: L('Profile name', 'Nama profil'), label: L('Nickname', 'Nama panggilan'), value: p.nickname || '', maxlength: 64, validate: (x) => (x.length <= 64 ? '' : L('At most 64 characters', 'Maksimal 64 karakter')) });
              if (v != null) { await act(e.currentTarget, () => post('/api/esim/nickname', { iccid: p.iccid, name: v })); loadESIM(false); }
            },
          }));
          if (!p.enabled && !p.deleteNotAllowed) actions.push(button('', {
            size: 'sm', kind: 'ghost', icon: 'trash', aria: L('Delete the profile', 'Hapus profil'), disabled: busy, onClick: async (e) => {
              const name = profileName(p);
              const word = L('DELETE', 'HAPUS');
              const typed = await App.promptDialog({
                title: L('Delete the eSIM profile?', 'Hapus profil eSIM?'), icon: 'trash',
                text: L(`The profile "${name}" is deleted permanently from the eSIM. Using it again needs a new QR code from the operator. Type ${word} to continue.`, `Profil "${name}" dihapus permanen dari eSIM. Untuk memakainya lagi Anda perlu kode QR baru dari operator. Ketik ${word} untuk melanjutkan.`),
                label: L('Confirmation', 'Konfirmasi'), okText: L('Delete permanently', 'Hapus permanen'), validate: (x) => (x.toUpperCase() === word ? '' : L('Type ', 'Ketik ') + word),
              });
              if (typed) { await act(e.currentTarget, () => post('/api/esim/delete', { iccid: p.iccid })); loadESIM(false); }
            },
          }));
          return h('div.profile' + (p.enabled ? '.active' : ''),
            p.icon && /^data:image\//.test(p.icon) ? h('img', { src: p.icon, alt: '' }) : h('span.p-icon', icon('qr')),
            h('div.p-body', h('div.p-name', profileName(p), ' ', p.enabled ? h('span.tag.good', L('In use', 'Aktif')) : h('span.tag', L('Off', 'Nonaktif')), ' ', h('span.tag.esim', 'eSIM'), p.class && p.class !== 'operational' ? h('span.tag', ' ' + p.class) : null),
              h('div.p-sub', [p.provider, p.name && p.name !== p.nickname ? p.name : '', 'ICCID ' + fmt.mask(p.iccid), p.number ? L('No. ', 'No. ') + fmt.maskPhone(p.number) : ''].filter(Boolean).join(' · '))),
            h('div.row', actions));
        })) : App.empty(L('No eSIM profile yet. Add one with an activation code from the operator.', 'Belum ada profil eSIM. Tambahkan dengan kode aktivasi dari operator.'), 'qr');
        put(esimBody, info, h('div.section-title', L('Profiles', 'Profil') + ' (' + profiles.length + ')'), list);
      }

      function renderDownload() {
        if (!esim) { put(dlBody, App.empty(esimCode === 'not_euicc' ? L('Available when an eSIM card or chip is active.', 'Tersedia saat kartu atau chip eSIM aktif.') : esimErr ? L('The eSIM cannot be read.', 'eSIM tidak dapat dibaca.') : L('Reading the eSIM…', 'Membaca eSIM…'))); return; }
        if (dlBody.contains(document.activeElement)) return;
        const code = h('input', { type: 'text', placeholder: L('LPA:1$smdp.operator.com$ACTIVATION-CODE', 'LPA:1$smdp.operator.com$KODE-AKTIVASI'), autocomplete: 'off', spellcheck: 'false' });
        const smdp = h('input', { type: 'text', placeholder: 'smdp.operator.com', autocomplete: 'off', spellcheck: 'false' });
        const match = h('input', { type: 'text', placeholder: L('Matching ID / activation code', 'Matching ID / kode aktivasi'), autocomplete: 'off', spellcheck: 'false' });
        const conf = h('input', { type: 'password', placeholder: L('If the operator gave one', 'Bila operator memberikan'), autocomplete: 'off' });
        const enable = h('label.check', h('input', { type: 'checkbox', checked: true }), L('Enable the profile after download', 'Aktifkan profil setelah diunduh'));
        const manual = h('div.form-grid', { hidden: true }, App.field(L('SM-DP+ address', 'Alamat SM-DP+'), smdp), App.field('Matching ID', match));
        const toggleManual = button(L('Enter manually (no LPA code)', 'Isi manual (tanpa kode LPA)'), { kind: 'ghost', size: 'sm', icon: 'edit' });
        toggleManual.addEventListener('click', () => { manual.hidden = !manual.hidden; });
        const go = button(L('Download profile', 'Unduh profil'), { kind: 'primary', icon: 'download' });
        const status = h('div.small.muted');
        go.addEventListener('click', async () => {
          const body = { activationCode: code.value.trim(), smdp: smdp.value.trim(), matchingId: match.value.trim(), confirmationCode: conf.value.trim(), enable: enable.querySelector('input').checked };
          if (!body.activationCode && !body.smdp) { App.toast('warn', L('Enter the activation code', 'Masukkan kode aktivasi'), L('Paste the QR text (starting with LPA:1$) or fill in the SM-DP+ address.', 'Tempel isi QR (diawali LPA:1$) atau isi alamat SM-DP+.')); code.focus(); return; }
          if (body.activationCode && !/^LPA:1\$/i.test(body.activationCode)) { App.toast('warn', L('The activation code must start with "LPA:1$"', 'Kode aktivasi harus diawali "LPA:1$"')); code.focus(); return; }
          const ok = await App.confirmDialog({
            title: L('Download the eSIM profile?', 'Unduh profil eSIM?'), icon: 'download', okText: L('Download', 'Unduh'),
            text: [L('The modem downloads the profile directly from the operator server over the available internet connection (internet required). It takes 1–5 minutes.', 'Modem mengunduh profil langsung dari server operator melalui koneksi internet yang tersedia (memerlukan internet). Proses 1–5 menit.'),
              body.enable ? L('Once installed, the profile is enabled and the connection moves to the new operator.', 'Setelah terpasang, profil diaktifkan dan koneksi berpindah ke operator baru.') : L('The profile is installed without enabling it.', 'Profil dipasang tanpa diaktifkan.')],
          });
          if (!ok) return;
          status.textContent = L('Downloading the profile… do not unplug the modem.', 'Mengunduh profil… jangan cabut modem.');
          const r = await act(go, () => post('/api/esim/download', body), null, L('Profile download failed', 'Unduhan profil gagal'));
          status.textContent = '';
          if (r.ok) {
            App.toast('success', L('eSIM profile installed', 'Profil eSIM terpasang'), [r.data.provider, r.data.name].filter(Boolean).join(' · '));
            code.value = ''; match.value = ''; conf.value = '';
            loadESIM(true);
          }
        });
        const ds = h('input', { type: 'text', value: esim.rootSmds || 'lpa.ds.gsma.com', 'aria-label': L('SM-DS address', 'Alamat SM-DS') });
        const dsBtn = button(L('Look for waiting profiles', 'Cari profil menunggu'), { size: 'sm', icon: 'search' });
        const dsOut = h('div');
        dsBtn.addEventListener('click', async () => {
          const r = await act(dsBtn, () => post('/api/esim/discover', { address: ds.value.trim() }), null, L('Search failed', 'Pencarian gagal'));
          if (!r.ok) return;
          const list = r.data.addresses || [];
          put(dsOut, list.length ? h('div.list', list.map((a) => h('div.list-item', h('div.li-body', h('div.li-title', a)), button(L('Use', 'Pakai'), { size: 'sm', onClick: () => { manual.hidden = false; smdp.value = a; match.focus(); } }))))
            : h('div.small.muted.mt-8', L('No profile is waiting for this eSIM.', 'Tidak ada profil yang menunggu untuk eSIM ini.')));
        });
        put(dlBody, h('div.form',
          App.field(L('Activation code (QR content)', 'Kode aktivasi (isi QR)'), code, L('Scan the operator QR with a phone camera, copy its text (LPA:1$…) and paste it here.', 'Pindai QR operator dengan kamera ponsel, salin teksnya (LPA:1$…), lalu tempel di sini.')),
          h('div', toggleManual), manual,
          App.field(L('Confirmation code', 'Kode konfirmasi'), conf),
          enable,
          h('div.row.wrap', go, status),
          h('hr.divider'),
          h('div.field', h('span.field-label', L('Profiles sent by the operator (SM-DS)', 'Profil yang dikirim operator (SM-DS)')), h('div.input-group', ds, dsBtn), dsOut)));
      }

      function renderNotifs() {
        if (!esim) { put(notifBody, App.empty(L('Available when an eSIM card or chip is active.', 'Tersedia saat kartu atau chip eSIM aktif.'))); return; }
        const list = esim.notifications || [];
        const opName = { install: L('Installation', 'Pemasangan'), enable: L('Enabling', 'Aktivasi'), disable: L('Disabling', 'Penonaktifan'), delete: L('Deletion', 'Penghapusan') };
        put(notifBody,
          list.length ? h('div.list', list.map((n) => h('div.list-item',
            h('span.li-icon.info', icon('bell', 'sm')),
            h('div.li-body', h('div.li-title', (opName[n.operation] || n.operation) + ' · #' + n.sequence), h('div.li-text', n.address + ' · ICCID ' + fmt.mask(n.iccid))),
            button('', {
              size: 'sm', kind: 'ghost', icon: 'trash', aria: L('Remove the notification', 'Hapus notifikasi'), onClick: async (e) => {
                const ok = await App.confirmDialog({ title: L('Remove the notification without sending it?', 'Hapus notifikasi tanpa mengirim?'), text: [L('The operator does not receive this report. Usually harmless, but sending it first is better.', 'Operator tidak menerima laporan ini. Biasanya aman, tetapi sebaiknya kirim dulu.')], okText: L('Remove', 'Hapus') });
                if (ok) { await act(e.currentTarget, () => post('/api/esim/notifications/remove', { sequence: n.sequence })); loadESIM(false); }
              },
            })))) : App.empty(L('No pending notifications.', 'Tidak ada notifikasi tertunda.'), 'checkCircle'),
          list.length ? h('div.card-foot', button(L('Send all to the operator', 'Kirim semua ke operator'), {
            kind: 'primary', size: 'sm', icon: 'send', onClick: async (e) => {
              const r = await act(e.currentTarget, () => post('/api/esim/notifications/process'), null);
              if (r.ok) App.toast(r.data.failed ? 'warn' : 'success', L(`${r.data.sent} notification(s) sent`, `${r.data.sent} notifikasi terkirim`) + (r.data.failed ? L(`, ${r.data.failed} failed`, `, ${r.data.failed} gagal`) : ''));
              loadESIM(false);
            },
          })) : null);
      }

      // ------------------------------------------------ phonebook
      put(pbBody, App.empty(L('Press Read to load the entries from the SIM.', 'Tekan Baca untuk memuat entri dari SIM.'), 'contacts'));
      pbBtn.addEventListener('click', async () => {
        const r = await act(pbBtn, () => api('/api/sim/phonebook?storage=' + encodeURIComponent(pbStorage.value)), null, L('Phonebook not read', 'Buku telepon tidak terbaca'));
        if (!r.ok || !ctx.alive) return;
        const pb = r.data || {};
        const list = pb.contacts || [];
        put(pbBody,
          h('div.muted.small', { style: 'margin-bottom:8px' }, L(`${pb.used || 0} of ${pb.total || 0} entries used`, `${pb.used || 0} dari ${pb.total || 0} entri terpakai`)),
          list.length ? h('div.list', list.map((c) => h('div.list-item',
            h('span.li-icon.info', icon('user', 'sm')),
            h('div.li-body', h('div.li-title', c.name || L('(no name)', '(tanpa nama)')), h('div.li-text.mono', c.number || '–')),
            h('span.li-time', '#' + c.index))))
            : App.empty(L('No entries in this storage.', 'Tidak ada entri di penyimpanan ini.'), 'contacts'));
      });

      // ------------------------------------------------ live state
      let wasMaint = false, lineKey = null;
      let wasLocked = false;
      function onSnap() {
        const s = store.snap;
        if (!s) return;
        const locked = s.state === 'no_device' || s.state === 'driver';
        lock.hidden = !locked;
        main.hidden = locked;
        if (wasLocked && !locked) { loadSlots(); loadESIM(false); loadNumber(); }
        wasLocked = locked;
        if (locked) return;
        renderSim(s);
        const lk = (s.sim && s.sim.ready ? 'r' : '') + ((s.sim && s.sim.iccid) || '');
        if (lineKey !== null && lk !== lineKey) loadNumber(); // another SIM or profile: its own number
        lineKey = lk;
        renderNumber(s);
        renderUnlock(s);
        renderPin(s);
        renderSlots(s);
        const maint = s.state === 'maintenance';
        progress.hidden = !maint;
        if (maint) put(progress, App.spinner(), h('div.grow', h('div.b-title', L('SIM/eSIM operation in progress', 'Operasi SIM/eSIM berjalan')), h('div.small', s.progress || L('Please wait, do not unplug the modem.', 'Mohon tunggu, jangan cabut modem.'))));
        if (wasMaint && !maint) { loadSlots(); loadESIM(false); }
        wasMaint = maint;
      }
      onSnap();
      loadSlots();
      loadESIM(false);
      loadNumber();
      ctx.on('snap', onSnap);
      ctx.on('config', () => { lastPinKey = ''; onSnap(); });
      ctx.on('event', (ev) => {
        if (ev.type === 'esim' || ev.type === 'sim') { loadSlots(); loadESIM(false); loadNumber(); }
        else if (ev.type === 'sms' || ev.type === 'ussd') loadNumber(); // an operator reply may name the number
      });
    },
  });
})();
