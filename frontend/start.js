'use strict';
// 首次使用跟随系统，之后保留用户的语言和主题。
function localize() {
  document.documentElement.lang = t('zh-CN', 'en');
  for (const el of query('[data-en]')) {
    if (!el.dataset.zh) el.dataset.zh = el.textContent;
    el.textContent = t(el.dataset.zh, el.dataset.en);
  }
  for (const el of query('[data-tip]')) {
    el.title = t(...el.dataset.tip.split('|'));
    el.setAttribute('aria-label', el.title);
  }
  $('shortcuts').replaceChildren();
  const mod = initial?.Platform === 'darwin' ? '⌘ ' : 'Ctrl+';
  for (const [title, key] of [
    [t('打开图片', 'Open'), mod + 'O'],
    [t('保存工程', 'Save 3MF'), mod + 'S'],
    [t('粘贴图片', 'Paste'), mod + 'V'],
    [t('耗材档案', 'Profiles'), mod + 'M'],
    [t('专注模式', 'Focus'), 'F'],
    [t('适应窗口', 'Fit'), '0'],
  ]) {
    const row = node('div', '');
    row.append(node('span', title), node('kbd', key));
    $('shortcuts').append(row);
  }
  for (const s of stock) s.name = t(s.zh, s.en);
  inkNames = english
    ? ['Cyan', 'Magenta', 'Yellow', 'Black', 'White', 'Gold']
    : ['青', '品红', '黄', '透黑', '白', '丝绸金'];
  if (sample) {
    imageName = t('湖畔列车', 'Lakeside Express');
    $('fileinfo').textContent = imageName;
  }
}
function language() {
  if (!initial || exporting || working) return;
  const values = Object.fromEntries(['layers', 'size', 'base', 'height'].map((k) => [k, $(k).value]));
  english = !english;
  try {
    localStorage.setItem(langKey, t('zh', 'en'));
  } catch {}
  localize();
  fillStockOptions();
  if (regions.on) $('base').add(new Option(t('2 层 · 0.40 mm', '2 layers · 0.40 mm'), '2'));
  for (const [k, v] of Object.entries(values)) $(k).value = v;
  regions.names = english ? ['Base', 'Subject', 'Text', 'Trim'] : ['背景', '人物', '文字', '装饰'];
  regions.names.forEach((name, i) => {
    $('zones').children[i].childNodes[1].textContent = name;
    $('applyZone').children[i].textContent = name;
  });
  for (const opt of $('accent').options)
    if (opt.value !== '' && opt.value !== '9') opt.textContent = stock[Number(opt.value)].name;
  if (regions.on) regions.sync();
  plateMaterials();
  relabelPortrait();
  if (vector) {
    if (plate && mode === 'layers') layerImage();
    if (plate && lastPos) inspectPlate(...lastPos);
    ready();
  } else if (raw) {
    showChoice();
    ranking();
    if (lastPos) inspect(...lastPos);
    ready();
  } else ready();
}
function theme(dark) {
  document.documentElement.dataset.theme = dark ? 'dark' : 'light';
  setIcon($('theme').firstElementChild, dark ? 'sun' : 'moon');
}
function focusMode() {
  const on = document.body.classList.toggle('focus');
  $('expand').setAttribute('aria-pressed', String(on));
  setIcon($('expand').firstElementChild, on ? 'collapse' : 'expand');
}
function setupWindow() {
  if (initial.Platform !== 'windows') return;
  $('window').hidden = false;
  const win = window.runtime;
  $('minimize').onclick = () => win.WindowMinimise();
  $('maximize').onclick = () => win.WindowToggleMaximise();
  $('closeApp').onclick = () => win.Quit();
  let update;
  const titleIcon = () => {
    clearTimeout(update);
    update = setTimeout(
      async () =>
        setIcon(
          $('maximize').firstElementChild,
          (await win.WindowIsMaximised()) ? 'restore' : 'maximize'
        ),
      150
    );
  };
  window.addEventListener('resize', titleIcon);
  titleIcon();
}
$('theme').onclick = () => {
  theme(document.documentElement.dataset.theme !== 'dark');
  try {
    localStorage.setItem('chromarelief.theme', document.documentElement.dataset.theme);
  } catch {}
};
$('language').onclick = language;
$('expand').onclick = focusMode;
$('about').onclick = () => $('help').showModal();
$('legal').ontoggle = async () => {
  if ($('legal').open && !$('notices').textContent) $('notices').textContent = await api().Notices();
};
for (const b of query('[data-close]')) b.onclick = () => b.closest('dialog').close();
for (const el of query('#panelTabs button')) {
  el.onclick = () => selectPanel(el);
  el.onkeydown = (e) => {
    const all = query('#panelTabs button');
    if (['ArrowLeft', 'ArrowRight', 'Home', 'End'].includes(e.key)) {
      e.preventDefault();
      const next =
        e.key === 'Home'
          ? all[0]
          : e.key === 'End'
            ? all.at(-1)
            : all[(all.indexOf(el) + (e.key === 'ArrowLeft' ? all.length - 1 : 1)) % all.length];
      next.focus();
      next.click();
    }
  };
}
$('usePlate').onclick = () => {
  if (!vector) workspace(true);
};
$('useStock').onclick = () => {
  if (vector) workspace(false);
};
$('demo').onclick = () => openImage(null, true);
$('open').onclick = () => openImage();

document.addEventListener('keydown', (e) => {
  if (!initial || document.querySelector('dialog[open]')) return;
  const key = e.key.toLowerCase(),
    mod = e.metaKey || e.ctrlKey;
  if (key === 'escape' && working) {
    $('abort').click();
    return;
  }
  if (exporting) return;
  if (mod && ['s', 'm', 'o'].includes(key)) {
    e.preventDefault();
    $(key === 's' ? (e.shiftKey ? 'save' : 'export') : key === 'm' ? 'materials' : 'open').click();
    return;
  }
  if (e.target.closest('input,select,textarea')) {
    if (key === 'enter' && e.target.type === 'number') e.target.blur();
    return;
  }
  if (mod || e.altKey) return;
  if (key === 'f' || (key === 'escape' && document.body.classList.contains('focus'))) focusMode();
  if (key === '0') resetView();
  if (key === '+' || key === '=') $('plus').click();
  if (key === '-') $('minus').click();
});
document.addEventListener('paste', (e) => {
  const file = e.clipboardData?.files?.[0];
  if (!file || !initial || document.querySelector('dialog[open]') || exporting) return;
  e.preventDefault();
  openImage(file);
});
let dragCount = 0;
document.ondragenter = (e) => {
  e.preventDefault();
  if (++dragCount > 1 || !initial || exporting || document.querySelector('dialog[open]')) return;
  $('dropText').textContent = t('松开以导入', 'Drop to import');
  $('drop').hidden = false;
};
document.ondragover = (e) => e.preventDefault();
document.ondragleave = () => {
  if (--dragCount <= 0) {
    dragCount = 0;
    $('drop').hidden = true;
  }
};
document.ondrop = (e) => {
  e.preventDefault();
  dragCount = 0;
  $('drop').hidden = true;
  if (!initial || exporting || working) return;
  const list = [...e.dataTransfer.files];
  if (!list.length || document.querySelector('dialog[open]:not(#library)')) return;
  if ($('library').open || /\.(json|zip)$/i.test(list[0].name)) {
    if (!$('library').open) library();
    loadProfiles(null, list);
  } else openImage(list[0]);
};

async function start() {
  const dark =
    pref('chromarelief.theme', matchMedia('(prefers-color-scheme:dark)').matches ? 'dark' : 'light') ===
    'dark';
  theme(dark);
  initial = await api().Init();
  setupWindow();
  stock = initial.Stock.map((s) => ({ ...s, zh: s.name }));
  localize();
  readMaterials();
  stockControls();
  selectPanel($('choiceTab'));
  $('version').textContent = initial.Version;
  await openImage(null, true);
}
window.addEventListener('DOMContentLoaded', () => start().catch(showError));
