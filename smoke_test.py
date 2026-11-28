"""Real HTTP integration checks against a running local Compose stack."""
import json, urllib.request, urllib.error, uuid, time
BASE='http://127.0.0.1:5173/api/'
def call(path, method='GET', data=None, token=None, expected=200):
    headers={'Content-Type':'application/json'}
    if token: headers['Authorization']='Bearer '+token
    req=urllib.request.Request(BASE+path, data=json.dumps(data).encode() if data is not None else None, headers=headers, method=method)
    try:
        with urllib.request.urlopen(req, timeout=20) as r: status, result=r.status,json.load(r)
    except urllib.error.HTTPError as e: status,result=e.code,json.load(e)
    assert status==expected,(path,status,expected,result)
    return result
for _ in range(30):
    try: call('health'); break
    except Exception: time.sleep(2)
else: raise RuntimeError('Service did not become healthy')
tag=uuid.uuid4().hex
password='Test-only-password-123!'
def account(prefix):
    data={'email':prefix+tag+'@example.invalid','password':password}
    call('register','POST',data)
    return call('login','POST',data)['token']
a,b=account('owner'),account('candidate')
call('jobs','POST',{'title':tag,'company':'Demo','location':'Remote','description':'Integration test listing'},a)
j=str(call('jobs?q='+tag)[0]['id'])
call('jobs/'+j,'DELETE',token=b,expected=404)
call('applications','POST',{'job_id':j},b)
call('applications','POST',{'job_id':j},b)
apps=call('applications',token=b); assert len(apps)==1
id=str(apps[0]['id'])
call('applications/'+id,'PATCH',{'status':'interview'},a,404)
call('applications/'+id,'PATCH',{'status':'interview'},b)
assert call('applications',token=b)[0]['status']=='interview'
call('referrals','POST',{'job_id':j,'message':'Test request'},b)
r=str(call('referrals',token=a)[0]['id'])
call('referrals/'+r,'PATCH',{'status':'accepted'},b,404)
call('referrals/'+r,'PATCH',{'status':'accepted'},a)
assert call('referrals',token=b)[0]['status']=='accepted'
call('jobs/'+j,'DELETE',token=a)
assert call('applications',token=b)==[]
call('logout','POST',token=b)
call('applications',token=b,expected=401)
print('HTTP integration checks passed')
