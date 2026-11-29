"""Exercise registration, password recovery and sessions against an isolated local stack.

Set REFERBRIDGE_TEST_API and REFERBRIDGE_TEST_MAILPIT explicitly to loopback
URLs. This creates synthetic accounts; use a dedicated test database and Mailpit.
"""
import json
from datetime import datetime, timezone, timedelta
import os
import re
import time
import urllib.error
import urllib.parse
import urllib.request
import uuid


def local_url(name):
    value = os.environ.get(name, '')
    parsed = urllib.parse.urlsplit(value)
    if parsed.scheme != 'http' or parsed.hostname not in ('127.0.0.1', 'localhost', '::1') or not parsed.port:
        raise RuntimeError(f'{name} must be an explicitly supplied loopback HTTP URL with port')
    return value.rstrip('/')


API, MAIL = local_url('REFERBRIDGE_TEST_API'), local_url('REFERBRIDGE_TEST_MAILPIT')


def request(base, path, method='GET', data=None, token=None, expected=200):
    headers = {'Content-Type': 'application/json'}
    if token:
        headers['Authorization'] = 'Bearer ' + token
    raw = json.dumps(data).encode() if data is not None else None
    req = urllib.request.Request(base + path, data=raw, headers=headers, method=method)
    try:
        with urllib.request.urlopen(req, timeout=10) as response:
            status, body = response.status, json.load(response)
    except urllib.error.HTTPError as exc:
        status = exc.code
        raw_error = exc.read().decode('utf-8', errors='replace')
        try:
            body = json.loads(raw_error)
        except json.JSONDecodeError:
            body = {'non_json_error': raw_error[:1000]}
    if status != expected:
        raise AssertionError(
            f'{method} {path}: expected {expected}, received {status}; response: {body}'
        )
    return body


def message_for(recipient, subject, contains=None):
    deadline = time.monotonic() + 45
    while time.monotonic() < deadline:
        listing = request(MAIL, '/api/v1/messages')
        for entry in listing.get('messages', []):
            if entry.get('Subject') != subject:
                continue
            message = request(MAIL, '/api/v1/message/' + urllib.parse.quote(entry['ID'], safe=''))
            if any(a.get('Address', '').lower() == recipient for a in message.get('To', [])):
                text = message.get('Text', '')
                if contains is None or contains in text:
                    return text
        time.sleep(1)
    raise AssertionError('Expected message did not arrive in isolated Mailpit')


def check_frontend_status(path, expected):
    req = urllib.request.Request(API + path)
    try:
        with urllib.request.urlopen(req, timeout=10) as response:
            status = response.status
    except urllib.error.HTTPError as exc:
        status = exc.code
    if status != expected:
        raise AssertionError(f'Frontend {path}: expected {expected}, received {status}')


def wait_for_api_ready():
    """Wait for the API to finish its startup migrations behind the frontend proxy."""
    deadline = time.monotonic() + 90
    last_error = None
    while time.monotonic() < deadline:
        try:
            with urllib.request.urlopen(API + '/api/health', timeout=5) as response:
                if response.status == 200 and json.load(response).get('status') == 'ok':
                    return
                last_error = f'unexpected health response status {response.status}'
        except (urllib.error.HTTPError, urllib.error.URLError, json.JSONDecodeError) as exc:
            last_error = str(exc)
        time.sleep(1)
    raise AssertionError(f'API did not become ready within 90 seconds: {last_error}')


def main():
    wait_for_api_ready()
    check_frontend_status('/', 200)
    check_frontend_status('/reset-password', 200)
    check_frontend_status('/privacy', 200)
    check_frontend_status('/unknown-test-path', 404)
    check_frontend_status('/assets/missing-test-file.js', 404)
    email = 'test-' + uuid.uuid4().hex + '@example.invalid'
    # Exercise code-point lengths that differ from UTF-8 byte lengths.
    password = 'Aa1!' + 'é' * 8
    new_password = 'Aa1!' + '😀' * 124
    request(API, '/api/register', 'POST', {'email': email})
    request(API, '/api/login', 'POST', {'email': email, 'password': password}, expected=401)
    text = message_for(email, 'Verify your ReferBridge email')
    match = re.search(r'\b(\d{6})\b', text)
    assert match, 'Verification code missing from message'
    code = match.group(1)
    request(API, '/api/verification/confirm', 'POST', {'email': email, 'code': code, 'password': 'é' * 11, 'confirm_password': 'é' * 11}, expected=400)
    request(API, '/api/verification/confirm', 'POST', {'email': email, 'code': code, 'password': password, 'confirm_password': password})
    request(API, '/api/verification/confirm', 'POST', {'email': email, 'code': code, 'password': password, 'confirm_password': password}, expected=400)
    message_for(email, 'Welcome to ReferBridge', 'Your email is verified')
    other_email = 'test-' + uuid.uuid4().hex + '@example.invalid'
    request(API, '/api/register', 'POST', {'email': other_email})
    other_match = re.search(r'\b(\d{6})\b', message_for(other_email, 'Verify your ReferBridge email'))
    assert other_match, 'Second verification code missing'
    request(API, '/api/verification/confirm', 'POST', {'email': other_email, 'code': other_match.group(1), 'password': password, 'confirm_password': password})
    other_token = request(API, '/api/login', 'POST', {'email': other_email, 'password': password})['token']
    other_session = request(API, '/api/sessions', token=other_token)[0]
    token1 = request(API, '/api/login', 'POST', {'email': email, 'password': password})['token']
    message_for(email, 'ReferBridge sign-in notice', 'Your ReferBridge account was signed in')
    listing_name = 'synthetic-' + uuid.uuid4().hex
    request(API, '/api/jobs', 'POST', {'title': listing_name, 'company': 'Test only', 'location': 'Remote', 'description': 'Synthetic test listing', 'workplace_type': 'remote', 'employment_type': 'internship', 'skills': 'Go, SQL', 'salary_min': '10', 'salary_max': '20', 'salary_currency': 'USD', 'salary_period': 'hour'}, token=token1)
    jobs = request(API, '/api/jobs?q=' + listing_name)
    assert len(jobs) == 1 and not jobs[0]['verified'], 'New listing must not be verified'
    job_id = str(jobs[0]['id'])
    saved_job_path = '/api/saved-jobs/' + job_id
    request(API, saved_job_path, 'PUT', token=other_token)
    request(API, saved_job_path, 'PUT', token=other_token)
    assert [str(item['id']) for item in request(API, '/api/saved-jobs', token=other_token)] == [job_id]
    assert request(API, '/api/saved-jobs', token=token1) == []
    details = request(API, saved_job_path, token=other_token)
    assert details['title'] == listing_name and details['skills'] == ['go', 'sql']
    request(API, saved_job_path, token=token1, expected=404)
    request(API, saved_job_path, 'DELETE', token=token1)
    assert len(request(API, '/api/saved-jobs', token=other_token)) == 1
    request(API, saved_job_path, 'DELETE', token=other_token)
    assert request(API, '/api/saved-jobs', token=other_token) == []
    filters = urllib.parse.urlencode({'q': listing_name, 'workplace': 'remote', 'employment': 'internship', 'skills': 'go,sql', 'salary_min': '15', 'currency': 'USD', 'period': 'hour', 'size': '5'})
    search = request(API, '/api/v1/jobs?' + filters)
    assert search['total'] == 1 and str(search['items'][0]['id']) == job_id
    version = search['items'][0]['edit_version']
    assert isinstance(version, int) and version > 0
    request(API, '/api/v1/jobs?salary_min=15', expected=400)
    request(API, '/api/profile', 'PATCH', {'display_name': 'Synthetic candidate', 'skills': 'Go, SQL', 'bio': ''}, token=other_token)
    recommendations = request(API, '/api/v1/jobs/recommendations', token=other_token)
    match = next(j for j in recommendations['items'] if str(j['id']) == job_id)
    assert match['matched_skills'] == ['go', 'sql'] and match['listed_skill_count'] == 2 and match['edit_version'] == version
    saved = request(API, '/api/v1/saved-searches', 'POST', {'name': 'Synthetic saved search', 'q': listing_name, 'workplace': 'remote', 'skills': 'go,sql', 'size': '5'}, token=token1)
    saved_path = '/api/v1/saved-searches/' + str(saved['id'])
    alert_capability = request(API, '/api/job-alerts/capability', token=token1)
    assert isinstance(alert_capability.get('enabled'), bool), 'Invalid job-alert capability response'
    alert_path = saved_path + '/alert'
    if alert_capability['enabled']:
        request(API, alert_path, 'PUT', {'frequency': 'daily'}, token=other_token, expected=404)
        request(API, alert_path, 'PUT', {'frequency': 'daily'}, token=token1)
        settings = request(API, '/api/v1/saved-searches', token=token1)
        assert settings[0]['alert_frequency'] == 'daily'
        request(API, '/api/notification-preferences', 'PATCH', {'job_alert_email': 'true'}, token=token1)
        assert request(API, '/api/notification-preferences', token=token1)[0]['job_alert_email'] is True
        request(API, '/api/notification-preferences', 'PATCH', {'job_alert_email': 'false'}, token=token1)
        assert request(API, '/api/notification-preferences', token=token1)[0]['job_alert_email'] is False
    else:
        request(API, alert_path, 'PUT', {'frequency': 'daily'}, token=token1, expected=503)
        request(API, '/api/notification-preferences', 'PATCH', {'job_alert_email': 'true'}, token=token1, expected=503)
        assert request(API, '/api/notification-preferences', token=token1)[0]['job_alert_email'] is False
    request(API, alert_path, 'PUT', {'frequency': 'off'}, token=other_token, expected=404)
    request(API, alert_path, 'PUT', {'frequency': 'off'}, token=token1)
    assert request(API, '/api/v1/saved-searches', token=token1)[0]['alert_frequency'] == 'off'
    assert len(request(API, '/api/v1/saved-searches', token=token1)) == 1
    assert request(API, '/api/v1/saved-searches', token=other_token) == []
    request(API, saved_path + '/run', token=other_token, expected=404)
    saved_result = request(API, saved_path + '/run', token=token1)
    assert saved_result['total'] == 1 and saved_result['items'][0]['edit_version'] == version
    request(API, saved_path, 'PATCH', {'name': 'Renamed search', 'q': listing_name}, token=other_token, expected=404)
    request(API, saved_path, 'PATCH', {'name': 'Renamed search', 'q': listing_name}, token=token1)
    request(API, saved_path, 'DELETE', token=other_token, expected=404)
    request(API, saved_path, 'DELETE', token=token1)
    request(API, saved_path + '/run', token=token1, expected=404)
    request(API, '/api/jobs/' + job_id + '/verification', 'POST', {'evidence': 'Test evidence'}, token=other_token, expected=404)
    request(API, '/api/jobs/' + job_id + '/verification', 'POST', {'evidence': 'Test evidence'}, token=token1)
    submitted = request(API, '/api/verification-requests', token=token1)
    assert len(submitted) == 1 and submitted[0]['status'] == 'pending'
    request(API, '/api/admin/verification-requests', token=other_token, expected=403)
    request(API, '/api/admin/verification-requests/' + str(submitted[0]['id']) + '/decision', 'POST', {'decision': 'approved', 'note': 'Unauthorized attempt'}, token=other_token, expected=403)
    assert not request(API, '/api/jobs?q=' + listing_name)[0]['verified'], 'Unapproved listing gained a badge'
    edit = {'title': listing_name, 'company': 'Test only', 'location': 'Remote', 'description': 'Updated synthetic listing', 'edit_version': str(version), 'workplace_type': 'remote', 'employment_type': 'internship', 'skills': 'Go, SQL', 'salary_min': '10', 'salary_max': '20', 'salary_currency': 'USD', 'salary_period': 'hour'}
    request(API, '/api/jobs/' + job_id, 'PATCH', edit, token=other_token, expected=404)
    request(API, '/api/jobs/' + job_id, 'PATCH', edit, token=token1)
    stale_edit = {**edit, 'description': 'Stale edit should fail', 'edit_version': str(version)}
    request(API, '/api/jobs/' + job_id, 'PATCH', stale_edit, token=token1, expected=409)
    assert request(API, '/api/verification-requests', token=token1)[0]['status'] == 'revoked'
    request(API, '/api/applications', 'POST', {'title': 'Manual synthetic job', 'company': 'Synthetic company', 'notes': 'Private synthetic note'}, token=token1)
    manual = next(a for a in request(API, '/api/applications', token=token1) if a['title'] == 'Manual synthetic job')
    app_path = '/api/applications/' + str(manual['id'])
    request(API, '/api/applications', 'POST', {'title': 'Second synthetic application', 'company': 'Synthetic company'}, token=token1)
    second_manual = next(a for a in request(API, '/api/applications', token=token1) if a['title'] == 'Second synthetic application')
    move_path = '/api/applications/' + str(second_manual['id']) + '/move'
    move_data = {'status': 'saved', 'before_id': str(manual['id'])}
    request(API, move_path, 'POST', move_data, token=other_token, expected=404)
    request(API, move_path, 'POST', move_data, token=token1)
    ordered = [a['id'] for a in request(API, '/api/applications', token=token1) if a['status'] == 'saved']
    assert ordered.index(second_manual['id']) < ordered.index(manual['id']), 'Board ordering did not persist'
    request(API, app_path, 'PATCH', {'status': 'applied'}, token=token1)
    request(API, app_path, 'PATCH', {'status': 'interview', 'notes': 'Updated private note'}, token=token1)
    event = {'application_id': str(manual['id']), 'title': 'Synthetic interview', 'starts_at': (datetime.now(timezone.utc) + timedelta(days=20)).isoformat().replace('+00:00', 'Z'), 'time_zone': 'Asia/Kolkata'}
    request(API, '/api/interviews', 'POST', event, token=other_token, expected=404)
    request(API, '/api/interviews', 'POST', event, token=token1)
    interview = next(i for i in request(API, '/api/interviews', token=token1) if i['title'] == 'Synthetic interview')
    interview_path = '/api/interviews/' + str(interview['id'])
    new_time = {'starts_at': (datetime.now(timezone.utc) + timedelta(days=21)).isoformat().replace('+00:00', 'Z'), 'time_zone': 'Asia/Kolkata'}
    request(API, interview_path + '/reschedule', 'POST', new_time, token=other_token, expected=404)
    request(API, interview_path + '/reschedule', 'POST', new_time, token=token1)
    request(API, interview_path + '/cancel', 'POST', token=token1)
    assert [e['event'] for e in request(API, interview_path + '/history', token=token1)] == ['cancelled', 'rescheduled', 'scheduled']
    request(API, interview_path + '/history', token=other_token, expected=404)
    request(API, '/api/notification-preferences', 'PATCH', {'interview_email': 'true'}, token=token1)
    soon = (datetime.now(timezone.utc) + timedelta(hours=1)).isoformat().replace('+00:00', 'Z')
    reminder_event = {'application_id': str(manual['id']), 'title': 'Synthetic reminder interview', 'starts_at': soon, 'time_zone': 'UTC'}
    request(API, '/api/interviews', 'POST', reminder_event, token=token1)
    reminder_interview = next(i for i in request(API, '/api/interviews', token=token1) if i['title'] == 'Synthetic reminder interview')
    deadline = time.monotonic() + 70
    while time.monotonic() < deadline:
        notices = request(API, '/api/notifications', token=token1)
        reminder = next((n for n in notices if n['kind'] == 'interview' and n['obsolete_at'] is None), None)
        if reminder: break
        time.sleep(2)
    else: raise AssertionError('In-app interview reminder did not arrive')
    reminder_mail = message_for(email, 'Upcoming ReferBridge interview')
    assert 'UTC' in reminder_mail, 'Interview reminder email missing time-zone context'
    request(API, '/api/interviews/' + str(reminder_interview['id']) + '/cancel', 'POST', token=token1)
    updated = next(n for n in request(API, '/api/notifications', token=token1) if n['id'] == reminder['id'])
    assert updated['obsolete_at'] is not None, 'Cancelled interview left a current reminder'
    request(API, app_path, 'PATCH', {'status': 'closed'}, token=other_token, expected=404)
    request(API, app_path + '/history', token=other_token, expected=404)
    history = request(API, app_path + '/history', token=token1)
    assert [h['status'] for h in history] == ['interview', 'applied', 'saved']
    today = datetime.now(timezone.utc).date().isoformat()
    analytics_path = '/api/analytics/applications?from=' + today + '&to=' + today
    metrics = request(API, analytics_path, token=token1)
    assert metrics['applications'] == 2 and metrics['reached_applied'] == 1 and metrics['applied_then_interview'] == 1
    assert request(API, analytics_path, token=other_token)['applications'] == 0
    assert not any(a.get('title') == 'Manual synthetic job' for a in request(API, '/api/applications/export', token=other_token))
    request(API, '/api/referrals', 'POST', {'job_id': job_id, 'message': 'Synthetic private referral text'}, token=other_token)
    referral = next(r for r in request(API, '/api/referrals', token=token1) if r['title'] == listing_name)
    notice = next(n for n in request(API, '/api/notifications', token=token1) if n['kind'] == 'referral')
    assert 'Synthetic private referral text' not in notice['body']
    notice_path = '/api/notifications/' + str(notice['id'])
    request(API, notice_path + '/read', 'PATCH', token=other_token, expected=404)
    request(API, notice_path + '/read', 'PATCH', token=token1)
    request(API, '/api/notification-preferences', 'PATCH', {'message_in_app': 'false'}, token=token1)
    request(API, '/api/messages/' + str(referral['id']), 'POST', {'message': 'Synthetic private message'}, token=other_token)
    assert not any(n['kind'] == 'message' for n in request(API, '/api/notifications', token=token1))
    request(API, '/api/referrals/' + str(referral['id']), 'PATCH', {'status': 'accepted'}, token=token1)
    assert any(n['kind'] == 'referral' for n in request(API, '/api/notifications', token=other_token))
    request(API, '/api/notifications/read-all', 'POST', token=other_token)
    assert request(API, '/api/notifications/unread-count', token=other_token)[0]['count'] == 0
    request(API, '/api/applications', 'POST', {'job_id': job_id}, token=other_token)
    assert all(str(j['id']) != job_id for j in request(API, '/api/v1/jobs/recommendations', token=other_token)['items'])
    request(API, '/api/jobs/' + job_id, 'DELETE', token=token1)
    retained = next(a for a in request(API, '/api/applications', token=other_token) if a['title'] == listing_name)
    assert retained['job_id'] is None, 'Job deletion did not preserve the application snapshot'
    request(API, '/api/sessions/' + str(other_session['id']), 'DELETE', token=token1, expected=404)
    request(API, '/api/sessions', token=other_token)
    token2 = request(API, '/api/login', 'POST', {'email': email, 'password': password})['token']
    sessions = request(API, '/api/sessions', token=token1)
    second = next(s for s in sessions if not s['current'])
    request(API, '/api/sessions/' + str(second['id']), 'DELETE', token=token1)
    request(API, '/api/sessions', token=token2, expected=401)
    request(API, '/api/forgot-password', 'POST', {'email': email})
    text = message_for(email, 'Reset your ReferBridge password')
    match = re.search(r'#token=([0-9a-f]{64})', text)
    assert match, 'Reset token missing from message'
    request(API, '/api/reset-password', 'POST', {'token': match.group(1), 'password': '😀' * 129, 'confirm_password': '😀' * 129}, expected=400)
    payload = {'token': match.group(1), 'password': new_password, 'confirm_password': new_password}
    request(API, '/api/reset-password', 'POST', payload)
    request(API, '/api/reset-password', 'POST', payload, expected=400)
    request(API, '/api/sessions', token=token1, expected=401)
    reset_alert = message_for(email, 'ReferBridge password security notice', 'password was reset')
    assert new_password not in reset_alert and match.group(1) not in reset_alert
    token3 = request(API, '/api/login', 'POST', {'email': email, 'password': new_password})['token']
    token4 = request(API, '/api/login', 'POST', {'email': email, 'password': new_password})['token']
    changed_password = 'Aa1!' + '新' * 8
    request(API, '/api/password/change', 'POST', {'current_password': 'Incorrect-Test-Password-1!', 'password': changed_password, 'confirm_password': changed_password}, token=token3, expected=400)
    request(API, '/api/password/change', 'POST', {'current_password': new_password, 'password': changed_password, 'confirm_password': changed_password}, token=token3)
    request(API, '/api/sessions', token=token3, expected=401)
    request(API, '/api/sessions', token=token4, expected=401)
    change_alert = message_for(email, 'ReferBridge password security notice', 'password was changed')
    assert changed_password not in change_alert and new_password not in change_alert
    token3 = request(API, '/api/login', 'POST', {'email': email, 'password': changed_password})['token']
    assert any(n['kind'] == 'security' for n in request(API, '/api/notifications', token=token3))
    request(API, '/api/sessions/revoke-all', 'POST', token=token3)
    request(API, '/api/sessions', token=token3, expected=401)
    print('Registration, recovery and session integration checks passed')


if __name__ == '__main__':
    main()
