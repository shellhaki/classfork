#!/usr/bin/env python3
"""Plays a teacher and a small class against a running Classfork API.

pip install requests websockets
CLASSFORK_URL=https://classfork-vm.boxd.sh python3 infra/check.py

It makes one class called "API check" with 9 students, and ends it.
"""
from concurrent.futures import ThreadPoolExecutor
import asyncio,json,os,sys,time,requests,websockets
B=os.environ.get('CLASSFORK_URL','http://127.0.0.1:3000').rstrip('/'); W=B.replace('http','ws',1); PW='check-'+os.urandom(4).hex()
failed=[]
def ok(n,c,x=''):
    print('PASS' if c else 'FAIL',n,'' if c else x)
    if not c: failed.append(n)
T=requests.Session(); P=lambda s,m,p,b=None:s.request(m,B+'/api'+p,json=b)
ck=lambda s:'; '.join(f'{k}={v}' for k,v in s.cookies.items())
async def ws(path,s,origin=B): return await websockets.connect(W+'/api'+path,additional_headers={'Cookie':ck(s)} if s else {},origin=origin,max_size=None)
async def code(path,s):
    c=await ws(path,s)
    try:
        while True: await asyncio.wait_for(c.recv(),3)
    except websockets.ConnectionClosed as e: return e.rcvd.code if e.rcvd else None
    except asyncio.TimeoutError: return 'open'
async def typ(path,s,word):
    c=await ws(path,s); await c.send(json.dumps({'type':'resize','cols':90,'rows':30})); await c.send(f'echo {word}\n'.encode()); got=b''
    t=time.time()
    while time.time()-t<5:
        try: got+=await asyncio.wait_for(c.recv(),1)
        except asyncio.TimeoutError: pass
        if got.count(word.encode())>=1: return c,True
    return c,False
def wait(f,n=180):
    t=time.time()
    while time.time()-t<n:
        if f(): return True
        time.sleep(.2)
async def main():
    ok('wrong teacher key',P(T,'POST','/teacher/login',{'key':'x'}).status_code==401); ok('classes signed out',P(T,'GET','/classes').status_code==401)
    r=P(T,'POST','/classes',{'name':'API check','password':PW}); c=r.json(); ok('create',r.status_code==201,r.text); cid=c['id']; cv=lambda:P(T,'GET','/classes/'+cid).json()
    live=await ws(f'/classes/{cid}/live',T); first=json.loads(await live.recv()); ok('live first message',first['type']=='class')
    ok('teacher live',wait(lambda:cv()['teacher']['state']=='live'))
    S=[]
    for i in range(8):
        s=requests.Session(); r=P(s,'POST','/join',{'code':c['code'].lower(),'password':PW,'name':'Ada'}); S.append((s,r.json())); 
    ok('join',r.status_code==201 and r.json()['machine']['state']=='waiting',r.text); ok('same names split',len({x[1]['name'] for x in S})==8,[x[1] for x in S])
    ok('bad code',P(requests.Session(),'POST','/join',{'code':'ZZZ','password':PW,'name':'x'}).status_code==404); ok('bad password',P(requests.Session(),'POST','/join',{'code':c['code'],'password':'no','name':'x'}).status_code==401)
    a,am=S[0][0],S[0][1]['machine']['id']; b,bm=S[1][0],S[1][1]['machine']['id']
    ok('terminal before fork 4004',await code(f'/machines/{am}/terminal',a)==4004); ok('reset before fork busy',P(a,'POST',f'/machines/{am}/reset').status_code==409)
    me=await ws('/me/live',a); await me.recv()
    ok('student cannot fork',P(a,'POST',f'/classes/{cid}/fork',{'replace':True}).status_code==403)
    ok('fork',P(T,'POST',f'/classes/{cid}/fork',{'replace':True}).status_code==202); ok('second fork busy',P(T,'POST',f'/classes/{cid}/fork',{'replace':True}).status_code==409)
    ok('all live',wait(lambda:all(x['state']=='live' for x in cv()['students']) and not cv()['forking']),cv())
    st=set()
    try:
        while True: st.add(json.loads(await asyncio.wait_for(me.recv(),1))['me']['machine']['state'])
    except asyncio.TimeoutError: pass
    ok('student told live','live' in st,st)
    t,g=await typ(f'/machines/{am}/terminal',a,'hello1'); ok('student types',g); t2,g=await typ(f'/machines/{am}/terminal',T,'hello2'); ok('teacher types there',g)
    ok("other's terminal 4003",await code(f'/machines/{bm}/terminal',a)==4003); ok('no cookie 4001',await code(f'/machines/{am}/terminal',None)==4001)
    try: await ws(f'/machines/{am}/terminal',a,'http://evil.test'); ok('other site refused',False)
    except Exception: ok('other site refused',True)
    ok('stuck',P(a,'POST',f'/machines/{am}/stuck',{'stuck':True}).status_code==204 and cv()['students'][0]['stuckSince']); ok('stuck on other 403',P(a,'POST',f'/machines/{bm}/stuck',{'stuck':True}).status_code==403)
    r=P(T,'POST',f'/machines/{am}/debug'); ok('debug',r.status_code==202,r.text); d=r.json()['id']; ok('debug live',wait(lambda:cv()['debugs'][0]['state']=='live'),cv()['debugs']); _,g=await typ(f'/machines/{d}/terminal',T,'dbg'); ok('teacher in copy',g)
    await t.send(b'echo still\n'); got=b''
    try:
        while b'still' not in got: got+=await asyncio.wait_for(t.recv(),3)
    except Exception: pass
    ok('student typed on',b'still' in got); ok('student cannot see copy',await code(f'/machines/{d}/terminal',a)==4003)
    ok('delete copy',P(T,'DELETE',f'/machines/{d}').status_code==204 and wait(lambda:cv()['debugs']==[],60),cv()['debugs']); ok('delete student refused',P(T,'DELETE',f'/machines/{am}').status_code==403)
    n=list(ThreadPoolExecutor(5).map(lambda _:requests.post(B+f'/api/machines/{am}/reset',cookies=a.cookies.get_dict()).status_code,range(5))); ok('reset x5 one works',n.count(202)==1 and n.count(409)==4,n)
    try:
        while True: await asyncio.wait_for(t.recv(),60)
    except websockets.ConnectionClosed as e: ok('old terminal 4009',e.rcvd and e.rcvd.code==4009,e)
    except asyncio.TimeoutError: ok('old terminal 4009',False,'open')
    ok('reset live',wait(lambda:cv()['students'][0]['state']=='live')); x,g=await typ(f'/machines/{am}/terminal',a,'fresh'); ok('types after reset',g)
    l=requests.Session(); r=P(l,'POST','/join',{'code':c['code'],'password':PW,'name':'Late'}); ok('late joiner forks',wait(lambda:cv()['students'][-1]['state']=='live'),r.text)
    mem=None; t0=time.time()
    while time.time()-t0<8 and not mem:
        try: m=json.loads(await asyncio.wait_for(live.recv(),3)); mem=m if m['type']=='memory' else None
        except asyncio.TimeoutError: break
    ok('memory on live',bool(mem),mem); print('   ',mem)
    ok('second mid-lesson fork',P(T,'POST',f'/classes/{cid}/fork',{'replace':True}).status_code==202 and wait(lambda:not cv()['forking']) and all(z['state']=='live' for z in cv()['students']))
    y,g=await typ(f'/machines/{am}/terminal',a,'aft'); await asyncio.sleep(24)
    await y.send(b'echo late\n'); got=b''
    try:
        while b'late' not in got: got+=await asyncio.wait_for(y.recv(),3)
    except Exception as e: got+=repr(e).encode()
    ok('terminal survives 24 s idle',b'late' in got,got[-90:])
    O=requests.Session(); k=P(T,'POST',f'/classes/{cid}/key').json()['key']; ok('teacher key works once',P(O,'POST','/teacher/login',{'key':k}).status_code==200 and P(O,'GET','/classes/'+cid).status_code==200 and P(requests.Session(),'POST','/teacher/login',{'key':k}).status_code==401)
    ok('student cannot end it',P(a,'DELETE',f'/classes/{cid}').status_code==403); r=P(T,'DELETE',f'/classes/{cid}'); ok('end class',r.status_code==202,r.text)
    ok('signed out at once',P(a,'GET','/me').status_code==401 and P(T,'GET','/classes').json()==[]); ok('code is gone',P(requests.Session(),'POST','/join',{'code':c['code'],'password':PW,'name':'x'}).status_code==404)
asyncio.run(main())
print('\nAll passed' if not failed else '\nFailed: '+', '.join(failed)); sys.exit(bool(failed))
