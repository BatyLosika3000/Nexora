from playwright.sync_api import sync_playwright
from pathlib import Path
import base64, json, os

root=Path(__file__).resolve().parent.parent/'frontend'
image='data:image/png;base64,'+base64.b64encode(Path(os.environ['NEXORA_PREVIEW_FIXTURE']).read_bytes()).decode()
mock=r"""
window.actions=[]
window.testState={bound:true,remoteEnabled:false,remoteTrusted:false,remoteShortcut:true,phone:{ble:true,percent:82,locked:true,charging:true,eco:true},update:{phase:'current',auto:true},en:false,language:'ru',status:'Тестовый телефон · На связи',online:true,progress:'Ожидаю передачу',incoming:'Загрузки / PhoneBridge',indicator:true,lan:false,hide:false,auto:true,direct:true,bound:true,ip:'',navigation:1,route:'home',cards:Array.from({length:24},(_,i)=>['Nexora','Уведомление '+i,'Тестовое сообщение','12:00','']),recent:Array.from({length:35},(_,i)=>'12:00   File '+i+'.zip')};
window.saved={glass:64,shine:48,rim:38,tint:42,light:27,shadow:45,softness:18,lift:6,glow:12,glowColor:0x75d5ff,shadowColor:0,markCustom:false,theme:'Orbit',scale:100,opacity:94,position:50,offset:8,floating:true,corners:100,speed:150,primaryMonitor:false,background:0x090b10,accent:0x66d4ff,text:0xf8fbff}
window.draft={...window.saved}
let seq=0
window.go={main:{Dashboard:{
 Request:async(a='',v='',id='')=>{
  actions.push([a,v,id])
  let result,error
  if(a==='remote_prepare')result={nonce:'test-only',phone:'M2101K7BNY',mode:v}
  if(a==='remote_toggle' && (v==='off'||(v!=='cancel'&&id==='test-only'))){testState.remoteEnabled=v!=='off';testState.remoteTrusted=v==='always'}
  if(a==='update_check')testState.update={phase:'available',version:'1.2.1',auto:true}
  if(a==='update_install')testState.update.phase='loading'
  if(a==='panel_live')draft=JSON.parse(v)
  if(a==='panel_begin'){draft={...saved};result={config:draft,monitors:[{ID:'',Label:'Экран под курсором'},{ID:'primary',Label:'Основной монитор'},{ID:'DISPLAY2',Label:'DISPLAY2 · 1920 × 1080'}],themes:['MD3','Air','Graphite','Adwaita','Nord','Latte','Tokyo Night','Orbit','Aurora','Dusk','Obsidian','Frost','Smoke','Crystal','Ink','Pearl','Adaptive','Mono'],image:PREVIEW}}
  if(a==='panel_preview'){draft=JSON.parse(v);result={config:draft,image:id==='5'&&draft.glass===78?EFFECTIMG:PREVIEW}}
  if(a==='panel_preset'){draft={...JSON.parse(v),theme:id,background:id==='Frost'?0xf0f6fc:0x090b10};result={config:draft,image:PREVIEW}}
  if(a==='panel_reset'){draft={...saved,scale:100,theme:'Orbit'};result={config:draft,image:PREVIEW}}
  if(a==='panel_save'){saved=JSON.parse(v);result='Сохранено'}
  if(a==='panel_cancel')draft={...saved}
  if(a==='browser_prepare')result='C:\\Users\\Test\\AppData\\Local\\Programs\\PhoneBridge\\browser-extension'
  if(a==='browser_copy')result='Путь скопирован'
  if(a==='diag')result={lines:['BLE · тест','GATT · тест','Wi-Fi Direct · тест','RAM · test'],trace:'Тестовые данные',direct:'Локальный тест'}
  if(a==='renderer_info'||a==='renderer_set')result={gpu:v==='cpu'?false:true,frames:24,milliseconds:1.42}
  if(a==='lan'||a==='bt')error='Телефон уже привязан'
  if(a==='toggle')testState[v]=!testState[v]
  if(a==='language')testState.language=v
  if(a==='ip')testState.ip=v
  if(a==='reset')testState.bound=false
  if(a==='notice_clear')testState.notice=''
  return JSON.stringify({Seq:++seq,state:testState,result,error})
 },
 ChooseFile:async()=>'', Hide:async()=>actions.push(['hidden']),Minimise:async()=>actions.push(['min']),Maximised:async()=>!!window.maxed,ToggleMaximise:async()=>{window.maxed=!window.maxed;window.dispatchEvent(new Event('resize'));actions.push(['max'])}
}}}
""".replace('PREVIEW',json.dumps(image)).replace('EFFECTIMG',json.dumps('data:image/png;base64,'+base64.b64encode(Path(os.environ.get('DOCK_SAMPLE',os.environ['NEXORA_PREVIEW_FIXTURE'])).read_bytes()).decode()))
with sync_playwright() as pw:
 b=pw.chromium.launch(executable_path=os.environ.get('NEXORA_TEST_CHROMIUM'),args=['--no-sandbox','--disable-dev-shm-usage'])
 p=b.new_page(viewport={'width':1050,'height':720})
 errors=[];p.on('pageerror', lambda e:errors.append(str(e)))
 p.route('http://localhost/**',lambda r:r.fulfill(path=root/(r.request.url.split('/')[-1] or 'index.html')))
 p.add_init_script(mock)
 p.goto('http://localhost/')
 p.wait_for_selector('aside',timeout=10000)
 assert '82%' in p.locator('.hero').inner_text() and 'BLE' in p.locator('.hero').inner_text()
 if os.environ.get('NEXORA_SAMPLE'):p.screenshot(path=os.environ['NEXORA_SAMPLE'])
 def nav(i):p.locator('aside>button').nth(i).click();p.wait_for_timeout(250)
 def assert_scrollable():
  assert p.evaluate('document.documentElement.scrollHeight===innerHeight && document.documentElement.scrollWidth===innerWidth')
  el=p.locator('.scroll-area')
  # Wheel events and composited scrolling complete asynchronously.
  # Wait for the same real wheel gesture to move the viewport.
  el.hover()
  p.mouse.wheel(0,600)
  p.wait_for_function("() => document.querySelector('.scroll-area').scrollTop > 0", timeout=2500)
  assert el.evaluate('(e)=>e.scrollTop')>0,(p.locator('h1').inner_text(),el.evaluate('(e)=>[e.scrollHeight,e.clientHeight,e.scrollTop]'))
  assert p.locator('main header').bounding_box()['y']<=1
  assert p.locator('aside').bounding_box()['y']<=1
  p.wait_for_timeout(70)
  assert el.evaluate('(e)=>e.scrollTop')>0
 def assert_fits():
  overflow=p.evaluate('Array.from(document.querySelectorAll("main,section,button,.scroll-area")).filter(x=>x.scrollWidth>x.clientWidth+2).map(x=>[x.tagName,x.innerText.slice(0,40),x.scrollWidth,x.clientWidth])')
  assert not overflow,overflow
 def button(text):return p.get_by_role('button',name=text,exact=True)
 assert not p.get_by_text('В трей',exact=True).count()
 assert p.locator('header').evaluate("e=>getComputedStyle(e).getPropertyValue('--wails-draggable').trim()")=='drag'
 button('На 15 минут').click()
 assert p.get_by_role('dialog').is_visible()
 assert not p.evaluate('testState.remoteEnabled')
 p.keyboard.press('Escape')
 p.wait_for_function("()=>actions.some(a=>a[1]==='cancel')")
 assert not p.evaluate('testState.remoteEnabled')
 button('На 15 минут').click()
 button('Разрешить на 15 минут').click()
 button('Отозвать доступ').click()
 button('Всегда разрешать этому телефону').click()
 assert p.get_by_role('dialog').is_visible()
 assert p.get_by_text('M2101K7BNY',exact=True).count()==1
 if os.environ.get('NEXORA_DIALOG'):p.screenshot(path=os.environ['NEXORA_DIALOG'])
 button('Разрешить постоянно').click()
 p.wait_for_function("()=>testState.remoteTrusted")
 assert p.get_by_text('Этому телефону разрешён постоянный доступ',exact=False).count()==1
 button('Отозвать доступ').click()
 assert p.evaluate("!testState.remoteEnabled && !testState.remoteTrusted && actions.filter(a=>a[0]==='remote_toggle').map(a=>a[1]).join(',')==='cancel,on,off,always,off'")
 button('Свернуть окно').click();button('Развернуть').click();button('Восстановить').click()
 p.locator('h1').dblclick();p.wait_for_timeout(200)
 assert p.evaluate("window.maxed && actions.some(a=>a[0]==='min')")
 button('Восстановить').click()
 nav(2)
 for skin in ['Air','Graphite','Adwaita','Nord','Latte','Tokyo Night','Dusk','Iris','Mist','Orbit']:
  button(skin).click();assert_fits();assert p.evaluate('localStorage.getItem("nexora.skin")')==skin.lower().split()[0]
  if skin=='Air':
   p.wait_for_timeout(450)
 button('Проверить обновления').click()
 nav(0)
 button('Позже').click()
 assert button('Обновить и перезапустить').count()==0
 nav(2)
 button('Обновить и перезапустить').click()
 assert p.evaluate("actions.some(a=>a[0]==='update_install'&&a[1]==='1.2.1')")
 p.reload();p.wait_for_selector('aside');assert p.evaluate('document.documentElement.dataset.skin')=='orbit'
 nav(2);p.wait_for_timeout(330)
 button('Внешний вид').click();button('У края').click();p.wait_for_timeout(350);assert not p.evaluate('draft.floating')
 for name in ['Air','Latte','Nord','Adwaita','Tokyo Night','Graphite','Orbit']:
  p.locator(f'[data-theme="{name}"]').click()
  p.wait_for_function('name=>draft.theme===name',arg=name,timeout=3000)
 button('Капсула').click();p.wait_for_timeout(350);assert p.evaluate('draft.floating')
 button('Стекло и тени').click();button('Жидкое стекло').click()
 for mode in range(6):
  p.locator(f'[data-mode="{mode}"]').click()
  p.wait_for_function("i=>actions.some(a=>a[0]==='panel_live'&&a[2]===String(i))",arg=mode,timeout=2000)
 p.wait_for_timeout(400)
 assert p.evaluate('draft.glass===78&&draft.shadow===51&&draft.opacity===89')
 p.locator('.scroll-area').evaluate('e=>e.scrollTop=0');p.wait_for_timeout(400)
 p.locator('#range-lift').press('Home');p.wait_for_timeout(350);assert p.evaluate('draft.lift')==-8
 p.locator('#range-glow').press('End');p.wait_for_timeout(350);assert p.evaluate('draft.glow')==100
 button('Индикатор').click();p.get_by_role('switch',name='Свой стиль индикатора').click()
 p.locator('#range-markWidth').press('Home');p.wait_for_timeout(350)
 assert p.evaluate('draft.markWidth===4 && draft.markCustom')
 button('Телефон').click()
 p.locator('[data-preset="tbpzlsn"]').click()
 p.wait_for_function("()=>draft.phoneItems==='tbpzlsn'")
 p.locator('[data-item="t"] button').nth(2).click()
 p.wait_for_function("()=>draft.phoneItems==='btpzlsn'")
 p.locator('[data-item="z"] button').first.click()
 p.wait_for_function("()=>draft.phoneItems==='btplsn'")
 p.locator('#range-phoneGap').press('End')
 p.locator('#range-phoneLow').press('Home')
 p.get_by_role('switch',name='Отмечать потерю связи').click()
 p.wait_for_function("()=>draft.phoneGap===16&&draft.phoneLow===1&&draft.phoneOffline")
 assert_fits()
 if os.environ.get('NEXORA_PHONE_EDITOR'):
  p.locator('.editor-tabs').evaluate("e=>e.scrollIntoView()")
  p.wait_for_timeout(440)
  p.screenshot(path=os.environ['NEXORA_PHONE_EDITOR'])
 p.locator('[data-preset=""]').click()
 p.wait_for_function("()=>draft.phoneItems===''")
 
 button('Форма и цвет').click()
 button('Пример сообщения').click()
 p.locator('.demo-message').click();p.wait_for_timeout(480)
 assert p.locator('.demo-message').get_attribute('aria-expanded')=='true'
 assert_fits()
 p.locator('.scroll-area').evaluate('e=>e.scrollTop=0');p.wait_for_timeout(340)
 p.wait_for_timeout(250)
 p.get_by_role('button',name='Закрыть уведомление',exact=True).click()
 assert p.locator('.demo-message').count()==0
 button('Показать ещё раз').click()
 assert p.locator('.demo-message').get_attribute('aria-expanded')=='false'
 assert p.evaluate("actions.some(a=>a[0]==='panel_live'&&a[2]==='1')")
 p.locator('#range-opacity').press('Home');button('Усилить контраст').click();p.wait_for_timeout(350)
 assert p.evaluate('draft.opacity')==100
 button('Отмена').click()
 assert p.evaluate('saved.glass')==64
 button('Внешний вид').click();button('Стекло и тени').click();button('Сатин').click()
 button('Сохранить').click()
 p.wait_for_timeout(240)
 assert p.evaluate('saved.glass===24&&saved.shadow===65')
 button('Внешний вид').click();button('Стекло и тени').click()
 assert p.locator('#range-glass').input_value()=='24'
 button('Отмена').click()
 p.evaluate('saved.glass=64;saved.shine=48;saved.rim=38;saved.tint=42;saved.light=27;saved.shadow=45;saved.softness=18;saved.lift=6;saved.glow=12;saved.opacity=94')

 for width,height in [(1050,720),(780,540),(840,576)]:
  p.set_viewport_size(dict(width=width,height=height))
  for en in [False,True]:
   p.evaluate('v=>{testState.en=v;testState.language=v?"en":"ru"}',en)
   p.wait_for_timeout(700)
   tr=lambda ru,enText:enText if en else ru
   nav(0);assert_scrollable();assert_fits()
   button(tr('Всегда разрешать этому телефону','Always allow this phone')).click()
   assert_fits()
   button(tr('Разрешить постоянно','Always allow')).click()
   p.wait_for_function("()=>testState.remoteTrusted")
   assert_fits()
   button(tr('Отозвать доступ','Revoke access')).click()
   p.wait_for_function("()=>!testState.remoteTrusted")
   assert p.locator('.window-close').is_visible()

   nav(1);assert p.locator('.scroll-area').evaluate('(e)=>e.scrollTop')==0;assert_scrollable();assert_fits()
   nav(2);assert p.locator('.scroll-area').evaluate('(e)=>e.scrollTop')==0
   button(tr('Внешний вид','Appearance')).click()
   p.wait_for_selector('.preview-frame img');p.wait_for_timeout(250)
   assert p.locator('.preview-frame img').evaluate('e=>e.complete && e.naturalWidth===640')
   assert_fits()
   assert p.locator('.scroll-area').bounding_box()['y']+p.locator('.scroll-area').bounding_box()['height']<=p.locator('.editor-actions').bounding_box()['y']+.5
   assert_scrollable()
   button(tr('Стекло и тени','Glass and shadows')).click();assert_fits()
   button(tr('Индикатор','Indicator')).click();assert_fits()
   button(tr('Форма и цвет','Shape and colour')).click()
   p.locator('#range-scale').focus();p.locator('#range-scale').press('End')
   p.wait_for_timeout(340)
   assert p.evaluate('draft.modeScale[1]')==140
   p.locator('[data-mode="5"]').click()
   p.wait_for_timeout(340)
   assert p.evaluate("actions.some(a=>a[0]==='panel_preview'&&a[2]==='5')")
   assert p.locator('select').count()==0
   assert p.locator('#range-scale').input_value()=='100'
   p.locator('#range-scale').press('Home')
   p.wait_for_function('()=>draft.modeScale[5]===50&&draft.modeScale[1]===140')
   button(tr('Телефон','Phone')).click()
   p.locator('[data-preset="tbpzlsn"]').click()
   p.wait_for_function("()=>draft.phoneItems==='tbpzlsn'")
   assert_fits()
   button(tr('Форма и цвет','Shape and colour')).click()
   p.locator('[data-display=DISPLAY2]').click()
   p.wait_for_function("()=>draft.monitor==='DISPLAY2'")
   p.locator('[data-theme=Frost]').click()
   p.wait_for_timeout(500)
   assert p.evaluate('draft.theme')=='Frost'
   # UI updates the preview, but Cancel restores the original saved configuration.
   button(tr('Отмена','Cancel')).click()
   p.wait_for_timeout(330)
   assert p.evaluate('draft.scale')==p.evaluate('saved.scale')
   assert p.locator('h1').inner_text()==tr('Настройки','Settings')
   button(tr('Внешний вид','Appearance')).click()
   p.wait_for_selector('.preview-frame img')
   p.locator('#range-scale').focus();p.locator('#range-scale').press('Home')
   p.wait_for_timeout(350)
   button(tr('Сохранить','Save')).click()
   p.wait_for_timeout(330)
   assert p.evaluate('saved.modeScale[1]')==50
   p.evaluate('saved.modeScale=null') 
   button(tr('Расширение Chrome и Edge','Chrome and Edge extension')).click()
   p.wait_for_selector('.standalone');p.wait_for_timeout(280)
   assert p.locator('.standalone').input_value().endswith('browser-extension')
   button(tr('Копировать путь','Copy path')).click();p.wait_for_timeout(250)
   assert p.evaluate("actions.some(a=>a[0]==='browser_copy')")
   p.get_by_title(tr('Назад','Back')).click()
   p.locator('summary').click()
   button(tr('Диагностика','Diagnostics')).click()
   p.wait_for_selector('pre');p.wait_for_timeout(300)
   assert 'Тестовые данные' in p.locator('pre').inner_text()
   p.get_by_title(tr('Назад','Back')).click()
   button(tr('Графика панели','Panel graphics')).click();p.wait_for_timeout(330);assert 'GPU' in p.locator('main').inner_text()
   p.get_by_title(tr('Назад','Back')).click()
   button('Bluetooth + Wi-Fi').click();p.wait_for_timeout(360);assert 'Телефон уже привязан' in p.locator('main').inner_text()
   nav(2);button(tr('Внешний вид','Appearance')).click();p.wait_for_selector('.preview-frame img')
   nav(0);p.wait_for_timeout(200)
   assert len(p.context.pages)==1
   print(f'PASS {width}x{height}, {"EN" if en else "RU"}: scroll / navigation / preview / config / cancel / save / browser / diagnostics / renderer / pairing',flush=True)
 assert not errors,errors
 button(tr('Закрыть окно','Close window')).click()
 p.wait_for_timeout(200)
 assert p.evaluate("actions.some(a=>a[0]==='hidden')")
 b.close()
