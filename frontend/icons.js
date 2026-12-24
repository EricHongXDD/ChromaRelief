'use strict';
// 共用 24 单位图标网格，颜色由控件的状态决定。
const shapes = {
  calibration: 'M3 8V4h4m10 0h4v4M3 16v4h4m10 0h4v-4M7 7h10v10H7zM7 12h10M12 7v10',
  folder: 'M3 7V5a1 1 0 0 1 1-1h5l2.5 2.5H20a1 1 0 0 1 1 1V10M3 7v12a1 1 0 0 0 1 1h15l3-10H6l-3 9',
  export: 'M12 3v12m-5-5 5 5 5-5M4 15v4a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-4',
  photo:
    'M5 3.5h14q2 0 2 2v13q0 2-2 2H5q-2 0-2-2v-13q0-2 2-2ZM3 17l4-4 4 4 6-7 4 4M10 8.5a1.5 1.5 0 1 0-3 0 1.5 1.5 0 1 0 3 0Z',
  split: 'M12 2v20M9 5H5Q3 5 3 7v10q0 2 2 2h4m6 0h4q2 0 2-2V7q0-2-2-2h-4m1 4 4-4m-4 9 5-5m-5 10 5-5',
  layers: 'M2 8l10-5 10 5-10 5ZM2 13l10 5 10-5M4 18l8 4 8-4',
  stack: 'M2 7l10-5 10 5-10 5ZM2 11v2l10 5 10-5v-2M2 16v1l10 5 10-5v-1',
  palette:
    'M12 2.5a9.5 9.5 0 1 0 0 19c2.7 0 3.1-2 1.8-3.5-1.5-1.8-.6-3.7 2-3.7h1.7c3 0 4.4-1.8 4-4.8C20.9 5.3 16.7 2.5 12 2.5ZM7.7 9a1 1 0 1 0-2 0 1 1 0 1 0 2 0Zm5-2a1 1 0 1 0-2 0 1 1 0 1 0 2 0Zm5 2a1 1 0 1 0-2 0 1 1 0 1 0 2 0Zm-10 5a1 1 0 1 0-2 0 1 1 0 1 0 2 0Z',
  spool:
    'M3 12a5 9 0 1 0 10 0 5 9 0 1 0-10 0ZM8 3h8a5 9 0 1 1 0 18H8m-.9-9a1 2 0 1 0 2 0 1 2 0 1 0-2 0ZM12 4c5 3 5 14 0 16m4-17c4 4 4 14 0 18',
  heat: 'M12 2C10 6 5 10 5 14a7 7 0 0 0 14 0c0-4-5-8-7-12Zm-2 14q2 2 4 0',
  map: 'M2.5 5l6-2.5 7 3 6-2.5v16l-6 2.5-7-3-6 2.5Zm6-2v15m7-12v15',
  cube: 'M12 2.5 21 7v10l-9 4.5L3 17V7Zm0 19v-10L3 7m9 4.5L21 7',
  slice: 'M3 12l9-4 9 4-9 4ZM3 7l9-4 9 4M3 17l9 4 9-4',
  face: 'M3 8V5q0-2 2-2h3m8 0h3q2 0 2 2v3m0 8v3q0 2-2 2h-3m-8 0H5q-2 0-2-2v-3m5-7v2m8-2v2m-8 4q4 4 8 0',
  front: 'M5 3h14q2 0 2 2v14q0 2-2 2H5q-2 0-2-2V5q0-2 2-2Z',
  expand: 'M3 9V3h6m6 0h6v6M3 15v6h6m6 0h6v-6',
  collapse: 'M9 3v6H3m12-6v6h6M3 15h6v6m6 0v-6h6',
  drag: 'M8 7l-5 5 5 5m8-10 5 5-5 5',
  fit: 'M4 9V4h5m6 0h5v5M4 15v5h5m6 0h5v-5M8 8h8v8H8Z',
  landscape: 'M2 19 9 6l7 13Zm11-6 3-5 6 11h-6m4-15a1.6 1.6 0 1 0-3.2 0 1.6 1.6 0 1 0 3.2 0Z',
  language: 'M2 5h12M8 2v3m3 0q-1 9-9 13M5 9q1 4 6 7m0 5 5.5-14L22 21m-9.5-4h8',
  sun: 'M17 12a5 5 0 1 0-10 0 5 5 0 1 0 10 0ZM12 2v2m0 16v2M2 12h2m16 0h2M5 5l1.5 1.5m11 11L19 19M5 19l1.5-1.5m11-11L19 5',
  moon: 'M20.5 14A9 9 0 1 1 10 3.5 8 8 0 0 0 20.5 14Z',
  info: 'M21.5 12a9.5 9.5 0 1 0-19 0 9.5 9.5 0 1 0 19 0ZM12 11v6m0-10v.6',
  dropper: 'M15 4a3 3 0 0 1 5 5l-3 3-5-5ZM12 7l-1.5-1.5M17 12l1.5 1.5M13 8l-9 9-1 4 4-1 9-9',
  list: 'M9 6h12M9 12h12M9 18h12M3 6h1m-1 6h1m-1 6h1',
  right: 'M9 5l7 7-7 7',
  plus: 'M5 12h14M12 5v14',
  minus: 'M5 12h14',
  tune: 'M3 7h4m4 0h10M3 17h10m4 0h4M11 7a2 2 0 1 0-4 0 2 2 0 1 0 4 0Zm6 10a2 2 0 1 0-4 0 2 2 0 1 0 4 0Z',
  wand: 'M3 18l12-12 3 3L6 21Zm8-8 3 3M5 3v4M3 5h4m12 9v5m-2.5-2.5h5M20 1v3m-1.5-1.5h3',
  reset: 'M4 4v6h6m-6 0a8.5 8.5 0 1 1 .4 6',
  undo: 'M4 10h11a6 6 0 0 1 0 12H8M3 10l6-6m-6 6 6 6',
  printer: 'M6 8V3h12v5M6 17H4q-2 0-2-2v-5q0-2 2-2h16q2 0 2 2v5q0 2-2 2h-2M6 14h12v7H6Zm12-3h.5',
  minimize: 'M4 12h16',
  maximize: 'M5 5h14v14H5Z',
  restore: 'M4 8h12v12H4ZM8 8V4h12v12h-4',
  close: 'M5 5l14 14M19 5 5 19',
  tick: 'M4 13l5 5L20 6',
};
function setIcon(el, key) {
  const n = 'http://www.w3.org/2000/svg',
    s = document.createElementNS(n, 'svg'),
    path = document.createElementNS(n, 'path');
  s.setAttribute('viewBox', '0 0 24 24');
  s.setAttribute('aria-hidden', 'true');
  path.setAttribute('d', shapes[key]);
  s.append(path);
  el.replaceChildren(s);
}
for (const el of document.querySelectorAll('[data-icon]')) setIcon(el, el.dataset.icon);
