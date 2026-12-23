"""Verify the universal VSIX and optionally exercise its native language server."""
import json
from pathlib import Path
import stat
import struct
import subprocess
import sys
import tempfile
import zipfile

def verify(data, target):
    system, arch = target.split('-')
    arm = arch == 'arm64'
    if system == 'win32':
        pe = struct.unpack_from('<I', data, 60)[0]
        assert data[:2] == b'MZ' and data[pe:pe+4] == b'PE\0\0'
        assert struct.unpack_from('<H', data, pe+4)[0] == (0xaa64 if arm else 0x8664)
    elif system == 'linux':
        assert data[:6] == b'\x7fELF\x02\x01'
        assert struct.unpack_from('<H', data, 18)[0] == (183 if arm else 62)
    else:
        assert struct.unpack_from('<II', data) == (0xfeedfacf, 0x100000c if arm else 0x1000007)

def frame(method, params, request=None):
    msg = dict(jsonrpc='2.0', method=method, params=params)
    if request is not None:
        msg['id'] = request
    body = json.dumps(msg).encode()
    return f'Content-Length: {len(body)}\r\n\r\n'.encode() + body

def smoke(binary):
    binary.chmod(0o755)
    uri = (binary.parent / 'test file %20.py').as_uri()
    stream = (frame('initialize', {}, 1) + frame('initialized', {}) +
              frame('textDocument/didOpen', {'textDocument': dict(uri=uri, languageId='python',
                    version=1, text='import pickle\npickle.loads(data)\n')}) +
              frame('shutdown', None, 2) + frame('exit', None))
    result = subprocess.run([str(binary), 'serve'], input=stream, capture_output=True,
                            check=True, timeout=30)
    assert b'SEC-002' in result.stdout and uri.encode() in result.stdout, result
    print('Native language server returned a diagnostic')

with zipfile.ZipFile(sys.argv[1]) as package:
    assert b'TargetPlatform=' not in package.read('extension.vsixmanifest')
    assert 'extension/out/enginePath.js' in package.namelist()
    files = {name for name in package.namelist() if name.startswith('extension/bin/') and not name.endswith('/')}
    native = sys.argv[2] if len(sys.argv) > 2 else None
    for system in ['darwin', 'linux', 'win32']:
        for arch in ['x64', 'arm64']:
            target = system + '-' + arch
            name = f'extension/bin/{target}/sentinel' + ('.exe' if system == 'win32' else '')
            files.remove(name)
            data = package.read(name)
            verify(data, target)
            if system != 'win32':
                assert package.getinfo(name).external_attr >> 16 & stat.S_IXUSR, name
            print(target, 'verified')
            if native == target:
                with tempfile.TemporaryDirectory() as folder:
                    smoke(Path(package.extract(name, folder)))
                native = None
    assert not files and not native, (files, native)
