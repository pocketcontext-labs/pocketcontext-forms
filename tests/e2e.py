#!/usr/bin/env python3
"""End-to-end test of the pocketcontext-forms binary."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import shutil
import socket
import subprocess
import sys
import tempfile
import urllib.error
import urllib.request

ROOT = Path(__file__).resolve().parents[1]
SCRUBBED_PREFIXES = ('POCKETCONTEXT_FORMS_', 'TEMPLATE' + 'CONTEXT_')


def free_port() -> int:
    with socket.socket(socket.AF_INET, socket.SOCK_STREAM) as s:
        s.bind(('127.0.0.1', 0))
        return s.getsockname()[1]


def clean_env(home: Path) -> dict[str, str]:
    env = {k: v for k, v in os.environ.items() if not k.startswith(SCRUBBED_PREFIXES)}
    env['HOME'] = str(home)
    env['USERPROFILE'] = str(home)
    env['XDG_CACHE_HOME'] = str(home / '.cache')
    env['XDG_CONFIG_HOME'] = str(home / '.config')
    env['LOCALAPPDATA'] = str(home / 'AppData' / 'Local')
    env['APPDATA'] = str(home / 'AppData' / 'Roaming')
    return env


def run_cli(binary: Path, env: dict[str, str], *args: str, stdin: str | None = None, expect: int = 0) -> str:
    proc = subprocess.run(
        [str(binary), *args],
        env=env,
        input=stdin,
        text=True,
        capture_output=True,
        check=False,
    )
    if proc.returncode != expect:
        raise AssertionError(f'command {args} exited {proc.returncode} (expected {expect})\nstdout: {proc.stdout}\nstderr: {proc.stderr}')
    return proc.stdout


def http_req(url: str, method: str = 'GET', data: bytes | None = None, headers: dict[str, str] | None = None) -> tuple[int, str, dict[str, str]]:
    req = urllib.request.Request(url, data=data, method=method, headers=headers or {})
    try:
        with urllib.request.urlopen(req, timeout=10) as r:
            return r.status, r.read().decode('utf-8', 'replace'), dict(r.headers)
    except urllib.error.HTTPError as e:
        return e.code, e.read().decode('utf-8', 'replace'), dict(e.headers)


def main() -> None:
    parser = argparse.ArgumentParser()
    parser.add_argument('--binary', default=str(ROOT / 'bin' / 'pocketcontext-forms'))
    args = parser.parse_args()
    binary = Path(args.binary).resolve()
    assert binary.is_file(), f'missing binary: {binary}'

    with tempfile.TemporaryDirectory(prefix='pc-forms-e2e-') as tmp:
        root = Path(tmp)
        home = root / 'home'
        home.mkdir()
        env = clean_env(home)
        db = root / 'project' / 'forms.db'
        port = free_port()

        # 1. Init project and verify account & schema.
        init_out = json.loads(run_cli(binary, env, 'init', '--db', str(db), '--port', str(port), '--password-stdin', stdin='a very strong synthetic password\n'))
        base = init_out['url']
        assert base == f'http://127.0.0.1:{port}', init_out

        try:
            who = json.loads(run_cli(binary, env, 'whoami', '--db', str(db)))
            assert who['id'], who

            schema = json.loads(run_cli(binary, env, 'schema', '--db', str(db)))
            tables = {t['name']: [c['name'] for c in t['columns']] for t in schema['tables']}
            assert 'forms' in tables and 'token_hash' not in tables['form_responses'] and 'storage_key' not in tables['form_assets'], tables

            # 2. Create and publish a form via CLI work-client write.
            created = json.loads(run_cli(binary, env, 'write', 'form.create', json.dumps({
                'title': 'Launch Feedback',
                'slug': 'launch-feedback',
                'theme': 'ocean',
                'settings': {'minSubmitMs': 0},
            }), '--db', str(db), '--agent', 'e2e-bot'))
            form_id = created['form']['id']
            blocks = created['blocks']
            q_block = next(b for b in blocks if b['type'] == 'short_text')

            # Draft form returns 404 anonymously.
            code, _, _ = http_req(f'{base}/api/forms/public/launch-feedback')
            assert code == 404, f'draft form returned {code}'

            # Publish via CLI/agent write.
            pub = json.loads(run_cli(binary, env, 'write', 'form.publish', json.dumps({'form_id': form_id}), '--db', str(db), '--agent', 'e2e-bot'))
            assert pub['public_path'] == '/f/launch-feedback', pub

            # Public page serves public.html with strict CSP.
            code, html_body, hdrs = http_req(f'{base}/f/launch-feedback')
            assert code == 200 and 'public-root' in html_body, (code, html_body[:200])
            csp = hdrs.get('Content-Security-Policy', '')
            assert "style-src 'self'" in csp and 'frame-ancestors *' in csp, csp

            # Anonymous respondent solves signed PoW challenge, starts, and completes the form.
            code, ch_body, _ = http_req(f'{base}/api/forms/public/launch-feedback/challenge')
            assert code == 200, (code, ch_body)
            ch = json.loads(ch_body)
            salt = ch['salt']
            diff = int(ch['difficulty'])
            full_bytes, rem_bits = divmod(diff, 8)
            mask = ((0xFF << (8 - rem_bits)) & 0xFF) if rem_bits else 0
            solution = None
            for i in range(1 << 20):
                digest = hashlib.sha256(f'{salt}:{i}'.encode()).digest()
                if all(digest[j] == 0 for j in range(full_bytes)) and (not rem_bits or (digest[full_bytes] & mask) == 0):
                    solution = str(i)
                    break
            assert solution is not None, 'failed to solve PoW'

            code, body, _ = http_req(
                f'{base}/api/forms/public/launch-feedback/start',
                method='POST',
                data=json.dumps({'_challenge': ch['token'], '_solution': solution}).encode(),
                headers={'Content-Type': 'application/json'},
            )
            assert code == 200, (code, body)
            started = json.loads(body)

            code, body, _ = http_req(
                f'{base}/api/forms/public/launch-feedback/answer',
                method='POST',
                data=json.dumps({
                    'response_id': started['response_id'],
                    'block_id': q_block['id'],
                    'value': 'Ada Lovelace',
                    'complete': True,
                }).encode(),
                headers={
                    'Content-Type': 'application/json',
                    'X-Forms-Response-Token': started['token'],
                },
            )
            assert code == 200, (code, body)

            # Verify dashboard, SQL, and search see the form and response.
            dash = json.loads(run_cli(binary, env, 'read', 'dashboard', '--db', str(db)))
            assert dash['summary']['published_count'] == 1 and dash['summary']['completed_count'] == 1, dash

            sql_out = json.loads(run_cli(binary, env, 'sql', "SELECT slug, status FROM forms", '--db', str(db)))
            assert sql_out['rows'] == [['launch-feedback', 'published']], sql_out

            search_out = json.loads(run_cli(binary, env, 'search', 'Launch', '--index', 'forms', '--db', str(db)))
            assert len(search_out['hits']) == 1, search_out

            # 3. Portable backup while running -> stop -> restore into fresh project.
            backup_zip = root / 'forms-backup.zip'
            run_cli(binary, env, 'backup', '--out', str(backup_zip), '--db', str(db))
            assert backup_zip.is_file() and backup_zip.stat().st_size > 1000

            # 4. Install skills into isolated HOME and verify no {{ placeholders remain.
            (home / '.claude').mkdir(exist_ok=True)
            run_cli(binary, env, 'skill', '--agent', 'claude-code', '--db', str(db))
            skill_md = home / '.claude' / 'skills' / 'pocketcontext-forms' / 'SKILL.md'
            assert skill_md.is_file() and '{{' not in skill_md.read_text(encoding='utf-8')
        finally:
            run_cli(binary, env, 'stop', '--db', str(db))

        # Restore into a brand new project and verify published status preserved.
        db2 = root / 'restored' / 'forms.db'
        run_cli(binary, env, 'restore', str(backup_zip), '--db', str(db2))
        try:
            run_cli(binary, env, 'start', '--db', str(db2))
            sql2 = json.loads(run_cli(binary, env, 'sql', "SELECT slug, status FROM forms", '--db', str(db2)))
            assert sql2['rows'] == [['launch-feedback', 'published']], sql2
        finally:
            run_cli(binary, env, 'stop', '--db', str(db2))

        # Restore with --unpublish-all resets published form to draft.
        db3 = root / 'staging' / 'forms.db'
        run_cli(binary, env, 'restore', str(backup_zip), '--unpublish-all', '--db', str(db3))
        try:
            run_cli(binary, env, 'start', '--db', str(db3))
            sql3 = json.loads(run_cli(binary, env, 'sql', "SELECT slug, status FROM forms", '--db', str(db3)))
            assert sql3['rows'] == [['launch-feedback', 'draft']], sql3
        finally:
            run_cli(binary, env, 'stop', '--db', str(db3))

    print('ok - pocketcontext-forms e2e passed')


if __name__ == '__main__':
    main()
