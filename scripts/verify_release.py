"""检查二进制的真实架构与安装包格式，为完整发布生成 SHA-256 清单。"""

import argparse
import hashlib
import struct
from pathlib import Path

DIST = Path(__file__).resolve().parent.parent / 'dist'
SYSTEMS = ('windows', 'linux', 'macos')
ARCHES = ('x64', 'arm64')


def name(system, arch):
    return f'chromarelief-{system}-{arch}' + ('.exe' if system == 'windows' else '')


def installer(system, arch):
    return f'chromarelief-{system}-{arch}' + {
        'windows': '-setup.exe', 'linux': '.deb', 'macos': '.dmg'}[system]


def checksum(path):
    h = hashlib.sha256()
    with path.open('rb') as f:
        for b in iter(lambda: f.read(1024 * 1024), b''):
            h.update(b)
    return h.hexdigest()


def verify_binary(path, system, arch):
    with path.open('rb') as f:
        head = f.read(64)
        if system == 'windows' and head[:2] == b'MZ':
            f.seek(struct.unpack_from('<I', head, 60)[0])
            valid = f.read(6) == b'PE\x00\x00' + struct.pack('<H', {'x64': 0x8664, 'arm64': 0xaa64}[arch])
        elif system == 'linux':
            valid = head[:6] == b'\x7fELF\x02\x01' and struct.unpack_from('<H', head, 18)[0] == {
                'x64': 62, 'arm64': 183}[arch]
        elif system == 'macos':
            valid = head[:8] == struct.pack('<II', 0xfeedfacf, {'x64': 0x01000007, 'arm64': 0x0100000c}[arch])
        else:
            valid = False
    if not valid or path.stat().st_size < 30_000_000:
        raise ValueError(f'Wrong executable format, size or architecture: {path}')
    print('OK', path.name, path.stat().st_size)


def verify_installer(path, system):
    with path.open('rb') as f:
        if system == 'macos':
            f.seek(-512, 2)
            valid = f.read(4) == b'koly'
        elif system == 'linux':
            valid = f.read(21).startswith(b'!<arch>\ndebian-binary')
        else:
            valid = f.read(2) == b'MZ'
    if not valid or path.stat().st_size < 10_000_000:
        raise ValueError(f'Invalid package: {path}')
    print('OK', path.name, path.stat().st_size)


def verify(check=False):
    files = []
    for system in SYSTEMS:
        for arch in ARCHES:
            exe = DIST / name(system, arch)
            pkg = DIST / installer(system, arch)
            verify_binary(exe, system, arch)
            verify_installer(pkg, system)
            files.extend([exe, pkg])
    manifest = DIST / 'SHA256SUMS.txt'
    unexpected = [p.name for p in DIST.iterdir() if p.is_file() and p not in [*files, manifest]]
    if unexpected:
        raise ValueError(f'Unexpected release files: {unexpected}')
    body = ''.join(f'{checksum(p)}  {p.name}\n' for p in sorted(files))
    if check:
        if manifest.read_bytes() != body.encode('utf-8'):
            raise ValueError('SHA-256 mismatch')
    else:
        manifest.write_bytes(body.encode('utf-8'))


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--check', action='store_true', help='只核验已有的清单')
    verify(parser.parse_args().check)
