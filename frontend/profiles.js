'use strict';
// 档案只保留本机反射和衰减参数，不持久化原始 ZIP 或文件路径。
const profileKey = () => (vector ? 'chromarelief.plate.v1' : 'chromarelief.stock.v1');
let draft = [],
  pending = [],
  loadTicket = 0;
function stored(key, defaults) {
  try {
    const a = JSON.parse(pref(key, 'null'));
    const valid = (p) =>
      p === null ||
      (p?.E?.length === 3 &&
        p?.K?.length === 3 &&
        p.E.every((n) => n >= 0 && n <= 1) &&
        p.K.every((n) => n > 0 && n <= 200));
    if (Array.isArray(a) && a.length === defaults.length && a.every(valid)) return a;
  } catch {}
  return defaults.slice();
}
function readMaterials() {
  paletteDefault = initial.Palette.Profiles;
  paletteProfiles = stored('chromarelief.plate.v1', paletteDefault);
  profiles = stored('chromarelief.stock.v1', Array(9).fill(null));
}
function slots() {
  return vector
    ? initial.Palette.Slots.slice(0, 5).map((s, i) => ({
        name: inkNames[i],
        id: s.ID,
        hex: s.Hex,
        en: inkNames[i],
      }))
    : stock;
}
function displayDraft() {
  $('inventory').replaceChildren();
  slots().forEach((v, i) => {
    const d = node('div', ''),
      p = draft[i];
    const name = node('div', '');
    name.append(node('strong', v.name), node('code', v.id));
    const caption = p
      ? p.Name + (p.Height ? ' · ' + p.Height + ' mm' : '')
      : vector
        ? t('未导入', 'Missing')
        : t('估算 · TD ', 'Est. · TD ') + v.td;
    const value = node('span', caption, 'record');
    value.title = caption;
    const replace = node('button', p ? t('更换', 'Replace') : t('导入', 'Import'), 'link');
    replace.onclick = () => loadProfiles(i);
    d.append(sw(v.hex, 26), name, value, replace);
    if (p) {
      d.title = (p.Source || '') + ' · E ' + p.E.join(' / ') + ' · k ' + p.K.join(' / ');
      const clear = node('button', t('移除', 'Clear'), 'link');
      clear.onclick = () => {
        draft[i] = null;
        displayDraft();
      };
      d.append(clear);
    }
    $('inventory').append(d);
  });
}
function resetDraft(restore) {
  loadTicket++;
  const data = restore
    ? vector
      ? paletteDefault
      : Array(9).fill(null)
    : vector
      ? paletteProfiles
      : profiles;
  draft = data.slice();
  pending = [];
  $('mapping').replaceChildren();
  $('report').textContent = '';
  $('commit').disabled = $('import').disabled = false;
  $('inventory').inert = false;
  displayDraft();
}
function library() {
  if (!initial || exporting) return;
  $('profileTitle').textContent = vector
    ? t('五色调色盘', 'CMYKW profiles')
    : t('库存耗材', 'Filament library');
  $('profileIntro').textContent = vector
    ? t(
        '导入 0.08 mm 的 Lumina 档案，丝绸金 13405 独立铺料。',
        'Use 0.08 mm Lumina profiles. Silk+ Gold 13405 is a separate accent.'
      )
    : t(
        '导入 Lumina 耗材 ZIP 或单卷 JSON。没有档案的颜色使用 TD 估算。',
        'Import Lumina ZIP or single-spool JSON files. Unassigned slots use TD estimates.'
      );
  resetDraft(false);
  $('library').showModal();
}
function addMapping(p, name, index) {
  const label = node('label', ''),
    sel = document.createElement('select');
  const caption = [p.Brand, p.Name, name, p.Height ? p.Height + ' mm' : ''].filter(Boolean).join(' · ');
  label.append(node('span', caption), sel);
  label.title = caption;
  sel.add(new Option(t('跳过', 'Skip'), ''));
  const entries = slots();
  entries.forEach((a, i) => sel.add(new Option(a.name + ' ' + a.id, i)));
  const normalize = (x) => x.toLowerCase().replace(/[\s_-]/g, '');
  const s = normalize(p.Name + ' ' + p.Source + ' ' + name);
  const match = entries
    .map((v, i) =>
      [v.id, ...(vector ? [] : [v.name, v.zh, v.en])].some((k) => s.includes(normalize(k))) ? i : -1
    )
    .filter((i) => i >= 0);
  if (Number.isInteger(index)) sel.value = index;
  else if (match.length === 1) sel.value = match[0];
  pending.push({ sel, p });
  $('mapping').append(label);
}
async function loadProfiles(index, files) {
  if ($('import').disabled) return;
  const ticket = ++loadTicket,
    notes = [];
  $('commit').disabled = $('import').disabled = true;
  $('inventory').inert = true;
  $('report').textContent = t('正在读取档案…', 'Reading profiles…');
  try {
    let items;
    if (files) {
      items = [];
      for (const f of files) {
        try {
          if (f.size > 128 * 1024 * 1024) throw Error(t('文件超过 128 MB', 'File exceeds 128 MB'));
          const result = await api().ReadProfile(
            f.name,
            encodeBytes(new Uint8Array(await f.arrayBuffer()))
          );
          items.push({ ...result, Name: f.name });
        } catch (e) {
          notes.push(f.name + ' · ' + String(e.message || e));
        }
      }
    } else items = (await api().OpenProfiles(t('导入 Lumina 档案', 'Import Lumina profiles'))) || [];
    if (ticket !== loadTicket) return;
    for (const item of items) {
      if (item.Error) {
        notes.push(item.Name + ' · ' + item.Error);
        continue;
      }
      for (const p of item.Profiles || []) {
        if (vector && Math.abs(p.Height - 0.08) > 0.00001) {
          notes.push(item.Name + t(' · 需要 0.08 mm 档案', ' · Requires 0.08 mm profiles'));
          continue;
        }
        addMapping(
          p,
          item.Profiles.length === 1 ? item.Name : p.Source,
          items.length === 1 && item.Profiles.length === 1 ? index : null
        );
      }
      notes.push(...(item.Warnings || []));
    }
  } catch (e) {
    notes.push(String(e.message || e));
  } finally {
    if (ticket === loadTicket) {
      $('commit').disabled = $('import').disabled = false;
      $('inventory').inert = false;
      if (pending.length)
        notes.unshift(
          t(
            '请核对 ' + pending.length + ' 份档案与槽位的对应关系',
            'Review the ' + pending.length + ' profile assignments'
          )
        );
      $('report').textContent = notes.join('\n');
      if (pending.length || notes.length) $('report').scrollIntoView({ block: 'nearest' });
    }
  }
}
$('commit').onclick = () => {
  const target = draft.slice(),
    used = new Set();
  for (const { sel, p } of pending) {
    if (sel.value === '') continue;
    if (used.has(sel.value)) {
      $('report').textContent = t('同一颜色只能绑定一份档案', 'Assign only one profile to each color');
      return;
    }
    used.add(sel.value);
    target[+sel.value] = p;
  }
  if (pending.length && !used.size) {
    $('report').textContent = t('请为档案选择耗材槽位', 'Assign a slot before applying');
    return;
  }
  try {
    localStorage.setItem(profileKey(), JSON.stringify(target));
  } catch {
    $('report').textContent = t('无法保存本机档案', 'Unable to save local profiles');
    return;
  }
  if (vector) {
    paletteProfiles = target;
    plateMaterials();
  } else profiles = target;
  $('library').close();
  rerun();
};
$('library').onclose = () => {
  loadTicket++;
};
for (const b of query('[data-materials],#materials')) b.onclick = library;
$('import').onclick = () => loadProfiles();
$('restore').onclick = () => resetDraft(true);
