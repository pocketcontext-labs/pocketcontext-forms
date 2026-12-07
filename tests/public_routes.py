#!/usr/bin/env python3
"""Verify anonymous loopback route isolation for pocketcontext-forms."""
import argparse
import json
import os
from pathlib import Path
import socket
import subprocess
import tempfile
import urllib.error
import urllib.request

ROOT = Path(__file__).resolve().parents[1]
SCRUBBED_PREFIXES = ('POCKETCONTEXT_FORMS_', 'TEMPLATE' + 'CONTEXT_')


def free_port() -> int:
    with socket.socket(socket.AF_INET, socket.SOCK_STREAM) as s:
        s.bind(('127.0.0.1', 0))
        return s.getsockname()[1]


def http_status(url: str, method: str = 'GET', body: bytes | None = None) -> int:
    req = urllib.request.Request(url, data=body, method=method, headers={'Content-Type': 'application/json'} if body else {})
    try:
        with urllib.request.urlopen(req, timeout=10) as r:
            return r.status
    except urllib.error.HTTPError as e:
        return e.code


def main() -> None:
    parser = argparse.ArgumentParser()
    parser.add_argument('--binary', default=str(ROOT / 'bin' / 'pocketcontext-forms'))
    args = parser.parse_args()
    binary = Path(args.binary).resolve()

    with tempfile.TemporaryDirectory(prefix='pc-forms-routes-') as tmp:
        root = Path(tmp)
        home = root / 'home'
        home.mkdir()
        env = {k: v for k, v in os.environ.items() if not k.startswith(SCRUBBED_PREFIXES)}
        env['HOME'] = str(home)
        env['XDG_CACHE_HOME'] = str(home / '.cache')
        env['XDG_CONFIG_HOME'] = str(home / '.config')
        db = root / 'forms.db'
        port = free_port()

        init = subprocess.run(
            [str(binary), 'init', '--db', str(db), '--port', str(port), '--password-stdin'],
            env=env, input='a strong route test password\n', text=True, capture_output=True, check=True,
        )
        base = json.loads(init.stdout)['url']
        try:
            # Admin & data APIs must reject anonymous requests.
            for method, path, body in [
                ('GET', '/api/context/schema', None),
                ('POST', '/api/context/query', b'{"sql":"SELECT 1"}'),
                ('POST', '/api/context/search', b'{"index":"forms","query":"test"}'),
                ('POST', '/api/forms/read', b'{"op":"dashboard"}'),
                ('POST', '/api/forms/write', b'{"op":"form.create","input":{"title":"Anon"}}'),
                ('POST', '/api/forms/agent-write', b'{"op":"form.create","input":{"title":"Anon"}}'),
                ('GET', '/api/forms/portable-backup', None),
            ]:
                status = http_status(base + path, method, body)
                assert 400 <= status < 500, f'anonymous {method} {path} returned {status}'

            # Unknown public form slug returns 404 cleanly.
            assert http_status(base + '/api/forms/public/nonexistent-slug') == 404
            assert http_status(base + '/f/nonexistent-slug') == 404
            assert http_status(base + '/f/nonexistent-slug/theme.css') == 404
            assert http_status(base + '/api/bundle/auth-mode') == 200
            assert http_status(base + '/') == 200
        finally:
            subprocess.run([str(binary), 'stop', '--db', str(db)], env=env, check=False, capture_output=True)

    print('ok - pocketcontext-forms anonymous route checks passed')


if __name__ == '__main__':
    main()
