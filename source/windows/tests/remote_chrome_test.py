"""Isolated Chrome for Testing, disposable profile, local fixtures and a test native host."""
from playwright.sync_api import sync_playwright
from pathlib import Path
import tempfile, os, json, time, io, wave, base64

HOST = """#!/usr/bin/env python3
from pathlib import Path
import struct,sys,json,time,os
root=Path(__file__).parent
def read():
 b=sys.stdin.buffer.read(4)
 if len(b)!=4:sys.exit(0)
 return json.loads(sys.stdin.buffer.read(struct.unpack('<I',b)[0]))
def write(m):
 data=json.dumps(m).encode()
 sys.stdout.buffer.write(struct.pack('<I',len(data))+data);sys.stdout.buffer.flush()
def record(m):
 with (root/'events').open('a') as f:f.write(json.dumps(m)+'\\n')
assert read()['kind']=='remote-connect'
write(dict(kind='ready',ok=True))
import threading
def receive():
 while True: record(read())
threading.Thread(target=receive,daemon=True).start()
for i in range(1100):
 q=root/'inbox'
 if q.exists():
  val=json.loads(q.read_text());q.unlink()
  if val=='finish':break
  write(val)
 time.sleep(.025)
"""
with tempfile.TemporaryDirectory() as temp,sync_playwright() as pw:
 root=Path(temp)
 ext=Path(__file__).resolve().parents[1]/'browser-extension'
 host=root/'host.py';host.write_text(HOST);host.chmod(0o700)
 folder=root/'NativeMessagingHosts';folder.mkdir()
 origin='chrome-extension://lgknnbpackknimkchgmheepafboekadl/'
 (folder/'local.phonebridge.tabs.json').write_text(json.dumps(dict(name='local.phonebridge.tabs',description='Nexora test peer',type='stdio',path=str(host),allowed_origins=[origin])))
 c=pw.chromium.launch_persistent_context(temp,headless=True,executable_path=os.environ['NEXORA_CHROME'],
  ignore_default_args=['--disable-extensions'],args=['--disable-extensions-except='+str(ext),'--load-extension='+str(ext),'--no-sandbox','--disable-dev-shm-usage','--autoplay-policy=no-user-gesture-required'])
 try:
  audio=io.BytesIO()
  with wave.open(audio,'wb') as wav:
   wav.setparams((1,1,8000,0,'NONE','none'));wav.writeframes(b'\x80'*(8000*30))
  data=base64.b64encode(audio.getvalue()).decode()
  def fixture(route):
   name='Music' if 'youtube' in route.request.url else 'News'
   route.fulfill(status=200,content_type='text/html',body='<title>'+name+'</title><h1>'+name+'</h1><audio id="audio" preload="auto" src="data:audio/wav;base64,'+data+'"></audio>')
  c.route('**/*',fixture)
  p=c.pages[0];p.goto('https://www.youtube.com/watch?v=fixture&token=not-for-export')
  sw=c.service_workers[0] if c.service_workers else c.wait_for_event('serviceworker',timeout=9000)
  assert sw.url==origin+'worker.js',sw.url
  def events():
   path=root/'events'
   return [json.loads(x) for x in path.read_text().splitlines()] if path.exists() else []
  def wait(fn):
   end=time.monotonic()+5
   while time.monotonic()<end:
    res=fn()
    if res:return res
    p.wait_for_timeout(70)
   raise AssertionError(str(events())[-500:])
  def issue(op,tab,domain,link='',success=True):
   idx=str(len(events())+1)
   msg=dict(kind='remote',ticket=idx,payload=dict(op=op,tab=tab,host=domain,url=link))
   tmp=root/'new';tmp.write_text(json.dumps(msg));tmp.replace(root/'inbox')
   reply=wait(lambda:next((e for e in events() if e.get('ticket')==idx),None))
   assert reply['ok']==success,(op,reply)
  def tabs():
   return next((e['payload'] for e in reversed(events()) if e['kind']=='tabs'),[])
  sw.evaluate("async()=>{let [tab]=await chrome.tabs.query({active:true,lastFocusedWindow:true});connectRemote(tab);}")
  initial=wait(tabs);a=initial[0];tid=a['Tab'];domain=a['Host']
  assert a['Title']=='Music' and domain=='www.youtube.com' and 'not-for-export' not in str(events())
  assert sw.evaluate("()=>[remoteTab({incognito:true,id:99,url:'https://test.local/'}),remoteTab({id:9,url:'https://user:pass@test.local/'}),remoteTab({id:9,url:'file:///tmp/test'})]")==[None]*3
  p.wait_for_function('document.querySelector("audio").readyState>1',timeout=5000)
  issue('video',tid,domain);assert p.evaluate('!audio.paused')
  issue('video',tid,domain);assert p.evaluate('audio.paused')
  issue('skip',tid,domain);assert p.evaluate('audio.currentTime')>=10
  issue('rewind',tid,domain);assert p.evaluate('audio.currentTime')<5
  p.evaluate("()=>{const f=document.createElement('input');f.type='password';document.body.appendChild(f)}")
  issue('video',tid,domain,success=False);assert p.evaluate('audio.paused')
  issue('newtab',0,'','https://news.test/index')
  news=wait(lambda:next((t for t in tabs() if t['Title']=='News'),None))
  issue('activate',tid,domain)
  issue('navigate',news['Tab'],'news.test','https://news.test/next')
  wait(lambda:any(q.url.endswith('/next') for q in c.pages))
  issue('back',news['Tab'],'news.test');wait(lambda:any(q.url.endswith('/index') for q in c.pages))
  issue('forward',news['Tab'],'news.test');wait(lambda:any(q.url.endswith('/next') for q in c.pages))
  issue('reload',news['Tab'],'news.test')
  issue('tabclose',news['Tab'],'news.test');wait(lambda:len(tabs())==1)
  issue('reload',news['Tab'],'news.test',success=False)
  print('Chrome MV3: native messaging, tabs, open/activate/navigate/back/forward/reload/close, stale tab, play/pause/seek and protected input OK')
 finally:
  (root/'inbox').write_text(json.dumps('finish'))
  c.close()

