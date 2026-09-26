#!/usr/bin/env python3
"""Verify an unpacked TeamSync release. Never executes bundle contents."""
import argparse
import hashlib
import json
import re
from pathlib import Path, PurePosixPath


def sha256(file):
    digest = hashlib.sha256()
    with file.open('rb') as source:
        for chunk in iter(lambda: source.read(1024 * 1024), b''):
            digest.update(chunk)
    return digest.hexdigest()


def verify_release(directory, allow_dirty=False):
    root = Path(directory).resolve()
    manifest = json.loads((root / 'release.json').read_text())
    if manifest.get('schemaVersion') != 1 or not isinstance(manifest.get('files'), dict):
        raise ValueError('不支持的发布清单')
    if not re.fullmatch(r'[a-f0-9]{40}', manifest.get('gitCommit', '')):
        raise ValueError('发布包缺少完整 Git 提交号')
    if not isinstance(manifest.get('dirty'), bool) or manifest.get('tag') != manifest['gitCommit'][:12] + ('-dirty' if manifest['dirty'] else ''):
        raise ValueError('发布标签与提交号不一致')
    if not {'backend/teamsync.jar', 'frontend/index.html', 'compose.yml'}.issubset(manifest['files']):
        raise ValueError('发布清单缺少必需文件')
    if manifest.get('dirty') and not allow_dirty:
        raise ValueError('拒绝部署含未提交代码的发布包')
    for name, expected in manifest['files'].items():
        relative = PurePosixPath(name)
        if relative.is_absolute() or '..' in relative.parts or '\\' in name:
            raise ValueError('发布清单含无效路径')
        file = root.joinpath(*relative.parts)
        if (any(root.joinpath(*relative.parts[:i]).is_symlink() for i in range(1, len(relative.parts)+1))
                or not file.is_file() or root not in file.resolve().parents):
            raise ValueError('发布文件缺失或含符号链接: ' + name)
        actual = sha256(file)
        if actual != expected:
            raise ValueError('发布文件校验失败: ' + name)
    actual_files = {str(p.relative_to(root)) for p in root.rglob('*') if p.is_file()}
    if actual_files != set(manifest['files']) | {'release.json'}:
        raise ValueError('发布目录包含清单以外的文件')
    return manifest


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('directory', type=Path)
    parser.add_argument('--allow-dirty', action='store_true')
    args = parser.parse_args()
    result = verify_release(args.directory, args.allow_dirty)
    print('发布文件校验通过: ' + result['gitCommit'])
