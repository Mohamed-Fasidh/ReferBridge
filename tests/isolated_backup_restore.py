"""Rehearse PostgreSQL dump and restore using two new synthetic databases.

Runs only in the specifically named local test container; does not touch the
existing referbridge_test database or remove the newly created databases.
"""
import argparse
import os
import re
import secrets
import subprocess
from pathlib import Path

CONTAINER = 'referbridge-test-66dffb37952d-db-1'
PROJECT = 'referbridge-test-66dffb37952d'


def docker(*args, **kwargs):
    return subprocess.run(['docker', *args], check=True, **kwargs)


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument('--output-dir', required=True, type=Path)
    parser.add_argument('--confirm-isolated', action='store_true')
    args = parser.parse_args()
    if not args.confirm_isolated:
        parser.error('pass --confirm-isolated after checking the test container')
    out = args.output_dir.resolve()
    workspace = Path(r'D:\Download\ReferBridge_Upgrade_20261127_083839').resolve()
    if not out.is_relative_to(workspace):
        parser.error('output directory must be inside the D: workspace')
    project = docker('inspect', '--format', '{{ index .Config.Labels "com.docker.compose.project" }}', CONTAINER, capture_output=True, text=True).stdout.strip()
    if project != PROJECT:
        raise RuntimeError('unexpected Docker Compose project')
    port = docker('port', CONTAINER, '5432/tcp', capture_output=True, text=True).stdout.strip()
    if port != '127.0.0.1:15432':
        raise RuntimeError('test PostgreSQL must be bound only to 127.0.0.1:15432')
    suffix = secrets.token_hex(8)
    source, target = 'rb_backup_source_' + suffix, 'rb_restore_target_' + suffix
    assert re.fullmatch(r'[a-z0-9_]+', source) and re.fullmatch(r'[a-z0-9_]+', target)
    out.mkdir(parents=True, exist_ok=True)
    dump = out / (source + '.dump')
    for name in (source, target):
        docker('exec', CONTAINER, 'createdb', '-U', 'referbridge_test', name)
    toolroot = workspace / 'tools'
    go = toolroot / 'go' / 'bin' / 'go.exe'
    if not go.is_file():
        raise RuntimeError('D:-local Go toolchain is missing')
    env = os.environ.copy()
    env.update({
        'APPDATA': str(toolroot), 'GOCACHE': str(toolroot / 'gocache'),
        'GOMODCACHE': str(toolroot / 'gomodcache'), 'REFERBRIDGE_BACKUP_FIXTURE': '1',
        'TEST_DATABASE_URL': 'postgres://referbridge_test:isolated_test_only@127.0.0.1:15432/' + source + '?sslmode=disable',
    })
    backend = Path(__file__).resolve().parent.parent / 'backend'
    subprocess.run([str(go), 'test', '-count=1', '-timeout', '120s', '-run', '^TestBackupRestoreFixture$', './...'], cwd=backend, env=env, check=True)
    with dump.open('xb') as f:
        docker('exec', CONTAINER, 'pg_dump', '-U', 'referbridge_test', '-Fc', '-d', source, stdout=f)
    if dump.stat().st_size == 0:
        raise RuntimeError('empty backup')
    with dump.open('rb') as f:
        docker('exec', '-i', CONTAINER, 'pg_restore', '--exit-on-error', '-U', 'referbridge_test', '-d', target, stdin=f)
    restored = docker('exec', CONTAINER, 'psql', '-X', '-At', '-v', 'ON_ERROR_STOP=1', '-U', 'referbridge_test', '-d', target, '-c', 'SELECT id, label FROM restore_probe', capture_output=True, text=True).stdout.strip()
    if restored != '1|synthetic backup check':
        raise RuntimeError('restored data did not match')
    schema = docker('exec', CONTAINER, 'psql', '-X', '-At', '-v', 'ON_ERROR_STOP=1', '-U', 'referbridge_test', '-d', target, '-c', "SELECT (to_regclass('public.users') IS NOT NULL AND to_regclass('public.sessions') IS NOT NULL AND to_regclass('public.email_queue') IS NOT NULL)", capture_output=True, text=True).stdout.strip()
    if schema != 't':
        raise RuntimeError('restored application tables were missing')
    app_data = docker('exec', CONTAINER, 'psql', '-X', '-At', '-v', 'ON_ERROR_STOP=1', '-U', 'referbridge_test', '-d', target, '-c', "SELECT u.email,j.title,a.status FROM applications a JOIN users u ON u.id=a.user_id JOIN jobs j ON j.id=a.job_id WHERE u.email='backup-fixture@example.invalid'", capture_output=True, text=True).stdout.strip()
    if app_data != 'backup-fixture@example.invalid|Fixture job|applied':
        raise RuntimeError('restored application data did not match')
    print(f'PASS: synthetic PostgreSQL backup and restore; databases {source}, {target}; backup {dump}')
    print('The two synthetic databases and backup are retained. Production backups were not checked.')


if __name__ == '__main__':
    main()
