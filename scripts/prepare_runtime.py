"""下载并校验目标平台的 ONNX Runtime。只在构建时联网。"""

import argparse
import hashlib
import json
import platform
import shutil
import tarfile
import tempfile
import time
import urllib.request
import zipfile
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
LOCK = json.loads((ROOT / 'scripts/runtime-lock.json').read_text(encoding='utf-8'))
OUT = ROOT / 'internal/studio/runtime'


def host():
    system = {'Darwin': 'macos'}.get(platform.system(), platform.system().lower())
    arch = {'amd64': 'x64', 'x86_64': 'x64', 'aarch64': 'arm64'}.get(
        platform.machine().lower(), platform.machine().lower())
    return system + '-' + arch


def valid(file, spec):
    return (file.is_file() and file.stat().st_size == spec['size']
            and hashlib.sha256(file.read_bytes()).hexdigest() == spec['sha256'])


def download(spec):
    cache = ROOT / 'build' / 'cache'
    cache.mkdir(exist_ok=True, parents=True)
    file = cache / spec['url'].rsplit('/', 1)[1]
    if not valid(file, spec):
        for attempt in range(3):
            try:
                with urllib.request.urlopen(spec['url'], timeout=90) as src, file.open('wb') as dst:
                    shutil.copyfileobj(src, dst)
                if not valid(file, spec):
                    raise ValueError('Archive checksum mismatch')
                break
            except (ValueError, OSError):
                if attempt == 2:
                    raise
                time.sleep(2**attempt)
    return file


def read(file, path):
    name = file.name.split('.tgz')[0].split('.zip')[0] + '/' + path
    if file.suffix == '.zip':
        with zipfile.ZipFile(file) as z:
            return z.read(name)
    with tarfile.open(file, 'r:gz') as t:
        # 部分 Intel Mac 包在所有相对路径前保留了 ./。
        try:
            member = t.getmember(name)
        except KeyError:
            member = t.getmember('./' + name)
        if not member.isfile():
            raise ValueError(name)
        return t.extractfile(member).read()


def prepare(target):
    spec = LOCK[target]
    file = download(spec)
    OUT.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(dir=OUT.parent) as stage:
        stage = Path(stage)
        lib = read(file, 'lib/' + spec['library'])
        (stage / (target + '.bin')).write_bytes(lib)
        for part in ('LICENSE', 'ThirdPartyNotices.txt'):
            (stage / ('ort-' + part)).write_bytes(read(file, part))
        # 避免交叉构建时把其他平台的运行库编入同一个可执行文件。
        for arch in LOCK:
            if arch != target:
                (OUT / (arch + '.bin')).unlink(missing_ok=True)
        for p in stage.iterdir():
            p.replace(OUT / p.name)
    print(target, spec['library'], hashlib.sha256(lib).hexdigest())


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('target', nargs='?', default=host(), choices=list(LOCK))
    prepare(parser.parse_args().target)
