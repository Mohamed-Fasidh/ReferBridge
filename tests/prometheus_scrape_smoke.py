"""Opt-in Prometheus scrape check against a synthetic loopback fixture only."""
import argparse
import json
import os
from pathlib import Path
import re
import secrets
import socket
import subprocess
import time
import urllib.parse
import urllib.request

ROOT = Path(r'D:\Download\ReferBridge_Upgrade_20261127_083839')
TOOLS = ROOT / 'tools'


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument('--base', required=True)
    parser.add_argument('--stop-file', required=True, type=Path)
    args = parser.parse_args()
    target = urllib.parse.urlsplit(args.base)
    if target.scheme != 'http' or target.hostname != '127.0.0.1' or not target.port or target.path or target.query or target.fragment:
        parser.error('base must be a synthetic loopback HTTP URL with an explicit port')
    stop = args.stop_file.resolve()
    stop_root = (TOOLS / 'browser-test').resolve()
    if stop.parent != stop_root or not re.fullmatch(r'stop-[a-z0-9-]+', stop.name) or stop.exists():
        parser.error('stop file must be a new named file in the D: browser-test folder')
    binary = TOOLS / 'prometheus-3.15.1.exe'
    checker = TOOLS / 'promtool-3.15.1.exe'
    if not binary.is_file() or not checker.is_file():
        parser.error('the verified D:-local Prometheus tools are missing')
    work = TOOLS / 'monitoring-test' / secrets.token_hex(8)
    work.mkdir(parents=True, exist_ok=False)
    token = work / 'synthetic-token.txt'
    token.write_text('synthetic-metrics-token-for-test-only', encoding='ascii')
    source = (Path(__file__).resolve().parent.parent / 'monitoring' / 'prometheus.yml').read_text(encoding='utf-8')
    rules_source = Path(__file__).resolve().parent.parent / 'monitoring' / 'alerts.yml'
    # Shorten only the copied test rules, never the checked-in thresholds.
    rules = work / 'alerts.yml'
    rules.write_text(rules_source.read_text(encoding='utf-8').replace('for: 2m', 'for: 2s').replace('for: 1m', 'for: 1s').replace('for: 5m', 'for: 5s'), encoding='utf-8')
    replacements = {'/etc/prometheus/alerts.yml': rules.as_posix(), '/run/secrets/metrics_token': token.as_posix(), 'backend:8080': f'127.0.0.1:{target.port}'}
    for old, new in replacements.items():
        if old not in source: raise RuntimeError('monitoring template is missing an expected value')
        source = source.replace(old, new)
    source = source.replace('30s', '1s')
    config = work / 'prometheus.yml'
    config.write_text(source, encoding='utf-8')
    env = os.environ.copy()
    env.update({'TEMP': str(work), 'TMP': str(work), 'APPDATA': str(work), 'LOCALAPPDATA': str(work)})
    opener = urllib.request.build_opener(urllib.request.ProxyHandler({}))
    process = None
    try:
        subprocess.run([str(checker), 'check', 'config', str(config)], check=True, stdout=subprocess.DEVNULL, env=env)
        with socket.socket() as sock:
            sock.bind(('127.0.0.1', 0))
            port = sock.getsockname()[1]
        with (work / 'prometheus.log').open('wb') as log:
            process = subprocess.Popen([str(binary), '--config.file='+str(config), '--storage.tsdb.path='+str(work/'tsdb'), '--storage.tsdb.retention.time=2h', '--web.listen-address=127.0.0.1:'+str(port)], stdout=log, stderr=subprocess.STDOUT, env=env, creationflags=subprocess.CREATE_NO_WINDOW)
            deadline = time.monotonic()+45
            while time.monotonic() < deadline:
                if process.poll() is not None: raise RuntimeError('synthetic Prometheus process exited; inspect its D: test log')
                try:
                    def query(expr):
                        url = 'http://127.0.0.1:'+str(port)+'/api/v1/query?'+urllib.parse.urlencode({'query':expr})
                        with opener.open(url, timeout=2) as response: return json.load(response)['data']['result']
                    up, database, queue = query('up{job="referbridge"}'), query('referbridge_database_up'), query('referbridge_email_queue_messages')
                    if up and up[0]['value'][1]=='1' and database and database[0]['value'][1]=='1' and len(queue)==4:
                        print('PASS: Prometheus scraped the protected synthetic endpoint and queried database and queue metrics')
                        break
                except (OSError, KeyError, ValueError):
                    pass
                time.sleep(0.5)
            else: raise RuntimeError('synthetic Prometheus scrape did not become healthy in time')
            # Test authentication failure and recovery using only the synthetic
            # token file created by this test, never a production credential.
            for credential, expected in [('invalid-synthetic-monitoring-token', '0'), ('synthetic-metrics-token-for-test-only', '1')]:
                token.write_text(credential, encoding='ascii')
                deadline = time.monotonic()+15
                while time.monotonic() < deadline:
                    try:
                        up = query('up{job="referbridge"}')
                        if up and up[0]['value'][1] == expected: break
                    except (OSError, KeyError, ValueError):
                        pass
                    time.sleep(0.5)
                else: raise RuntimeError('synthetic scrape authentication transition was not observed')
                if expected == '0':
                    alert_deadline = time.monotonic()+15
                    while time.monotonic() < alert_deadline:
                        try:
                            active = query('ALERTS{alertname="ReferBridgeMetricsUnavailable",alertstate="firing"}')
                            if active: break
                        except (OSError, KeyError, ValueError):
                            pass
                        time.sleep(0.5)
                    else: raise RuntimeError('synthetic scrape-failure alert did not fire')
            print('PASS: invalid synthetic monitoring credentials caused scrape failure and recovery followed restoration')
            print('PASS: scrape-failure alert fired using shortened test-only threshold')
    finally:
        if process is not None and process.poll() is None:
            process.terminate()
            try: process.wait(timeout=10)
            except subprocess.TimeoutExpired: process.kill(); process.wait(timeout=5)
        stop.touch(exist_ok=False)
    print('Synthetic configuration, log and monitoring database retained under', work)


if __name__ == '__main__':
    main()
