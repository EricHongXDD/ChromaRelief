'use strict';
// 五色档案参与光学计算，丝绸金只作为独立的表面装饰。
const inkKeys = 'CMYKWG';
let inkNames = english
  ? ['Cyan', 'Magenta', 'Yellow', 'Black', 'White', 'Gold']
  : ['青', '品红', '黄', '透黑', '白', '丝绸金'];
let paletteProfiles = [],
  paletteDefault = [],
  inFrame;
function plateSettings() {
  return {
    Excluded: excluded,
    CleanHair: $('cleanHair').checked,
    ColorStrategy: $('colorStrategy').value,
    Compensation: calibration.active(+$('depth').value),
    EvenSkin: $('blush').value === 'even',
    RemoveBlush: $('blush').value !== 'keep',
    Depth: +$('depth').value,
    Long: +$('long').value,
    Layout: +$('layout').value,
    Grain: +$('pitch').value,
    Merge: +$('merge').value,
    Profiles: paletteProfiles.map((p) => (p ? { E: p.E, K: p.K, Height: p.Height } : null)),
  };
}
function plateMaterials() {
  const slots = initial.Palette.Slots;
  $('plateColors').replaceChildren();
  slots.forEach((s, i) => {
    const a = node('div', ''),
      chip = node('i', '', 'sw');
    chip.style.background = i === 5 ? 'linear-gradient(130deg,#DB8512,#FFDB78,#ED9E17)' : s.Hex;
    a.title = i + 1 + ' · ' + inkNames[i] + ' ' + s.ID;
    a.append(chip, inkNames[i]);
    $('plateColors').append(a);
  });
  const n = paletteProfiles.filter(Boolean).length;
  $('plateState').textContent =
    n === 5
      ? t('5 份档案 · PLA Silk+ 13405 独立铺料', '5 profiles · Separate Silk+ Gold 13405')
      : t('已导入 ' + n + ' / 5 份 0.08 mm 耗材档案', n + ' / 5 profiles at 0.08 mm');
  $('plateState').classList.toggle('warn', n !== 5);
  if (calibration.active(+$('depth').value))
    $('plateState').textContent += t(' · 已补偿', ' · Corrected');
  $('addProfiles').hidden = n === 5;
}
function initPlate() {
  const ratio = Math.max(
    photo.naturalWidth / photo.naturalHeight,
    photo.naturalHeight / photo.naturalWidth
  );
  const max = Math.min(244, Math.floor(167.8 * ratio * 10) / 10);
  $('long').max = max;
  $('long').value = Math.min(240, max);
  plateMaterials();
  fit();
}
function showPlateInfo() {
  $('vectorStats').hidden = !plate;
  $('dims').textContent = '—';
  $('layerCount').textContent = '';
  $('printHint').hidden = true;
  $('export').disabled = !plate || working;
  if (!plate) return;
  const m = plate;
  const dims =
    photo.naturalWidth < photo.naturalHeight
      ? [m.Stats.Short, m.Stats.Long]
      : [m.Stats.Long, m.Stats.Short];
  $('dims').textContent =
    [...dims, m.Steps.reduce((a, b) => a + b, 0) / 100].map(mm).join(' × ') + ' mm';
  $('layerCount').textContent = m.Steps.length + t(' 层', ' layers');
  $('grid').textContent = t('网格 ', 'Grid ') + nf(m.Stats.Pixels) + t(' 点', ' samples');
  $('removed').textContent = nf(m.Stats.Removed);
  $('edges').textContent = nf(m.Stats.Raw) + ' → ' + nf(m.Stats.Segments);
  const groups = [];
  for (const h of m.Steps) {
    if (groups.at(-1)?.h === h) groups.at(-1).n++;
    else groups.push({ h, n: 1 });
  }
  $('steps').replaceChildren(
    ...groups.map((s) => node('span', s.n + ' × ' + dec(s.h / 100), s.h === 8 ? 'thin' : ''))
  );
}
function inspectPlate(x, y) {
  if (!plate || x < 0 || x >= plate.W || y < 0 || y >= plate.H) return;
  const a = plate.Inks[plate.px[y * plate.W + x]];
  if (!a?.Stack) return;
  const color = '#' + a.RGB.toString(16).padStart(6, '0').toUpperCase();
  lastPos = [x, y];
  $('pixel').replaceChildren(
    node('span', freeze ? t('已锁定', 'Locked') : t('取色', 'Color')),
    sw(color, 16),
    node('code', color),
    node('strong', 'Z ' + dec(a.Z / 100) + ' mm')
  );
  const recipe = $('recipe');
  recipe.replaceChildren(node('span', t('底 → 面', 'Layers')));
  const parts = [...a.Stack].map((k) => inkKeys.indexOf(k));
  recipe.title = parts.map((i) => inkNames[i]).join(' → ');
  for (let i = 0; i < parts.length; ) {
    const k = parts[i];
    let j = i + 1;
    while (parts[j] === k) j++;
    const chip = sw(initial.Palette.Slots[k].Hex, 21, inkNames[k] + ' × ' + (j - i));
    chip.textContent = j - i;
    chip.style.color = [0, 1, 3].includes(k) ? 'white' : '#162239';
    recipe.append(chip);
    i = j;
  }
}
function layerImage() {
  const { W, H, Steps, Inks, px } = plate,
    index = Number($('layer').value) - 1;
  dest.width = W;
  dest.height = H;
  const ctx = dest.getContext('2d'),
    pic = ctx.createImageData(W, H);
  const cols = Inks.map((d) => {
    const i = inkKeys.indexOf(d.Stack[index]);
    return i === -1 ? 0x353c47 : parseInt(initial.Palette.Slots[i].Hex.slice(1), 16);
  });
  for (let i = 0; i < px.length; i++) {
    const c = cols[px[i]],
      p = i * 4;
    pic.data[p] = c >> 16;
    pic.data[p + 1] = (c >> 8) & 255;
    pic.data[p + 2] = c & 255;
    pic.data[p + 3] = 255;
  }
  ctx.putImageData(pic, 0, 0);
  $('layerText').textContent = t(
    '第 ' + (index + 1) + ' / ' + Steps.length + ' 层',
    'Layer ' + (index + 1) + ' / ' + Steps.length
  );
  $('layerZ').textContent =
    'Z ' + dec(Steps.slice(0, index + 1).reduce((a, b) => a + b, 0) / 100) + ' mm';
}
function paintPlate() {
  if (mode === 'layers') {
    layerImage();
    return;
  }
  if (mode === 'model') {
    if (inFrame === plate) return;
    const { px, W, H, Inks } = plate,
      n = px.length,
      z = new Float32Array(n),
      rgba = new Uint8ClampedArray(n * 4),
      metal = new Uint8Array(n);
    for (let p = 0; p < n; p++) {
      const d = Inks[px[p]],
        col = d.RGB;
      z[p] = d.Z / 100;
      metal[p] = Number(d.Stack.endsWith('G'));
      rgba[p * 4] = col >> 16;
      rgba[p * 4 + 1] = (col >> 8) & 255;
      rgba[p * 4 + 2] = col & 255;
      rgba[p * 4 + 3] = 255;
    }
    reliefView.set(W, H, plate.Stats.Long / Math.max(W, H), z, rgba, metal);
    inFrame = plate;
    return;
  }
  dest.width = plate.proof.width;
  dest.height = plate.proof.height;
  dest.getContext('2d').drawImage(plate.proof, 0, 0);
}
async function refreshPlate() {
  if (!vector || !imageKey || exporting) return;
  const desired = mode;
  const id = startJob(t('正在求解叠色与矢量轮廓…', 'Tracing contours and solving colors…'));
  resetResults();
  inFrame = null;
  changeView();
  $('grid').textContent = '';
  $('vectorStats').hidden = true;
  if (!paletteProfiles.every(Boolean)) {
    busy();
    ready();
    paintPortraitControls(null, 0, photo, () => {});
    return;
  }
  const size = $('long');
  if (!size.checkValidity() || !size.value || +size.max < 40) {
    failed(t('长边范围 40 – ' + size.max + ' mm', 'Long edge must be 40 – ' + size.max + ' mm'));
    return;
  }
  try {
    const settings = plateSettings();
    const data = await api().Preview(id, imageKey, JSON.stringify(settings));
    if (id !== serial) return;
    data.px = unpack(data.Labels);
    delete data.Labels;
    data.settings = settings;
    data.proof = new Image();
    data.proof.src = 'data:image/png;base64,' + data.PNG;
    delete data.PNG;
    await data.proof.decode();
    const mask = await portraitMask(data);
    if (id !== serial) return;
    maskImage = mask;
    settings.PreviewKey = data.Key;
    plate = data;
    paintPortraitControls(plate, excluded, photo, (i) => {
      if (working || plate !== data) return;
      excluded ^= 1 << i;
      refreshPlate();
    });
    $('layer').max = data.Steps.length;
    $('layer').value = data.Steps.lastIndexOf(8) + 1 || 1;
    mode = desired === 'orig' || (desired === 'areas' && !mask) ? 'preview' : desired;
    changeView();
    fit();
    inspectPlate(Math.floor(data.W / 2), Math.floor(data.H / 2));
    busy();
    ready();
  } catch (e) {
    if (id === serial) {
      plate = null;
      failed(e);
    }
  }
}
$('layer').oninput = () => {
  if (plate) layerImage();
};
for (const id of ['long', 'layout', 'depth', 'pitch', 'merge'])
  $(id).onchange = () => {
    if (id === 'depth' && $('depth').value !== '10' && $('colorStrategy').value === 'jade')
      $('colorStrategy').value = 'standard';
    if (['long', 'layout', 'pitch'].includes(id)) excluded = 0;
    if (id === 'depth') plateMaterials();
    refreshPlate();
  };
$('colorStrategy').onchange = () => {
  if ($('colorStrategy').value === 'jade') $('depth').value = '10';
  plateMaterials();
  refreshPlate();
};
$('long').oninput = () => {
  $('export').disabled = true;
};
$('plateReset').onclick = () => {
  for (const id of ['layout', 'depth', 'pitch', 'merge', 'blush', 'colorStrategy']) {
    const el = $(id);
    el.selectedIndex = Math.max(
      0,
      [...el.options].findIndex((o) => o.defaultSelected)
    );
  }
  $('cleanHair').checked = true;
  excluded = 0;
  initPlate();
  refreshPlate();
};
