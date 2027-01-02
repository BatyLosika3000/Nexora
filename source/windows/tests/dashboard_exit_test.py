"""Actual shipped dashboard in Chromium; only the Windows IPC bridge is mocked."""
import json, os
from pathlib import Path
from playwright.sync_api import sync_playwright
root = Path(__file__).resolve().parents[1] / 'frontend'

with sync_playwright() as pw:
    browser = pw.chromium.launch(executable_path=os.environ.get('NEXORA_TEST_CHROMIUM'),args=['--no-sandbox','--disable-dev-shm-usage'])
    for en in (False, True):
        page = browser.new_page()
        page.route('http://localhost/**',lambda r:r.fulfill(path=root/(r.request.url.split('/')[-1] or 'index.html')))
        page.add_init_script('window.english='+json.dumps(en)+';'+"""
            window.calls=[];
            window.go={main:{Dashboard:{
              Request:async(a='',v='',id='')=>{calls.push(a);return JSON.stringify({state:{
                en:english,language:english?'en':'ru',route:'settings',navigation:1,cards:[],recent:[],bound:true,
                update:{phase:'current',auto:true},status:'Ready'
              }})},
              Hide:async()=>calls.push('window-hide'),Maximised:async()=>false
            }}};
        """)
        page.goto('http://localhost/')
        page.get_by_role('button',name='Exit Nexora' if en else 'Выйти из Nexora',exact=True).click(timeout=1500)
        page.wait_for_function("() => calls.includes('exit_request')")
        assert not page.evaluate("calls.includes('exit_confirm') || calls.includes('window-hide')")
        page.get_by_role('button',name='Close window' if en else 'Закрыть окно',exact=True).click()
        page.wait_for_function("() => calls.includes('window-hide')")
        page.close()
        print('PASS: full exit requests the guarded worker exit; X closes only the UI:', 'EN' if en else 'RU')
    browser.close()
