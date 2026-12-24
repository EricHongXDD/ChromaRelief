'use strict';
// 单卷档案和原耗材库共用。二级补偿只对生成时的五份参数和层数生效。
const calibration = (() => {
  const key = 'chromarelief.cal.v1',
    rolls = 'chromarelief.plate.v1';
  const dialog = $('calibration'),
    canvas = $('cardCanvas'),
    select = $('cardType');
  const names = ['18600', '18200', '18400', '18101', '18100', 'Mix5', 'Mix10'];
  let db = {},
    result,
    source,
    points,
    busy = false,
    mode = 0,
    restore;
  try {
    db = JSON.parse(pref(key, '{}')) || {};
  } catch {}
  const basis = (profiles) => JSON.stringify(profiles.map((p) => p && [p.E, p.K, p.Height]));
  function active(depth) {
    const entry = db[depth];
    return entry?.enabled && entry.fit?.Basis && basis(entry.fit.Basis) === basis(paletteProfiles)
      ? entry.fit
      : null;
  }
  const message = (s = '', warn = false) => {
    $('calStatus').textContent = s;
    $('calStatus').classList.toggle('warn', warn);
  };
  const name = (id) =>
    id < 5 ? inkNames[id] + ' · ' + names[id] : (id === 5 ? 5 : 10) + t(' 层混色', ' layers');
  function commit(next, profiles) {
    const old = localStorage.getItem(rolls);
    try {
      localStorage.setItem(rolls, JSON.stringify(profiles));
      localStorage.setItem(key, JSON.stringify(next));
    } catch (e) {
      if (old === null) localStorage.removeItem(rolls);
      else localStorage.setItem(rolls, old);
      throw e;
    }
    db = next;
    paletteProfiles = profiles;
    if (vector) {
      plateMaterials();
      refreshPlate();
    }
  }
  async function task(fn) {
    if (busy) return;
    busy = true;
    dialog.querySelector('.dialogBody').inert = true;
    dialog.querySelector('[data-close]').disabled = true;
    $('applyCal').disabled = true;
    try {
      await fn();
    } catch (e) {
      message(String(e), true);
    } finally {
      dialog.querySelector('.dialogBody').inert = false;
      dialog.querySelector('[data-close]').disabled = false;
      busy = false;
      $('applyCal').disabled = !(result?.Usable || restore);
    }
  }
  function clear() {
    source = points = result = restore = null;
    $('calGrid').replaceChildren();
    $('calStats').textContent = $('calInfo').textContent = '';
    $('applyCal').disabled = true;
    $('applyCal').textContent = t('应用档案', 'Apply profile');
    $('manualCard').hidden = true;
    canvas.style.cursor = '';
    message();
  }
  function draw() {
    canvas.width = source?.width || 600;
    canvas.height = source?.height || 600;
    const ctx = canvas.getContext('2d');
    const id = +select.value;
    if (source) {
      ctx.drawImage(source, 0, 0);
      const list = points || result?.Centers || [];
      ctx.strokeStyle = '#16daef';
      ctx.lineWidth = Math.max(2, canvas.width / 390);
      for (const c of list) {
        ctx.beginPath();
        ctx.arc(c.X, c.Y, canvas.width / 65, 0, Math.PI * 2);
        ctx.stroke();
      }
      return;
    }
    // 示意图与生成器使用相同的物理坐标，颜色只作示意。
    ctx.scale(6, 6);
    ctx.fillStyle = 'white';
    ctx.fillRect(0, 0, 100, 100);
    ctx.fillStyle = '#121721';
    for (const x of [3, 89]) for (const y of [3, 89]) ctx.fillRect(x, y, 8, 8);
    for (let i = 0; i < 7; i++)
      if (((id + 1) & (i + 1)).toString(2).split('1').length % 2 === 0)
        ctx.fillRect(18 + i * 10, 5, 4, 4);
    for (let i = 0; i < 36; i++) {
      const x = 15 + (i % 6) * 12,
        y = 15 + Math.floor(i / 6) * 12;
      ctx.fillStyle = i < 18 ? '#f2f3f6' : '#19212c';
      ctx.fillRect(x, y, 10, 10);
      ctx.globalAlpha = id < 5 ? 1 - Math.exp(-0.18 * (i % 18)) : 1;
      ctx.fillStyle =
        id < 5
          ? initial.Palette.Slots[id].Hex
          : 'hsl(' +
            [210, 225, 160, 8, 293, 38][Math.floor(i / 6)] +
            ' ' +
            (i < 6 ? 3 : 68) +
            '% ' +
            (28 + (i % 6) * 10) +
            '%)';
      ctx.fillRect(x, y, 10, 10);
      ctx.globalAlpha = 1;
    }
  }
  function setup() {
    clear();
    $('calName').textContent = name(+select.value) + ' · 100 × 100 mm';
    $('calGuide').textContent =
      mode === 0
        ? t(
            '上半白底，下半黑底。每卷一张，黑白料也需各打一张。',
            'White and black bases on one card. Print one per spool, including black and white.',
          )
        : t(
            '30 格拟合，6 格独立验证。请先确认五份单卷档案。',
            '30 samples for fitting, 6 for validation. Check all five profiles first.',
          );
    $('calInfo').textContent = t(
      '按原尺寸打印。正对有编码的一面拍摄，拍全四角。使用均匀散射光，关闭滤镜，保留白边细节。',
      'Print at 100%. Face the coded side, include all corners and use diffuse light. Avoid filters and clipped whites.',
    );
    message(
      t(
        '仅识别本工具生成的 P3C 校准卡。照片仅在本机处理。',
        'Only ChromaRelief P3C cards. Photos stay on your device.',
      ),
    );
    draw();
  }
  function change(tab, id) {
    mode = tab;
    clear();
    ['rollTab', 'mixTab', 'archiveTab'].forEach((k, i) =>
      $(k).setAttribute('aria-pressed', tab === i),
    );
    $('calWork').hidden = tab === 2;
    $('calArchive').hidden = tab !== 2;
    if (tab === 2) {
      archive();
      return;
    }
    select.replaceChildren();
    for (const k of tab ? [5, 6] : [0, 1, 2, 3, 4]) select.add(new Option(name(k), k));
    select.value = id ?? (tab ? (+$('depth').value === 5 ? 5 : 6) : 3);
    setup();
  }
  const color = (n) => '#' + n.toString(16).padStart(6, '0');
  function report(r) {
    const id = r.Measurement.Card,
      mix = id >= 5,
      photo = source;
    change(mix ? 1 : 0, id);
    source = photo;
    result = r;
    draw();
    $('manualCard').hidden = !source;
    $('calStats').textContent =
      (mix ? t('验证', 'Validation ') : t('拟合', 'Fit ')) +
      ' ΔE00  ' +
      (mix || paletteProfiles[id] ? dec(r.Before) + ' → ' : '') +
      dec(r.After);
    $('calGuide').textContent = mix
      ? t(
          '左侧为预测，右侧为实拍。末列为验证格。',
          'Prediction on the left, photo on the right. Last column held out.',
        )
      : t(
          '左侧为拟合，右侧为实拍。点击查看单格。',
          'Fitted color on the left, photo on the right. Select a patch.',
        );
    r.Checks.forEach((v, i) => {
      const b = node('button', '');
      b.style.background =
        'linear-gradient(90deg,' + color(v.Expected) + ' 50%,' + color(v.Measured) + ' 50%)';
      b.title =
        i + 1 + ' · ' + v.Stack + ' · ΔE00 ' + dec(v.Before) + (mix ? ' → ' + dec(v.After) : '');
      b.onclick = () => {
        $('calInfo').textContent = b.title;
      };
      $('calGrid').append(b);
    });
    $('calInfo').textContent = mix
      ? t('箭头表示补偿前后，数值越小越好。', 'Lower is better. The arrow shows before and after.')
      : 'E  ' + r.Profile.E.map(dec).join(' / ') + '　k  ' + r.Profile.K.map(dec).join(' / ');
    message(
      r.Usable
        ? t('已识别，请核对卡型与取样颜色。', 'Detected. Review the card and patches.')
        : mix
          ? t(
              '验证色差未改善或偏差过大，不应用补偿。请核对料位和光线。',
              'Validation failed. Check slots and lighting.',
            )
          : t(
              '拟合或颜色异常，请检查料位和光线。',
              'Poor fit or unexpected color. Check slots and lighting.',
            ),
      !r.Usable,
    );
  }
  async function scan() {
    message(t('正在识别…', 'Reading card…'));
    const data = source.toDataURL('image/png').split(',')[1];
    const r = await api().Calibrate(
      data,
      JSON.stringify({ Profiles: paletteProfiles, Centers: points }),
    );
    report(r);
  }
  $('calibrate').onclick = () => {
    if (!initial || busy || exporting) return;
    change(0);
    dialog.showModal();
  };
  dialog.onclose = () => {
    clear();
    canvas.width = 1;
    canvas.height = 1;
  };
  dialog.oncancel = (e) => {
    if (busy) e.preventDefault();
  };
  ['rollTab', 'mixTab', 'archiveTab'].forEach((k, i) => ($(k).onclick = () => change(i)));
  select.onchange = setup;
  $('saveCard').onclick = () =>
    task(async () => {
      const file = await api().SaveCard(+select.value, 'P3C-' + names[+select.value] + '.3mf');
      if (file) message(t('已保存 ', 'Saved ') + file);
    });
  $('readCard').onclick = () => $('cardFile').click();
  $('cardFile').onchange = (e) =>
    task(async () => {
      const f = e.target.files[0];
      e.target.value = '';
      if (!f) return;
      setup();
      if (f.size > 48 * 1024 * 1024 || !['image/png', 'image/jpeg'].includes(f.type))
        throw t('请选择不超过 48 MB 的 PNG 或 JPEG', 'Choose a PNG or JPEG up to 48 MB');
      const im = new Image(),
        url = URL.createObjectURL(f);
      try {
        im.src = url;
        await im.decode();
        const scale = Math.min(1, 1600 / Math.max(im.width, im.height));
        source = document.createElement('canvas');
        source.width = Math.round(im.width * scale);
        source.height = Math.round(im.height * scale);
        source.getContext('2d').drawImage(im, 0, 0, source.width, source.height);
      } finally {
        URL.revokeObjectURL(url);
      }
      draw();
      $('manualCard').hidden = false;
      await scan();
    });
  $('manualCard').onclick = () => {
    result = null;
    points = [];
    draw();
    $('applyCal').disabled = true;
    $('calGrid').replaceChildren();
    $('calStats').textContent = $('calInfo').textContent = '';
    canvas.style.cursor = 'crosshair';
    message(
      t(
        '顺时针点选四个大黑方块的中心，任意角开始。',
        'Click all four large black centers clockwise, starting anywhere.',
      ),
    );
  };
  canvas.onclick = (e) => {
    if (!points || points.length >= 4 || busy) return;
    const rect = canvas.getBoundingClientRect(),
      s = Math.min(rect.width / canvas.width, rect.height / canvas.height);
    const X = (e.clientX - rect.left - rect.width / 2) / s + canvas.width / 2;
    const Y = (e.clientY - rect.top - rect.height / 2) / s + canvas.height / 2;
    if (X < 0 || Y < 0 || X >= canvas.width || Y >= canvas.height) return;
    points.push({ X, Y });
    draw();
    if (points.length === 4) task(scan);
  };
  function archive() {
    const list = $('calList');
    list.replaceChildren();
    const row = (title, info) => {
      const el = node('div', '');
      el.append(node('strong', title), node('small', info), node('div', '', 'grow'));
      list.append(el);
      return el;
    };
    paletteProfiles.forEach((p, i) => row(name(i), p?.Name || t('待标定', 'Missing')));
    for (const d of [5, 10]) {
      const v = db[d],
        valid = v && basis(v.fit.Basis) === basis(paletteProfiles);
      const el = row(
        name(d === 5 ? 5 : 6),
        !v
          ? t('待校准', 'Not calibrated')
          : !valid
            ? t('耗材已变更，请复测', 'Profiles changed. Recheck.')
            : 'ΔE00 ' + dec(v.before) + ' → ' + dec(v.after) + ' · ' + v.date,
      );
      if (valid) {
        const btn = node(
          'button',
          v.enabled ? t('停用', 'Disable') : t('启用', 'Enable'),
          'outline',
        );
        btn.onclick = () =>
          task(async () => {
            commit({ ...db, [d]: { ...v, enabled: !v.enabled } }, paletteProfiles);
            change(2);
          });
        el.append(btn);
      }
    }
    message(
      t(
        '先备份原档案。更换单卷参数后，对应混色补偿自动停用。',
        'Back up first. Changing spool parameters disables mismatched corrections.',
      ),
    );
  }
  $('applyCal').onclick = () =>
    task(async () => {
      if (restore) commit(restore.db, restore.profiles);
      else if (result?.Usable) {
        const profiles = paletteProfiles.slice(),
          next = { ...db };
        if (result.Profile) {
          result.Profile.Name +=
            ' · ' + new Date().toLocaleDateString() + ' · ΔE00 ' + dec(result.After);
          profiles[result.Measurement.Card] = result.Profile;
        } else {
          const c = result.Compensation;
          next[c.Depth] = {
            fit: c,
            measurement: result.Measurement,
            enabled: true,
            date: new Date().toLocaleDateString(),
            before: result.Before,
            after: result.After,
          };
        }
        commit(next, profiles);
      }
      change(2);
      message(
        t('已应用到矢量浮雕。请重新导出 3MF。', 'Applied to Vector relief. Export a new 3MF.'),
      );
    });
  $('backupCal').onclick = () =>
    task(async () => {
      const file = await api().SaveCalibration(
        JSON.stringify({ format: 'ChromaRelief-P3C-1', profiles: paletteProfiles, db }),
      );
      if (file) message(t('已备份 ', 'Saved ') + file);
    });
  $('restoreCal').onclick = () => $('calJSON').click();
  $('calJSON').onchange = (e) =>
    task(async () => {
      const f = e.target.files[0];
      e.target.value = '';
      if (!f) return;
      change(2);
      const fail = t('校准备份格式不匹配', 'Invalid calibration backup');
      if (f.size > 1048576) throw fail;
      const a = JSON.parse(await f.text());
      const ok = (p) =>
        p === null ||
        (typeof p?.Name === 'string' &&
          p.Height === 0.08 &&
          Array.isArray(p.E) &&
          Array.isArray(p.K) &&
          p.E.length === 3 &&
          p.K.length === 3 &&
          p.E.every((v) => Number.isFinite(v) && v >= 0 && v <= 1) &&
          p.K.every((v) => Number.isFinite(v) && v > 0 && v <= 200));
      if (
        a?.format !== 'ChromaRelief-P3C-1' ||
        !Array.isArray(a.profiles) ||
        a.profiles.length !== 5 ||
        !a.profiles.every(ok)
      )
        throw fail;
      const next = {};
      for (const d of [5, 10]) {
        const v = a.db?.[d];
        if (!v) continue;
        const r = await api().Calibrate(
          '',
          JSON.stringify({ Profiles: v.fit.Basis, Measurement: v.measurement }),
        );
        if (!r.Usable || r.Compensation?.Depth !== d) throw fail;
        next[d] = {
          fit: r.Compensation,
          measurement: r.Measurement,
          enabled: !!v.enabled,
          date: String(v.date),
          before: r.Before,
          after: r.After,
        };
      }
      restore = { db: next, profiles: a.profiles };
      $('applyCal').textContent = t('确认恢复', 'Confirm restore');
      message(
        f.name +
          t(' 将覆盖当前五色与补偿档案。', ' will replace current profiles and corrections.'),
        true,
      );
    });
  return { active };
})();
