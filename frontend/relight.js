'use strict';
// 正交投影。将等高平台作为带纹理的水平面，对相邻高度不等的网格构造垂直四边形。
// 从低到高逐段绘制，同段侧壁按观察方向排序。无需显卡或网络。
class ReliefView {
  constructor(canvas, pick) {
    this.el = canvas;
    this.ctx = canvas.getContext('2d');
    this.pick = pick;
    this.az = 225;
    this.gain = 1;
    this.spin = 0;
    this.tilt = 0;
    this.zoom = 1;
    let press;
    canvas.onpointerdown = (e) => {
      if (e.button || !e.isPrimary) return;
      e.stopPropagation();
      canvas.setPointerCapture(e.pointerId);
      press = [e.clientX, e.clientY, this.spin, this.tilt, false];
    };
    canvas.onpointermove = (e) => {
      if (!press || !e.isPrimary) return;
      const dx = e.clientX - press[0],
        dy = e.clientY - press[1];
      if (Math.abs(dx) + Math.abs(dy) < 4 && !press[4]) return;
      press[4] = true;
      this.spin = press[2] + dx * 0.009;
      this.tilt = Math.max(-1.46, Math.min(1.46, press[3] + dy * 0.009));
      this.schedule();
    };
    canvas.onpointerup = (e) => {
      if (!press) return;
      if (!press[4]) this.hit(e);
      press = null;
    };
    canvas.onpointercancel = () => (press = null);
  }
  reset(angled = false) {
    this.spin = angled ? -0.28 : 0;
    this.tilt = angled ? 0.77 : 0;
    this.zoom = 1;
    this.draw();
  }
  schedule() {
    if (!this.frame)
      this.frame = requestAnimationFrame(() => {
        this.frame = 0;
        this.draw();
      });
  }
  set(w, h, step, z, pixels, metal) {
    Object.assign(this, { w, h, step, z, pixels, metal });
    const levels = [...new Set(z)].filter((v) => v > 0).sort((a, b) => a - b);
    this.max = levels.at(-1) || 0;
    const size = 1280 / Math.max(w, h);
    this.el.width = Math.round(size * w);
    this.el.height = Math.round(size * h);
    this.planes = levels.map((top, j) => {
      const bottom = levels[j - 1] || 0,
        edges = [],
        cv = document.createElement('canvas');
      cv.width = w;
      cv.height = h;
      // 只保留外露的壁面，并合并共线且同色的边。
      const edge = (x, y, dx, dy, nx, ny, p) => {
        const last = edges.at(-1),
          col = pixels[p * 4] * 65536 + pixels[p * 4 + 1] * 256 + pixels[p * 4 + 2];
        if (
          last &&
          last.nx === nx &&
          last.ny === ny &&
          last.x2 === x &&
          last.y2 === y &&
          last.col === col
        ) {
          last.x2 += dx;
          last.y2 += dy;
        } else edges.push({ x, y, x2: x + dx, y2: y + dy, nx, ny, col });
      };
      for (let y = 0; y < h; y++)
        for (let x = 0; x < w; x++) {
          let i = y * w + x;
          if (z[i] < top) continue;
          if (!x || z[i - 1] < top) edge(x, y, 0, 1, -1, 0, i);
          if (x === w - 1 || z[i + 1] < top) edge(x + 1, y, 0, 1, 1, 0, i);
          if (!y || z[i - w] < top) edge(x, y, 1, 0, 0, -1, i);
          if (y === h - 1 || z[i + w] < top) edge(x, y + 1, 1, 0, 0, 1, i);
        }
      return { top, bottom, edges, cv };
    });
    this.shade();
  }
  shade() {
    if (!this.planes) return;
    const { w, h, z, pixels, metal, step } = this,
      angle = (this.az * Math.PI) / 180,
      lx = Math.cos(angle),
      ly = Math.sin(angle);
    const data = new Map(this.planes.map((p) => [p.top, new ImageData(w, h)]));
    const taps = [];
    for (let k = 0.65; k <= Math.min(50, (this.max / step) * 2 + 1); k += 0.85)
      taps.push([Math.round(k * lx), Math.round(k * ly), k * step]);
    for (let y = 0; y < h; y++)
      for (let x = 0; x < w; x++) {
        const p = y * w + x,
          t = z[p];
        if (!t) continue;
        const a = data.get(t).data,
          i = p * 4;
        let shadow = 0;
        for (const [dx, dy, d] of taps) {
          if (x + dx < 0 || x + dx >= w || y + dy < 0 || y + dy >= h) break;
          const rise = z[p + dx + w * dy] - t;
          if (rise > 0)
            shadow = Math.max(shadow, Math.min(1, (rise / d - 0.22) * 1.25) / (1 + d * 0.17));
          if (shadow > 0.94) break;
        }
        const slope =
          (x && x < w - 1 ? (z[p + 1] - z[p - 1]) * lx : 0) +
          (y && y < h - 1 ? (z[p + w] - z[p - w]) * ly : 0);
        const bevel = Math.max(-1, Math.min(1, -slope / step));
        const silk = metal?.[p],
          grain = Math.sin(((x + y) * step * 2 * Math.PI) / 0.57);
        const glint = silk
          ? Math.pow(0.5 + 0.5 * Math.cos(8 * ((x / w) * lx + (y / h) * ly) + angle), 5)
          : 0;
        const light =
          (1 - shadow * 0.49) * (1 + bevel * 0.17 + grain * (silk ? 0.045 : 0.012) + glint * 0.095);
        for (let c = 0; c < 3; c++)
          a[i + c] = pixels[i + c] * light + Math.max(0, bevel) * 13 + glint * 17;
        a[i + 3] = 255;
      }
    for (const p of this.planes) p.cv.getContext('2d').putImageData(data.get(p.top), 0, 0);
    this.draw();
  }
  draw() {
    if (!this.planes) return;
    const { ctx: c, w, h, el, gain, tilt, spin, step } = this;
    const u = Math.cos(spin),
      v = Math.sin(spin),
      cs = Math.cos(tilt),
      sn = Math.sin(tilt);
    const dz = (sn * gain) / step;
    const scale =
      this.zoom *
      Math.min(
        el.width / (w * Math.abs(u) + h * Math.abs(v)),
        el.height / ((h * Math.abs(u) + w * Math.abs(v)) * cs + Math.abs(dz) * this.max)
      );
    const matrix = (t) =>
      new DOMMatrix([
        u * scale,
        v * cs * scale,
        -v * scale,
        u * cs * scale,
        el.width / 2,
        el.height / 2 + dz * (this.max / 2 - t) * scale,
      ]).translate(-w / 2, -h / 2);
    c.resetTransform();
    c.clearRect(0, 0, el.width, el.height);
    c.imageSmoothingEnabled = false;
    const lx = Math.cos((this.az * Math.PI) / 180),
      ly = Math.sin((this.az * Math.PI) / 180);
    for (const p of this.planes) {
      const m = matrix(p.top);
      p.inverse = m.inverse();
      c.setTransform(m);
      if (Math.abs(sn) > 0.001) {
        const dy = ((p.top - p.bottom) * dz) / cs;
        const faces = p.edges.filter((f) => (v * f.nx + u * f.ny) * sn > 0);
        faces.sort((a, b) => sn * (v * (a.x - b.x) + u * (a.y - b.y)));
        c.lineWidth = 0.65 / scale;
        for (const f of faces) {
          const { x, y, x2, y2, col } = f;
          const shade = 0.62 + 0.26 * (f.nx * lx + f.ny * ly);
          c.fillStyle = c.strokeStyle =
            'rgb(' +
            [col >> 16, (col >> 8) & 255, col & 255].map((n) => Math.round(n * shade)).join(',') +
            ')';
          c.beginPath();
          c.moveTo(x, y);
          c.lineTo(x2, y2);
          c.lineTo(x2 + v * dy, y2 + u * dy);
          c.lineTo(x + v * dy, y + u * dy);
          c.closePath();
          c.fill();
          c.stroke();
        }
      }
      c.drawImage(p.cv, 0, 0);
    }
    c.resetTransform();
  }
  hit(e) {
    const r = this.el.getBoundingClientRect();
    const point = new DOMPoint(
      ((e.clientX - r.left) * this.el.width) / r.width,
      ((e.clientY - r.top) * this.el.height) / r.height
    );
    for (const p of [...this.planes].reverse()) {
      const pos = point.matrixTransform(p.inverse),
        x = Math.floor(pos.x),
        y = Math.floor(pos.y);
      if (x >= 0 && x < this.w && y >= 0 && y < this.h && this.z[y * this.w + x] === p.top) {
        this.pick?.(x, y);
        return;
      }
    }
  }
}
