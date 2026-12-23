'use strict';
// 在分析网格上处理连通域，使用外围主色、面积、位置和笔画密度估计初始分区。
function connected(w, h, start, accept, seen = new Uint8Array(w * h)) {
  const list = [start];
  seen[start] = 1;
  function add(p) {
    if (!seen[p] && accept(p)) {
      seen[p] = 1;
      list.push(p);
    }
  }
  for (let j = 0; j < list.length; j++) {
    const p = list[j],
      x = p % w;
    if (x) add(p - 1);
    if (x < w - 1) add(p + 1);
    if (p >= w) add(p - w);
    if (p + w < w * h) add(p + w);
  }
  return list;
}
function gap(a, b) {
  const i = 4 * a,
    j = 4 * b;
  return Math.hypot(
    original[i] - original[j],
    original[i + 1] - original[j + 1],
    original[i + 2] - original[j + 2],
    original[i + 3] - original[j + 3]
  );
}
function goldPixel(p) {
  const i = p * 4,
    r = original[i],
    g = original[i + 1],
    b = original[i + 2];
  return r > 140 && g > 78 && r >= g * 0.94 && g > b * 1.35 && r - b > 75;
}
function segment(w, h) {
  const n = w * h,
    bin = new Map(),
    kind = new Uint8Array(n),
    zones = new Uint8Array(n),
    seen = new Uint8Array(n);
  let bg = 0,
    best = 0;
  const fields = new Map();
  // 在带外框的图片里优先寻找内部大块匀色，避免把边框当成背景。
  for (let y = 2; y < h - 2; y++)
    for (let x = 2; x < w - 2; x++) {
      const p = y * w + x,
        i = p * 4;
      if (!original[i + 3] || gap(p, p - 2) + gap(p, p + 2) + gap(p, p - w * 2) + gap(p, p + w * 2) > 66)
        continue;
      const key = (original[i] >> 5) * 64 + (original[i + 1] >> 5) * 8 + (original[i + 2] >> 5);
      const sample = fields.get(key) || { p, count: 0 };
      sample.count++;
      fields.set(key, sample);
    }
  for (let p = 0; p < n; p++) {
    const x = p % w,
      y = Math.floor(p / w),
      i = p * 4;
    if (Math.min(x / w, y / h, (w - 1 - x) / w, (h - 1 - y) / h) > 0.12) continue;
    const key = !original[i + 3]
      ? -1
      : (original[i] >> 5) * 64 + (original[i + 1] >> 5) * 8 + (original[i + 2] >> 5);
    const count = (bin.get(key) || 0) + 1;
    bin.set(key, count);
    if (count > best) {
      best = count;
      bg = p;
    }
  }
  const flat = [...fields.values()].sort((a, b) => b.count - a.count)[0];
  if (flat && flat.count > n * 0.045 && original[bg * 4 + 3] && gap(bg, flat.p) < 108) bg = flat.p;
  const redBase = original[4 * bg] > 95 && original[4 * bg + 1] < 72 && original[4 * bg + 2] < 72;
  for (let p = 0; p < n; p++) {
    const i = 4 * p,
      r = original[i],
      g = original[i + 1],
      b = original[i + 2];
    if (!original[i + 3]) continue;
    if (redBase && g < 71 && b < 65 && r > 2.6 * Math.max(g, b)) {
      kind[p] = r > original[4 * bg] + 31 ? 4 : 0;
      continue;
    }
    if (gap(p, bg) < 43) continue;
    kind[p] = goldPixel(p) ? 2 : Math.max(r, g, b) < 72 ? 3 : 1;
  }
  for (let p = 0; p < n; p++) {
    const k = kind[p];
    if (!k || seen[p]) continue;
    const pts = connected(w, h, p, (q) => kind[q] === k, seen);
    let x0 = w,
      x1 = 0,
      y0 = h,
      y1 = 0;
    for (const q of pts) {
      const x = q % w,
        y = Math.floor(q / w);
      x0 = Math.min(x0, x);
      x1 = Math.max(x1, x);
      y0 = Math.min(y0, y);
      y1 = Math.max(y1, y);
    }
    const rw = (x1 - x0 + 1) / w,
      rh = (y1 - y0 + 1) / h,
      cx = (x1 + x0 + 1) / w / 2,
      cy = (y1 + y0 + 1) / h / 2;
    const density = pts.length / (rw * rh * n),
      ratio = rw / rh;
    const banner = (cy > 0.81 || cy < 0.17) && cx > 0.14 && cx < 0.86;
    const glyph = rh > 0.021 && rw > 0.007 && ratio > 0.12 && ratio < 2.5 && density < 0.92;
    const border = cx < 0.13 || cx > 0.87 || cy < 0.13 || cy > 0.91;
    let label = 1;
    if (k === 4) label = 3;
    else if (k === 2) {
      label = glyph && (banner || (rh > 0.15 && density > 0.26 && rw < 0.55 && rh < 0.65)) ? 2 : 3;
    } else if (glyph && banner && rh < 0.16 && rw < 0.17) label = 2;
    else if ((border && pts.length < n * 0.024) || (rw > 0.93 && density < 0.22)) label = 3;
    for (const q of pts) zones[q] = label;
  }
  // 抑制拍摄噪声造成的孤立尖柱，保留相邻像素连成的细笔画。
  const clean = zones.slice();
  for (let y = 1; y < h - 1; y++)
    for (let x = 1; x < w - 1; x++) {
      const p = y * w + x,
        v = zones[p],
        count = [0, 0, 0, 0];
      for (let j = -1; j <= 1; j++) for (let i = -1; i <= 1; i++) count[zones[p + i + j * w]]++;
      if (count[v] < 3 && Math.max(...count) >= 6) clean[p] = count.indexOf(Math.max(...count));
    }
  return clean;
}

const regions = {
  on: false,
  levels: [10, 25, 20, 33],
  names: english ? ['Base', 'Subject', 'Text', 'Trim'] : ['背景', '人物', '文字', '装饰'],
  colors: ['#7B8EA6', '#3384E5', '#F2A523', '#AB58CE'],
  mm: (n) => (0.4 + 0.08 * n).toFixed(2),
  snap(v) {
    return clamp(Math.round((Number(v) - 0.4) / 0.08), +$('layers').value, 70);
  },
  high() {
    let m = 0;
    for (const t of this.tops) m = Math.max(m, t);
    return m;
  },
  init() {
    this.view = reliefView;
    stock.forEach((s, i) => {
      if (i !== 1) $('accent').add(new Option(s.name, i));
    });
    this.inputs = this.names.map((s, i) => {
      const label = node('label', ''),
        input = node('input', '');
      Object.assign(input, { type: 'number', step: '.08', max: '6', value: this.mm(this.levels[i]) });
      input.onchange = () => {
        this.remember();
        this.levels[i] = this.snap(input.value);
        this.zones.forEach((v, p) => {
          if (v === i) this.tops[p] = this.levels[i];
        });
        this.changed(false);
      };
      label.append(sw(this.colors[i], 12), s, input);
      $('zones').append(label);
      const b = node('button', s);
      b.onclick = () => {
        if (!this.selection.size) return;
        this.remember();
        for (const p of this.selection) {
          this.zones[p] = i;
          this.tops[p] = this.levels[i];
        }
        this.changed(true);
      };
      $('applyZone').append(b);
      return input;
    });
    $('adaptive').onchange = () => {
      this.sync();
      analyze();
    };
    $('raised').onchange = () => this.toggle($('raised').checked);
    $('accent').onchange = $('scope').onchange = () => this.changed(true);
    $('localZ').onchange = () => {
      if (!this.selection.size) return;
      this.remember();
      const t = this.snap($('localZ').value);
      for (const p of this.selection) this.tops[p] = t;
      this.changed(false);
    };
    $('auto').onclick = () => {
      this.remember();
      this.classify();
      this.changed(true);
    };
    $('undo').onclick = () => {
      const last = this.history.pop();
      if (last) {
        Object.assign(this, last);
        this.selection.clear();
        this.changed(true);
      }
    };
    $('normal').onclick = () => {
      this.show('model');
      this.view.reset();
    };
    $('angle').onclick = () => {
      this.show('model');
      this.view.reset(true);
    };
    $('sun').oninput = () => {
      this.view.az = +$('sun').value;
      this.show('model');
      this.view.shade();
    };
    $('gain').onchange = () => {
      this.view.gain = +$('gain').value;
      this.show('model');
      this.view.draw();
    };
    $('tool').onchange = () => {
      this.selection.clear();
      this.show('map');
      this.sync();
    };
    $('reliefTab').addEventListener('click', () => {
      if (this.on && raw && !['map', 'model'].includes(mode)) this.show('map');
    });
    box.addEventListener(
      'pointerdown',
      (e) => {
        if (vector || mode !== 'map' || !raw || $('tool').value !== 'brush' || !e.isPrimary || e.button)
          return;
        e.stopImmediatePropagation();
        box.setPointerCapture(e.pointerId);
        this.painting = true;
        this.selection.clear();
        this.paint(e);
      },
      true
    );
    box.addEventListener(
      'pointermove',
      (e) => {
        if (this.painting) {
          e.stopImmediatePropagation();
          this.paint(e);
        }
      },
      true
    );
    for (const k of ['pointerup', 'pointercancel', 'lostpointercapture'])
      box.addEventListener(k, () => {
        this.painting = false;
        this.previous = null;
      });
  },
  toggle(on, run = true) {
    this.on = on;
    $('raised').checked = on;
    $('offTip').hidden = on;
    $('controls').hidden = !on;
    const settings = { height: '0.08', base: '2', face: 'up', layers: '10' };
    if (on) {
      this.old = { white: $('white').checked };
      $('base').add(new Option(t('2 层 · 0.40 mm', '2 layers · 0.40 mm'), '2'));
      for (const id in settings) {
        this.old[id] = $(id).value;
        $(id).value = settings[id];
      }
      $('white').checked = true;
      if (!this.zones || this.fresh) this.resize();
      else this.align();
      mode = 'map';
    } else {
      for (const id in settings) $(id).value = this.old[id];
      $('white').checked = this.old.white;
      $('base').querySelector('[value="2"]')?.remove();
      mode = 'split';
    }
    for (const id of ['base', 'height', 'face', 'white']) $(id).disabled = on;
    if (run) analyze();
    else changeView();
  },
  resize() {
    if (!this.on) {
      this.fresh = true;
      return;
    }
    const w = src.width,
      h = src.height;
    this.history = [];
    this.selection = new Set();
    if (this.fresh || !this.zones) {
      this.classify();
      this.fresh = false;
    } else {
      const scale = (a) =>
        Uint8Array.from(
          { length: w * h },
          (_, p) =>
            a[
              Math.floor(((Math.floor(p / w) + 0.5) * this.h) / h) * this.w +
                Math.floor((((p % w) + 0.5) * this.w) / w)
            ]
        );
      this.tops = scale(this.tops);
      this.zones = scale(this.zones);
    }
    this.w = w;
    this.h = h;
    this.align();
    mode = 'map';
  },
  classify() {
    this.zones = segment(src.width, src.height);
    this.tops = this.zones.map((k) => this.levels[k]);
    this.selection.clear();
  },
  align() {
    this.history = [];
    const n = +$('layers').value;
    this.tops = this.tops.map((t) => Math.max(t, n));
    this.levels = this.levels.map((t) => Math.max(t, n));
    this.sync();
  },
  remember() {
    if (this.history.length === 12) this.history.shift();
    this.history.push({
      tops: this.tops.slice(),
      zones: this.zones.slice(),
      levels: this.levels.slice(),
    });
  },
  accent() {
    return this.on && $('accent').value !== '' ? +$('accent').value : null;
  },
  fixed(k, p) {
    if (this.accent() === null) return false;
    if ($('scope').value === 'yellow') return goldPixel(p);
    return (k === 2 && $('scope').value !== 'decor') || (k === 3 && $('scope').value !== 'text');
  },
  optimized() {
    return this.on && $('adaptive').checked;
  },
  updateSteps(steps) {
    this.steps = steps || null;
    $('saved').textContent = '';
    $('schedule').replaceChildren();
    if (!this.on || !raw || (this.optimized() && !steps)) return;
    const stack = [20, 20, ...(steps || Array(this.high()).fill(8))];
    if (steps)
      $('saved').textContent = t(
        '减少 ' + (this.high() - steps.length) + ' 层',
        this.high() - steps.length + ' layers saved'
      );
    let z = 0;
    for (let i = 0; i < stack.length; ) {
      let j = i + 1;
      while (j < stack.length && stack[j] === stack[i]) j++;
      const h = stack[i],
        end = z + (j - i) * h;
      const el = node('span', j - i + ' × ' + dec(h / 100), h === 8 ? 'thin' : '');
      el.title = dec(z / 100) + ' – ' + dec(end / 100) + ' mm';
      $('schedule').append(el);
      i = j;
      z = end;
    }
  },
  recipeSteps(i) {
    if (!this.optimized() || !this.steps) return Array(+$('layers').value).fill(8);
    const top = this.tops[i] * 8,
      lo = top - 8 * +$('layers').value;
    let z = 0;
    return this.steps.filter((h) => {
      z += h;
      return z > lo && z <= top;
    });
  },
  plan(output) {
    if (!this.on) return {};
    const data = { Accent: this.accent() };
    if (data.Accent !== null) data.Mask = encodeBytes(this.zones.map((k, p) => +this.fixed(k, p)));
    if (output || this.optimized()) data.Tops = encodeBytes(this.tops);
    if (this.optimized()) {
      if (output) data.Steps = this.steps;
      else data.Zones = encodeBytes(this.zones);
    }
    return data;
  },
  sync() {
    const min = this.mm(+$('layers').value);
    this.inputs.forEach((el, i) => {
      el.min = min;
      el.value = this.mm(this.levels[i]);
    });
    const first = this.selection.values().next().value;
    $('localZ').disabled = !this.selection.size;
    $('localZ').min = min;
    $('localZ').value = this.selection.size ? this.mm(this.tops[first]) : '';
    for (const b of $('applyZone').querySelectorAll('button')) b.disabled = !this.selection.size;
    $('undo').disabled = !this.history.length;
    $('scope').disabled = this.accent() === null;
    const locked = this.accent();
    $('tip').textContent =
      (locked === null ? '' : t('独立铺料 · ', 'Accent · ') + material(locked).name + ' · ') +
      (this.optimized()
        ? t('叠色 0.08 mm · 结构 0.20 mm', 'Color 0.08 mm · Support 0.20 mm')
        : t('白底 2 × 0.20 mm · 叠色 0.08 mm', 'Base 2 × 0.20 mm · Color 0.08 mm'));
  },
  changed(recolor) {
    this.sync();
    this.dirty = true;
    if (recolor || this.optimized()) {
      analyze();
      return;
    }
    this.updateSteps(null);
    this.display();
    printInfo();
    if (lastPos) inspect(...lastPos);
  },
  show(next) {
    chooseView(next);
  },
  display() {
    const model = mode === 'model',
      map = mode === 'map';
    $('model').hidden = !model;
    box.classList.toggle('solid', model);
    $('look').classList.toggle('on', model);
    $('editMap').classList.toggle('on', map);
    if (!this.on || !raw) return;
    if (map) this.drawMap();
    if (model && this.dirty) {
      const z = Float32Array.from(this.tops, (t) => 0.4 + t * 0.08),
        pixels = preview.data.slice(),
        metal = new Uint8Array(z.length);
      for (let i = 0; i < z.length; i++) {
        if (!original[i * 4 + 3]) pixels.fill(255, i * 4, i * 4 + 4);
        else if (this.accent() === 9 && this.fixed(this.zones[i], i)) metal[i] = 1;
      }
      this.view.set(
        src.width,
        src.height,
        printLength() / Math.max(src.width, src.height),
        z,
        pixels,
        metal
      );
      this.dirty = false;
    }
  },
  drawMap() {
    const image = new ImageData(this.w, this.h);
    const colors = this.colors.map((c) => c.match(/[a-f0-9]{2}/gi).map((k) => parseInt(k, 16)));
    const s = this.selection;
    for (let i = 0; i < this.zones.length; i++) {
      const c = colors[this.zones[i]],
        active = s.has(i);
      const outline =
        active && (!s.has(i - 1) || !s.has(i + 1) || !s.has(i - this.w) || !s.has(i + this.w));
      for (let k = 0; k < 3; k++)
        image.data[i * 4 + k] = outline
          ? 255
          : active
            ? [0, 238, 207][k]
            : 0.55 * c[k] + 0.45 * original[i * 4 + k];
      image.data[i * 4 + 3] = 255;
    }
    dest.getContext('2d').putImageData(image, 0, 0);
  },
  xy(e) {
    const r = box.getBoundingClientRect();
    return [
      clamp(Math.floor(((e.clientX - r.x) * this.w) / r.width), 0, this.w - 1),
      clamp(Math.floor(((e.clientY - r.y) * this.h) / r.height), 0, this.h - 1),
    ];
  },
  paint(e) {
    const [x, y] = this.xy(e),
      [u, v] = this.previous || [x, y],
      steps = Math.max(1, Math.abs(x - u), Math.abs(y - v));
    for (let j = 1; j <= steps; j++) {
      const a = Math.round(u + ((x - u) * j) / steps),
        b = Math.round(v + ((y - v) * j) / steps);
      for (let r = Math.max(0, b - 2); r <= Math.min(this.h - 1, b + 2); r++)
        for (let c = Math.max(0, a - 2); c <= Math.min(this.w - 1, a + 2); c++)
          this.selection.add(r * this.w + c);
    }
    this.previous = [x, y];
    this.drawMap();
    this.sync();
  },
  pick(e) {
    this.select(...this.xy(e));
  },
  select(x, y) {
    if (!raw) return;
    const p = y * this.w + x,
      wand = $('tool').value === 'wand';
    selectPanel($('reliefTab'));
    this.selection = new Set(
      connected(this.w, this.h, p, (i) =>
        wand ? gap(p, i) < 65 : this.zones[i] === this.zones[p] && this.tops[i] === this.tops[p]
      )
    );
    if (mode === 'map') this.drawMap();
    this.sync();
  },
};
