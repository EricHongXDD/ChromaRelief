'use strict';
// 头像只从原图读取。选择状态随预览请求发送，导出沿用同一组选项。
let relabelPortrait = () => {};
function paintPortraitControls(m, excluded, source, toggle) {
  relabelPortrait = () => paintPortraitControls(m, excluded, source, toggle);
  const result = m?.Portrait,
    faces = result?.Faces || [],
    list = $('faceList'),
    note = $('portraitNotice');
  const applied = faces.reduce((n, _, i) => n + Number(!(excluded & (1 << i))), 0);
  $('areaTab').hidden = !result?.Mask;
  list.replaceChildren();
  list.hidden = !faces.length;
  note.hidden = true;
  note.textContent = '';
  note.classList.remove('warn');
  let status = t('本机自动识别', 'On device');
  if ([1, 2].includes(m?.Layout)) status = t('年画专用分区', 'Artwork preset');
  else if (m && !result) status = t('已关闭', 'Off');
  else if (result?.Warning) {
    status = t('已保留原配方', 'Original colors');
    note.textContent = result.Warning;
    note.hidden = false;
    note.classList.add('warn');
  } else if (result) {
    status = faces.length
      ? t(
          applied === faces.length
            ? '已识别 ' + faces.length + ' 人'
            : '已启用 ' + applied + ' / ' + faces.length + ' 人',
          applied + ' / ' + faces.length + ' active'
        )
      : t('未识别到人脸', 'No faces detected');
    if (result.Limited) {
      note.textContent = t(
        '本次仅处理置信度最高的 24 张脸',
        'Only the 24 highest confidence faces are used'
      );
      note.hidden = false;
    }
    if (applied && m.settings.CleanHair && !result.Hair) {
      note.textContent = t(
        '未找到可信发区，保留发色',
        'No reliable hair mask found. Keeping the original colors.'
      );
      note.hidden = false;
    }
  }
  $('personCount').textContent = status;
  faces.forEach((f, i) => {
    const on = !(excluded & (1 << i)),
      btn = document.createElement('button'),
      sprite = document.createElement('canvas');
    const w = source.naturalWidth,
      h = source.naturalHeight;
    const size = Math.min(w, h, Math.max(f.W * w, f.H * h) * 1.48);
    const u = Math.max(0, Math.min(w - size, f.X * w - size * 0.5)),
      v = Math.max(0, Math.min(h - size, f.Y * h - size * 0.59));
    sprite.width = sprite.height = 92;
    sprite.getContext('2d').drawImage(source, u, v, size, size, 0, 0, 92, 92);
    btn.append(sprite);
    btn.setAttribute('aria-pressed', String(on));
    btn.title = t(
      '人物 ' + (i + 1) + ' · ' + (on ? '停用' : '启用') + '优化',
      'Face ' + (i + 1) + ' · ' + (on ? 'Disable' : 'Enable')
    );
    btn.setAttribute('aria-label', btn.title);
    btn.onclick = () => toggle(i);
    list.append(btn);
  });
}

async function portraitMask(data) {
  if (!data.Portrait?.Mask) return null;
  const img = new Image();
  img.src = 'data:image/png;base64,' + data.Portrait.Mask;
  await img.decode();
  return img;
}
