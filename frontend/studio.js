'use strict';
// 共享画布与任务状态。两个工作区使用同一张原图，所有文件操作经桌面绑定完成。
const $ = (id) => document.getElementById(id);
const query = (s) => Array.from(document.querySelectorAll(s));
const langKey = 'chromarelief.lang';
const pref = (key, fallback) => {
  try {
    return localStorage.getItem(key) ?? fallback;
  } catch {
    return fallback;
  }
};
let english = pref(langKey, navigator.language.startsWith('zh') ? 'zh' : 'en') === 'en';
const t = (zh, en) => (english ? en : zh);
const api = () => window.go.main.Desktop;
const src = document.createElement('canvas'),
  dest = $('result'),
  stage = $('stage'),
  box = $('canvasBox'),
  photo = $('photo');
let initial,
  stock = [],
  imageName = '',
  imageKey = '',
  sample = false,
  vector = false;
let original, raw, preview, heatmap, maskImage, plate;
let zoom = 1,
  panX = 0,
  panY = 0,
  split = 0.5,
  mode = 'split',
  freeze = false,
  drag = false,
  press,
  lastPos;
let serial = 0,
  reading = 0,
  working = false,
  exporting = false,
  stockExcluded = 0,
  excluded = 0;
const clamp = (n, a, b) => Math.max(a, Math.min(b, n));
const dec = (n) => n.toFixed(2),
  mm = (n) => +n.toFixed(2);
const nf = (n) => n.toLocaleString(english ? 'en-US' : 'zh-CN');
const hex = (a) =>
  '#' +
  Array.from(a, (x) => x.toString(16).padStart(2, '0'))
    .join('')
    .toUpperCase();
function node(tag, text, cls = '') {
  const el = document.createElement(tag);
  el.className = cls;
  el.textContent = text;
  return el;
}
function sw(h, w = 18, label = '') {
  const el = node('i', '', 'sw');
  Object.assign(el.style, { width: w + 'px', height: w + 'px', background: h });
  el.title = label;
  return el;
}
function encodeBytes(a) {
  let b = '';
  for (let i = 0; i < a.length; i += 16384) b += String.fromCharCode(...a.subarray(i, i + 16384));
  return btoa(b);
}
function unpack(text) {
  const raw = atob(text),
    out = new Uint8Array(raw.length);
  for (let i = 0; i < raw.length; i++) out[i] = raw.charCodeAt(i);
  return out;
}
function message(text = '', error = false) {
  const el = $('message');
  clearTimeout(el.timer);
  el.hidden = !text;
  el.textContent = text;
  el.classList.toggle('error', error);
  if (text) el.timer = setTimeout(() => (el.hidden = true), error ? 8500 : 4200);
}
function showError(e) {
  let reason = String(e?.message || e || '');
  if (reason.includes('context canceled')) return;
  message(reason || t('操作失败，请重试', 'Unable to complete the action'), true);
}
function setStatus(text, state = 'ok') {
  $('status').textContent = text;
  $('status').dataset.state = state;
}
function busy(text = '') {
  working = !!text;
  $('busy').hidden = !text;
  $('busyText').textContent = text;
  $('retry').hidden = true;
  for (const id of ['export', 'save', 'rankBtn']) $(id).disabled = true;
  if (working) setStatus(t('处理中', 'Processing'), 'busy');
  $('tabs').inert = working;
  for (const id of ['panel', 'rail', 'open']) $(id).inert = exporting;
  $('faceList').inert = working;
}
function startJob(text) {
  message();
  busy(text);
  return ++serial;
}
function stopJob() {
  const id = serial++;
  if (working) api().Cancel(id).catch(showError);
  exporting = false;
  busy();
  ready();
}
function ready() {
  if (working) return;
  const valid = vector ? !!plate : !!raw;
  $('save').disabled = !valid;
  $('rankBtn').disabled = !raw;
  if (vector) showPlateInfo();
  else printInfo();
  if (valid) setStatus(t('就绪', 'Ready'));
  else if (vector && !paletteProfiles.every(Boolean))
    setStatus(t('等待档案', 'Profiles needed'), 'warn');
  else setStatus(t('待计算', 'Not calculated'), 'warn');
}
function failed(e) {
  busy();
  ready();
  $('retry').hidden = false;
  showError(e);
}
const reliefView = new ReliefView($('model'), (x, y) => {
  if (vector) inspectPlate(x, y);
  else if (regions.on && raw) {
    inspect(x, y);
    regions.select(x, y);
  }
});
function selectPanel(tab) {
  for (const button of query('#panelTabs button')) {
    const active = button === tab;
    button.setAttribute('aria-selected', String(active));
    button.tabIndex = active ? 0 : -1;
    $(button.getAttribute('aria-controls')).hidden = vector || !active;
  }
  $('portrait').hidden = !vector && tab !== $('settingsTab');
  $('scroll').scrollTop = 0;
}
function workspace(isVector) {
  vector = isVector;
  $('usePlate').setAttribute('aria-pressed', String(vector));
  $('useStock').setAttribute('aria-pressed', String(!vector));
  $('plate').hidden = !vector;
  $('panelTabs').hidden = vector;
  $('evenLabel').hidden = vector;
  $('blushField').hidden = !vector;
  selectPanel($('choiceTab'));
  resetView();
  if (!imageKey) return;
  if (vector) {
    mode = 'preview';
    initPlate();
    refreshPlate();
  } else {
    mode = regions.on ? 'map' : 'split';
    resizeImage();
  }
}
function rerun() {
  if (!imageKey || exporting) return;
  if (vector) refreshPlate();
  else analyze();
}
function filename() {
  const suffix = { jade: '-BlueGreen', protect: '-Protect' }[plate?.settings?.ColorStrategy] || '';
  const palette = 'CMYKW-Gold' + suffix + (plate?.settings?.Compensation ? '-Cal' : '');
  return (
    (sample ? 'ChromaRelief' : imageName.replace(/\.[^.]+$/, '')) +
    '-' +
    (vector ? palette : regions.on ? 'Relief' : '7C')
  );
}

async function openImage(file, example = false) {
  if (exporting) return;
  const ticket = ++reading;
  try {
    let source,
      name,
      key = '';
    if (example) {
      source = 'sample.svg';
      name = t('湖畔列车', 'Lakeside Express');
    } else if (file) {
      if (file.size > 96 * 1024 * 1024 || !/^image\/(png|jpg|jpeg|webp|avif|bmp)$/i.test(file.type))
        throw Error(
          t(
            '选择 96 MB 内的 PNG、JPEG、WebP、AVIF 或 BMP 图片',
            'Choose a PNG, JPEG, WebP, AVIF or BMP up to 96 MB'
          )
        );
      name = file.name || 'Clipboard.png';
      source = 'data:' + file.type + ';base64,' + encodeBytes(new Uint8Array(await file.arrayBuffer()));
    } else {
      const item = await api().OpenImage(t('打开图片', 'Open image'));
      if (!item?.Data) return;
      source = 'data:image/' + item.Kind + ';base64,' + item.Data;
      name = item.Name;
      key = item.Key;
    }
    if (ticket !== reading) return;
    const tmp = new Image();
    tmp.src = source;
    await tmp.decode();
    if (ticket !== reading) return;
    const w = tmp.naturalWidth,
      h = tmp.naturalHeight;
    if (!w || !h || w * h > 24000000 || Math.max(w, h) > 8192)
      throw Error(
        t(
          '尺寸上限为 2400 万像素，单边不超过 8192 像素',
          'Maximum 24 megapixels and 8,192 pixels per side'
        )
      );
    if (!key) {
      let bytes;
      if (/^data:image\/(png|jpeg|jpg);/i.test(source)) bytes = source.split(',')[1];
      else {
        const canvas = document.createElement('canvas');
        canvas.width = w;
        canvas.height = h;
        canvas.getContext('2d').drawImage(tmp, 0, 0);
        bytes = canvas.toDataURL().split(',')[1];
      }
      const entry = await api().AttachImage(name, bytes);
      key = entry.Key;
    }
    if (ticket !== reading) return;
    stopJob();
    photo.src = source;
    await photo.decode();
    if (ticket !== reading) return;
    sample = example;
    imageName = name;
    imageKey = key;
    $('fileinfo').textContent = name;
    $('demoTag').hidden = !sample;
    $('resolution').textContent = w + ' × ' + h + ' px';
    box.hidden = false;
    regions.fresh = true;
    raw = null;
    plate = null;
    maskImage = null;
    freeze = false;
    lastPos = null;
    excluded = stockExcluded = 0;
    split = 0.5;
    resetView();
    $('layout').value = '-1';
    if (vector) {
      mode = 'preview';
      initPlate();
      refreshPlate();
    } else {
      mode = 'split';
      resizeImage();
    }
  } catch (e) {
    if (ticket === reading) showError(e);
  }
}
function resetView() {
  zoom = 1;
  panX = panY = 0;
  press = null;
  drag = false;
  freeze = false;
  if (mode === 'model') reliefView.reset(true);
  fit();
}
function fit() {
  if (box.hidden || !photo.naturalWidth) return;
  const w = photo.naturalWidth,
    h = photo.naturalHeight,
    gap = stage.clientWidth > 760 ? 78 : 44;
  const scale = Math.min((stage.clientWidth - gap) / w, Math.max(1, stage.clientHeight - 26) / h) * zoom;
  const width = w * scale,
    height = h * scale;
  const limitX = Math.max(0, (width - stage.clientWidth) / 2),
    limitY = Math.max(0, (height - stage.clientHeight) / 2);
  panX = clamp(panX, -limitX, limitX);
  panY = clamp(panY, -limitY, limitY);
  stage.classList.toggle('movable', !!(limitX || limitY));
  Object.assign(box.style, {
    width: width + 'px',
    height: height + 'px',
    left: 'calc(50% + ' + panX + 'px)',
    top: 'calc(50% + ' + panY + 'px)',
  });
  if (limitX) split = clamp(split, (limitX - panX + 18) / width, 1 - (limitX + panX + 18) / width);
  $('rule').firstElementChild.style.transform = 'translateY(' + -panY + 'px)';
  updateDivider();
  $('percent').textContent = Math.round(zoom * 100) + '%';
  $('minus').disabled = zoom <= 0.5;
  $('plus').disabled = zoom >= 8;
}
function magnify(value, x = 0, y = 0) {
  const next = clamp(value, 0.5, 8);
  panX = x + ((panX - x) * next) / zoom;
  panY = y + ((panY - y) * next) / zoom;
  zoom = next;
  fit();
}
function updateDivider() {
  $('rule').setAttribute('aria-valuenow', Math.round(split * 100));
  $('rule').style.left = split * 100 + '%';
  $('left').hidden = mode !== 'split' || split < 0.15;
  $('right').hidden = mode !== 'split' || split > 0.85;
  dest.style.clipPath = mode === 'split' ? 'inset(0 0 0 ' + split * 100 + '%)' : 'none';
}
function changeView() {
  const valid = vector ? !!plate : !!raw;
  const raised = vector || regions.on;
  const enabled = {
    map: !vector && raised,
    model: raised,
    heat: !vector,
    layers: vector,
    areas: !!maskImage,
  };
  if (!valid || enabled[mode] === false) mode = 'orig';
  for (const b of query('#tabs button')) {
    const key = b.dataset.mode;
    b.hidden = enabled[key] === false;
    b.disabled = !valid && key !== 'orig';
    b.setAttribute('aria-pressed', String(key === mode));
  }
  $('viewer').classList.toggle('crowded', query('#tabs button:not([hidden])').length > 5);
  $('regionKey').hidden = mode !== 'areas';
  $('legend').hidden = mode !== 'heat';
  $('rule').hidden = mode !== 'split';
  $('slices').hidden = mode !== 'layers';
  $('lighting').hidden = mode !== 'model';
  $('model').hidden = mode !== 'model';
  box.classList.toggle('solid', mode === 'model');
  photo.hidden = mode === 'model' || (!!maskImage && mode === 'areas');
  dest.hidden = ['model', 'orig'].includes(mode);
  if (valid) {
    if (mode === 'areas' && maskImage) {
      dest.width = maskImage.width;
      dest.height = maskImage.height;
      const c = dest.getContext('2d');
      c.drawImage(photo, 0, 0, dest.width, dest.height);
      c.drawImage(maskImage, 0, 0);
    } else if (vector) paintPlate();
    else {
      dest.width = src.width;
      dest.height = src.height;
      if (mode === 'map' || mode === 'model') regions.display();
      else dest.getContext('2d').putImageData(mode === 'heat' ? heatmap : preview, 0, 0);
    }
  }
  updateDivider();
}
function chooseView(next) {
  const before = mode;
  mode = next;
  changeView();
  if ((mode === 'model' || before === 'model') && mode !== before) resetView();
}
function pointer(e) {
  if (mode === 'model' || (vector ? !plate : !raw)) return;
  const rect = box.getBoundingClientRect(),
    u = clamp((e.clientX - rect.left) / rect.width, 0, 1),
    v = clamp((e.clientY - rect.top) / rect.height, 0, 1);
  if (drag) {
    split = u;
    updateDivider();
  }
  if (freeze) return;
  const w = vector ? plate.W : src.width,
    h = vector ? plate.H : src.height;
  const x = Math.min(w - 1, Math.floor(u * w)),
    y = Math.min(h - 1, Math.floor(v * h));
  if (vector) inspectPlate(x, y);
  else inspect(x, y);
}

// 拖柄、取色与移动共用一个指针序列，避免松开拖柄时锁定色点。
box.onpointerdown = (e) => {
  if (mode === 'model' || !e.isPrimary || e.button !== 0) return;
  const rect = box.getBoundingClientRect();
  drag = mode === 'split' && Math.abs(e.clientX - rect.left - split * rect.width) < 18;
  box.setPointerCapture(e.pointerId);
  if (drag) {
    freeze = false;
    pointer(e);
  } else press = { x: e.clientX, y: e.clientY, panX, panY, moved: false };
};
box.onpointermove = (e) => {
  if (!e.isPrimary) return;
  if (press) {
    const dx = e.clientX - press.x,
      dy = e.clientY - press.y;
    if (!press.moved && Math.hypot(dx, dy) < 4) return;
    press.moved = true;
    panX = press.panX + dx;
    panY = press.panY + dy;
    stage.classList.add('panning');
    fit();
  } else pointer(e);
};
box.onpointerup = box.onpointercancel = (e) => {
  if (!e.isPrimary) return;
  if (e.type === 'pointerup' && press && !press.moved) {
    if (mode === 'map') regions.pick(e);
    const old = freeze;
    freeze = false;
    pointer(e);
    freeze = !old;
    if (lastPos) (vector ? inspectPlate : inspect)(...lastPos);
  }
  drag = false;
  press = null;
  stage.classList.remove('panning');
};
$('rule').onkeydown = (e) => {
  const d = { ArrowLeft: -0.025, ArrowRight: 0.025, Home: -1, End: 1 }[e.key];
  if (d) {
    e.preventDefault();
    split = clamp(split + d, 0, 1);
    fit();
  }
};
$('plus').onclick = () => magnify(zoom * 1.25);
$('minus').onclick = () => magnify(zoom / 1.25);
$('fit').onclick = $('percent').onclick = resetView;
stage.addEventListener(
  'wheel',
  (e) => {
    e.preventDefault();
    const r = stage.getBoundingClientRect();
    magnify(
      zoom * Math.exp(-e.deltaY * 0.0015),
      e.clientX - r.x - r.width / 2,
      e.clientY - r.y - r.height / 2
    );
  },
  { passive: false }
);
new ResizeObserver(fit).observe(stage);

async function save(kind, payload, suffix = '') {
  try {
    const saved = await api().Save(
      t('另存为', 'Save as'),
      filename() + suffix + '.' + kind,
      kind,
      payload
    );
    if (saved) message(t('已保存 ', 'Saved ') + saved);
  } catch (e) {
    showError(e);
  }
}
$('save').onclick = () => {
  try {
    let target = mode === 'model' ? $('model') : dest;
    if (mode === 'orig') {
      target = document.createElement('canvas');
      target.width = photo.naturalWidth;
      target.height = photo.naturalHeight;
      target.getContext('2d').drawImage(photo, 0, 0);
    }
    save('png', target.toDataURL().split(',')[1], '-' + (mode === 'split' ? 'preview' : mode));
  } catch (e) {
    showError(e);
  }
};
$('export').onclick = async () => {
  if (working || exporting || $('export').disabled) return;
  exporting = true;
  const id = startJob(t('正在生成 3MF…', 'Building 3MF…'));
  try {
    const payload = vector ? plate.settings : stockProject();
    const saved = await api().Export(
      id,
      t('保存 3MF 工程', 'Save 3MF project'),
      filename() + '.3mf',
      vector ? imageKey : '',
      JSON.stringify(payload)
    );
    if (id === serial && saved) message(t('已保存 ', 'Saved ') + saved);
  } catch (e) {
    if (id === serial) showError(e);
  } finally {
    if (id === serial) {
      exporting = false;
      busy();
      ready();
    }
  }
};
$('abort').onclick = () => {
  const wasExport = exporting;
  stopJob();
  if (!wasExport) {
    $('retry').hidden = false;
    changeView();
  }
  message(t('已取消', 'Canceled'));
};
$('retry').onclick = rerun;
$('message').onclick = () => message();
$('tabs').onclick = (e) => {
  const b = e.target.closest('[data-mode]');
  if (b && !b.disabled) chooseView(b.dataset.mode);
};
