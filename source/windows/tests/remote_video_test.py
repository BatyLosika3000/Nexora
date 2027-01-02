"""Run the extension's actual media function on a local audio fixture in Chromium.
Only the extension API boundary is replaced by a page-local test adapter."""
import os, io, wave, base64
from pathlib import Path
from playwright.sync_api import sync_playwright
audio=io.BytesIO()
with wave.open(audio,'wb') as wav:
 wav.setparams((1,1,8000,0,'NONE','none'))
 wav.writeframes(b'\x80'*(8000*30))
fixture=base64.b64encode(audio.getvalue()).decode()
root=Path(__file__).resolve().parents[1]/'browser-extension'
with sync_playwright() as pw:
 b=pw.chromium.launch(executable_path=os.environ.get('NEXORA_TEST_CHROMIUM'),args=['--no-sandbox','--disable-dev-shm-usage','--autoplay-policy=no-user-gesture-required'])
 p=b.new_page()
 p.route('**/*',lambda route:route.fulfill(content_type='text/html',body='<audio id="audio" preload="auto" src="data:audio/wav;base64,'+fixture+'"></audio>'))
 p.goto('https://fixture.test/music')
 p.wait_for_function('document.querySelector("audio").readyState>1',timeout=8000)
 for s in ('handoff.js','remote.js'):p.add_script_tag(path=str(root/s))
 p.evaluate("""() => {
   globalThis.chrome ??= {}; chrome.tabs={get:async id=>({id,title:'Music',url:location.href})};
   chrome.scripting={executeScript:async ({args,func})=>[{result:await func(...args)}]};
   window.playback=op=>controlTab({op,tab:123,host:location.hostname});
 }""")
 p.evaluate("playback('video')");assert p.evaluate('!audio.paused')
 p.evaluate("playback('video')");assert p.evaluate('audio.paused')
 p.evaluate("playback('skip')");assert p.evaluate('audio.currentTime')>=10
 p.evaluate("playback('rewind')");assert p.evaluate('audio.currentTime')<5
 p.evaluate("()=>{const f=document.createElement('input');f.type='password';document.body.appendChild(f)}")
 assert p.evaluate("playback('video').then(()=>false,()=>true)") and p.evaluate('audio.paused')
 print("PASS Chromium media play, pause, skip, rewind and refusal with password field")
 b.close()
