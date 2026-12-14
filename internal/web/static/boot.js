'use strict';
/* Entry point: picks the setup experience or the dashboard. The window
   injects window.__FM350 (token, mode); a plain browser asks /api/ping. */
(function () {
  const { h, put, icon, L } = App;

  function denied() {
    put(document.getElementById('app'), h('div.overlay-screen', { style: 'position:static;min-height:100vh' },
      h('div.overlay-card',
        h('img', { src: 'icon.png', alt: '', width: 56, height: 56 }),
        h('h2', 'Dashboard Fibocom FM350 GL'),
        h('p.muted', L('The dashboard opens only from the app on this computer. Click the modem icon next to the Windows clock, or open "Dashboard Fibocom FM350 GL" from the Start menu.',
          'Dasbor hanya dapat dibuka dari aplikasi di komputer ini. Klik ikon modem di samping jam Windows, atau buka "Dashboard Fibocom FM350 GL" dari menu Start.')),
        h('div.row', { style: 'justify-content:center' }, h('span.pill.idle', h('span.dot'), L('Access needs the app token', 'Akses memerlukan token aplikasi'))))));
  }

  async function detectMode() {
    const injected = window.__FM350 && window.__FM350.mode;
    if (injected) return injected;
    try {
      const r = await fetch('/api/ping', { cache: 'no-store' });
      const j = await r.json();
      return (j && j.data && j.data.mode) || 'service';
    } catch (e) {
      return 'service';
    }
  }

  /* The app window registers window.__FM350 (and its native functions) with
     WebView2 asynchronously, so a page can occasionally load first. Reload
     once: by then the scripts are registered. */
  function injectionMissed() {
    if (window.__FM350 || !(window.chrome && window.chrome.webview)) return false;
    try {
      const last = Number(sessionStorage.getItem('fm350.bootReload') || 0);
      if (Date.now() - last < 15000) return false; // already tried: fall through to the normal checks
      sessionStorage.setItem('fm350.bootReload', String(Date.now()));
    } catch (e) {
      return false;
    }
    location.reload();
    return true;
  }

  async function boot() {
    if (injectionMissed()) return;
    const token = App.initToken();
    const mode = await detectMode();
    if (!token) { denied(); return; }
    if (mode === 'setup') {
      if (App.Setup) await App.Setup.start();
      return;
    }
    await App.start();
  }

  boot().catch((e) => {
    console.error(e);
    put(document.getElementById('app'), h('div.overlay-screen', { style: 'position:static;min-height:100vh' },
      h('div.overlay-card', icon('alert', 'lg'), h('h2', L('The dashboard could not load', 'Dasbor gagal dimuat')), h('p.muted', String((e && e.message) || e)),
        h('button.btn.primary', { type: 'button', onclick: () => location.reload() }, L('Reload', 'Muat ulang')))));
  });
})();
