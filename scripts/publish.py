"""只在标签工作流中发布。先上传草稿，所有文件校验通过后再公开。"""

import json
import os
import re
import subprocess
import time

from verify_release import DIST, checksum, verify


def gh(*args):
    return subprocess.check_output(['gh', *args], text=True, encoding='utf-8').strip()


def publish():
    tag = os.environ['GITHUB_REF_NAME']
    repo = os.environ['GITHUB_REPOSITORY']
    if (os.environ.get('GITHUB_REF_TYPE') != 'tag' or not re.fullmatch(r'v\d+\.\d+\.\d+', tag) or
            gh('api', f'repos/{repo}/commits/{tag}', '--jq', '.sha')
            != os.environ['GITHUB_SHA']):
        raise ValueError('Expected a version tag pointing to the build commit')
    verify(True)
    files = {p.name: ('sha256:' + checksum(p), p.stat().st_size)
             for p in DIST.iterdir() if p.is_file()}
    title = 'ChromaRelief ' + tag
    path = f'repos/{repo}/releases'
    releases = json.loads(gh('api', path + '?per_page=100'))
    current = next((r for r in releases if r['tag_name'] == tag), None)
    if current:
        if not current['draft'] or current['name'] != title:
            raise ValueError('Refusing to modify an existing published or unrelated release')
    else:
        print(gh('release', 'create', tag, '--verify-tag', '--draft', '--title', title,
                 '--notes-file', 'docs/release.md', '--repo', repo))
    for name in sorted(files):
        print('Uploading', name, flush=True)
        gh('release', 'upload', tag, str(DIST / name), '--clobber', '--repo', repo)
    for attempt in range(5):
        drafts = json.loads(gh('api', path + '?per_page=100'))
        draft = next(r for r in drafts if r['draft'] and r['tag_name'] == tag)
        uploaded = {a['name']: (a.get('digest'), a['size']) for a in draft['assets']
                    if a['state'] == 'uploaded'}
        if uploaded == files and len(draft['assets']) == len(files):
            print(gh('release', 'edit', tag, '--draft=false', '--latest', '--repo', repo))
            final = json.loads(gh('api', path + '/tags/' + tag))
            if final['draft'] or final['id'] != draft['id'] or len(final['assets']) != len(files):
                raise ValueError('Could not confirm public release')
            print(final['html_url'])
            return
        time.sleep(2 ** attempt)
    raise ValueError('Draft asset list or digests differ from local build')


if __name__ == '__main__':
    publish()
