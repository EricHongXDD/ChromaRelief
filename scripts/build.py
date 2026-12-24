"""在目标系统生成 ChromaRelief 桌面程序，按需测试并打包。"""

import argparse
import errno
import os
import plistlib
import re
import shutil
import subprocess
import tempfile
import time
from pathlib import Path

import prepare_runtime as runtime
from verify_release import DIST, installer, name, verify_binary, verify_installer

ROOT = runtime.ROOT
ICON = ROOT / 'frontend/icon.png'
TAGS = 'desktop,production,webkit2_41'


def run(*args, env=None):
    print('+', *args, flush=True)
    subprocess.run(args, cwd=ROOT, env=env, check=True)


def build(version, target, check):
    system, arch = target.split('-')
    goos = 'darwin' if system == 'macos' else system
    goarch = 'amd64' if arch == 'x64' else arch
    native = subprocess.check_output(['go', 'env', 'GOHOSTOS', 'GOHOSTARCH'], cwd=ROOT,
                                     text=True, encoding='utf-8').split()
    if native != [goos, goarch] and (check or system != 'windows'):
        raise SystemExit(f'Use a native {target} Go toolchain for this build. Current host: {native}')
    runtime.prepare(target)
    DIST.mkdir(exist_ok=True)
    run('go', 'mod', 'download')
    run('go', 'mod', 'verify')
    win = system == 'windows'
    args = ['-win', goarch] if win else []
    run('go', 'run', './tools/resources', '-version', version, *args)
    flags = '-s -w -X main.version=' + version + (' -H windowsgui' if win else '')
    env = dict(os.environ, GOOS=goos, GOARCH=goarch, CGO_ENABLED='0' if win else '1',
               CHROMARELIEF_REQUIRE_ORT='1')
    if check:
        run('go', 'vet', '-tags', TAGS, './...', env=env)
        run('go', 'test', '-count=1', '-tags', TAGS, './...', env=env)
    program = DIST / name(system, arch)
    run('go', 'build', '-trimpath', '-tags', TAGS, '-ldflags', flags, '-o', program, '.', env=env)
    if system == 'macos':
        run('codesign', '--force', '--sign', '-', program)
        run('codesign', '--verify', '--strict', program)
    verify_binary(program, system, arch)
    return program


def deb(stage, program, out, arch, version):
    cpu = 'amd64' if arch == 'x64' else 'arm64'
    base = stage / 'deb'
    for path in ['DEBIAN', 'usr/bin', 'usr/share/applications', 'usr/share/doc/chromarelief',
                 'usr/share/icons/hicolor/1024x1024/apps']:
        (base / path).mkdir(parents=True)
    binary = base / 'usr/bin/chromarelief'
    shutil.copyfile(program, binary)
    binary.chmod(0o755)
    shutil.copyfile(ICON, base / 'usr/share/icons/hicolor/1024x1024/apps/chromarelief.png')
    shutil.copyfile(ROOT / 'packaging/chromarelief.desktop', base / 'usr/share/applications/chromarelief.desktop')
    shutil.copyfile(ROOT / 'LICENSE', base / 'usr/share/doc/chromarelief/copyright')
    shutil.copytree(ROOT / 'licenses', base / 'usr/share/doc/chromarelief/licenses')
    control = f"""Package: chromarelief
Version: {version}
Section: graphics
Priority: optional
Architecture: {cpu}
Maintainer: EricHongXDD <28833366+EricHongXDD@users.noreply.github.com>
Homepage: https://github.com/EricHongXDD/ChromaRelief
Depends: libc6 (>= 2.38), libgtk-3-0, libwebkit2gtk-4.1-0, libstdc++6
Description: Local multi-filament colour and relief designer
 Convert images to layered 3MF projects, preview optical colour blends
 and compare filament sets in a desktop workspace.
"""
    (base / 'DEBIAN/control').write_text(control, encoding='utf-8')
    run('dpkg-deb', '--root-owner-group', '-Zxz', '-z4', '--build', base, out)
    run('dpkg-deb', '--info', out)
    run('dpkg-deb', '--extract', out, stage / 'check')
    if program.read_bytes() != (stage / 'check/usr/bin/chromarelief').read_bytes():
        raise ValueError('Unexpected application in Debian package')


def dmg(stage, program, out, version):
    image = stage / 'image'
    bundle = image / 'ChromaRelief.app'
    contents = bundle / 'Contents'
    mac = contents / 'MacOS'
    resources = contents / 'Resources'
    for p in (mac, resources):
        p.mkdir(parents=True)
    iconset = stage / 'AppIcon.iconset'
    iconset.mkdir()
    for size in (16, 32, 128, 256, 512):
        for scale, suffix in ((1, ''), (2, '@2x')):
            edge = str(size * scale)
            run('sips', '-z', edge, edge, ICON, '--out', iconset / f'icon_{size}x{size}{suffix}.png')
    run('iconutil', '--convert', 'icns', '-o', resources / 'AppIcon.icns', iconset)
    shutil.copy2(program, mac / 'ChromaRelief')
    shutil.copyfile(ROOT / 'LICENSE', resources / 'LICENSE')
    shutil.copytree(ROOT / 'licenses', resources / 'licenses')
    info = dict(CFBundlePackageType='APPL', CFBundleName='ChromaRelief', CFBundleDisplayName='ChromaRelief',
                CFBundleExecutable='ChromaRelief', CFBundleIconFile='AppIcon',
                CFBundleIdentifier='com.github.erichongxdd.ChromaRelief', CFBundleInfoDictionaryVersion='6.0',
                CFBundleShortVersionString=version, CFBundleVersion=version, NSHighResolutionCapable=True,
                NSPrincipalClass='NSApplication', LSApplicationCategoryType='public.app-category.graphics-design',
                NSHumanReadableCopyright='© 2026 EricHongXDD · GPL-3.0-only')
    (contents / 'Info.plist').write_bytes(plistlib.dumps(info))
    run('plutil', '-lint', contents / 'Info.plist')
    run('codesign', '--force', '--sign', '-', bundle)
    run('codesign', '--verify', '--deep', '--strict', bundle)
    make_disk_image(stage, bundle, out)


def detach_volume(volume):
    # 签名校验后系统可能短暂占用卷。只重试繁忙错误，不强制弹出。
    for attempt in range(4):
        try:
            run('hdiutil', 'detach', volume)
            return
        except subprocess.CalledProcessError as exc:
            if exc.returncode != errno.EBUSY or attempt == 3:
                raise
            time.sleep(2 ** attempt)


def make_disk_image(stage, bundle, out):
    # 嵌入模型的可执行文件在 APFS 上可能含稀疏块。以逻辑大小计算容量，
    # 给 HFS+ 的目录、元数据和分配块留出余量，然后再转为压缩只读镜像。
    used = sum(p.stat().st_size for p in bundle.rglob('*') if p.is_file())
    capacity = max(192, (used + (1 << 20) - 1) // (1 << 20) + 96)
    disk = stage / 'writable.dmg'
    run('hdiutil', 'create', '-size', f'{capacity}m', '-fs', 'HFS+', '-volname', 'ChromaRelief', disk)
    attached = plistlib.loads(subprocess.check_output(
        ['hdiutil', 'attach', '-plist', '-nobrowse', '-noautoopen', disk]))
    volume = next(Path(x['mount-point']) for x in attached['system-entities'] if x.get('mount-point'))
    try:
        installed = volume / bundle.name
        run('ditto', bundle, installed)
        (volume / 'Applications').symlink_to('/Applications', target_is_directory=True)
        run('codesign', '--verify', '--deep', '--strict', installed)
        executable = Path('Contents/MacOS/ChromaRelief')
        if (bundle / executable).read_bytes() != (installed / executable).read_bytes():
            raise ValueError('Unexpected application in macOS package')
    finally:
        detach_volume(volume)
    run('hdiutil', 'convert', disk, '-format', 'UDZO', '-ov', '-o', out)
    run('hdiutil', 'verify', out)


def package(version, target):
    system, arch = target.split('-')
    program = DIST / name(system, arch)
    out = DIST / installer(system, arch)
    verify_binary(program, system, arch)
    with tempfile.TemporaryDirectory() as d:
        if system == 'linux':
            deb(Path(d), program, out, arch, version)
        elif system == 'macos':
            dmg(Path(d), program, out, version)
        else:
            # Windows 的安装器还可以在 Linux 汇总任务中用 NSIS 生成。
            run('makensis', '-NOCD', '-DVERSION=' + version, '-DARCH=' + arch,
                'packaging/installer.nsi')
    verify_installer(out, system)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--version', default='0.1.0')
    parser.add_argument('--target', choices=list(runtime.LOCK), default=runtime.host())
    parser.add_argument('--check', action='store_true', help='运行静态检查、单元测试和本机模型推理')
    modes = parser.add_mutually_exclusive_group()
    modes.add_argument('--package', action='store_true', help='构建后生成安装包')
    modes.add_argument('--package-only', action='store_true', help='仅对现有程序打包')
    args = parser.parse_args()
    version = args.version.removeprefix('v')
    if not re.fullmatch(r'(?:0|[1-9]\d{0,3})(?:\.(?:0|[1-9]\d{0,3})){2}', version):
        parser.error('Expected version X.Y.Z')
    if args.target not in runtime.LOCK:
        parser.error('Unsupported architecture')
    if not args.package_only:
        build(version, args.target, args.check)
    if args.package or args.package_only:
        package(version, args.target)


if __name__ == '__main__':
    main()
