'use strict';
/* Charts: time-series lines (crosshair + tooltip), stacked columns
   (per-bar tooltip), sparklines and the chart card with legend and
   table view. Marks: 2px lines, ≤24px columns with a 4px rounded data end,
   2px surface gaps, 8px end dots with a 2px surface ring, 10% area wash,
   hairline solid gridlines. Text always uses text tokens. */
(function () {
  const { h, svg, put, fmt, icon, L } = App;
  const Charts = (App.Charts = {});
  const isNum = (v) => typeof v === 'number' && isFinite(v);

  // ------------------------------------------------------------ scales
  function niceNum(range, round) {
    if (!(range > 0)) return 1;
    const exp = Math.floor(Math.log10(range));
    const f = range / Math.pow(10, exp);
    let n;
    if (round) n = f < 1.5 ? 1 : f < 3 ? 2 : f < 7 ? 5 : 10;
    else n = f <= 1 ? 1 : f <= 2 ? 2 : f <= 5 ? 5 : 10;
    return n * Math.pow(10, exp);
  }
  function yScale(values, o) {
    if (o.bytes) {
      // byte axes tick on round binary units (10 MB, 0,5 GB …), matching
      // how labels are formatted (1 MB = 1024² bytes)
      let top = 0;
      for (const v of values) if (isNum(v) && v > top) top = v;
      const unit = top > 0 ? Math.pow(1024, Math.max(0, Math.floor(Math.log(top) / Math.log(1024)))) : 1;
      const sc = (v) => (v == null ? undefined : v / unit);
      const s = yScale(values.map((v) => (isNum(v) ? v / unit : v)), Object.assign({}, o, { bytes: false, yMin: sc(o.yMin), yMax: sc(o.yMax), minSpan: o.minSpan ? o.minSpan / unit : 0 }));
      return { min: s.min * unit, max: s.max * unit, ticks: s.ticks.map((t) => t * unit) };
    }
    let lo = Infinity, hi = -Infinity;
    for (const v of values) {
      if (!isNum(v)) continue;
      if (v < lo) lo = v;
      if (v > hi) hi = v;
    }
    if (lo === Infinity) { lo = o.yMin != null ? o.yMin : 0; hi = o.yMax != null ? o.yMax : lo + 1; }
    if (o.yMin != null) lo = Math.min(lo, o.yMin);
    if (o.yMax != null) hi = Math.max(hi, o.yMax);
    const minSpan = o.minSpan || 0;
    if (hi - lo < minSpan) {
      if (o.yMin != null && lo === o.yMin) hi = lo + minSpan;
      else { const mid = (lo + hi) / 2; lo = mid - minSpan / 2; hi = mid + minSpan / 2; }
    }
    if (hi === lo) hi = lo + 1;
    const step = niceNum((hi - lo) / Math.max(1, o.ticks || 4), true);
    const nlo = o.yMin != null && lo === o.yMin ? lo : Math.floor(lo / step + 1e-9) * step;
    const nhi = o.yMax != null && hi === o.yMax ? hi : Math.ceil(hi / step - 1e-9) * step;
    const ticks = [];
    for (let v = nlo; v <= nhi + step * 1e-6; v += step) ticks.push(Math.round(v / step) * step);
    if (ticks[ticks.length - 1] < nhi - step * 1e-6) ticks.push(nhi);
    return { min: nlo, max: nhi === nlo ? nlo + step : nhi, ticks };
  }
  const STEPS = [5, 10, 15, 30, 60, 120, 300, 600, 900, 1800, 3600, 7200, 10800, 21600, 43200, 86400, 172800, 604800, 1209600];
  function timeTicks(t0, t1, maxN) {
    const span = Math.max(1, t1 - t0);
    let step = STEPS[STEPS.length - 1];
    for (const s of STEPS) { if (span / s <= maxN) { step = s; break; } }
    const tz = -new Date().getTimezoneOffset() * 60;
    const ticks = [];
    for (let t = Math.ceil((t0 + tz) / step) * step - tz; t <= t1; t += step) ticks.push(t);
    return { ticks, step };
  }
  function timeLabel(t, step, span) {
    const d = new Date(t * 1000);
    if (step >= 86400) return fmt.dateShort(d);
    if (span > 86400 && d.getHours() === 0 && d.getMinutes() === 0) return fmt.dateShort(d);
    return fmt.time(d, step < 60);
  }
  function defaultTipTime(t, res) {
    const d = new Date(t * 1000);
    if (res === 'raw') return fmt.time(d, true);
    if (res === 'hour') return `${fmt.dateShort(d)} ${String(d.getHours()).padStart(2, '0')}:00`;
    const today = new Date().toDateString() === d.toDateString();
    return today ? fmt.time(d) : `${fmt.dateShort(d)} ${fmt.time(d)}`;
  }
  function autoGap(rows) {
    if (rows.length < 3) return Infinity;
    const d = [];
    for (let i = 1; i < rows.length && d.length < 200; i++) d.push(rows[i].t - rows[i - 1].t);
    d.sort((a, b) => a - b);
    const med = d[Math.floor(d.length / 2)] || 1;
    return Math.max(med * 3.5, med + 2);
  }
  function seriesGetter(s) { return s.get || ((r) => r[s.key]); }
  function textWidth(t) { return String(t).length * 6.6; }

  // ------------------------------------------------------------ table view
  function table(rows, cols, opts) {
    opts = opts || {};
    const max = opts.max || 500;
    const t = h('table.table');
    t.appendChild(h('thead', h('tr', cols.map((c) => h('th' + (c.num ? '.num' : ''), { scope: 'col' }, c.label)))));
    const tb = h('tbody');
    const list = opts.newestFirst === false ? rows : rows.slice().reverse();
    for (const r of list.slice(0, max)) {
      tb.appendChild(h('tr', cols.map((c) => {
        const v = c.get(r);
        return h('td' + (c.num ? '.num' : ''), c.fmt ? c.fmt(v, r) : v == null ? '–' : String(v));
      })));
    }
    t.appendChild(tb);
    const wrap = h('div.table-wrap', t);
    if (rows.length > max) wrap.appendChild(h('div.hint', { style: 'padding:6px 10px' }, L(`Showing the latest ${max} of ${rows.length} rows.`, `Menampilkan ${max} baris terbaru dari ${rows.length}.`)));
    if (!rows.length) return h('div.empty', L('No data yet', 'Belum ada data'));
    return wrap;
  }
  Charts.table = table;

  // ------------------------------------------------------------ legend
  function legend(series, kind) {
    if (!series || series.length < 2) return null;
    return h('div.legend', series.map((s) => h('span', h(kind === 'rect' ? 'i.k-rect' : 'i.k-line', { style: { background: s.color } }), s.label)));
  }
  Charts.legend = legend;

  // ------------------------------------------------------------ tooltip positioning
  function placeTip(tip, root, x, y) {
    tip.hidden = false;
    const W = root.clientWidth;
    const tw = tip.offsetWidth;
    let left = x + 14;
    if (left + tw > W - 2) left = x - tw - 14;
    if (left < 0) left = Math.max(0, Math.min(W - tw, x - tw / 2));
    tip.style.left = left + 'px';
    tip.style.top = Math.max(0, y) + 'px';
  }
  function observe(root, fn) {
    let w = 0;
    const ro = new ResizeObserver(() => {
      const nw = Math.round(root.clientWidth);
      if (nw && nw !== w) { w = nw; fn(); }
    });
    ro.observe(root);
    return ro;
  }

  // ------------------------------------------------------------ line chart
  /**
   * Charts.line({series:[{key|get,label,color,fmt}], height, yMin, yMax, minSpan,
   *   yFormat, tipFormat, resolution, domain:[t0,t1], area, empty, title})
   * rows: [{t: unixSeconds, ...values}]
   */
  Charts.line = function (opts) {
    const o = Object.assign({ height: 200, ticks: 4, series: [], empty: L('No data for this range yet.', 'Belum ada data untuk rentang ini.') }, opts);
    o.series.forEach((s) => { s.get = seriesGetter(s); });
    const root = h('div.chart', { style: { height: o.height + 'px' } });
    const tip = h('div.chart-tip', { hidden: true, role: 'presentation' });
    let rows = [], geom = null, idx = -1;

    function lastValid(s) {
      for (let i = rows.length - 1; i >= 0; i--) { const v = s.get(rows[i]); if (isNum(v)) return { i, v }; }
      return null;
    }
    function fmtFor(s) { return s.fmt || o.tipFormat || o.yFormat || fmt.auto; }

    function render() {
      const W = Math.round(root.clientWidth);
      if (!W) return;
      put(root);
      geom = null;
      const H = o.height;
      const has = rows.length && o.series.some((s) => rows.some((r) => isNum(s.get(r))));
      if (!has) { root.appendChild(h('div.chart-empty', { style: { height: H + 'px' } }, o.empty)); return; }
      const vals = [];
      for (const s of o.series) for (const r of rows) vals.push(s.get(r));
      const ys = yScale(vals, o);
      const yl = ys.ticks.map((v) => (o.yFormat || fmt.auto)(v));
      const ml = Math.max(28, Math.max(...yl.map(textWidth)) + 12);
      const lasts = o.series.map(lastValid);
      const endTexts = lasts.map((lv, k) => (lv ? fmtFor(o.series[k])(lv.v) : ''));
      const useEnd = o.endLabels !== false && o.series.length <= 2;
      const mr = useEnd ? Math.max(14, ...endTexts.map((t) => textWidth(t) + 16)) : 14;
      const mt = 10, mb = 24;
      const pw = Math.max(20, W - ml - mr), ph = Math.max(20, H - mt - mb);
      const t0 = o.domain ? o.domain[0] : rows[0].t;
      const t1 = o.domain ? Math.max(o.domain[1], rows[rows.length - 1].t) : rows[rows.length - 1].t;
      const span = Math.max(1, t1 - t0);
      const X = (t) => ml + ((t - t0) / span) * pw;
      const Y = (v) => mt + ph - ((v - ys.min) / (ys.max - ys.min)) * ph;
      const s = svg('svg', { width: W, height: H, viewBox: `0 0 ${W} ${H}`, role: 'img', 'aria-label': (o.title || L('Chart', 'Grafik')) + ': ' + o.series.map((se, k) => se.label + L(' latest ', ' terakhir ') + (endTexts[k] || '–')).join(', ') });
      // grid & y axis labels
      ys.ticks.forEach((v, i) => {
        const y = Math.round(Y(v)) + 0.5;
        s.appendChild(svg('line.' + (v === 0 || (i === 0 && o.yMin === v) ? 'baseline' : 'gridline'), { x1: ml, x2: ml + pw, y1: y, y2: y }));
        s.appendChild(svg('text', { x: ml - 8, y: y + 3.5, 'text-anchor': 'end', text: yl[i] }));
      });
      // x axis labels
      const tt = timeTicks(t0, t1, Math.max(2, Math.floor(pw / 86)));
      let lastX = -1e9;
      for (const t of tt.ticks) {
        const x = X(t);
        const label = timeLabel(t, tt.step, span);
        if (x - lastX < textWidth(label) + 10 || x < ml + 10 || x > ml + pw - 8) continue;
        lastX = x;
        s.appendChild(svg('text', { x, y: H - 6, 'text-anchor': 'middle', text: label }));
      }
      // marks
      const gap = o.gapSec || autoGap(rows);
      const single = o.series.length === 1 && o.area !== false;
      o.series.forEach((se) => {
        const segs = [];
        let cur = null, prevT = null;
        for (const r of rows) {
          const v = se.get(r);
          if (!isNum(v) || (prevT != null && r.t - prevT > gap)) { if (cur && cur.length) segs.push(cur); cur = null; }
          if (isNum(v)) { (cur = cur || []).push([X(r.t), Y(Math.max(ys.min, Math.min(ys.max, v)))]); prevT = r.t; }
        }
        if (cur && cur.length) segs.push(cur);
        for (const seg of segs) {
          const d = 'M' + seg.map((p) => p[0].toFixed(1) + ',' + p[1].toFixed(1)).join('L');
          if (single && seg.length > 1) {
            const base = (Y(o.areaBase != null ? Math.max(ys.min, o.areaBase) : ys.min)).toFixed(1);
            s.appendChild(svg('path.area', { d: d + `L${seg[seg.length - 1][0].toFixed(1)},${base}L${seg[0][0].toFixed(1)},${base}Z`, style: 'fill:' + se.color }));
          }
          if (seg.length === 1) s.appendChild(svg('circle', { cx: seg[0][0], cy: seg[0][1], r: 2.5, style: 'fill:' + se.color }));
          else s.appendChild(svg('path.line', { d, style: 'stroke:' + se.color }));
        }
      });
      // end dots and direct labels
      const ends = [];
      lasts.forEach((lv, k) => {
        if (!lv) return;
        const x = X(rows[lv.i].t), y = Y(Math.max(ys.min, Math.min(ys.max, lv.v)));
        s.appendChild(svg('circle.end-dot', { cx: x, cy: y, r: 4, style: 'fill:' + o.series[k].color }));
        ends.push({ k, x, y });
      });
      if (useEnd && ends.length && !(ends.length === 2 && Math.abs(ends[0].y - ends[1].y) < 15)) {
        for (const e of ends) s.appendChild(svg('text.end-label', { x: e.x + 9, y: e.y + 4, text: endTexts[e.k] }));
      }
      // interaction layer
      const xh = svg('line.xhair', { x1: 0, x2: 0, y1: mt, y2: mt + ph, visibility: 'hidden' });
      const dots = o.series.map((se) => svg('circle.hover-dot', { r: 4.5, visibility: 'hidden', style: 'fill:' + se.color }));
      const ov = svg('rect.overlay', { x: ml - 6, y: 0, width: pw + 12, height: mt + ph, tabindex: 0, role: 'slider', 'aria-label': (o.title || L('Chart', 'Grafik')) + L(' — use the left/right arrows to read the values', ' — gunakan panah kiri/kanan untuk membaca nilai'), 'aria-valuetext': '' });
      s.append(xh, ...dots, ov);
      root.append(s, tip);
      geom = { X, Y, xh, dots, ov, mt, ph, ys };
      ov.addEventListener('pointermove', (e) => {
        const r = root.getBoundingClientRect();
        showAt(nearest(t0 + ((e.clientX - r.left - ml) / pw) * span));
      });
      ov.addEventListener('pointerleave', hide);
      ov.addEventListener('blur', hide);
      ov.addEventListener('focus', () => showAt(idx >= 0 ? idx : rows.length - 1));
      ov.addEventListener('keydown', (e) => {
        let i = idx < 0 ? rows.length - 1 : idx;
        if (e.key === 'ArrowLeft') i = Math.max(0, i - 1);
        else if (e.key === 'ArrowRight') i = Math.min(rows.length - 1, i + 1);
        else if (e.key === 'Home') i = 0;
        else if (e.key === 'End') i = rows.length - 1;
        else if (e.key === 'PageUp') i = Math.max(0, i - 10);
        else if (e.key === 'PageDown') i = Math.min(rows.length - 1, i + 10);
        else if (e.key === 'Escape') { hide(); return; }
        else return;
        e.preventDefault();
        showAt(i);
      });
    }
    function nearest(t) {
      let lo = 0, hi = rows.length - 1;
      while (hi - lo > 1) { const m = (lo + hi) >> 1; if (rows[m].t < t) lo = m; else hi = m; }
      return Math.abs(rows[lo].t - t) <= Math.abs(rows[hi].t - t) ? lo : hi;
    }
    function showAt(i) {
      if (!geom || i < 0 || i >= rows.length) return;
      idx = i;
      const r = rows[i];
      const x = geom.X(r.t);
      geom.xh.setAttribute('x1', x); geom.xh.setAttribute('x2', x); geom.xh.setAttribute('visibility', 'visible');
      const parts = [];
      o.series.forEach((se, k) => {
        const v = se.get(r);
        const d = geom.dots[k];
        if (isNum(v)) {
          d.setAttribute('cx', x); d.setAttribute('cy', geom.Y(Math.max(geom.ys.min, Math.min(geom.ys.max, v)))); d.setAttribute('visibility', 'visible');
        } else d.setAttribute('visibility', 'hidden');
        parts.push(h('div.tr', h('span.tk', { style: { background: se.color } }), h('span.tv', isNum(v) ? fmtFor(se)(v) : '–'), h('span.tl', se.label)));
      });
      const when = (o.tipTime || ((t) => defaultTipTime(t, o.resolution)))(r.t);
      put(tip, h('div.tt', when), parts);
      geom.ov.setAttribute('aria-valuetext', when + ': ' + o.series.map((se) => se.label + ' ' + (isNum(se.get(r)) ? fmtFor(se)(se.get(r)) : L('none', 'tidak ada'))).join(', '));
      placeTip(tip, root, x, geom.mt);
    }
    function hide() {
      idx = -1;
      tip.hidden = true;
      if (!geom) return;
      geom.xh.setAttribute('visibility', 'hidden');
      for (const d of geom.dots) d.setAttribute('visibility', 'hidden');
    }
    const ro = observe(root, render);
    return {
      el: root,
      series: o.series,
      kind: 'line',
      update(data, extra) {
        rows = (data || []).filter((r) => isNum(r.t)).sort((a, b) => a.t - b.t);
        if (extra) Object.assign(o, extra);
        root.classList.remove('loading');
        const keep = idx;
        render();
        if (keep >= 0 && keep < rows.length && document.activeElement && geom && document.activeElement === geom.ov) showAt(keep);
      },
      loading(on) { root.classList.toggle('loading', on !== false); },
      table() {
        const cols = [{ label: L('Time', 'Waktu'), get: (r) => r.t, fmt: (t) => (o.tipTime || ((x) => defaultTipTime(x, o.resolution)))(t) }];
        for (const se of o.series) cols.push({ label: se.label, get: se.get, num: true, fmt: (v) => (isNum(v) ? fmtFor(se)(v) : '–') });
        return table(rows, cols);
      },
      destroy() { ro.disconnect(); root.remove(); },
    };
  };

  // ------------------------------------------------------------ stacked columns
  function topRounded(x, y, w, hh, r) {
    r = Math.max(0, Math.min(r, w / 2, hh));
    return `M${x},${y + hh}V${y + r}A${r},${r} 0 0 1 ${x + r},${y}H${x + w - r}A${r},${r} 0 0 1 ${x + w},${y + r}V${y + hh}Z`;
  }
  /**
   * Charts.columns({series:[{key|get,label,color}], label(row) (axis), title(row) (tooltip),
   *   yFormat, height, empty})
   */
  Charts.columns = function (opts) {
    const o = Object.assign({ height: 220, ticks: 4, series: [], empty: L('No data yet.', 'Belum ada data.') }, opts);
    o.series.forEach((s) => { s.get = seriesGetter(s); });
    const root = h('div.chart', { style: { height: o.height + 'px' } });
    const tip = h('div.chart-tip', { hidden: true, role: 'presentation' });
    let rows = [], geom = null, idx = -1;
    const total = (r) => o.series.reduce((a, s) => a + (isNum(s.get(r)) ? Math.max(0, s.get(r)) : 0), 0);
    const yf = () => o.yFormat || fmt.auto;

    function render() {
      const W = Math.round(root.clientWidth);
      if (!W) return;
      put(root);
      geom = null;
      const H = o.height;
      const totals = rows.map(total);
      if (!rows.length || !totals.some((v) => v > 0)) { root.appendChild(h('div.chart-empty', { style: { height: H + 'px' } }, o.empty)); return; }
      const ys = yScale(totals, { yMin: 0, ticks: o.ticks, minSpan: o.minSpan, bytes: o.bytes });
      const yl = ys.ticks.map((v) => yf()(v));
      const ml = Math.max(28, Math.max(...yl.map(textWidth)) + 12);
      const mr = 8, mt = 18, mb = 24;
      const pw = Math.max(20, W - ml - mr), ph = Math.max(20, H - mt - mb);
      const n = rows.length;
      const band = pw / n;
      const bw = Math.max(2, Math.min(24, band * 0.72));
      const Y = (v) => mt + ph - (v / (ys.max || 1)) * ph;
      const s = svg('svg', { width: W, height: H, viewBox: `0 0 ${W} ${H}`, role: 'img', 'aria-label': (o.title || L('Column chart', 'Grafik kolom')) + ', ' + n + L(' columns', ' kolom') });
      ys.ticks.forEach((v, i) => {
        const y = Math.round(Y(v)) + 0.5;
        s.appendChild(svg('line.' + (v === 0 ? 'baseline' : 'gridline'), { x1: ml, x2: ml + pw, y1: y, y2: y }));
        s.appendChild(svg('text', { x: ml - 8, y: y + 3.5, 'text-anchor': 'end', text: yl[i] }));
      });
      // x labels, thinned to avoid collisions
      const labels = rows.map((r, i) => (o.label ? o.label(r, i) : String(i + 1)));
      const maxL = Math.max(...labels.map(textWidth)) + 10;
      const every = Math.max(1, Math.ceil(maxL / band));
      for (let i = n - 1; i >= 0; i -= every) {
        s.appendChild(svg('text', { x: ml + i * band + band / 2, y: H - 6, 'text-anchor': 'middle', text: labels[i] }));
      }
      const groups = [];
      let maxI = 0;
      rows.forEach((r, i) => {
        if (totals[i] > totals[maxI]) maxI = i;
        const g = svg('g.bar-group');
        const x = ml + i * band + (band - bw) / 2;
        let acc = 0, drawn = 0;
        const nz = o.series.map((se) => (isNum(se.get(r)) ? Math.max(0, se.get(r)) : 0));
        let topK = -1;
        nz.forEach((v, k) => { if (v > 0) topK = k; });
        o.series.forEach((se, k) => {
          const v = nz[k];
          if (v <= 0) return;
          let y0 = Y(acc), y1 = Y(acc + v);
          acc += v;
          if (drawn > 0) y0 -= 2; // surface gap between stacked segments
          const hh = y0 - y1;
          drawn++;
          if (hh <= 0.4) return;
          if (k === topK) g.appendChild(svg('path.bar-seg', { d: topRounded(x, y1, bw, hh, 4), style: 'fill:' + se.color }));
          else g.appendChild(svg('rect.bar-seg', { x, y: y1, width: bw, height: hh, style: 'fill:' + se.color }));
        });
        groups.push(g);
        s.appendChild(g);
      });
      // one direct label: the extreme (largest column), on its cap
      if (totals[maxI] > 0) {
        const tx = ml + maxI * band + band / 2;
        const t = yf()(totals[maxI]);
        const lx = Math.max(ml + textWidth(t) / 2, Math.min(ml + pw - textWidth(t) / 2, tx));
        s.appendChild(svg('text.end-label', { x: lx, y: Y(totals[maxI]) - 6, 'text-anchor': 'middle', text: t }));
      }
      const ov = svg('rect.bar-hit', { x: ml, y: 0, width: pw, height: mt + ph, tabindex: 0, role: 'slider', 'aria-label': (o.title || L('Column chart', 'Grafik kolom')) + L(' — use the left/right arrows to read the values', ' — gunakan panah kiri/kanan untuk membaca nilai'), 'aria-valuetext': '' });
      s.appendChild(ov);
      root.append(s, tip);
      geom = { groups, ov, band, ml, Y, totals };
      ov.addEventListener('pointermove', (e) => {
        const r = root.getBoundingClientRect();
        const i = Math.floor((e.clientX - r.left - ml) / band);
        if (i >= 0 && i < n) showAt(i);
      });
      ov.addEventListener('pointerleave', hide);
      ov.addEventListener('blur', hide);
      ov.addEventListener('focus', () => showAt(idx >= 0 ? idx : n - 1));
      ov.addEventListener('keydown', (e) => {
        let i = idx < 0 ? n - 1 : idx;
        if (e.key === 'ArrowLeft') i = Math.max(0, i - 1);
        else if (e.key === 'ArrowRight') i = Math.min(n - 1, i + 1);
        else if (e.key === 'Home') i = 0;
        else if (e.key === 'End') i = n - 1;
        else if (e.key === 'Escape') { hide(); return; }
        else return;
        e.preventDefault();
        showAt(i);
      });
    }
    function showAt(i) {
      if (!geom) return;
      if (idx >= 0 && geom.groups[idx]) geom.groups[idx].classList.remove('hover');
      idx = i;
      const g = geom.groups[i];
      g.classList.add('hover');
      for (const seg of g.children) seg.style.filter = 'brightness(1.15)';
      for (const other of geom.groups) if (other !== g) for (const seg of other.children) seg.style.filter = '';
      const r = rows[i];
      const title = o.tipTitle ? o.tipTitle(r) : o.label ? o.label(r, i) : '';
      const lines = o.series.map((se) => h('div.tr', h('span.tk', { style: { background: se.color, height: '8px', width: '8px', borderRadius: '2px' } }), h('span.tv', yf()(isNum(se.get(r)) ? se.get(r) : 0)), h('span.tl', se.label)));
      if (o.series.length > 1) lines.push(h('div.tr', h('span.tk', { style: { background: 'transparent' } }), h('span.tv', yf()(geom.totals[i])), h('span.tl', 'Total')));
      put(tip, h('div.tt', title), lines);
      geom.ov.setAttribute('aria-valuetext', title + ': ' + o.series.map((se) => se.label + ' ' + yf()(isNum(se.get(r)) ? se.get(r) : 0)).join(', '));
      const x = geom.ml + i * geom.band + geom.band / 2;
      placeTip(tip, root, x, Math.max(0, geom.Y(geom.totals[i]) - 10));
    }
    function hide() {
      if (geom && idx >= 0 && geom.groups[idx]) for (const seg of geom.groups[idx].children) seg.style.filter = '';
      idx = -1;
      tip.hidden = true;
    }
    const ro = observe(root, render);
    return {
      el: root,
      series: o.series,
      kind: 'rect',
      update(data, extra) { rows = data || []; if (extra) Object.assign(o, extra); root.classList.remove('loading'); render(); },
      loading(on) { root.classList.toggle('loading', on !== false); },
      table() {
        const cols = [{ label: o.tableLabel || L('Period', 'Periode'), get: (r) => r, fmt: (r) => (o.tipTitle ? o.tipTitle(r) : o.label ? o.label(r) : '') }];
        for (const se of o.series) cols.push({ label: se.label, get: se.get, num: true, fmt: (v) => yf()(isNum(v) ? v : 0) });
        if (o.series.length > 1) cols.push({ label: 'Total', get: total, num: true, fmt: (v) => yf()(v) });
        return table(rows, cols);
      },
      destroy() { ro.disconnect(); root.remove(); },
    };
  };

  // ------------------------------------------------------------ sparkline
  /** Small trend line in the de-emphasis hue; the current value in the accent. */
  Charts.spark = function (opts) {
    const o = Object.assign({ height: 30 }, opts);
    const root = h('div.spark', { style: { height: o.height + 'px' }, 'aria-hidden': 'true' });
    let vals = [];
    function render() {
      const W = Math.round(root.clientWidth);
      put(root);
      const pts = vals.filter(isNum);
      if (!W || pts.length < 2) return;
      let lo = Math.min(...pts), hi = Math.max(...pts);
      if (o.min != null) lo = Math.min(lo, o.min);
      if (o.max != null) hi = Math.max(hi, o.max);
      if (hi === lo) hi = lo + 1;
      const H = o.height, pad = 4;
      const X = (i) => pad + (i / (vals.length - 1)) * (W - pad * 2);
      const Y = (v) => pad + (H - pad * 2) * (1 - (v - lo) / (hi - lo));
      let d = '', first = null, last = null;
      vals.forEach((v, i) => {
        if (!isNum(v)) return;
        const p = X(i).toFixed(1) + ',' + Y(v).toFixed(1);
        d += (d ? 'L' : 'M') + p;
        if (first == null) first = i;
        last = i;
      });
      const s = svg('svg', { width: W, height: H, viewBox: `0 0 ${W} ${H}` });
      s.appendChild(svg('path.sa', { d: d + `L${X(last).toFixed(1)},${H}L${X(first).toFixed(1)},${H}Z` }));
      s.appendChild(svg('path.sl', { d }));
      s.appendChild(svg('circle', { cx: X(last), cy: Y(vals[last]), r: 3.5 }));
      root.appendChild(s);
    }
    const ro = observe(root, render);
    return { el: root, update(v) { vals = v || []; render(); }, destroy() { ro.disconnect(); } };
  };

  // ------------------------------------------------------------ chart card
  /** Card with title, legend (≥2 series), the chart and a table-view toggle. */
  Charts.card = function (opt) {
    const chart = opt.chart;
    const body = h('div');
    const tableBox = h('div.chart-table', { hidden: true });
    let showTable = false;
    const tbtn = App.button('', { kind: 'ghost', size: 'sm', icon: 'table', aria: L('Show as a table', 'Tampilkan sebagai tabel') });
    tbtn.setAttribute('aria-pressed', 'false');
    const renderTable = () => { if (showTable) put(tableBox, chart.table()); };
    tbtn.addEventListener('click', () => {
      showTable = !showTable;
      tbtn.setAttribute('aria-pressed', String(showTable));
      put(tbtn, icon(showTable ? 'chart' : 'table', 'sm'));
      tbtn.setAttribute('aria-label', showTable ? L('Show as a chart', 'Tampilkan sebagai grafik') : L('Show as a table', 'Tampilkan sebagai tabel'));
      tbtn.title = tbtn.getAttribute('aria-label');
      body.hidden = showTable;
      tableBox.hidden = !showTable;
      renderTable();
    });
    tbtn.title = L('Show as a table', 'Tampilkan sebagai tabel');
    const sub = h('div.card-sub', opt.sub || '');
    const head = h('div.card-head',
      h('div.grow', h('div.card-title', opt.title), sub),
      opt.actions ? h('div.row', opt.actions) : null, tbtn);
    body.append(legend(chart.series, chart.kind) || '', chart.el);
    const el = h('section.card.chart-card' + (opt.cls ? '.' + opt.cls : ''), { 'aria-label': opt.title }, head, body, tableBox, opt.foot || null);
    const update = chart.update;
    chart.update = function (...a) { update.apply(chart, a); renderTable(); };
    return { el, chart, setSub(t) { sub.textContent = t || ''; } };
  };

  Charts.yScale = yScale;
})();
