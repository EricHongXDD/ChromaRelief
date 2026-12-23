'use strict';
// 库存模式保留三到十层的配方字节，导出不通过预览颜色反推耗材。
let profiles = Array(9).fill(null),
  ranks = [],
  rows = [],
  active = 0;
const stride = () => (+$('layers').value > 6 ? 10 : 8);
const material = (i) =>
  i === 9
    ? { name: t('丝绸金', 'Silk+ Gold'), hex: '#F4A925', id: '13405', en: 'PLA Silk+ Gold' }
    : stock[i];
const others = (r) =>
  stock
    .filter((_, i) => !r.IDs.includes(i))
    .map((a) => a.name)
    .join(t('、', ' / '));
function printLength() {
  return clamp(Math.round(+$('length').value) || 150, 15, +$('length').max);
}
function resizeImage() {
  if (!imageKey || vector) return;
  stockExcluded = 0;
  const size = +$('size').value,
    w = photo.naturalWidth,
    h = photo.naturalHeight;
  const long = Math.max(w, h),
    short = Math.min(w, h);
  const scaleAt = (mm) => Math.min(1, (size < 1 ? Math.floor(mm / size + 1e-7) : size) / long);
  let maxMM = Math.min(210, Math.floor((120 * long) / short));
  while (
    maxMM > 120 &&
    maxMM * Math.round(short * scaleAt(maxMM)) > 120 * Math.round(long * scaleAt(maxMM))
  )
    maxMM--;
  $('length').max = maxMM;
  $('length').value = printLength();
  const scale = scaleAt(printLength());
  src.width = Math.max(1, Math.round(w * scale));
  src.height = Math.max(1, Math.round(h * scale));
  const c = src.getContext('2d', { willReadFrequently: true });
  c.imageSmoothingQuality = 'high';
  c.drawImage(photo, 0, 0, src.width, src.height);
  original = c.getImageData(0, 0, src.width, src.height).data;
  $('grid').textContent = t('网格 ', 'Grid ') + src.width + ' × ' + src.height;
  regions.resize();
  fit();
  analyze();
}
function printInfo() {
  const step = printLength() / Math.max(src.width, src.height),
    base = +$('base').value,
    layers = +$('layers').value,
    h = +$('height').value;
  const upper = regions.on ? regions.high() : layers;
  const valid = raw && rows[active];
  let reason = '';
  if (!valid) reason = t('请先完成选色', 'Finish matching first');
  else if (h < 0.08)
    reason = t('0.4 mm 喷嘴请选择至少 0.08 mm 层高', 'Choose a layer height of at least 0.08 mm');
  else if (step < 0.399999)
    reason = t('导出时请将分析网格切换到毫米选项', 'Use a millimeter grid to export');
  else if (!rows[active].IDs.includes(1)) {
    if (base)
      reason = t('勾选必选棉花白，或移除白色背板', 'Require Cotton White or remove the white base');
    else if (original.some((v, i) => i % 4 === 3 && !v))
      reason = t('透明区域需要棉花白', 'Transparent areas need Cotton White');
  }
  $('dims').textContent = valid
    ? [src.width * step, src.height * step, regions.on ? 0.4 + upper * 0.08 : (base + layers) * h]
        .map(mm)
        .join(' × ') + ' mm'
    : '—';
  $('layerCount').textContent = valid
    ? base + (regions.on && regions.steps ? regions.steps.length : upper) + t(' 层', ' layers')
    : '';
  $('printHint').hidden = !reason || !valid;
  $('printHint').textContent = reason;
  $('export').disabled = working || !!reason;
}
function stockProject() {
  const rgb = new Uint8Array(src.width * src.height * 3),
    k = stride(),
    b = k - 5,
    codes = new Uint8Array(src.width * src.height * b);
  for (let i = 0, p = 0; i < raw.length; i += k, p++) {
    rgb.set(raw.subarray(i, i + 3), p * 3);
    if (original[p * 4 + 3]) codes.set(raw.subarray(i + 3, i + 3 + b), p * b);
    else codes.fill(255, p * b, p * b + b);
  }
  return {
    W: src.width,
    H: src.height,
    Height: +$('height').value,
    Layers: +$('layers').value,
    Base: +$('base').value,
    ...regions.plan(true),
    Long: printLength(),
    Down: $('face').value === 'down',
    IDs: rows[active].IDs,
    Codes: encodeBytes(codes),
    Preview: encodeBytes(rgb),
  };
}
function resetResults() {
  $('pixel').replaceChildren();
  $('recipe').replaceChildren();
  $('dims').textContent = '—';
  $('layerCount').textContent = '';
  $('printHint').hidden = true;
  freeze = false;
  lastPos = null;
  maskImage = null;
  plate = null;
  raw = null;
  $('personCount').textContent = t('处理中…', 'Working…');
  $('faceList').hidden = true;
  $('portraitNotice').hidden = true;
  if (!vector) regions.updateSteps(null);
  $('areaTab').hidden = true;
}
async function analyze(idx = null) {
  if (vector || !imageKey || exporting) return;
  const desired = mode;
  const id = startJob(
    idx === null ? t('正在比较耗材组合…', 'Matching palettes…') : t('正在计算叠色…', 'Blending colors…')
  );
  resetResults();
  changeView();
  if (idx === null) {
    ranks = [];
    rows = [];
    active = 0;
    for (const name of ['rows', 'slots', 'metrics', 'except', 'total', 'tag', 'colorBand'])
      $(name).replaceChildren();
    $('heading').textContent = t('推荐组合', 'Recommended');
  }
  try {
    const settings = {
      EvenSkin: $('evenSkin').checked,
      CleanHair: $('cleanHair').checked,
      Excluded: stockExcluded,
    };
    const data = await api().Solve(
      id,
      JSON.stringify({
        ...regions.plan(false),
        Portrait: settings,
        Image: src.toDataURL().split(',')[1],
        Profiles: profiles,
        Height: +$('height').value,
        Layers: +$('layers').value,
        IDs: idx === null ? null : rows[idx].IDs,
      })
    );
    if (id !== serial) return;
    if (idx === null) {
      ranks = data.Ranks;
      filter();
      if (rows[0] !== ranks[0]) {
        mode = desired;
        return analyze(0);
      }
    }
    const mask = await portraitMask(data);
    if (id !== serial) return;
    maskImage = mask;
    paintPortraitControls({ Portrait: data.Portrait, settings }, stockExcluded, photo, (i) => {
      if (!raw || working || vector) return;
      stockExcluded ^= 1 << i;
      analyze();
    });
    active = idx ?? 0;
    raw = unpack(data.Pixels);
    mode = desired === 'areas' && !mask ? 'preview' : desired;
    regions.updateSteps(data.Steps);
    regions.dirty = true;
    render();
    showChoice();
    ranking();
    const mismatch = rows[active].IDs.filter(
      (i) => profiles[i]?.Height && Math.abs(profiles[i].Height - Number($('height').value)) > 0.0001
    );
    if (mismatch.length)
      message(
        t(
          '部分档案层高与当前设置不同，颜色可能有偏差',
          'Some profiles use a different layer height. Colors may vary.'
        )
      );
    busy();
    ready();
  } catch (e) {
    if (id !== serial) return;
    raw = null;
    paintPortraitControls(null, 0, photo, () => {});
    changeView();
    failed(e);
  }
}
function filter() {
  rows = ranks.filter((r) => !$('white').checked || r.IDs.includes(1));
}
const shades = [
  [21, 73, 92],
  [58, 182, 152],
  [255, 219, 130],
  [205, 54, 74],
];
function render() {
  preview = new ImageData(src.width, src.height);
  heatmap = new ImageData(src.width, src.height);
  const kBytes = stride();
  for (let j = 0; j < raw.length; j += kBytes) {
    let n = (j / kBytes) * 4;
    if (!original[n + 3]) continue;
    const de = (raw[j + kBytes - 2] * 256 + raw[j + kBytes - 1]) / 100,
      k = de < 5 ? 0 : de < 10 ? 1 : 2,
      r = Math.min(1, (de - k * 5) / (k === 2 ? 10 : 5));
    for (let t = 0; t < 3; t++) {
      preview.data[n + t] = raw[j + t];
      heatmap.data[n + t] = shades[k][t] * (1 - r) + shades[k + 1][t] * r;
    }
    preview.data[n + 3] = heatmap.data[n + 3] = 255;
  }
  changeView();
  inspect(Math.floor(src.width / 2), Math.floor(src.height / 2));
}
function inspect(x, y) {
  if (!raw) return;
  const index = y * src.width + x,
    j = index * stride();
  lastPos = [x, y];
  $('recipe').replaceChildren();
  if (!original[index * 4 + 3]) {
    $('pixel').textContent = t('透明区域', 'Transparent');
    return;
  }
  const a = original[index * 4 + 3] / 255,
    h = hex(original.slice(index * 4, index * 4 + 3).map((v) => Math.round(v * a + 255 * (1 - a)))),
    predicted = hex(raw.slice(j, j + 3));
  $('pixel').replaceChildren(
    node('span', freeze ? t('已锁定', 'Locked') : t('取色', 'Color')),
    sw(h, 16),
    node('code', h),
    node('span', '→'),
    sw(predicted, 16),
    node('code', predicted),
    node('strong', 'ΔE ' + dec((raw[j + stride() - 2] * 256 + raw[j + stride() - 1]) / 100))
  );
  let code = 0;
  for (let i = 3; i < stride() - 2; i++) code = code * 256 + raw[j + i];
  const parts = [];
  const thickness = regions.recipeSteps(index);
  for (let r = 0; r < thickness.length; r++) {
    parts.unshift(code % 16);
    code = Math.floor(code / 16);
  }
  $('recipe').append(
    node('span', regions.on ? regions.mm(regions.tops[index]) + ' mm' : t('底 → 面', 'Layers'))
  );
  for (const [layer, n] of parts.entries()) {
    const v = material(n);
    let chip = sw(v.hex, 21, v.name + ' · ' + dec(thickness[layer] / 100) + ' mm');
    chip.textContent = rows[active].IDs.indexOf(n) + 1;
    Object.assign(chip.style, {
      fontStyle: 'normal',
      textAlign: 'center',
      lineHeight: '21px',
      color: [0, 3, 8].includes(n) ? 'white' : '#182830',
    });
    $('recipe').append(chip);
  }
  $('recipe').title = parts
    .map((i, k) => material(i).name + ' ' + dec(thickness[k] / 100) + ' mm')
    .join(' → ');
}

function showChoice() {
  $('grid').textContent = t('网格 ', 'Grid ') + src.width + ' × ' + src.height;
  const r = rows[active],
    count = r.IDs.filter((i) => profiles[i] && i !== regions.accent()).length;
  const blend = r.IDs.filter((i) => i !== regions.accent()).length;
  $('heading').textContent = active
    ? t('第 ' + (active + 1) + ' 名组合', 'Palette #' + (active + 1))
    : t('推荐组合', 'Recommended');
  $('tag').textContent =
    count === blend
      ? t('实测档案', 'Calibrated')
      : count
        ? count + ' / ' + blend + t(' 实测', ' profiles')
        : t('TD 估算', 'TD estimate');
  $('tag').title = t(
    '无档案的耗材按色值和透光距离估算',
    'Missing profiles use color and transmission distance estimates'
  );
  $('tag').className = 'badge' + (count === blend ? ' ok' : '');
  $('metrics').replaceChildren();
  for (const [v, label] of [
    [dec(r.Mean), t('平均 ΔE', 'Mean ΔE')],
    [r.Within.toFixed(1) + '%', 'ΔE ≤ 5'],
    [dec(r.Max), t('最大 ΔE', 'Max ΔE')],
  ]) {
    const d = node('div', '');
    d.append(node('b', v), label);
    $('metrics').append(d);
  }
  $('slots').replaceChildren();
  $('colorBand').replaceChildren();
  r.IDs.forEach((i, k) => {
    const a = material(i),
      p = profiles[i],
      el = node('div', '', 'slot');
    el.title =
      a.hex +
      ' · ' +
      (p ? p.Name + ' · ' + p.Source : i === 9 ? 'PLA Silk+ 13405' : a.en + ' · TD ' + a.td + ' mm');
    const band = node('i', '');
    band.style.background = a.hex;
    band.title = a.name + ' · ' + a.hex;
    $('colorBand').append(band);
    el.append(
      node('span', '0' + (k + 1), 'num'),
      sw(a.hex, 24, a.hex),
      node('strong', a.name),
      node('code', a.id)
    );
    $('slots').append(el);
  });
  $('except').replaceChildren(node('span', t('未选', 'Unused')));
  stock.forEach((a, i) => {
    if (!r.IDs.includes(i)) $('except').append(sw(a.hex, 13), node('span', a.name));
  });
}
function ranking() {
  $('total').textContent = rows.length + t(' 套', ' sets');
  $('rows').replaceChildren();
  rows.forEach((r, i) => {
    const tr = node('tr', '', i === active ? 'selected' : ''),
      chips = node('td', '');
    tr.title = r.IDs.map((j) => material(j).name).join(' · ');
    for (const j of r.IDs) chips.append(sw(material(j).hex, 21, material(j).name));
    tr.append(node('td', String(i + 1).padStart(2, '0')), chips);
    for (const text of [others(r), dec(r.Mean), r.Within.toFixed(1) + '%', dec(r.Max), r.Colors])
      tr.append(node('td', text));
    const td = node('td', '');
    td.append(node('button', active === i ? t('当前', 'Current') : t('选用', 'Select')));
    tr.append(td);
    tr.onclick = () => {
      $('comparison').close();
      if (active !== i) analyze(i);
    };
    $('rows').append(tr);
  });
}
$('csv').onclick = () => {
  const lines = [
    t(
      '排名,头1,头2,头3,头4,头5,头6,头7,未选,平均ΔE76,ΔE≤5比例,最大ΔE76,预测色数,已导入档案数,层高mm,叠色层数',
      'Rank,Slot1,Slot2,Slot3,Slot4,Slot5,Slot6,Slot7,Unused,Mean DE76,DE within 5,Maximum DE76,Colors,Profiles,Height mm,Layers'
    ),
  ];
  rows.forEach((r, i) =>
    lines.push(
      [
        i + 1,
        ...r.IDs.map((n) => material(n).name + ' ' + material(n).id),
        others(r),
        r.Mean.toFixed(5),
        r.Within.toFixed(3) + '%',
        r.Max.toFixed(5),
        r.Colors,
        r.IDs.filter((j) => profiles[j]).length,
        $('height').value,
        $('layers').value,
      ].join(',')
    )
  );
  save('csv', lines.join('\r\n'), '-palettes');
};
$('rankBtn').onclick = () => {
  $('comparison').showModal();
  $('rows').querySelector('.selected')?.scrollIntoView({ block: 'center' });
};

function fillStockOptions() {
  for (const id of ['layers', 'height', 'size', 'base']) $(id).replaceChildren();
  for (let n = 3; n <= 10; n++)
    $('layers').add(
      new Option(
        n + t(' 层', ' layers') + (n > 6 ? t(' · 近似', ' · approx.') : ''),
        n,
        n === 5,
        n === 5
      )
    );
  for (const h of ['0.06', '0.08', '0.10', '0.12', '0.16', '0.20'])
    $('height').add(new Option(h + ' mm', h, h === '0.08', h === '0.08'));
  for (const s of ['0.40', '0.48', '0.60', '0.80', '320', '640', '960'])
    $('size').add(
      new Option(s + (+s < 1 ? ' mm' : t(' px · 预览', ' px · proof')), s, s === '0.48', s === '0.48')
    );
  for (const n of [0, 5, 10, 15, 20])
    $('base').add(new Option(n ? n + t(' 层', ' layers') : t('无', 'None'), n, n === 10, n === 10));
}
function stockControls() {
  fillStockOptions();
  $('reset').onclick = () => {
    if (regions.on) regions.toggle(false, false);
    for (const id of ['layers', 'height', 'size', 'base', 'face']) {
      const el = $(id);
      el.selectedIndex = Math.max(
        0,
        [...el.options].findIndex((o) => o.defaultSelected)
      );
    }
    $('white').checked = true;
    $('length').value = 150;
    resizeImage();
  };
  $('white').onchange = () => {
    filter();
    analyze(rows.length ? 0 : null);
  };
  $('height').onchange = $('layers').onchange = () => {
    if (regions.on) regions.align();
    analyze();
  };
  $('length').onchange = $('size').onchange = resizeImage;
  $('length').oninput = () => {
    $('export').disabled = true;
  };
  $('base').onchange = $('face').onchange = printInfo;
  $('evenSkin').onchange = $('cleanHair').onchange = $('blush').onchange = rerun;
  regions.init();
}
