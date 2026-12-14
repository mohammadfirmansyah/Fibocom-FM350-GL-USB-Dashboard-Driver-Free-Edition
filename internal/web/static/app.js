'use strict';
/* Dashboard Fibocom FM350 GL — core: language, DOM helpers, API client, live
   store, router, application shell (glass HUD), toasts, dialogs and
   formatters. Every value coming from the modem or the network is inserted
   with textContent (never innerHTML). */
(function () {
  const App = (window.App = window.App || {});
  const SVGNS = 'http://www.w3.org/2000/svg';

  // ---------------------------------------------------------------- language
  // English is the default; the choice is kept in the app settings (the
  // service uses it for its own texts) and mirrored locally for a fast start.
  let LANG = 'en';
  try { if (localStorage.getItem('fm350.lang') === 'id') LANG = 'id'; } catch (e) { /* ignore */ }
  document.documentElement.lang = LANG;
  /** L('English', 'Indonesia') returns the text of the active language. */
  function L(en, id) { return LANG === 'id' && id != null ? id : en; }
  /** Renders a server text kept in both languages ({en, id}) — or a plain string — in the active language. */
  function tx(v) {
    if (v == null) return '';
    if (typeof v !== 'object') return String(v);
    return (LANG === 'id' && v.id ? v.id : v.en || v.id) || '';
  }
  function lang() { return LANG; }
  function locale() { return LANG === 'id' ? 'id-ID' : 'en-US'; }
  let langChangedAt = 0;
  /** Switches the language and re-renders the interface. */
  function setLang(l, opts) {
    l = l === 'id' ? 'id' : 'en';
    opts = opts || {};
    if (opts.user) langChangedAt = Date.now();
    if (l === LANG) return;
    LANG = l;
    try { localStorage.setItem('fm350.lang', l); } catch (e) { /* ignore */ }
    document.documentElement.lang = l;
    for (const k in nf) delete nf[k];
    relocalize();
  }

  // ---------------------------------------------------------------- DOM
  function isAttrs(v) {
    return v != null && typeof v === 'object' && !(v instanceof Node) && !Array.isArray(v);
  }
  function append(el, kids) {
    for (const c of kids) {
      if (c == null || c === false || c === true) continue;
      if (Array.isArray(c)) append(el, c);
      else if (c instanceof Node) el.appendChild(c);
      else el.appendChild(document.createTextNode(String(c)));
    }
    return el;
  }
  function setAttrs(el, attrs) {
    for (const k in attrs) {
      const v = attrs[k];
      if (v == null || v === false) continue;
      if (k === 'class') el.className = el.className ? el.className + ' ' + v : v;
      else if (k === 'style') { if (typeof v === 'string') el.style.cssText = v; else Object.assign(el.style, v); }
      else if (k === 'text') el.textContent = v;
      else if (k === 'dataset') Object.assign(el.dataset, v);
      else if (k.startsWith('on') && typeof v === 'function') el.addEventListener(k.slice(2).toLowerCase(), v);
      else if (k === 'value' || k === 'checked' || k === 'selected' || k === 'indeterminate') el[k] = v;
      else if (v === true) el.setAttribute(k, '');
      else el.setAttribute(k, String(v));
    }
  }
  /** h('div.card.big', {attrs}, ...children) */
  function h(sel, ...rest) {
    const attrs = isAttrs(rest[0]) ? rest.shift() : null;
    const parts = sel.split('.');
    const el = document.createElement(parts[0] || 'div');
    if (parts.length > 1) el.className = parts.slice(1).join(' ');
    if (attrs) setAttrs(el, attrs);
    return append(el, rest);
  }
  /** svg('path.line', {d: ...}) */
  function svg(sel, ...rest) {
    const attrs = isAttrs(rest[0]) ? rest.shift() : null;
    const parts = sel.split('.');
    const el = document.createElementNS(SVGNS, parts[0]);
    if (parts.length > 1) el.setAttribute('class', parts.slice(1).join(' '));
    if (attrs) {
      for (const k in attrs) {
        const v = attrs[k];
        if (v == null || v === false) continue;
        if (k.startsWith('on') && typeof v === 'function') el.addEventListener(k.slice(2).toLowerCase(), v);
        else if (k === 'text') el.textContent = v;
        else if (k === 'class') el.setAttribute('class', (el.getAttribute('class') ? el.getAttribute('class') + ' ' : '') + v);
        else el.setAttribute(k, v === true ? '' : String(v));
      }
    }
    return append(el, rest);
  }
  function clear(el) { while (el.firstChild) el.removeChild(el.firstChild); return el; }
  function put(el, ...kids) { clear(el); return append(el, kids); }

  // ---------------------------------------------------------------- icons
  // 24×24 stroke icons drawn for this application.
  const ICONS = {
    home: ['M4 10.5 12 4l8 6.5', 'M6 9v11h12V9', 'M10 20v-5h4v5'],
    ai: ['M12 3.5l1.9 4.6 4.6 1.9-4.6 1.9L12 16.5l-1.9-4.6L5.5 10l4.6-1.9z', 'M18.5 15.5l.8 1.7 1.7.8-1.7.8-.8 1.7-.8-1.7-1.7-.8 1.7-.8z'],
    signal: ['M5 20v-3', 'M9.5 20v-6', 'M14 20v-9', 'M18.5 20V5'],
    usage: ['M12 3.5a8.5 8.5 0 1 0 8.5 8.5H12z', 'M15 3.9A8.6 8.6 0 0 1 20.1 9H15z'],
    sms: ['M5 4.5h14A1.5 1.5 0 0 1 20.5 6v9a1.5 1.5 0 0 1-1.5 1.5h-9l-4.5 3.5v-3.5H5A1.5 1.5 0 0 1 3.5 15V6A1.5 1.5 0 0 1 5 4.5z', 'M8 9h8', 'M8 12.5h5'],
    sim: ['M7 3.5h7.5L18.5 7.5V19a1.5 1.5 0 0 1-1.5 1.5H7A1.5 1.5 0 0 1 5.5 19V5A1.5 1.5 0 0 1 7 3.5z', 'r:8.5,11,7,6.5,1', 'M8.5 14.2h7', 'M12 11v6.5'],
    stats: ['M4 4v16h16', 'M7.5 14.5l3.5-4 3 2.5 4.5-6'],
    diagnostics: ['M3.5 12h4l2.5-6 4 12 2.5-6h4'],
    settings: ['M4.5 6.5h9.5', 'M18 6.5h1.5', 'c:16,6.5,2', 'M4.5 12h3.5', 'M12 12h7.5', 'c:10,12,2', 'M4.5 17.5h9.5', 'M18 17.5h1.5', 'c:16,17.5,2'],
    power: ['M12 3.5v8', 'M7 6.6a7.5 7.5 0 1 0 10 0'],
    refresh: ['M19.5 12a7.5 7.5 0 1 1-2.2-5.3', 'M19.5 4.5v4h-4'],
    rotate: ['M4.5 12a7.5 7.5 0 1 0 2.2-5.3', 'M4.5 4.5v4h4'],
    plane: ['M10.5 4.5c0-1 .7-1.8 1.5-1.8s1.5.8 1.5 1.8v5l7 4v2l-7-2v4.2l2 1.6v1.7L12 20.2 8.5 21v-1.7l2-1.6v-4.2l-7 2v-2l7-4z'],
    wifi: ['M4 9.5a12 12 0 0 1 16 0', 'M7 13a7.5 7.5 0 0 1 10 0', 'M10 16.5a3 3 0 0 1 4 0', 'c:12,19.5,.6'],
    download: ['M12 4v11', 'M7.5 10.5 12 15l4.5-4.5', 'M5 19.5h14'],
    upload: ['M12 15V4', 'M7.5 8.5 12 4l4.5 4.5', 'M5 19.5h14'],
    down: ['M12 5v14', 'M6.5 13.5 12 19l5.5-5.5'],
    up: ['M12 19V5', 'M6.5 10.5 12 5l5.5 5.5'],
    check: ['M5 12.5l4.5 4.5L19 7.5'],
    x: ['M6 6l12 12', 'M18 6 6 18'],
    alert: ['M10.3 4.3 2.9 17.5a2 2 0 0 0 1.7 3h14.8a2 2 0 0 0 1.7-3L13.7 4.3a2 2 0 0 0-3.4 0z', 'M12 9.5v4', 'M12 17h.01'],
    info: ['c:12,12,8.5', 'M12 11v5.5', 'M12 7.6h.01'],
    checkCircle: ['c:12,12,8.5', 'M8 12.2l2.8 2.8L16 9.5'],
    xCircle: ['c:12,12,8.5', 'M9 9l6 6', 'M15 9l-6 6'],
    chevronRight: ['M9.5 6l6 6-6 6'],
    chevronLeft: ['M14.5 6l-6 6 6 6'],
    chevronDown: ['M6 9.5l6 6 6-6'],
    send: ['M4.5 12 3.5 4.5 20.5 12 3.5 19.5z', 'M4.5 12h7'],
    trash: ['M4.5 7h15', 'M9.5 7V4.5h5V7', 'M6.5 7l1 12.5h9L17.5 7', 'M10.5 11v5', 'M13.5 11v5'],
    edit: ['M15.5 4.5l4 4L9 19H5v-4z', 'M13.5 6.5l4 4'],
    plus: ['M12 5v14', 'M5 12h14'],
    search: ['c:10.5,10.5,6', 'M15 15l5 5'],
    folder: ['M3.5 7V5.5a1 1 0 0 1 1-1h5l2 2.5h8a1 1 0 0 1 1 1v10.5a1 1 0 0 1-1 1h-15a1 1 0 0 1-1-1z'],
    file: ['M6 3.5h8.5l4 4v13H6z', 'M14.5 3.5v4h4', 'M9 12h6', 'M9 15.5h6'],
    terminal: ['r:3.5,4.5,17,15,2', 'M7.5 9.5l3 2.5-3 2.5', 'M12.5 15h4'],
    moon: ['M19.5 14.5A8 8 0 0 1 9.5 4.5a8 8 0 1 0 10 10z'],
    sun: ['c:12,12,4', 'M12 2.5v2', 'M12 19.5v2', 'M2.5 12h2', 'M19.5 12h2', 'M5.3 5.3l1.4 1.4', 'M17.3 17.3l1.4 1.4', 'M5.3 18.7l1.4-1.4', 'M17.3 6.7l1.4-1.4'],
    monitor: ['r:3,4.5,18,12,1.5', 'M8.5 20h7', 'M12 16.5V20'],
    thermometer: ['M10 13.5V5a2 2 0 1 1 4 0v8.5a4 4 0 1 1-4 0z', 'M12 9v6.5'],
    clock: ['c:12,12,8.5', 'M12 7.5V12l3 2'],
    zap: ['M13 3 5 13.5h6L10 21l8-10.5h-6z'],
    shield: ['M12 3.5 5 6v5.5c0 4.5 3 7.7 7 9 4-1.3 7-4.5 7-9V6z'],
    lock: ['r:5,10.5,14,10,2', 'M8 10.5V8a4 4 0 0 1 8 0v2.5'],
    unlock: ['r:5,10.5,14,10,2', 'M8 10.5V8a4 4 0 0 1 7.7-1.5'],
    eye: ['M2.5 12S6 5.5 12 5.5 21.5 12 21.5 12 18 18.5 12 18.5 2.5 12 2.5 12z', 'c:12,12,3'],
    eyeOff: ['M2.5 12S6 5.5 12 5.5 21.5 12 21.5 12 18 18.5 12 18.5 2.5 12 2.5 12z', 'c:12,12,3', 'M4 4l16 16'],
    external: ['M14 4.5h5.5V10', 'M19.5 4.5 11 13', 'M18 14v5a1 1 0 0 1-1 1H5a1 1 0 0 1-1-1V7a1 1 0 0 1 1-1h5'],
    copy: ['r:8.5,8.5,11,11,2', 'M15.5 8.5V5.5a1 1 0 0 0-1-1h-9a1 1 0 0 0-1 1v9a1 1 0 0 0 1 1h3'],
    table: ['r:3.5,4.5,17,15,2', 'M3.5 9.5h17', 'M3.5 14.5h17', 'M9.5 9.5v10'],
    chart: ['M4 4v16h16', 'M7.5 14.5l3.5-4 3 2.5 4.5-6'],
    bell: ['M6 16.5V11a6 6 0 0 1 12 0v5.5l1.5 2h-15z', 'M10 20.5a2 2 0 0 0 4 0'],
    globe: ['c:12,12,8.5', 'M3.5 12h17', 'M12 3.5c2.5 2.6 3.5 5.5 3.5 8.5s-1 5.9-3.5 8.5c-2.5-2.6-3.5-5.5-3.5-8.5s1-5.9 3.5-8.5z'],
    cpu: ['r:6,6,12,12,2', 'r:9.5,9.5,5,5,1', 'M9.5 3v3', 'M14.5 3v3', 'M9.5 18v3', 'M14.5 18v3', 'M3 9.5h3', 'M3 14.5h3', 'M18 9.5h3', 'M18 14.5h3'],
    usb: ['r:7.5,9,9,12,2', 'M9.5 9V4h5v5', 'M11 6.5h.01', 'M13 6.5h.01'],
    play: ['M7 4.5v15l12-7.5z'],
    stop: ['r:6,6,12,12,2'],
    list: ['M8.5 6.5h11', 'M8.5 12h11', 'M8.5 17.5h11', 'M4.5 6.5h.01', 'M4.5 12h.01', 'M4.5 17.5h.01'],
    tower: ['M12 10v11', 'M8.5 21h7', 'c:12,8,1.5', 'M7.8 4a6 6 0 0 0 0 8', 'M16.2 4a6 6 0 0 1 0 8'],
    key: ['c:8,15.5,3.5', 'M10.5 13 19 4.5', 'M16 7.5l2.5 2.5', 'M14 9.5l2 2'],
    qr: ['r:4,4,6,6,1', 'r:14,4,6,6,1', 'r:4,14,6,6,1', 'M14 14h2v2h-2z', 'M18 18h2v2h-2z', 'M14 18h2', 'M18 14h2'],
    calendar: ['r:4,5,16,15,2', 'M4 9.5h16', 'M8.5 3v4', 'M15.5 3v4'],
    gauge: ['M4.5 17a8.5 8.5 0 1 1 15 0', 'M12 13.5l3.5-3.5', 'c:12,14,1.2'],
    inbox: ['M3.5 13.5 6 5h12l2.5 8.5', 'M3.5 13.5V19h17v-5.5h-5a3.5 3.5 0 0 1-7 0z'],
    hash: ['M5 9h14', 'M5 15h14', 'M10 4 8 20', 'M16 4l-2 16'],
    layers: ['M12 4 3.5 8.5 12 13l8.5-4.5z', 'M3.5 12.5 12 17l8.5-4.5', 'M3.5 16.5 12 21l8.5-4.5'],
    radar: ['c:12,12,8.5', 'c:12,12,4.5', 'M12 12l6-6'],
    help: ['c:12,12,8.5', 'M9.5 9.5a2.5 2.5 0 1 1 3.5 2.3c-.6.3-1 .8-1 1.5v.7', 'M12 17h.01'],
    route: ['M5 18h4a3 3 0 0 0 3-3V9a3 3 0 0 1 3-3h4', 'M16 3l3 3-3 3', 'c:5,18,1.5'],
    wrench: ['M15 4.5a4.5 4.5 0 0 0-5.6 5.6L4 15.5V20h4.5l5.4-5.4A4.5 4.5 0 0 0 19.5 9l-2.8 2.8-2.9-.6-.6-2.9z'],
    sidebar: ['r:3.5,4.5,17,15,2', 'M15 4.5v15'],
    dot: ['c:12,12,3'],
    user: ['c:12,8.5,3.5', 'M5 20a7 7 0 0 1 14 0'],
    link: ['M10 14a4 4 0 0 0 5.7 0l3-3a4 4 0 0 0-5.7-5.7l-1.5 1.5', 'M14 10a4 4 0 0 0-5.7 0l-3 3a4 4 0 0 0 5.7 5.7l1.5-1.5'],
    trophy: ['M7.5 4h9v5a4.5 4.5 0 0 1-9 0z', 'M7.5 6H5v1.2A3.3 3.3 0 0 0 8 10.5', 'M16.5 6H19v1.2a3.3 3.3 0 0 1-3 3.3', 'M12 13.5v3.5', 'M8.5 20.5h7', 'M9.5 17h5'],
    star: ['M12 3.8l2.5 5.2 5.7.8-4.1 4 1 5.6L12 16.7l-5.1 2.7 1-5.6-4.1-4 5.7-.8z'],
    rocket: ['M12 2.8c3 2.2 4.5 5.2 4.5 9.2v4.5h-9V12c0-4 1.5-7 4.5-9.2z', 'c:12,10,1.6', 'M7.5 13.5 5 16v3l2.5-1.5', 'M16.5 13.5 19 16v3l-2.5-1.5', 'M10.5 19.5c.3 1 .8 1.7 1.5 2.2.7-.5 1.2-1.2 1.5-2.2'],
    target: ['c:12,12,8.5', 'c:12,12,5', 'c:12,12,1.5'],
    database: ['M5 6c0-1.4 3.1-2.5 7-2.5s7 1.1 7 2.5-3.1 2.5-7 2.5S5 7.4 5 6z', 'M5 6v12c0 1.4 3.1 2.5 7 2.5s7-1.1 7-2.5V6', 'M5 12c0 1.4 3.1 2.5 7 2.5s7-1.1 7-2.5'],
    crown: ['M4 8l4 4 4-7 4 7 4-4-1.5 10.5h-13z', 'M5.5 20.5h13'],
    flag: ['M5.5 21V4', 'M5.5 4.5h11l-2 4 2 4h-11'],
    receipt: ['M6 3.5h12v17l-2-1.5-2 1.5-2-1.5-2 1.5-2-1.5-2 1.5z', 'M9 8h6', 'M9 11.5h6', 'M9 15h4'],
    heart: ['M12 20s-7.5-4.6-7.5-10A4.3 4.3 0 0 1 12 7.3 4.3 4.3 0 0 1 19.5 10c0 5.4-7.5 10-7.5 10z'],
    swap: ['M4.5 8.5h14', 'M15 5l3.5 3.5L15 12', 'M19.5 15.5h-14', 'M9 12l-3.5 3.5L9 19'],
    medal: ['c:12,15,5', 'M9 10.5 6.5 3.5h4l1.5 4', 'M15 10.5l2.5-7h-4l-1.5 4', 'M12 13v4'],
    book: ['M5 4.5h5.5A2.5 2.5 0 0 1 13 7v13a2 2 0 0 0-2-2H5z', 'M19 4.5h-5.5A2.5 2.5 0 0 0 11 7', 'M19 4.5V18h-6'],
    contacts: ['r:4.5,3.5,15,17,2', 'c:12,10,2.5', 'M8 16.5a4 4 0 0 1 8 0', 'M3 7.5h3', 'M3 12h3', 'M3 16.5h3'],
    crosshair: ['c:12,12,7.5', 'M12 2.5v5', 'M12 16.5v5', 'M2.5 12h5', 'M16.5 12h5'],
    phone: ['M6.5 3.5h3l1.5 4-2 1.5a11 11 0 0 0 6 6l1.5-2 4 1.5v3a2 2 0 0 1-2 2A16 16 0 0 1 4.5 5.5a2 2 0 0 1 2-2z'],
  };
  ICONS.bolt = ICONS.zap;
  ICONS.chip = ICONS.cpu;
  ICONS.spark = ICONS.ai;
  ICONS.achievements = ICONS.trophy;
  function icon(name, cls) {
    const el = svg('svg', { viewBox: '0 0 24 24', class: 'icon' + (cls ? ' ' + cls : ''), 'aria-hidden': 'true', focusable: 'false' });
    for (const d of ICONS[name] || ICONS.dot) {
      if (d.startsWith('c:')) {
        const [cx, cy, r] = d.slice(2).split(',');
        el.appendChild(svg('circle', { cx, cy, r }));
      } else if (d.startsWith('r:')) {
        const [x, y, w, hh, rx] = d.slice(2).split(',');
        el.appendChild(svg('rect', { x, y, width: w, height: hh, rx: rx || 0 }));
      } else el.appendChild(svg('path', { d }));
    }
    return el;
  }
  function spinner(cls) { return icon('rotate', 'spin' + (cls ? ' ' + cls : '')); }

  // ---------------------------------------------------------------- formatters
  const nf = {};
  function numFmt(d) {
    const k = LANG + d;
    if (!nf[k]) nf[k] = new Intl.NumberFormat(locale(), { minimumFractionDigits: d, maximumFractionDigits: d });
    return nf[k];
  }
  const NAMES = {
    en: {
      m: ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'],
      ml: ['January', 'February', 'March', 'April', 'May', 'June', 'July', 'August', 'September', 'October', 'November', 'December'],
      d: ['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday'],
      ds: ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'],
    },
    id: {
      m: ['Jan', 'Feb', 'Mar', 'Apr', 'Mei', 'Jun', 'Jul', 'Agu', 'Sep', 'Okt', 'Nov', 'Des'],
      ml: ['Januari', 'Februari', 'Maret', 'April', 'Mei', 'Juni', 'Juli', 'Agustus', 'September', 'Oktober', 'November', 'Desember'],
      d: ['Minggu', 'Senin', 'Selasa', 'Rabu', 'Kamis', 'Jumat', 'Sabtu'],
      ds: ['Min', 'Sen', 'Sel', 'Rab', 'Kam', 'Jum', 'Sab'],
    },
  };
  const names = () => NAMES[LANG];
  const pad = (n) => String(n).padStart(2, '0');

  /** Parses a Go time (RFC3339 string), unix seconds or Date; zero time → null. */
  function toDate(v) {
    if (v == null || v === '') return null;
    if (v instanceof Date) return isNaN(v) ? null : v;
    if (typeof v === 'number') return new Date(v * 1000);
    const d = new Date(v);
    if (isNaN(d) || d.getFullYear() < 2000) return null;
    return d;
  }
  const BYTE_UNITS = ['B', 'KB', 'MB', 'GB', 'TB'];
  function bytesParts(n) {
    if (n == null || isNaN(n)) return { value: '–', unit: '' };
    const neg = n < 0;
    let v = Math.abs(Number(n));
    let i = 0;
    while (v >= 1024 && i < BYTE_UNITS.length - 1) { v /= 1024; i++; }
    const d = i >= 2 && v < 100 ? 2 : i >= 1 && v < 10 ? 1 : 0;
    return { value: (neg ? '-' : '') + numFmt(d).format(v), unit: BYTE_UNITS[i] };
  }
  function rateParts(Bps) {
    if (Bps == null || isNaN(Bps)) return { value: '–', unit: 'Mbps' };
    const bits = Bps * 8;
    if (bits < 1e6) return { value: numFmt(0).format(bits / 1e3), unit: 'kbps' };
    const m = bits / 1e6;
    return { value: numFmt(m < 10 ? 2 : m < 100 ? 1 : 0).format(m), unit: 'Mbps' };
  }
  const fmt = {
    num(v, d = 0) { return v == null || isNaN(v) ? '–' : numFmt(d).format(v); },
    auto(v) { if (v == null || isNaN(v)) return '–'; const a = Math.abs(v); return numFmt(a < 10 ? 1 : 0).format(v); },
    bytes(n) { const p = bytesParts(n); return p.unit ? p.value + ' ' + p.unit : p.value; },
    /** Axis label: round byte values without trailing zeros ("80 MB", "1.5 GB"). */
    bytesAxis(n) {
      if (n == null || isNaN(n)) return '–';
      let v = Math.abs(Number(n)), i = 0;
      while (v >= 1024 && i < BYTE_UNITS.length - 1) { v /= 1024; i++; }
      return (n < 0 ? '-' : '') + new Intl.NumberFormat(locale(), { maximumFractionDigits: 2 }).format(v) + ' ' + BYTE_UNITS[i];
    },
    bytesParts,
    rate(Bps) { const p = rateParts(Bps); return p.value + ' ' + p.unit; },
    rateParts,
    mbps(v) { return v == null || isNaN(v) ? '–' : numFmt(v < 10 ? 2 : v < 100 ? 1 : 0).format(v) + ' Mbps'; },
    ms(v) { return v == null || isNaN(v) || v <= 0 ? '–' : numFmt(v < 10 ? 1 : 0).format(v) + ' ms'; },
    pct(v, d = 0) { return v == null || isNaN(v) ? '–' : numFmt(d).format(v) + '%'; },
    db(v, unit = 'dB') { return v == null || isNaN(v) ? '–' : numFmt(Number.isInteger(v) ? 0 : 1).format(v) + ' ' + unit; },
    temp(v) { return v == null || isNaN(v) || v <= 0 ? '–' : numFmt(0).format(v) + ' °C'; },
    dur(sec) {
      if (sec == null || isNaN(sec) || sec < 0) return '–';
      sec = Math.floor(sec);
      const d = Math.floor(sec / 86400), hh = Math.floor((sec % 86400) / 3600), m = Math.floor((sec % 3600) / 60), s = sec % 60;
      if (d) return L(`${d} d ${hh} h`, `${d} hari ${hh} jam`);
      if (hh) return L(`${hh} h ${m} min`, `${hh} jam ${m} mnt`);
      if (m) return L(`${m} min ${s} s`, `${m} mnt ${s} dtk`);
      return L(`${s} s`, `${s} dtk`);
    },
    time(v, secs) { const d = toDate(v); return d ? pad(d.getHours()) + ':' + pad(d.getMinutes()) + (secs ? ':' + pad(d.getSeconds()) : '') : '–'; },
    date(v, long) { const d = toDate(v); return d ? `${d.getDate()} ${(long ? names().ml : names().m)[d.getMonth()]} ${d.getFullYear()}` : '–'; },
    dateShort(v) { const d = toDate(v); return d ? `${d.getDate()} ${names().m[d.getMonth()]}` : '–'; },
    dateTime(v) {
      const d = toDate(v);
      if (!d) return '–';
      const now = new Date();
      const sameDay = d.toDateString() === now.toDateString();
      return sameDay ? fmt.time(d) : `${d.getDate()} ${names().m[d.getMonth()]}${d.getFullYear() !== now.getFullYear() ? ' ' + d.getFullYear() : ''} ${fmt.time(d)}`;
    },
    rel(v) {
      const d = toDate(v);
      if (!d) return '–';
      const s = (Date.now() - d.getTime()) / 1000;
      if (s < 45) return L('just now', 'baru saja');
      if (s < 3600) { const m = Math.max(1, Math.round(s / 60)); return L(m + ' min ago', m + ' menit lalu'); }
      if (s < 86400 && d.getDate() === new Date().getDate()) { const hh = Math.round(s / 3600); return L(hh + ' h ago', hh + ' jam lalu'); }
      const y = new Date(); y.setDate(y.getDate() - 1);
      if (d.toDateString() === y.toDateString()) return L('yesterday ', 'kemarin ') + fmt.time(d);
      return fmt.dateTime(d);
    },
    day(v) { const d = toDate(v); return d ? `${names().d[d.getDay()]}, ${d.getDate()} ${names().ml[d.getMonth()]} ${d.getFullYear()}` : '–'; },
    monthLabel(label) { // "2026-12" → "Dec 2026"
      const m = /^(\d{4})-(\d{2})/.exec(label || '');
      return m ? names().m[Number(m[2]) - 1] + ' ' + m[1] : label;
    },
    mask(s, keep = 4) {
      s = String(s || '');
      if (s.length <= keep) return s;
      return '•'.repeat(Math.min(12, s.length - keep)) + s.slice(-keep);
    },
    /** Phone number with the middle hidden: +6288•••••012. */
    maskPhone(s) {
      s = String(s || '');
      if (s.length <= 7) return s;
      const head = s.startsWith('+') ? 5 : 4;
      return s.slice(0, head) + '•'.repeat(Math.max(1, s.length - head - 3)) + s.slice(-3);
    },
  };
  Object.defineProperty(fmt, 'MONTHS', { get: () => names().m });
  Object.defineProperty(fmt, 'MONTHS_LONG', { get: () => names().ml });
  Object.defineProperty(fmt, 'DAYS', { get: () => names().d });
  Object.defineProperty(fmt, 'DAYS_SHORT', { get: () => names().ds });

  // ---------------------------------------------------------------- token & API
  let token = '';
  function initToken() {
    const m = /[#&?]token=([0-9a-fA-F]{64})/.exec(location.hash);
    if (m) {
      token = m[1];
      try { sessionStorage.setItem('fm350.token', token); } catch (e) { /* ignore */ }
      const rest = location.hash.replace(/[#&?]?token=[0-9a-fA-F]{64}/, '').replace(/^#?/, '');
      history.replaceState(null, '', location.pathname + (rest && rest !== '/' ? '#' + rest.replace(/^(?!\/)/, '/') : ''));
    } else if (window.__FM350 && window.__FM350.token) {
      token = window.__FM350.token;
    } else {
      try { token = sessionStorage.getItem('fm350.token') || ''; } catch (e) { token = ''; }
    }
    return token;
  }

  class ApiError extends Error {
    constructor(message, code, status, help) {
      super(message);
      this.code = code || '';
      this.status = status || 0;
      this.help = help || null;
    }
  }
  function authHeaders(extra) {
    const hd = Object.assign({}, extra || {});
    if (token) hd.Authorization = 'Bearer ' + token;
    return hd;
  }
  /** api('/api/state') · api('/api/connect', {method:'POST'}) · api(path, {body}) */
  async function api(path, opts) {
    opts = opts || {};
    const init = { method: opts.method || (opts.body !== undefined ? 'POST' : 'GET'), headers: authHeaders(), cache: 'no-store' };
    if (opts.body !== undefined) {
      init.headers['Content-Type'] = 'application/json';
      init.body = JSON.stringify(opts.body);
    }
    if (opts.signal) init.signal = opts.signal;
    let res;
    try {
      res = await fetch(path, init);
    } catch (e) {
      if (e && e.name === 'AbortError') throw e;
      throw new ApiError(L('The app service is not responding. Make sure it is running.', 'Layanan aplikasi tidak merespons. Pastikan layanan berjalan.'), 'offline', 0);
    }
    let env = null;
    try { env = await res.json(); } catch (e) { env = null; }
    if (!env) throw new ApiError(L(`Invalid response from the service (HTTP ${res.status})`, `Respons tidak valid dari layanan (HTTP ${res.status})`), '', res.status);
    if (!env.ok) throw new ApiError(env.error || L(`HTTP error ${res.status}`, `Galat HTTP ${res.status}`), env.code, res.status, env.help);
    return env.data;
  }
  const post = (path, body) => api(path, { method: 'POST', body: body === undefined ? {} : body });

  /** POST that answers with Server-Sent Events (Smart AI chat). */
  async function streamPost(path, body, onEvent, signal) {
    let res;
    try {
      res = await fetch(path, { method: 'POST', headers: authHeaders({ 'Content-Type': 'application/json' }), body: JSON.stringify(body), signal, cache: 'no-store' });
    } catch (e) {
      if (e && e.name === 'AbortError') throw e;
      throw new ApiError(L('The app service is not responding.', 'Layanan aplikasi tidak merespons.'), 'offline', 0);
    }
    const ct = res.headers.get('Content-Type') || '';
    if (!ct.includes('text/event-stream')) {
      let env = null;
      try { env = await res.json(); } catch (e) { env = null; }
      throw new ApiError((env && env.error) || L(`HTTP error ${res.status}`, `Galat HTTP ${res.status}`), env && env.code, res.status);
    }
    const reader = res.body.getReader();
    const dec = new TextDecoder();
    let buf = '';
    for (;;) {
      const { value, done } = await reader.read();
      if (done) break;
      buf += dec.decode(value, { stream: true });
      let idx;
      while ((idx = buf.indexOf('\n\n')) >= 0) {
        const chunk = buf.slice(0, idx);
        buf = buf.slice(idx + 2);
        let ev = 'message', data = '';
        for (const line of chunk.split('\n')) {
          if (line.startsWith('event:')) ev = line.slice(6).trim();
          else if (line.startsWith('data:')) data += (data ? '\n' : '') + line.slice(5).replace(/^ /, '');
        }
        if (!data) continue;
        let obj;
        try { obj = JSON.parse(data); } catch (e) { continue; }
        try { onEvent(ev, obj); } catch (e) { console.error(e); }
      }
    }
  }

  // ---------------------------------------------------------------- event bus & store
  const listeners = {};
  const bus = {
    on(type, fn) { (listeners[type] = listeners[type] || new Set()).add(fn); return () => listeners[type].delete(fn); },
    emit(type, data) { const set = listeners[type]; if (!set) return; for (const fn of [...set]) { try { fn(data); } catch (e) { console.error(e); } } },
  };
  const store = { snap: null, config: null, insights: [], events: [], info: null, aiStatus: null, online: false };

  // ---------------------------------------------------------------- native bridge (WebView2 window)
  const native = {
    available: () => !!(window.__FM350 && window.__FM350.native),
    has: (name) => typeof window[name] === 'function',
    async call(name, ...args) {
      if (typeof window[name] !== 'function') throw new Error(L('This is only available in the app window.', 'Fitur ini hanya tersedia di jendela aplikasi.'));
      return window[name](...args);
    },
  };
  function openExternal(url) {
    if (native.has('fm350_openExternal')) native.call('fm350_openExternal', url).catch((e) => toast('error', L('Could not open the link', 'Tidak dapat membuka tautan'), e.message || String(e)));
    else window.open(url, '_blank', 'noopener');
  }
  /** The distributor of this app (also the Publisher in Windows and the
      copyright in the executable's version information). */
  const DISTRIBUTOR = Object.freeze({
    name: 'mohammadfirmansyah',
    year: '2026',
    url: 'https://github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition',
  });
  /** The copyright line that stays at the bottom of every screen (the
      dashboard and the installer), linking to the project's GitHub page. */
  function footer() {
    const repo = DISTRIBUTOR.url.replace(/^https:\/\//, '');
    const link = h('a.af-link', {
      href: DISTRIBUTOR.url, target: '_blank', rel: 'noopener', title: DISTRIBUTOR.url,
      'aria-label': L('Project page on GitHub: ', 'Halaman proyek di GitHub: ') + repo,
      onclick: (e) => { e.preventDefault(); openExternal(DISTRIBUTOR.url); },
    }, icon('external', 'sm'), h('span.af-full', repo), h('span.af-short', 'GitHub'));
    return h('footer.app-foot', { role: 'contentinfo' },
      h('span.af-copy', L('Copyright', 'Hak cipta') + ' © ' + DISTRIBUTOR.year + ' ' + DISTRIBUTOR.name),
      h('span.af-role', L('Distributor', 'Distributor')),
      link);
  }
  function openFolder(kind) {
    native.call('fm350_openFolder', kind).catch((e) => toast('error', L('Could not open the folder', 'Tidak dapat membuka folder'), e.message || String(e)));
  }

  // ---------------------------------------------------------------- toasts
  let toastBox = null;
  function toast(type, title, text, ms) {
    if (!toastBox || !toastBox.isConnected) { toastBox = h('div.toasts', { role: 'status', 'aria-live': 'polite' }); document.body.appendChild(toastBox); }
    const ic = { success: 'checkCircle', error: 'xCircle', warn: 'alert', info: 'info', achievement: 'trophy' }[type] || 'info';
    const close = h('button.btn.ghost.sm.icon-only', { type: 'button', 'aria-label': L('Close', 'Tutup'), title: L('Close', 'Tutup') }, icon('x', 'sm'));
    const el = h('div.toast.' + type, icon(ic), h('div.tx', h('div.t1', title), text ? h('div.t2', text) : null), close);
    const remove = () => { if (!el.isConnected) return; el.classList.add('leaving'); setTimeout(() => el.remove(), 170); };
    close.addEventListener('click', remove);
    toastBox.appendChild(el);
    while (toastBox.children.length > 4) toastBox.firstChild.remove();
    setTimeout(remove, ms || (type === 'error' ? 9000 : type === 'achievement' ? 8000 : 4500));
    return remove;
  }
  function errorText(e) {
    if (!e) return L('Something went wrong', 'Terjadi kesalahan');
    let t = e.message || String(e);
    if (e.help && e.help.hint && !t.includes(e.help.hint)) t += ' — ' + e.help.hint;
    return t;
  }
  function showError(e, title) {
    if (e && e.name === 'AbortError') return;
    toast('error', title || L('Failed', 'Gagal'), errorText(e));
  }

  // ---------------------------------------------------------------- buttons & actions
  function busy(btn, on) {
    if (!btn) return;
    if (on) {
      if (btn.classList.contains('busy')) return;
      btn.classList.add('busy');
      btn.setAttribute('aria-busy', 'true');
      const first = btn.querySelector('svg.icon');
      if (first) { first.dataset.hidden = '1'; first.style.display = 'none'; }
      btn.insertBefore(spinner('sm'), btn.firstChild).dataset.spinner = '1';
    } else {
      btn.classList.remove('busy');
      btn.removeAttribute('aria-busy');
      const sp = btn.querySelector('[data-spinner]');
      if (sp) sp.remove();
      const hidden = btn.querySelector('svg[data-hidden]');
      if (hidden) { hidden.style.display = ''; delete hidden.dataset.hidden; }
    }
  }
  /** Runs fn with the button busy; shows the result message or the error.
      Resolves to {ok, data, error}. */
  async function act(btn, fn, okMsg, errTitle) {
    busy(btn, true);
    try {
      const data = await fn();
      const msg = okMsg === undefined ? data && data.message : okMsg;
      if (msg) toast('success', msg);
      return { ok: true, data };
    } catch (e) {
      showError(e, errTitle);
      return { ok: false, error: e };
    } finally {
      busy(btn, false);
    }
  }
  function button(label, opts) {
    opts = opts || {};
    const cls = 'button.btn' + (opts.kind ? '.' + opts.kind.split(' ').join('.') : '') + (opts.size ? '.' + opts.size : '') + (opts.block ? '.block' : '') + (!label ? '.icon-only' : '');
    return h(cls, { type: 'button', title: opts.title || (!label ? opts.aria : null), 'aria-label': !label ? opts.aria || opts.title : null, disabled: opts.disabled, onclick: opts.onClick },
      opts.icon ? icon(opts.icon, opts.size === 'sm' ? 'sm' : '') : null, label ? h('span.label', label) : null);
  }

  // ---------------------------------------------------------------- dialogs
  let modalSeq = 0;
  function modal(opt) {
    const prevFocus = document.activeElement;
    const titleId = 'mdl-title-' + (++modalSeq);
    const back = h('div.modal-back');
    const box = h('div.modal' + (opt.wide ? '.wide' : ''), { role: 'dialog', 'aria-modal': 'true', 'aria-labelledby': titleId });
    const close = (v) => {
      back.remove();
      document.removeEventListener('keydown', onKey, true);
      if (prevFocus && prevFocus.focus) prevFocus.focus();
      if (opt.onClose) opt.onClose(v);
    };
    const onKey = (e) => {
      if (e.key === 'Escape' && opt.dismissable !== false) { e.stopPropagation(); close(undefined); }
      if (e.key === 'Tab') {
        const f = [...box.querySelectorAll('button, input, select, textarea, [tabindex]:not([tabindex="-1"])')].filter((x) => !x.disabled && x.offsetParent !== null);
        if (!f.length) return;
        if (e.shiftKey && document.activeElement === f[0]) { e.preventDefault(); f[f.length - 1].focus(); }
        else if (!e.shiftKey && document.activeElement === f[f.length - 1]) { e.preventDefault(); f[0].focus(); }
      }
    };
    const head = h('div.modal-head',
      opt.icon ? h('div.icon-box' + (opt.danger ? '.danger' : ''), icon(opt.icon)) : null,
      h('div.grow', h('div.modal-title', { id: titleId }, opt.title || ''), opt.subtitle ? h('div.muted.small', opt.subtitle) : null));
    const body = h('div.modal-body');
    if (opt.body) append(body, [opt.body]);
    const foot = h('div.modal-foot');
    box.append(head, body, foot);
    back.appendChild(box);
    back.addEventListener('mousedown', (e) => { if (e.target === back && opt.dismissable !== false) close(undefined); });
    document.body.appendChild(back);
    document.addEventListener('keydown', onKey, true);
    const api_ = { el: box, body, foot, close };
    for (const a of opt.actions || []) {
      const b = button(a.label, { kind: a.kind, icon: a.icon });
      b.addEventListener('click', async () => {
        if (a.onClick) {
          const r = await a.onClick(b, api_);
          if (r === false) return;
        }
        close(a.value);
      });
      foot.appendChild(b);
    }
    setTimeout(() => {
      const f = box.querySelector('input:not([type=hidden]), textarea, select') || foot.querySelector('.btn.primary, .btn.solid') || foot.querySelector('.btn');
      if (f) f.focus();
    }, 20);
    return api_;
  }
  function confirmDialog(opt) {
    return new Promise((resolve) => {
      const body = [];
      for (const p of [].concat(opt.text || [])) body.push(typeof p === 'string' ? h('p', p) : p);
      modal({
        title: opt.title, icon: opt.icon || (opt.danger ? 'alert' : 'help'), danger: opt.danger, body,
        actions: [
          { label: opt.cancelText || L('Cancel', 'Batal'), value: false },
          { label: opt.okText || L('Continue', 'Lanjutkan'), kind: opt.danger ? 'danger solid' : 'primary', value: true },
        ],
        onClose: (v) => resolve(v === true),
      });
    });
  }
  function promptDialog(opt) {
    return new Promise((resolve) => {
      const input = h(opt.multiline ? 'textarea' : 'input', { type: opt.type || 'text', value: opt.value || '', placeholder: opt.placeholder || '', maxlength: opt.maxlength, rows: opt.multiline ? 3 : null, autocomplete: 'off', inputmode: opt.inputmode });
      const err = h('div.err-text', { hidden: true });
      const body = h('div.form', opt.text ? h('p', opt.text) : null, h('div.field', opt.label ? h('label', opt.label) : null, input, opt.hint ? h('div.hint', opt.hint) : null, err));
      let result = null;
      const m = modal({
        title: opt.title, icon: opt.icon || 'edit', body,
        actions: [
          { label: L('Cancel', 'Batal'), value: null },
          {
            label: opt.okText || L('Save', 'Simpan'), kind: 'primary', onClick: () => {
              const v = input.value.trim();
              const msg = opt.validate ? opt.validate(v) : '';
              if (msg) { err.textContent = msg; err.hidden = false; input.focus(); return false; }
              result = v;
              return true;
            },
          },
        ],
        onClose: () => resolve(result),
      });
      input.addEventListener('keydown', (e) => { if (e.key === 'Enter' && !opt.multiline) { e.preventDefault(); m.foot.querySelector('.btn.primary').click(); } });
    });
  }

  // ---------------------------------------------------------------- small UI helpers
  function meter(pct, level, opts) {
    opts = opts || {};
    const p = Math.max(0, Math.min(100, pct || 0));
    const cls = level === 'critical' || level === 'exceeded' || level === 'crit' ? 'crit' : level === 'warn' ? 'warn' : level === 'good' ? 'good' : '';
    const el = h('div.meter' + (cls ? '.' + cls : '') + (opts.lg ? '.lg' : ''), { role: 'meter', 'aria-valuemin': 0, 'aria-valuemax': 100, 'aria-valuenow': Math.round(p), 'aria-label': opts.label || '' },
      h('span', { style: { width: p + '%' } }));
    if (opts.mark != null) el.appendChild(h('i.mark', { style: { left: Math.max(0, Math.min(100, opts.mark)) + '%' }, title: opts.markTitle || '' }));
    return el;
  }
  function bars(n, lg) {
    const el = h('span.bars' + (lg ? '.lg' : ''), { role: 'img', 'aria-label': L(`Signal ${n || 0} of 5 bars`, `Sinyal ${n || 0} dari 5 bar`) });
    for (let i = 1; i <= 5; i++) el.appendChild(h('i' + (i <= (n || 0) ? '.on' : '')));
    return el;
  }
  function pill(level, text, lg) { return h('span.pill.' + (level || 'idle') + (lg ? '.lg' : ''), h('span.dot'), text); }
  function statusIcon(status) {
    const map = {
      ok: ['checkCircle', 'st-ok', 'OK'], info: ['info', 'st-info', 'Info'], warn: ['alert', 'st-warn', L('Attention', 'Perhatian')],
      fail: ['xCircle', 'st-fail', L('Failed', 'Gagal')], error: ['xCircle', 'st-fail', L('Error', 'Galat')],
    };
    const m = map[status] || map.info;
    return h('span.st.' + m[1], { title: m[2] }, icon(m[0]));
  }
  function kv(pairs, cls) {
    const dl = h('dl.kv' + (cls ? '.' + cls : ''));
    for (const p of pairs) {
      if (!p || p[1] == null || p[1] === '') continue;
      dl.append(h('dt', p[0]), h('dd', p[1]));
    }
    return dl;
  }
  function card(opt, ...body) {
    const head = opt.title ? h('div.card-head',
      opt.icon ? h('span.icon-box', icon(opt.icon)) : null,
      h('div.grow', h('div.card-title', opt.title), opt.sub ? h('div.card-sub', opt.sub) : null),
      opt.actions ? h('div.row', opt.actions) : null) : null;
    return h('section.card' + (opt.cls ? '.' + opt.cls : ''), { id: opt.id || null, 'aria-label': opt.title || null }, head, body);
  }
  function switchRow(label, desc, checked, onChange, opts) {
    opts = opts || {};
    const input = h('input', { type: 'checkbox', checked: !!checked, disabled: opts.disabled, 'aria-label': label });
    if (onChange) input.addEventListener('change', () => onChange(input.checked, input));
    const row = h('label.switch-row', h('div.txt', h('div.t1', label), desc ? h('div.t2', desc) : null), h('span.switch', input, h('span.track')));
    row.input = input;
    return row;
  }
  function field(label, control, hint) {
    const id = control.id || 'f' + Math.random().toString(36).slice(2, 9);
    control.id = id;
    return h('div.field', h('label', { for: id }, label), control, hint ? h('div.hint', hint) : null);
  }
  function select(options, value, attrs) {
    const el = h('select', attrs || {});
    for (const o of options) {
      const [v, t] = Array.isArray(o) ? o : [o, o];
      el.appendChild(h('option', { value: v, selected: String(v) === String(value) }, t));
    }
    return el;
  }
  function seg(options, value, onChange, aria) {
    const el = h('div.seg', { role: 'group', 'aria-label': aria || '' });
    const set = (v) => { for (const b of el.children) b.setAttribute('aria-pressed', String(b.dataset.v === String(v))); };
    for (const [v, t] of options) {
      const b = h('button', { type: 'button', dataset: { v: String(v) }, 'aria-pressed': String(String(v) === String(value)) }, t);
      b.addEventListener('click', () => { set(v); onChange(v); });
      el.appendChild(b);
    }
    el.setValue = set;
    return el;
  }
  function tabs(items, value, onChange) {
    const el = h('div.tabs', { role: 'tablist' });
    const set = (v) => { for (const b of el.children) b.setAttribute('aria-selected', String(b.dataset.v === v)); };
    for (const it of items) {
      const b = h('button', { type: 'button', role: 'tab', dataset: { v: it.id }, 'aria-selected': String(it.id === value) }, it.icon ? icon(it.icon, 'sm') : null, it.label, it.badge ? h('span.badge', String(it.badge)) : null);
      b.addEventListener('click', () => { set(it.id); onChange(it.id); });
      el.appendChild(b);
    }
    el.setValue = set;
    return el;
  }
  /** Empty state that still teaches: what is missing, why, and what to do
      (opts.sub, opts.actions), so no box is left blank. */
  function empty(text, ic, opts) {
    opts = opts || {};
    return h('div.empty', ic ? h('div.empty-ic', { 'aria-hidden': 'true' }, icon(ic, 'lg')) : null, h('div.empty-t', text),
      opts.sub ? h('div.empty-s', opts.sub) : null, opts.actions ? h('div.row.wrap.empty-a', opts.actions) : null);
  }
  /** One panel in place of a zone's cards while they cannot work (e.g. no
      modem): what unlocks it and what the zone holds, instead of the same
      "not available" line on every card. */
  function zoneLock(o) {
    return h('section.zone-lock', { role: 'status' },
      h('div.zl-art', { 'aria-hidden': 'true' }, h('i.zl-ring'), h('i.zl-ring.r2'), h('span.zl-ic', icon(o.icon || 'lock', 'lg')), h('span.zl-badge', icon('lock', 'sm'))),
      h('div.zl-body',
        h('div.zl-kicker', L('Zone locked', 'Zona terkunci')),
        h('div.zl-title', o.title),
        o.text ? h('p.zl-text', o.text) : null,
        o.modules && o.modules.length ? h('ul.zl-mods', { 'aria-label': L('Unlocks', 'Yang terbuka') }, o.modules.map(([ic, t]) => h('li', icon(ic, 'sm'), h('span', t)))) : null,
        o.actions && o.actions.length ? h('div.row.wrap.zl-acts', o.actions) : null));
  }
  function copyText(text, label) {
    const done = () => toast('success', L((label || 'Text') + ' copied', (label || 'Teks') + ' disalin'));
    if (navigator.clipboard && navigator.clipboard.writeText) navigator.clipboard.writeText(text).then(done, () => fallback());
    else fallback();
    function fallback() {
      const ta = h('textarea', { style: 'position:fixed;opacity:0' }, text);
      document.body.appendChild(ta); ta.select();
      try { document.execCommand('copy'); done(); } catch (e) { toast('error', L('Could not copy', 'Tidak dapat menyalin')); }
      ta.remove();
    }
  }
  /** Masked identifier with reveal & copy controls (masker: how to hide it). */
  function secretValue(value, label, masker) {
    if (!value) return h('span.muted', '–');
    const hide = masker || fmt.mask;
    let shown = false;
    const txt = h('span.mono', hide(value));
    const eye = button('', { kind: 'ghost', size: 'sm', icon: 'eye', aria: L('Show ', 'Tampilkan ') + label });
    eye.addEventListener('click', () => {
      shown = !shown;
      txt.textContent = shown ? value : hide(value);
      put(eye, icon(shown ? 'eyeOff' : 'eye', 'sm'));
      eye.setAttribute('aria-label', (shown ? L('Hide ', 'Sembunyikan ') : L('Show ', 'Tampilkan ')) + label);
    });
    const cp = button('', { kind: 'ghost', size: 'sm', icon: 'copy', aria: L('Copy ', 'Salin ') + label, onClick: () => copyText(value, label) });
    return h('span.row', { style: 'gap:2px' }, txt, eye, cp);
  }
  /** Radial progress ring (SVG) used by the HUD. */
  function ring(pct, opts) {
    opts = opts || {};
    const size = opts.size || 120, stroke = opts.stroke || 10, r = (size - stroke) / 2, c = 2 * Math.PI * r;
    const p = Math.max(0, Math.min(100, pct || 0));
    const el = svg('svg.ring' + (opts.cls ? '.' + opts.cls : ''), { viewBox: `0 0 ${size} ${size}`, width: size, height: size, role: 'img', 'aria-label': opts.label || Math.round(p) + '%' },
      svg('circle.ring-track', { cx: size / 2, cy: size / 2, r, 'stroke-width': stroke }),
      svg('circle.ring-value', { cx: size / 2, cy: size / 2, r, 'stroke-width': stroke, 'stroke-dasharray': `${(c * p) / 100} ${c}`, transform: `rotate(-90 ${size / 2} ${size / 2})` }));
    return el;
  }

  // ---------------------------------------------------------------- domain helpers
  const BUSY_STATES = ['starting', 'initializing', 'connecting', 'disconnecting', 'recovering', 'maintenance'];
  /** Short state names for the top bar (the full text is its tooltip). */
  const SHORT_STATE = {
    starting: ['Starting', 'Memulai'], initializing: ['Preparing', 'Menyiapkan'],
    connecting: ['Connecting', 'Menghubungkan'], disconnecting: ['Disconnecting', 'Memutuskan'],
    recovering: ['Recovering', 'Memulihkan'], maintenance: ['Maintenance', 'Pemeliharaan'],
    no_device: ['No modem', 'Tanpa modem'], driver: ['Driver issue', 'Masalah driver'],
    port_busy: ['Port in use', 'Port dipakai'], port_error: ['Port error', 'Port gagal'],
    sim_error: ['SIM problem', 'Masalah SIM'], blocked: ['Data limit', 'Batas kuota'],
  };
  function stateInfo(s) {
    if (!s) return { level: 'idle', label: L('Loading…', 'Memuat…'), short: L('Loading', 'Memuat') };
    const st = s.state;
    if (st === 'connected') {
      if (s.net && s.net.lastCheck && toDate(s.net.lastCheck) && !s.net.internet) return { level: 'warn', label: L('Connected, internet not available yet', 'Terhubung, internet belum tersedia'), short: L('No internet', 'Tanpa internet') };
      return { level: 'good', label: L('Connected', 'Terhubung'), short: L('Connected', 'Terhubung') };
    }
    const short = SHORT_STATE[st] ? L(SHORT_STATE[st][0], SHORT_STATE[st][1]) : s.stateText || st;
    if (BUSY_STATES.includes(st)) return { level: 'busy', label: s.progress || s.stateText, short };
    if (st === 'disconnected') return { level: 'idle', label: s.stateText || L('Not connected', 'Tidak terhubung'), short: L('Disconnected', 'Terputus') };
    return { level: 'crit', label: s.stateText || st, short };
  }
  function canConnect(s) { return s && ['disconnected', 'blocked'].includes(s.state); }
  function canDisconnect(s) { return s && ['connected', 'connecting', 'recovering'].includes(s.state); }
  async function toggleConnection(btn) {
    const s = store.snap;
    if (canDisconnect(s)) {
      return act(btn, () => post('/api/disconnect'));
    }
    if (s && s.state === 'blocked') {
      const ok = await confirmDialog({
        title: L('Data limit reached', 'Kuota mencapai batas'),
        text: [L('The connection is blocked because the data limit was reached. Stay connected for the rest of this cycle?', 'Koneksi diblokir karena batas paket data tercapai. Lanjutkan tetap tersambung untuk sisa siklus ini?')],
        okText: L('Stay connected', 'Lanjutkan tersambung'), icon: 'usage',
      });
      if (!ok) return { ok: false };
      const r = await act(btn, () => post('/api/usage/override'));
      if (!r.ok) return r;
    }
    return act(btn, () => post('/api/connect'));
  }
  function qualityWord(score) {
    if (score == null) return '–';
    return score >= 75 ? L('Excellent', 'Sangat baik') : score >= 55 ? L('Good', 'Baik') : score >= 35 ? L('Fair', 'Cukup') : score > 0 ? L('Weak', 'Lemah') : L('None', 'Tidak ada');
  }
  function metricLevel(kind, v) {
    if (v == null) return '';
    const t = { rsrp: [-80, -90, -100], rsrq: [-10, -15, -20], sinr: [20, 13, 0], rscp: [-75, -85, -100], ecno: [-6, -10, -14] }[kind];
    if (!t) return '';
    return v >= t[0] ? L('Excellent', 'Sangat baik') : v >= t[1] ? L('Good', 'Baik') : v >= t[2] ? L('Fair', 'Cukup') : L('Weak', 'Lemah');
  }
  /** Slot kinds and line forms, as identified by the service. */
  function slotKindLabel(kind) {
    switch (kind) {
      case 'card': return L('SIM card', 'Kartu SIM');
      case 'esim_card': return L('SIM card · eSIM card (eUICC)', 'Kartu SIM · kartu eSIM (eUICC)');
      case 'esim_chip': return L('eSIM · built-in chip', 'eSIM · chip tertanam');
      case 'empty': return L('no card', 'tidak ada kartu');
      default: return L('not checked yet', 'belum diperiksa');
    }
  }
  function formLabel(form) {
    return form === 'physical' ? L('physical SIM', 'SIM fisik') : form === 'esim' ? L('eSIM (digital profile)', 'eSIM (profil digital)') : L('unknown', 'tidak diketahui');
  }
  const EVENT_ICONS = { state: 'dot', connect: 'power', disconnect: 'power', sms: 'sms', ussd: 'hash', quota: 'usage', recovery: 'rotate', signal: 'signal', temperature: 'thermometer', sim: 'sim', esim: 'sim', driver: 'cpu', info: 'info', speedtest: 'zap', config: 'settings', ai: 'ai', achievement: 'trophy', schedule: 'calendar' };
  const LEVEL_CLASS = { success: 'good', warn: 'warn', error: 'crit', info: 'info' };
  function eventItem(ev) {
    return h('div.list-item',
      h('span.li-icon.' + (LEVEL_CLASS[ev.level] || 'info'), icon(EVENT_ICONS[ev.type] || 'info', 'sm')),
      h('div.li-body', h('div.li-title', ev.title || ev.type), ev.message ? h('div.li-text', ev.message) : null),
      h('span.li-time', { title: fmt.day(ev.time) + ' ' + fmt.time(ev.time, true) }, fmt.rel(ev.time)));
  }

  // ---------------------------------------------------------------- live connection (SSE)
  let es = null, lastMsg = 0, offlineSince = 0, watchdog = null, overlay = null, pingTimer = null;
  function setOnline(on) {
    if (store.online === on) return;
    store.online = on;
    if (on) { offlineSince = 0; hideOverlay(); }
    else offlineSince = offlineSince || Date.now();
    bus.emit('online', on);
  }
  function connectLive() {
    if (es) es.close();
    es = new EventSource('/api/events?token=' + encodeURIComponent(token));
    const touch = () => { lastMsg = Date.now(); setOnline(true); };
    es.addEventListener('hello', touch);
    es.addEventListener('snapshot', (e) => {
      touch();
      try { store.snap = JSON.parse(e.data); } catch (err) { return; }
      bus.emit('snap', store.snap);
    });
    es.addEventListener('event', (e) => {
      touch();
      let ev;
      try { ev = JSON.parse(e.data); } catch (err) { return; }
      store.events.unshift(ev);
      if (store.events.length > 300) store.events.length = 300;
      bus.emit('event', ev);
      if (ev.type === 'config') reloadConfig();
      if (ev.type === 'achievement') {
        bus.emit('achievement', ev);
        xpFloat(ev.data && ev.data.xp);
        loadAch();
        if (document.visibilityState === 'visible') toast('achievement', ev.title, ev.message);
        return;
      }
      if (ev.notify && document.visibilityState === 'visible' && (ev.level === 'error' || ev.level === 'warn' || ev.type === 'sms')) {
        toast(ev.level === 'error' ? 'error' : ev.level === 'warn' ? 'warn' : ev.level === 'success' ? 'success' : 'info', ev.title, ev.message);
      }
    });
    es.addEventListener('insights', (e) => {
      touch();
      try { store.insights = JSON.parse(e.data) || []; } catch (err) { return; }
      bus.emit('insights', store.insights);
    });
    es.addEventListener('message', touch);
    es.onopen = touch;
    es.onerror = () => {
      if (es.readyState === EventSource.CLOSED) setTimeout(() => recover(), 1500);
    };
    if (!watchdog) {
      watchdog = setInterval(() => {
        const silent = Date.now() - lastMsg;
        if (silent > 30000) { setOnline(false); recover(); }
        if (!store.online && offlineSince && Date.now() - offlineSince > 3500) showOverlay();
      }, 2500);
    }
  }
  let recovering = false;
  async function recover() {
    if (recovering) return;
    recovering = true;
    try {
      setOnline(false);
      const r = await fetch('/api/ping', { cache: 'no-store' }).then((x) => x.json()).catch(() => null);
      if (r && r.ok) {
        lastMsg = Date.now();
        connectLive();
        refreshAll();
        return;
      }
      if (native.has('fm350_reconnect')) {
        const res = await native.call('fm350_reconnect').catch(() => null);
        if (res && res.ok && !res.changed) { lastMsg = Date.now(); connectLive(); refreshAll(); }
      }
    } finally {
      recovering = false;
    }
  }
  function showOverlay() {
    if (overlay || !document.body) return;
    const status = h('div.muted.small', L('Reconnecting automatically…', 'Menghubungkan ulang secara otomatis…'));
    const startBtn = native.has('fm350_startService') ? button(L('Start the service', 'Mulai layanan'), {
      kind: 'primary', icon: 'play', onClick: async (e) => {
        const b = e.currentTarget;
        busy(b, true);
        try { await native.call('fm350_startService'); status.textContent = L('The service is starting…', 'Layanan sedang dimulai…'); } catch (err) { status.textContent = errorText(err); }
        setTimeout(() => busy(b, false), 4000);
      },
    }) : null;
    const retry = button(L('Try again', 'Coba lagi'), { icon: 'refresh', onClick: () => recover() });
    overlay = h('div.overlay-screen', { role: 'alertdialog', 'aria-live': 'assertive' },
      h('div.overlay-card',
        h('span.ai-orb.lg', icon('power', 'lg')),
        h('div', { style: 'font-weight:650;font-size:17px' }, L('The app service is not responding', 'Layanan aplikasi tidak merespons')),
        h('div.muted', L('The dashboard lost contact with the Windows service that manages the modem. It usually recovers by itself within seconds (for example after an update or when the computer wakes up).',
          'Dasbor kehilangan kontak dengan layanan Windows yang mengelola modem. Biasanya pulih sendiri dalam beberapa detik (misalnya setelah pembaruan atau komputer bangun dari tidur).')),
        status,
        h('div.row', startBtn, retry)));
    document.body.appendChild(overlay);
    clearInterval(pingTimer);
    pingTimer = setInterval(recover, 4000);
  }
  function hideOverlay() {
    clearInterval(pingTimer);
    pingTimer = null;
    if (overlay) { overlay.remove(); overlay = null; }
  }

  let cfgTimer = null;
  function reloadConfig() {
    clearTimeout(cfgTimer);
    cfgTimer = setTimeout(async () => {
      try { setConfig(await api('/api/config')); } catch (e) { /* offline */ }
    }, 300);
  }
  function setConfig(c) {
    store.config = c;
    applyTheme(c && c.theme);
    // the language can also change from Smart AI or another window
    if (c && c.language && c.language !== LANG && Date.now() - langChangedAt > 4000) setLang(c.language);
    bus.emit('config', c);
  }
  async function refreshAll() {
    const [snap, cfg, ais] = await Promise.allSettled([api('/api/state'), api('/api/config'), api('/api/ai/status')]);
    if (snap.status === 'fulfilled') { store.snap = snap.value; bus.emit('snap', store.snap); }
    if (cfg.status === 'fulfilled') setConfig(cfg.value);
    if (ais.status === 'fulfilled') { store.aiStatus = ais.value; bus.emit('aiStatus', ais.value); }
  }
  async function refreshAIStatus() {
    try { store.aiStatus = await api('/api/ai/status'); bus.emit('aiStatus', store.aiStatus); } catch (e) { /* ignore */ }
  }
  /** Saves a configuration patch; resolves to the new configuration or null. */
  async function saveConfig(patch, btn, okMsg) {
    const r = await act(btn, () => post('/api/config', patch), okMsg === undefined ? L('Settings saved', 'Pengaturan disimpan') : okMsg, L('Settings not saved', 'Pengaturan tidak disimpan'));
    if (r.ok) { setConfig(r.data); if (patch.ai || patch.language) refreshAIStatus(); return r.data; }
    return null;
  }
  /** The user picked a language. It is saved first (the service switches its
      own texts before it answers), then the interface is rebuilt. */
  async function chooseLang(l) {
    l = l === 'id' ? 'id' : 'en';
    langChangedAt = Date.now();
    if (store.config && store.config.language !== l) {
      try { store.config = await post('/api/config', { language: l }); } catch (e) { showError(e, L('Language not saved', 'Bahasa tidak disimpan')); }
    }
    setLang(l, { user: true });
  }
  function applyTheme(t) {
    const el = document.documentElement;
    if (t === 'light' || t === 'dark') el.setAttribute('data-theme', t);
    else el.removeAttribute('data-theme');
    try { localStorage.setItem('fm350.theme', t || 'system'); } catch (e) { /* ignore */ }
  }

  // ---------------------------------------------------------------- router & shell
  const pages = {};
  /** The zones (tabs). Every page is a zone of the game: a short description
      says what it teaches, "learn" opens the Smart AI question about it and
      "group" names the medals that measure the zone's mastery. */
  function navItems() {
    return [
      { id: 'home', label: L('Dashboard', 'Dasbor'), icon: 'home', learn: 'conn.status', group: 'connection',
        desc: L('The mission: activate the modem stage by stage while Smart AI explains every automatic setting.',
          'Misi: aktifkan modem tahap demi tahap sementara Smart AI menjelaskan setiap setelan otomatis.') },
      { id: 'ai', label: 'Smart AI', icon: 'ai', cls: 'ai-link', group: 'ai',
        desc: L('Ask with buttons: every answer explains your modem in plain words and unlocks new topics. Discover them all to earn XP.',
          'Bertanya lewat tombol: setiap jawaban menjelaskan modem dengan bahasa sederhana dan membuka topik baru. Jelajahi semuanya untuk meraih XP.') },
      { id: 'signal', label: L('Signal', 'Sinyal'), icon: 'signal', learn: 'sig.explain', group: 'signal',
        desc: L('Watch RSRP, RSRQ and SINR live and learn what they mean. Find the best spot for the modem and see the cells it uses.',
          'Pantau RSRP, RSRQ dan SINR secara langsung dan pelajari artinya. Temukan posisi terbaik modem dan lihat sel yang dipakainya.') },
      { id: 'usage', label: L('Data', 'Kuota'), icon: 'usage', learn: 'data.usage', group: 'data',
        desc: L('Track your data plan day by day, see the forecast and set a limit so the quota never runs out by surprise.',
          'Lacak paket data hari demi hari, lihat perkiraannya, dan pasang batas agar kuota tidak habis tiba-tiba.') },
      { id: 'sms', label: 'SMS', icon: 'sms', learn: 'msg', group: 'messages', badge: (s) => s && s.unreadSms,
        desc: L("Read and send SMS, and check your balance or packages with the operator's codes (USSD).",
          'Baca dan kirim SMS, serta cek pulsa atau paket dengan kode operator (USSD).') },
      { id: 'sim', label: 'SIM & eSIM', icon: 'sim', learn: 'sim', group: 'sim',
        desc: L('Choose the SIM slot, unlock the PIN and manage eSIM profiles. Every switch is checked and rolled back if it fails.',
          'Pilih slot SIM, buka PIN, dan kelola profil eSIM. Setiap perpindahan diperiksa dan dikembalikan bila gagal.') },
      { id: 'stats', label: L('Stats', 'Statistik'), icon: 'stats', learn: 'speed', group: 'speed',
        desc: L('Speed tests, connection history and long-term charts: the scoreboard of your connection.',
          'Uji kecepatan, riwayat koneksi dan grafik jangka panjang: rapor koneksi Anda.') },
      { id: 'achievements', label: L('Achievements', 'Pencapaian'), icon: 'trophy', learn: 'ach.next',
        desc: L('Your level, rank and medals. Using features and learning topics earns XP; some medals stay secret until you find them.',
          'Level, pangkat dan medali Anda. Memakai fitur dan mempelajari topik memberi XP; beberapa medali tetap rahasia sampai ditemukan.') },
      { id: 'diagnostics', label: L('Diagnostics', 'Diagnostik'), icon: 'diagnostics', learn: 'fix', group: 'care',
        desc: L('Run a check-up, read everything the modem reports and fix problems step by step.',
          'Jalankan pemeriksaan, baca semua yang dilaporkan modem, dan perbaiki masalah langkah demi langkah.') },
      { id: 'settings', label: L('Settings', 'Pengaturan'), icon: 'settings', learn: 'app', group: 'care',
        desc: L('Connection & APN, Windows network, recovery, notifications, schedules, Smart AI, graphics and more.',
          'Koneksi & APN, jaringan Windows, pemulihan, notifikasi, jadwal, Smart AI, grafis, dan lainnya.') },
    ];
  }
  /** The zone header above every page but the mission screen: zone number,
      what the zone teaches, its mastery and the Smart AI lesson. The page
      name itself is on the active tab, so it is only read to screen readers. */
  function zoneHead(pid, def) {
    const items = navItems();
    const i = items.findIndex((it) => it.id === pid);
    const it = items[i] || {};
    const mastery = h('a.zone-mastery', { href: '#/achievements', hidden: true });
    shell.mastery = mastery;
    shell.masteryGroup = it.group || null;
    renderMastery();
    return h('header.zone',
      h('span.zone-stripes', { 'aria-hidden': 'true' }),
      h('div.zone-icon', { 'aria-hidden': 'true' }, icon(it.icon || 'dot', 'lg')),
      h('div.zone-text',
        h('h1.sr-only', pageTitle(def)),
        h('div.zone-kicker', L('Zone ', 'Zona ') + String(i + 1).padStart(2, '0') + ' / ' + String(items.length).padStart(2, '0')),
        it.desc ? h('p.zone-desc', it.desc) : null),
      h('div.zone-side', mastery,
        it.learn ? button(L('Learn with Smart AI', 'Belajar dengan Smart AI'), { kind: 'learn', size: 'sm', icon: 'book', onClick: () => askAI(it.learn) }) : null));
  }
  /** Mastery of the current zone: how many of its medals are earned. */
  function renderMastery() {
    const el = shell.mastery, g = shell.masteryGroup;
    if (!el) return;
    const list = store.ach && store.ach.achievements;
    const mine = g && list ? list.filter((a) => a.group === g) : [];
    if (!mine.length) { el.hidden = true; return; }
    const got = mine.filter((a) => a.unlocked).length;
    el.hidden = false;
    el.classList.toggle('full', got === mine.length);
    put(el, h('span.zm-label', L('Mastery', 'Penguasaan')), h('span.zm-bar', h('i', { style: { width: ((got / mine.length) * 100).toFixed(0) + '%' } })), h('b.zm-num', got + '/' + mine.length));
    el.title = L(`${got} of ${mine.length} medals of this zone earned`, `${got} dari ${mine.length} medali zona ini diraih`);
    el.setAttribute('aria-label', el.title);
  }
  /** The recent event log (the service renders it in the active language). */
  function loadEvents() {
    api('/api/events/recent?n=100').then((list) => { if (Array.isArray(list)) { store.events = list.slice().reverse(); bus.emit('events', store.events); } }).catch(() => {});
  }
  async function loadAch() {
    try {
      store.ach = await api('/api/achievements');
      renderMastery();
      bus.emit('ach', store.ach);
    } catch (e) { /* offline: keep the last copy */ }
  }

  const shell = {};
  let current = null;

  function page(id, def) { pages[id] = def; }
  function pageTitle(def) { return typeof def.title === 'function' ? def.title() : def.title; }
  function parseHash() {
    const raw = location.hash.replace(/^#\/?/, '');
    const q = raw.indexOf('?');
    const path = q >= 0 ? raw.slice(0, q) : raw;
    return { id: (path || 'home').replace(/\/+$/, ''), params: new URLSearchParams(q >= 0 ? raw.slice(q + 1) : '') };
  }
  function go(id, params) {
    const qs = params ? '?' + new URLSearchParams(params).toString() : '';
    const target = '#/' + id + qs;
    if (location.hash === target) route(true); else location.hash = target;
  }
  function route(force) {
    const { id, params } = parseHash();
    const pid = pages[id] ? id : 'home';
    const def = pages[pid];
    if (!def) return;
    if (current && current.id === pid && !force) {
      if (def.params) def.params(params, current.ctx);
      return;
    }
    if (current) destroyCurrent();
    setMenu(false);
    const el = h('div.page.page-' + pid);
    shell.root.dataset.page = pid;
    shell.mastery = null;
    // the mission screen shows every problem in its own stages, so the
    // banners would only repeat them there
    put(shell.content, pid === 'home' ? null : shell.banners, def.noZone ? null : zoneHead(pid, def), el);
    shell.content.scrollTop = 0;
    const offs = [];
    const ctx = {
      id: pid, el, params, alive: true,
      on(type, fn) { const off = bus.on(type, fn); offs.push(off); return off; },
      every(ms, fn) { const t = setInterval(() => { if (ctx.alive) fn(); }, ms); offs.push(() => clearInterval(t)); return t; },
      later(ms, fn) { const t = setTimeout(() => { if (ctx.alive) fn(); }, ms); offs.push(() => clearTimeout(t)); return t; },
      onDestroy(fn) { offs.push(fn); },
    };
    current = { id: pid, def, ctx, offs };
    document.title = pageTitle(def) + ' — Dashboard Fibocom FM350 GL';
    for (const a of shell.tabs.querySelectorAll('a[data-page]')) {
      if (a.dataset.page === pid) a.setAttribute('aria-current', 'page'); else a.removeAttribute('aria-current');
    }
    layoutTabs();
    bannerKey = null;
    renderBanners(store.snap);
    // the drawer is redundant on the Smart AI page
    if (pid === 'ai') setDrawer(false, true);
    else if (drawerWanted) setDrawer(true, true);
    try { def.mount(el, ctx); } catch (e) { console.error(e); el.appendChild(card({ title: L('The page could not be loaded', 'Halaman gagal dimuat') }, h('p.muted', String(e && e.message || e)))); }
  }
  function destroyCurrent() {
    const c = current;
    current = null;
    c.ctx.alive = false;
    for (const off of c.offs) { try { off(); } catch (e) { /* ignore */ } }
    try { if (c.def.destroy) c.def.destroy(c.ctx); } catch (e) { console.error(e); }
  }

  let drawerWanted = false;
  function setDrawer(open, internal) {
    if (!internal) drawerWanted = open;
    const on = open && (!current || current.id !== 'ai');
    shell.root.classList.toggle('ai-open', on);
    shell.drawer.hidden = !on;
    shell.aiBtn.setAttribute('aria-pressed', String(on));
    if (on && App.chat) {
      if (App.chat.el.parentNode !== shell.drawerBody) shell.drawerBody.appendChild(App.chat.el);
      App.chat.setCompact(true);
      App.chat.scrollToEnd(true);
    }
    // the docked drawer narrows the stage: the tabs may need to fold
    requestAnimationFrame(layoutTabs);
  }
  function toggleDrawer() { setDrawer(!(shell.root.classList.contains('ai-open')), false); if (shell.root.classList.contains('ai-open') && App.chat) App.chat.focus(); }
  /** Opens Smart AI (drawer, or the page when already there) and asks one of
      its template questions (a question id such as "sig.now"). */
  function askAI(nodeId, opts) {
    if (!App.chat) return;
    if (!current || current.id !== 'ai') setDrawer(true, false);
    if (nodeId) App.chat.ask(nodeId, opts);
    else App.chat.focus();
  }

  // ---------------------------------------------------------------- zone tabs
  /* One row at every width (priority+): the zones show icon and name while
     they fit; then only the active zone keeps its name; then the last zones
     move into a "More" menu. A glass lens slides to the active zone. */
  function buildTabs() {
    const nav = h('nav.tabbar', { 'aria-label': L('Zones', 'Zona') });
    const track = h('div.tab-track');
    const lens = h('span.tab-lens', { 'aria-hidden': 'true' });
    // the lens slides inside a clipped rail, so its old position never counts
    // as overflow while the tabs are measured after a resize
    track.appendChild(h('span.tab-rail', { 'aria-hidden': 'true' }, lens));
    for (const it of navItems()) {
      const badge = it.badge ? h('span.badge', { hidden: true }) : null;
      const a = h('a.tab', { href: '#/' + it.id, dataset: { page: it.id }, class: it.cls || null, title: it.label + ' — ' + it.desc },
        icon(it.icon), h('span.label', it.label), badge);
      a._badge = badge;
      a._badgeFn = it.badge;
      a._item = it;
      track.appendChild(a);
    }
    const moreDot = h('span.more-dot', { hidden: true, 'aria-hidden': 'true' });
    const more = h('button.tab.tab-more', { type: 'button', hidden: true, 'aria-haspopup': 'menu', 'aria-expanded': 'false', title: L('More zones', 'Zona lainnya') },
      icon('list'), h('span.label', L('More', 'Lainnya')), moreDot);
    track.appendChild(more);
    const menu = h('div.more-menu', { role: 'menu', hidden: true, 'aria-label': L('More zones', 'Zona lainnya') });
    nav.append(track, menu);
    // on narrow windows the language and theme controls leave the HUD row
    // and wait at the bottom of this menu
    const qLang = seg([['en', 'EN'], ['id', 'ID']], LANG, (v) => { setMenu(false); chooseLang(v); }, L('Language', 'Bahasa'));
    qLang.classList.add('lang-seg');
    const qTheme = button('', { kind: 'ghost', size: 'sm', icon: 'moon', aria: L('Change theme', 'Ganti tema') });
    qTheme.addEventListener('click', cycleTheme);
    const quick = h('div.more-quick', h('span.mq-label', L('Language & theme', 'Bahasa & tema')), h('div.row', qLang, qTheme));
    more.addEventListener('click', (e) => { e.stopPropagation(); setMenu(menu.hidden, e.detail === 0); });
    menu.addEventListener('keydown', (e) => {
      const items = [...menu.querySelectorAll('a, button')];
      const i = items.indexOf(document.activeElement);
      if (e.key === 'ArrowDown') { e.preventDefault(); (items[i + 1] || items[0]).focus(); }
      if (e.key === 'ArrowUp') { e.preventDefault(); (items[i - 1] || items[items.length - 1]).focus(); }
      if (e.key === 'Escape') { e.stopPropagation(); setMenu(false); more.focus(); }
      if (e.key === 'Tab') setMenu(false);
    });
    Object.assign(shell, { tabs: nav, tabTrack: track, tabLens: lens, moreBtn: more, moreDot, moreMenu: menu, moreQuick: quick, themeBtn2: qTheme });
    if (shell.tabRO) shell.tabRO.disconnect();
    let pending = 0;
    shell.tabRO = new ResizeObserver(() => { cancelAnimationFrame(pending); pending = requestAnimationFrame(layoutTabs); });
    shell.tabRO.observe(nav);
    return nav;
  }
  const narrowHud = matchMedia('(max-width: 639px)');
  /** Fits the zone tabs into what the HUD row leaves free, always on one
      row: full labels, then icons only (the zone in view keeps its name),
      then the last zones fold into "More", and as a last resort the zone in
      view shows only its icon too. */
  function layoutTabs() {
    const track = shell.tabTrack;
    if (!track || !track.isConnected || !track.clientWidth) return;
    const tabs = [...track.querySelectorAll('a.tab')];
    const active = tabs.find((a) => a.getAttribute('aria-current') === 'page');
    const over = () => track.scrollWidth > track.clientWidth + 1;
    track.classList.remove('compact', 'tight');
    for (const a of tabs) a.hidden = false;
    shell.moreBtn.hidden = !narrowHud.matches; // it also holds language & theme there
    if (over()) track.classList.add('compact');
    const hidden = [];
    if (over()) {
      shell.moreBtn.hidden = false;
      for (let i = tabs.length - 1; i >= 0 && over(); i--) {
        if (tabs[i] === active) continue;
        tabs[i].hidden = true;
        hidden.unshift(tabs[i]);
      }
    }
    if (over()) track.classList.add('tight');
    shell.hiddenTabs = hidden;
    track.classList.toggle('folded', hidden.length > 0);
    renderMore();
    moveLens();
  }
  function moveLens() {
    const lens = shell.tabLens;
    if (!lens) return;
    const a = shell.tabTrack.querySelector('a.tab[aria-current="page"]:not([hidden])');
    lens.hidden = !a;
    if (!a) return;
    lens.style.width = a.offsetWidth + 'px';
    lens.style.transform = `translateX(${a.offsetLeft}px)`;
  }
  function renderMore() {
    const hidden = shell.hiddenTabs || [];
    const menu = shell.moreMenu;
    if (!menu) return;
    let unread = 0;
    put(menu, hidden.map((a) => {
      const it = a._item;
      const n = a._badge && !a._badge.hidden ? a._badge.textContent : '';
      if (n) unread++;
      const item = h('a.more-item', { href: '#/' + it.id, role: 'menuitem', tabindex: '-1' }, icon(it.icon), h('span.grow', it.label), n ? h('span.badge', n) : null);
      item.addEventListener('click', () => setMenu(false));
      return item;
    }), shell.moreQuick);
    shell.moreDot.hidden = !unread;
    if (!hidden.length && !narrowHud.matches) setMenu(false);
  }
  function setMenu(open, focusFirst) {
    const menu = shell.moreMenu;
    if (!menu) return;
    open = !!open && ((shell.hiddenTabs || []).length > 0 || narrowHud.matches);
    menu.hidden = !open;
    shell.moreBtn.setAttribute('aria-expanded', String(open));
    shell.moreBtn.classList.toggle('open', open);
    if (open) {
      const b = shell.moreBtn.getBoundingClientRect(), n = shell.tabs.getBoundingClientRect();
      menu.style.right = Math.max(0, n.right - b.right) + 'px';
      if (focusFirst) { const f = menu.querySelector('a, button'); if (f) f.focus(); }
    }
  }

  let keysBound = false;
  /** The game shell: a glass HUD bar on top (brand, player level, link
      status, controls), the zone tabs under it, and the stage with the page
      and the Smart AI panel (docked on wide screens, sliding over on smaller
      ones). */
  function buildShell(root) {
    const tabs = buildTabs();
    const linkStatus = h('div.link', { role: 'status' });
    const connectBtn = button(L('Connect', 'Sambungkan'), { kind: 'primary', icon: 'power' });
    connectBtn.classList.add('connect-btn');
    connectBtn.addEventListener('click', () => toggleConnection(connectBtn));
    // player card: level, rank and XP toward the next level
    const player = h('a.player', { href: '#/achievements', title: L('Level & achievements', 'Level & pencapaian') },
      h('span.lvl', { 'aria-hidden': 'true' }, h('b', '1')),
      h('div.pl-txt', h('div.pl-rank', L('Recruit', 'Rekrut')), h('div.xp', h('span', { style: 'width:0%' })), h('div.pl-xp', '0 XP')));
    const aiBtn = button('', { kind: 'ghost', icon: 'sidebar', aria: L('Smart AI panel (Ctrl+K)', 'Panel Smart AI (Ctrl+K)') });
    aiBtn.classList.add('ai-btn');
    aiBtn.setAttribute('aria-pressed', 'false');
    aiBtn.addEventListener('click', toggleDrawer);
    const langSeg = seg([['en', 'EN'], ['id', 'ID']], LANG, (v) => chooseLang(v), L('Language', 'Bahasa'));
    langSeg.classList.add('lang-seg');
    langSeg.title = L('Language: English / Bahasa Indonesia', 'Bahasa: English / Bahasa Indonesia');
    const themeBtn = button('', { kind: 'ghost', icon: 'moon', aria: L('Change theme', 'Ganti tema') });
    themeBtn.classList.add('theme-btn');
    // one HUD row: emblem, player, the zone tabs, the link and the controls
    // (the window title already names the app, so the emblem stands alone)
    const top = h('header.hud-top',
      h('a.brand', { href: '#/home', title: 'Fibocom FM350-GL', 'aria-label': L('Dashboard', 'Dasbor') }, h('img', { src: 'icon.png', alt: '' })),
      player, tabs, linkStatus,
      h('div.hud-actions', langSeg, themeBtn, aiBtn, connectBtn));
    themeBtn.addEventListener('click', cycleTheme);
    const banners = h('div.banners');
    banners.hidden = true;
    const content = h('main.content', { id: 'content', tabindex: '-1' });
    const drawerBody = h('div.drawer-body');
    const drawer = h('aside.drawer', { hidden: true, 'aria-label': 'Smart AI' },
      h('div.drawer-head', h('span.ai-orb', icon('ai', 'sm')), h('div.grow', h('div.title', 'Smart AI'), h('div.muted.small', { id: 'drawer-engine' }, L('Modem assistant', 'Asisten modem'))),
        button('', { kind: 'ghost', icon: 'external', aria: L('Open the Smart AI page', 'Buka halaman Smart AI'), onClick: () => go('ai') }),
        button('', { kind: 'ghost', icon: 'x', aria: L('Close Smart AI', 'Tutup Smart AI'), onClick: () => { setDrawer(false, false); aiBtn.focus(); } })),
      drawerBody);
    const scrim = h('div.scrim', { 'aria-hidden': 'true' });
    scrim.addEventListener('click', () => setDrawer(false, false));
    const shellEl = h('div.shell',
      h('div.backdrop', { 'aria-hidden': 'true' }, h('i.b1'), h('i.b2'), h('i.b3'), h('i.b4'), h('i.grid'), h('i.scan')),
      top, h('div.stage', content, drawer), footer(), scrim);
    put(root, shellEl);
    Object.assign(shell, { root: shellEl, linkStatus, connectBtn, player, aiBtn, langSeg, themeBtn, banners, content, drawer, drawerBody });
    if (!keysBound) {
      keysBound = true;
      document.addEventListener('keydown', (e) => {
        if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k') { e.preventDefault(); if (current && current.id === 'ai') App.chat && App.chat.focus(); else toggleDrawer(); }
        // Esc closes the menu, then the Smart AI panel, when no dialog is open
        if (e.key === 'Escape' && !document.querySelector('.modal-back')) {
          if (shell.moreMenu && !shell.moreMenu.hidden) { setMenu(false); shell.moreBtn.focus(); return; }
          if (shell.root && shell.root.classList.contains('ai-open')) { setDrawer(false, false); shell.aiBtn.focus(); }
        }
      });
      document.addEventListener('click', (e) => {
        if (shell.moreMenu && !shell.moreMenu.hidden && !shell.moreMenu.contains(e.target)) setMenu(false);
      });
      if (document.fonts && document.fonts.ready) document.fonts.ready.then(() => layoutTabs());
      bindGlassLight();
    }
  }
  /* Liquid glass: a soft light follows the pointer over the panel under it.
     One listener for the whole app, at most one update per frame, and only
     with a real pointer (touch screens keep the static highlight). */
  function bindGlassLight() {
    if (!matchMedia('(hover: hover) and (pointer: fine)').matches) return;
    let raf = 0, ev = null, lit = null;
    const SEL = '.card, .hud-panel, .hud-core, .zone, .panel, .hud-top';
    document.addEventListener('pointermove', (e) => {
      ev = e;
      if (raf) return;
      raf = requestAnimationFrame(() => {
        raf = 0;
        const t = ev.target instanceof Element ? ev.target.closest(SEL) : null;
        if (lit && lit !== t) lit.classList.remove('lit');
        lit = t;
        if (!t) return;
        const r = t.getBoundingClientRect();
        t.style.setProperty('--mx', (ev.clientX - r.left).toFixed(0) + 'px');
        t.style.setProperty('--my', (ev.clientY - r.top).toFixed(0) + 'px');
        t.classList.add('lit');
      });
    }, { passive: true });
    document.addEventListener('pointerleave', () => { if (lit) lit.classList.remove('lit'); lit = null; });
  }
  /** Rebuilds every text after a language switch (the chat keeps its log). */
  function relocalize() {
    bus.emit('lang', LANG);
    if (!shell.root || !shell.root.isConnected) return; // setup mode re-renders itself
    const root = shell.root.parentNode;
    const drawerOpen = shell.root.classList.contains('ai-open');
    if (current) destroyCurrent();
    buildShell(root);
    bannerKey = null;
    renderChrome(store.snap);
    updateThemeIcon();
    if (App.chat && App.chat.relabel) App.chat.relabel();
    route(true);
    if (drawerOpen) setDrawer(true, true);
    refreshAIStatus();
    // texts computed by the service follow on its next update
    api('/api/state').then((s) => { store.snap = s; bus.emit('snap', s); }).catch(() => {});
    api('/api/ai/insights').then((list) => { store.insights = list || []; bus.emit('insights', store.insights); }).catch(() => {});
    loadAch();
    loadEvents();
  }
  function cycleTheme() {
    const cur = (store.config && store.config.theme) || 'system';
    const next = cur === 'system' ? (matchMedia('(prefers-color-scheme: dark)').matches ? 'light' : 'dark') : cur === 'dark' ? 'light' : 'dark';
    applyTheme(next);
    saveConfig({ theme: next }, null, null);
  }
  function updateThemeIcon() {
    const dark = document.documentElement.getAttribute('data-theme') === 'dark' || (!document.documentElement.getAttribute('data-theme') && matchMedia('(prefers-color-scheme: dark)').matches);
    for (const b of [shell.themeBtn, shell.themeBtn2]) {
      if (!b) continue;
      put(b, icon(dark ? 'sun' : 'moon'));
      b.setAttribute('aria-label', dark ? L('Use the light theme', 'Pakai tema terang') : L('Use the dark theme', 'Pakai tema gelap'));
      b.title = b.getAttribute('aria-label');
    }
  }

  // ---------------------------------------------------------------- motion helpers
  const reducedMotion = matchMedia('(prefers-reduced-motion: reduce)');
  /** Types text into el like a game dialogue. The box takes its final size
      at once (no jumping layout), a click finishes the line, screen readers
      get the whole sentence, and reduced motion shows it immediately. */
  function typeText(el, text, opts) {
    opts = opts || {};
    if (el._typing) el._typing();
    text = String(text == null ? '' : text);
    el.classList.add('tt-host');
    const vis = h('span.tt-vis', { 'aria-hidden': 'true' });
    put(el, h('span.tt-ghost', { 'aria-hidden': 'true' }, text), vis, h('span.sr-only', text));
    if (reducedMotion.matches || opts.instant || text.length < 2) { vis.textContent = text; return; }
    const cps = opts.cps || 80;
    let raf = 0, t0 = 0;
    vis.classList.add('tt-on');
    const finish = () => {
      cancelAnimationFrame(raf);
      vis.textContent = text;
      vis.classList.remove('tt-on');
      el.removeEventListener('click', finish);
      if (el._typing === finish) el._typing = null;
    };
    const step = (t) => {
      if (!t0) t0 = t;
      const n = Math.min(text.length, Math.floor(((t - t0) / 1000) * cps) + 1);
      if (vis.textContent.length !== n) vis.textContent = text.slice(0, n);
      if (n < text.length && el.isConnected) raf = requestAnimationFrame(step); else finish();
    };
    el._typing = finish;
    el.addEventListener('click', finish);
    raf = requestAnimationFrame(step);
  }
  /** "+25 XP" rises from the player badge when a medal is earned. */
  function xpFloat(xp) {
    if (!shell.player || !xp) return;
    const f = h('span.xp-float', { 'aria-hidden': 'true' }, '+' + xp + ' XP');
    shell.player.appendChild(f);
    const done = () => f.remove();
    f.addEventListener('animationend', done);
    setTimeout(done, 2600);
  }

  let lastLevel = 0;
  function renderPlayer(s) {
    const lv = s && s.level;
    if (!shell.player || !lv || !lv.level) return;
    const span = Math.max(1, (lv.nextXp || 0) - (lv.levelXp || 0));
    const pct = Math.max(0, Math.min(100, (((lv.xp || 0) - (lv.levelXp || 0)) / span) * 100));
    shell.player.querySelector('.lvl b').textContent = String(lv.level);
    shell.player.querySelector('.pl-rank').textContent = lv.rank || '';
    shell.player.querySelector('.xp span').style.width = pct.toFixed(1) + '%';
    shell.player.style.setProperty('--xp', pct.toFixed(1) + '%');
    const line = L(`${lv.xp} XP · ${lv.unlocked}/${lv.total} medals`, `${lv.xp} XP · ${lv.unlocked}/${lv.total} medali`);
    shell.player.querySelector('.pl-xp').textContent = line;
    shell.player.title = (lv.rank ? lv.rank + ' · ' : '') + L(`Level ${lv.level} · ${line} — ${lv.nextXp - lv.xp} XP to level ${lv.level + 1}`, `Level ${lv.level} · ${line} — ${lv.nextXp - lv.xp} XP lagi ke level ${lv.level + 1}`);
    shell.player.setAttribute('aria-label', shell.player.title);
    if (lastLevel && lv.level > lastLevel) {
      shell.player.classList.remove('lvl-up');
      void shell.player.offsetWidth; // restart the burst
      shell.player.classList.add('lvl-up');
      const p = shell.player;
      setTimeout(() => p.classList.remove('lvl-up'), 1900);
    }
    lastLevel = lv.level;
  }
  function renderChrome(s) {
    if (!shell.root) return;
    const si = stateInfo(s);
    shell.root.dataset.state = s ? s.state : 'loading';
    shell.root.dataset.level = si.level;
    // link status (hidden on the mission screen, which shows it in full)
    const sig = s && s.signal;
    const where = s && s.state !== 'no_device' ? [(s.operator && (s.operator.serving || s.operator.home)) || (sig && sig.operator) || '', sig && sig.tech].filter(Boolean).join(' • ') : '';
    put(shell.linkStatus,
      h('span.link-led.' + si.level, { 'aria-hidden': 'true' }),
      bars(s && s.state !== 'no_device' && sig ? sig.bars : 0),
      h('div.txt', h('div.t1', si.short), where && where !== si.short ? h('div.t2', where) : null));
    shell.linkStatus.title = si.label + (where ? ' — ' + where : '');
    const b = shell.connectBtn;
    const dis = canDisconnect(s);
    const lbl = b.querySelector('.label');
    const want = dis ? L('Disconnect', 'Putuskan') : L('Connect', 'Sambungkan');
    if (lbl && lbl.textContent !== want) lbl.textContent = want;
    b.classList.toggle('primary', !dis);
    b.classList.toggle('danger', dis);
    b.disabled = !(dis || canConnect(s));
    b.title = b.disabled && s ? s.stateText : want;
    renderPlayer(s);
    // zone badges (the "More" menu mirrors the folded ones)
    let changed = false;
    for (const a of shell.tabs.querySelectorAll('a[data-page]')) {
      if (!a._badge) continue;
      const n = a._badgeFn(s) || 0;
      const txt = n > 99 ? '99+' : String(n);
      if (a._badge.hidden !== !n || a._badge.textContent !== txt) changed = true;
      a._badge.hidden = !n;
      a._badge.textContent = txt;
      a._badge.setAttribute('aria-label', L(n + ' unread', n + ' belum dibaca'));
    }
    if (changed) layoutTabs();
    renderBanners(s);
  }

  let bannerKey = null;
  function renderBanners(s) {
    // rebuilt only when what they show changes, so their buttons stay
    // clickable; a banner is left out on the page it points to, where the
    // page itself shows the problem. The top bar already names the state, so
    // a banner only says what to do about it (no banner when nothing can be
    // done here, e.g. no modem: the mission shows that step).
    const pid = current ? current.id : '';
    const key = s ? JSON.stringify([LANG, pid, s.state, s.usage && s.usage.blocked, s.usage && s.usage.message, s.sim && s.sim.status, s.state === 'sim_error' ? s.lastError : '',
      s.legacy ? s.legacy.length : 0, s.net && s.net.internet, s.net && s.net.viaModem, s.net && s.net.defaultVia, !!(s.net && toDate(s.net.lastCheck))]) : '';
    if (key === bannerKey) return;
    bannerKey = key;
    const list = [];
    const add = (target, el) => { if (target !== pid) list.push(el); };
    if (s) {
      if (s.state === 'blocked' || (s.usage && s.usage.blocked)) {
        add('usage', banner('crit', 'usage', L('Stay online past the data limit?', 'Tetap online melewati batas kuota?'), s.usage && s.usage.message,
          button(L('Stay connected', 'Lanjutkan tersambung'), { kind: 'primary', size: 'sm', onClick: (e) => act(e.currentTarget, () => post('/api/usage/override')) }),
          button(L('Data plan', 'Atur paket data'), { size: 'sm', onClick: () => go('usage') })));
      }
      if (s.state === 'sim_error') {
        const st = (s.sim && s.sim.status) || '';
        const pin = /PIN|PUK/i.test(st);
        add('sim', banner('crit', 'sim', pin ? L('Unlock the SIM (', 'Buka kunci SIM (') + st + L(') to continue', ') untuk melanjutkan') :L('Check the SIM card or pick another slot', 'Periksa kartu SIM atau pilih slot lain'),
          s.lastError && s.lastError !== s.stateText ? s.lastError : null,
          button(pin ? L('Unlock SIM', 'Buka SIM') : 'SIM & eSIM', { kind: 'primary', size: 'sm', onClick: () => go('sim') })));
      }
      if (s.state === 'driver') {
        add('', banner('crit', 'cpu', L('Install the modem driver to continue', 'Pasang driver modem untuk melanjutkan'), L('The modem AT port has no working driver yet; the built-in driver fixes it.', 'Port AT modem belum memiliki driver yang berfungsi; driver bawaan memperbaikinya.'),
          button(L('Install driver', 'Pasang driver'), { kind: 'primary', size: 'sm', onClick: (e) => act(e.currentTarget, () => post('/api/driver/install')) })));
      }
      if (s.state === 'port_busy' || (s.legacy && s.legacy.length)) {
        add('', banner('warn', 'terminal', L('Free the modem port', 'Bebaskan port modem'),
          s.legacy && s.legacy.length ? L(`${s.legacy.length} old Fibocom Connect script(s) still use it.`, `${s.legacy.length} skrip Fibocom Connect lama masih memakainya.`) : L('Close other apps that use the modem AT port.', 'Tutup aplikasi lain yang memakai port AT modem.'),
          s.legacy && s.legacy.length ? button(L('Stop old scripts', 'Hentikan skrip lama'), { kind: 'primary', size: 'sm', onClick: (e) => act(e.currentTarget, () => post('/api/legacy/stop'), L('Old scripts stopped', 'Skrip lama dihentikan')) }) : null));
      }
      if (s.state === 'connected' && s.net && toDate(s.net.lastCheck) && s.net.internet && !s.net.viaModem && s.net.defaultVia) {
        add('settings', banner('info', 'route', L('Windows internet uses ', 'Internet Windows memakai ') + s.net.defaultVia,
          L('The modem is connected but Windows traffic currently goes through another network. Change it in Settings → Windows network to use the modem.',
            'Modem tersambung tetapi lalu lintas Windows saat ini lewat jaringan lain. Atur di Pengaturan → Jaringan Windows bila ingin memakai modem.'),
          button(L('Route priority', 'Atur prioritas rute'), { size: 'sm', onClick: () => go('settings', { section: 'network' }) })));
      }
    }
    put(shell.banners, list);
    shell.banners.hidden = list.length === 0;
  }
  function banner(level, ic, title, text, ...actions) {
    return h('div.banner.' + level, { role: level === 'crit' ? 'alert' : 'status' }, icon(ic, 'lg'), h('div.grow', h('div.b-title', title), text ? h('div.small', text) : null), h('div.row.wrap', actions));
  }

  async function start() {
    const root = document.getElementById('app');
    buildShell(root);
    window.fm350Navigate = (p) => { const s = String(p || '').replace(/^#?\/*/, ''); location.hash = '#/' + (s || 'home'); };
    bus.on('snap', renderChrome);
    bus.on('config', updateThemeIcon);
    matchMedia('(prefers-color-scheme: dark)').addEventListener('change', updateThemeIcon);
    renderChrome(null);
    updateThemeIcon();
    await refreshAll();
    loadAch();
    api('/api/info').then((i) => { store.info = i; bus.emit('info', i); }).catch(() => {});
    loadEvents();
    connectLive();
    if (App.ChatView) App.chat = new App.ChatView();
    window.addEventListener('hashchange', () => route(false));
    const firstRun = store.config && !store.config.setupDone;
    if (firstRun && (!location.hash || location.hash === '#/' || location.hash === '#/home')) {
      history.replaceState(null, '', location.pathname + '#/ai?welcome=1');
    }
    route(true);
    if (!store.snap) setTimeout(() => { if (!store.online) showOverlay(); }, 4000);
  }

  Object.assign(App, {
    L, tx, lang, locale, setLang, chooseLang,
    h, svg, put, clear, append, icon, spinner, fmt, toDate, api, post, streamPost, ApiError, bus, store, native,
    openExternal, openFolder, footer, DISTRIBUTOR, toast, showError, errorText, busy, act, button, modal, confirmDialog, promptDialog,
    meter, bars, pill, statusIcon, kv, card, switchRow, field, select, seg, tabs, empty, zoneLock, copyText, secretValue, ring, typeText,
    stateInfo, canConnect, canDisconnect, toggleConnection, qualityWord, metricLevel, slotKindLabel, formLabel, eventItem, EVENT_ICONS, LEVEL_CLASS,
    page, go, route, askAI, setDrawer, saveConfig, setConfig, reloadConfig, refreshAIStatus, applyTheme, initToken, start,
  });
  // live values (Object.assign would copy a getter's value once, at load)
  Object.defineProperties(App, {
    token: { get() { return token; }, enumerable: true },
    currentPage: { get() { return current && current.id; }, enumerable: true },
  });
})();
