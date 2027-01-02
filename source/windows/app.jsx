import React,{useEffect,useLayoutEffect,useRef,useState,useCallback} from 'react'
import {createPortal} from 'react-dom'
import {createRoot} from 'react-dom/client'
import {Battery,Percent,Zap,Lock,Plus,Music,Play,PanelsTopLeft,History,Settings,PanelLeft,FileUp,Clipboard,ArrowRight,ArrowLeft,Bell,FolderOpen,Smartphone,Minus,Square,Copy,Sun,Sparkles,ArrowUpRight,Trash2,Link2,Wifi,Bluetooth,Monitor,Layers,ChevronRight,Send,Inbox,Radio,X,Check,Palette,Globe,RefreshCw,AlertCircle} from 'lucide-react'

const api=()=>window.go?.main?.Dashboard
const hex=n=>'#'+Number(n||0).toString(16).padStart(6,'0').toUpperCase()
const homePages=['home','history','settings']
function Action({children,icon,primary=false,className='',...rest}){
 return <button className={(primary?'primary ':'')+className} {...rest}>{icon}{children}</button>
}
function Setting({children,title,icon}){return <section><h2>{icon}{title}</h2>{children}</section>}
function RangeRow({label,field,config,min,max,unit,onChange}){
 const value=config[field]??0
 const [draft,setDraft]=useState(String(value))
 useEffect(()=>setDraft(String(value)),[value])
 return <div className="range-row">
  <label htmlFor={'range-'+field}>{label}</label>
  <div className="range-controls">
   <input id={'range-'+field} aria-label={label} type="range" min={min} max={max} value={value} onChange={e=>onChange(field,+e.target.value)}/>
   <div className="number-entry"><input aria-label={label+' '+unit} inputMode="numeric" value={draft} maxLength={3}
    onChange={e=>{const raw=e.target.value;const s=(min<0&&raw.startsWith('-')?'-':'')+raw.replace(/\D/g,'');setDraft(s);const v=Number(s);if(s&&v>=min&&v<=max)onChange(field,v)}}
    onBlur={()=>{const v=draft&&Number.isFinite(+draft)?Math.max(min,Math.min(max,Number(draft))):value;setDraft(String(v));onChange(field,v)}}/><span>{unit}</span></div>
  </div>
 </div>
}
function ColorRow({label,color,onChange}){
 const [draft,setDraft]=useState(hex(color))
 useEffect(()=>setDraft(hex(color)),[color])
 return <label className="color-row"><span>{label}</span><div className="color-entry"><input className="swatch" type="color" aria-label={label+' · RGB'} value={hex(color)} onChange={e=>onChange(parseInt(e.target.value.slice(1),16))}/><input value={draft} maxLength={7} aria-label={label} spellCheck={false} onChange={e=>{setDraft(e.target.value);if(/^#[0-9a-f]{6}$/i.test(e.target.value))onChange(parseInt(e.target.value.slice(1),16))}} onBlur={()=>setDraft(hex(color))}/></div></label>
}
function luminance(n){
 const [r,g,b]=[16,8,0].map(k=>((n>>k)&255)/255).map(v=>v<=.04045?v/12.92:((v+.055)/1.055)**2.4)
 return .2126*r+.7152*g+.0722*b
}
function Readability({config:c,t,update}){
 const bg=luminance(c.background),fg=luminance(c.text)
 const contrast=(Math.max(bg,fg)+.05)/(Math.min(bg,fg)+.05)
 if(contrast>=4.5&&c.opacity>=80)return null
 return <div className="contrast"><small>{contrast<4.5?t('Текст сливается с фоном.','Text contrast is low.'):t('На пёстром фоне текст может теряться.','Busy backgrounds may affect readability.')}</small>
 <Action onClick={()=>{update('text',bg>.179?0x000000:0xffffff);update('opacity',100)}}>{t('Усилить контраст','Increase contrast')}</Action></div>
}
function MessageDemo({t,config:c}){
 const rgba=(n,a)=>hex(n)+Math.round(a*255).toString(16).padStart(2,'0')
 const fx={background:`radial-gradient(ellipse at ${c.light||0}% 0%,rgba(255,255,255,${(c.shine||0)*.0021}),transparent 42%),linear-gradient(180deg,rgba(255,255,255,${(c.glass||0)*.0015}),transparent 54%,${rgba(c.accent,(c.tint||0)*.0015)}),${hex(c.background)}`,boxShadow:`inset 0 0 0 1px rgba(255,255,255,${(c.rim||0)*.006}),0 ${c.lift||0}px ${c.softness||0}px ${rgba(c.shadowColor,(c.shadow||0)*.008)},0 0 ${c.softness||0}px ${rgba(c.glowColor,(c.glow||0)*.006)}`}
 const [open,setOpen]=useState(false),[closed,setClosed]=useState(false)
 const duration=Math.round(320*150/c.speed)
 return <div className="demo-stage" style={{'--duration':duration+'ms','--tone':hex(c.accent),'--ink':hex(c.text),'--paper':hex(c.background),'--radius':c.corners*.32+'px'}}>
 {closed?<button type="button" className="demo-repeat" onClick={()=>setClosed(false)}><Bell/>{t('Показать ещё раз','Show again')}</button>:<>
 <div className={'demo-wrap'+(open?' expanded':'')} style={{marginTop:c.offset}}>
 <button type="button" className={'demo-message'+(open?' expanded':'')} style={{...fx,opacity:c.opacity/100,borderRadius:c.floating?'var(--radius)':'0 0 var(--radius) var(--radius)',fontSize:Math.min(18,c.scale*.155)}} aria-expanded={open} onClick={()=>setOpen(!open)}>
 <span className="demo-mark" style={{width:c.markCustom?c.markWidth:26,height:c.markCustom?c.markHeight:3,background:c.markCustom?hex(c.markColor):'#78d5a5'}}/><span className="demo-head"><span className="demo-app"><Layers/></span><span><b>Nexora</b><span>{t('Макет готов. Посмотришь?','The design is ready. Thoughts?')}</span></span><span className="demo-time">16:33</span></span>
 <span className="demo-reply"><span>{t('Да, сейчас посмотрю','Sure, I’ll take a look')}<ArrowRight/></span></span>
 </button>
 {open&&<button type="button" aria-label={t('Закрыть уведомление','Dismiss notification')} title={t('Закрыть уведомление','Dismiss notification')} className="demo-close" onClick={()=>{setOpen(false);setClosed(true)}}><X/></button>}
 </div><small>{open?t('Нажми, чтобы свернуть','Click to collapse'):t('Нажми на сообщение, чтобы раскрыть ответ','Click the message to reveal the reply')}</small></>}
 </div>
}
const looks=[
 {ru:'Без эффектов',en:'Plain',glass:0,shine:0,rim:0,tint:0,light:25,shadow:0,softness:16,lift:5,glow:0,opacity:100},
 {ru:'Жидкое стекло',en:'Liquid glass',glass:78,shine:72,rim:56,tint:43,light:26,shadow:51,softness:21,lift:6,glow:17,opacity:89},
 {ru:'Сатин',en:'Satin',glass:24,shine:12,rim:16,tint:28,light:38,shadow:65,softness:25,lift:9,glow:0,opacity:98},
 {ru:'Неон',en:'Neon',glass:48,shine:36,rim:74,tint:70,light:69,shadow:28,softness:22,lift:4,glow:70,opacity:96}
]
function Effects({t,c,update,patch,working}){
 const range=(field,ru,en,max=100,unit='%',min=0)=><RangeRow {...{field,min,max,unit}} label={t(ru,en)} config={c} onChange={update}/>
 return <>
 <div className="looks">{looks.map(({ru,en,...v},i)=><button disabled={working} key={en} aria-pressed={Object.keys(v).every(k=>(c[k]??0)===v[k])} onClick={()=>patch({...v,shadowColor:0,glowColor:c.accent})}><span className={'look l'+i} style={{'--sample':hex(c.accent)}}/>{t(ru,en)}</button>)}</div>
 <div className="grid appearance-grid">
 <Setting title={t('Свет и стекло','Light and glass')} icon={<Sun/>}>
 {range('glass','Глубина стекла','Glass depth')}
 {range('shine','Яркость блика','Reflection')}
 {range('light','Положение блика','Light position')}
 {range('tint','Оттенок акцента','Accent tint')}
 {range('rim','Подсветка кромки','Edge highlight')}
 <small>{t('Стекло создают полупрозрачность, блики и свет по краям.','Glass combines translucency, reflections and edge lighting.')}</small>
 </Setting>
 <Setting title={t('Тень и свечение','Shadow and glow')} icon={<Sparkles/>}>
 {range('shadow','Плотность тени','Shadow strength')}
 {range('softness','Радиус рассеивания','Softness',28,'px')}
 {range('lift','Смещение тени','Shadow offset',16,'px',-8)}
 <ColorRow label={t('Цвет тени','Shadow colour')} color={c.shadowColor} onChange={v=>update('shadowColor',v)}/>
 {range('glow','Внешнее свечение','Outer glow')}
 <ColorRow label={t('Цвет свечения','Glow colour')} color={c.glowColor} onChange={v=>update('glowColor',v)}/>
 </Setting>
 </div>
 </>
}
function PhoneWidgets({t,c,patch,working}){
 const options={
  b:[Battery,t('Батарея','Battery')],
  p:[Percent,t('Процент заряда','Battery percentage')],
  z:[Zap,t('Зарядка','Charging')],
  t:[Radio,t('Канал связи','Connection type')],
  l:[Lock,t('Блокировка','Lock status')],
  s:[Smartphone,t('Экран','Display')],
  n:[Bell,t('Служба уведомлений','Notification service')]
 }
 const items=c.phoneItems||''
 const arrange=phoneItems=>patch({phoneItems})
 function move(i,d){
  const next=Array.from(items)
  next.splice(i+d,0,next.splice(i,1)[0])
  arrange(next.join(''))
 }
 const toggle=(field,label)=><button disabled={working} className="switch" role="switch" aria-checked={!!c[field]} onClick={()=>patch({[field]:!c[field]})}>{label}<i/></button>
 const presets=[['',t('Скрыть','Hide')],['bpz',t('Заряд','Battery')],['tbpzln',t('Основное','Essentials')],['tbpzlsn',t('Все','All')]]
 return <div className="grid appearance-grid phone-settings">
 <Setting title={t('Телефон в доке','Phone in dock')} icon={<Smartphone/>}>
  <div className="phone-presets">{presets.map(([value,name])=><button key={value} data-preset={value} disabled={working} aria-pressed={items===value} onClick={()=>arrange(value)}>{name}</button>)}</div>
  <small>{t('Выбери показатели. Стрелки меняют их порядок слева направо.','Choose indicators. Use the arrows to change their order from left to right.')}</small>
  <div className="phone-list">{[...items,...Object.keys(options).filter(k=>!items.includes(k))].map((k,i)=>{
   const [Icon,label]=options[k], on=items.includes(k)
   return <div key={k} className="phone-item" data-item={k} data-active={on}>
    <button disabled={working} aria-pressed={on} onClick={()=>arrange(on?items.replace(k,''):items+k)}><Icon/><span>{label}</span>{on?<Check/>:<Plus/>}</button>
    {on&&<><button title={t('Левее','Move left')+' · '+label} disabled={working||i===0} onClick={()=>move(i,-1)}><ArrowLeft/></button>
    <button title={t('Правее','Move right')+' · '+label} disabled={working||i===items.length-1} onClick={()=>move(i,1)}><ArrowRight/></button></>}
   </div>
  })}</div>
 </Setting>
 <div>
 <Setting title={t('Вид и расположение','Layout and style')} icon={<Palette/>}>
  <RangeRow label={t('Размер в ожидании','Idle size')} field="phoneScale" config={{phoneScale:c.modeScale?.[0]||c.scale}} min={50} max={140} unit="%" onChange={(_,v)=>patch({modeScale:Array.from({length:6},(_,i)=>i===0?v:(c.modeScale?.[i]||0))})}/>
  <RangeRow label={t('Расстояние','Spacing')} field="phoneGap" config={{phoneGap:c.phoneGap||9}} min={4} max={16} unit="px" onChange={(k,v)=>patch({[k]:v})}/>
  <RangeRow label={t('Низкий заряд','Low battery')} field="phoneLow" config={{phoneLow:c.phoneLow||20}} min={1} max={50} unit="%" onChange={(k,v)=>patch({[k]:v})}/>
  {toggle('phoneMono',t('Без цветовых сигналов','Monochrome'))}
  <button className="switch" role="switch" disabled={working} aria-checked={!!c.phoneCustom} onClick={()=>patch({phoneCustom:!c.phoneCustom,phoneTint:c.phoneCustom?c.phoneTint:c.phoneTint||c.text})}>{t('Свой цвет','Custom colour')}<i/></button>
  {c.phoneCustom&&<ColorRow label={t('Значки и цифры','Icons and digits')} color={c.phoneTint} onChange={v=>patch({phoneTint:v})}/>}
  {toggle('phoneIdleOnly',t('Скрывать при непрочитанных','Hide with unread notifications'))}
  {!c.phoneIdleOnly&&toggle('phoneRight',t('Справа от уведомлений','After notifications'))}
  {toggle('phoneOffline',t('Отмечать потерю связи','Show disconnection'))}
 </Setting>
 <Setting title={t('Как читать док','Reading the dock')} icon={<Radio/>}>
  <small>{t('Точка у Bluetooth означает BLE. Яркая молния указывает на зарядку, заполненный экран — на включённый дисплей.','A dot beside Bluetooth means BLE. A bright bolt indicates charging. A filled phone means the screen is on.')}</small>
  <small>{t('Перечёркнутый колокольчик означает, что служба отключена. Прочерк появляется, когда данных нет. При потере связи остаётся точка с чертой, если ты включил эту опцию.','A crossed bell indicates an unavailable listener. A dash means no data. An optional dot and dash indicate disconnection.')}</small>
 </Setting></div></div>
}
function Appearance({t,request,back}){
 const [demo,showDemo]=useState(false),[tab,setTab]=useState(0)
 const remembered=useRef(1), live=useRef({active:false,next:null})
 const choose=i=>{showDemo(false);dirty.current=true;revision.current++;V(i);if(tab>=2&&i!==0)setTab(0)}
 const changeTab=i=>{
  setTab(i)
  if(i>=2&&tab<2){remembered.current=mode;choose(0)}
  else if(tab>=2&&i<2){choose(remembered.current);setTab(i)}
  document.querySelector('.scroll-area')?.scrollTo(0,0)
 }
 const patch=values=>{if(working)return;dirty.current=true;revision.current++;C(c=>({...c,...values}))}
 const [meta,M]=useState(null),[config,C]=useState(null),[preview,P]=useState(''),[mode,V]=useState(1),[working,W]=useState(false),[error,E]=useState('')
 const mounted=useRef(true),revision=useRef(0),dirty=useRef(false),timer=useRef(null)
 useEffect(()=>{
  mounted.current=true
  request('panel_begin').then(r=>{if(!mounted.current)return;if(r.error){E(r.error);return}M(r.result);C(r.result.config);P(r.result.image)})
  const visibility=()=>request('panel_visibility',document.visibilityState)
  document.addEventListener('visibilitychange',visibility)
  return ()=>{document.removeEventListener('visibilitychange',visibility);mounted.current=false;clearTimeout(timer.current);request('panel_cancel')}
 },[request])
 const update=(field,value)=>{if(working)return;dirty.current=true;revision.current++;C(c=>({...c,[field]:value}))}
 const updateMonitor=value=>{if(working)return;dirty.current=true;revision.current++;C(c=>({...c,monitor:value==='primary'?'':value,primaryMonitor:value==='primary'}))}
 useEffect(()=>{
  if(!config||!dirty.current||working)return
  const rev=revision.current, snapshot=JSON.stringify(config)
  // Keep at most one bridge call queued while dragging.
  const frame=requestAnimationFrame(async()=>{
    const q=live.current
    q.next={snapshot,mode,rev}
    if(q.active)return
    q.active=true
    while(q.next&&mounted.current){
      const job=q.next;q.next=null
      if(job.rev!==revision.current)continue
      const r=await request('panel_live',job.snapshot,String(job.mode))
      if(r.error&&mounted.current&&job.rev===revision.current)E(r.error)
    }
    q.active=false
  })
  timer.current=setTimeout(async()=>{
   const r=await request('panel_preview',snapshot,String(mode))
   if(!mounted.current||revision.current!==rev)return
   if(r.error){E(r.error);return}P(r.result.image);dirty.current=false
  },155)
  return ()=>{clearTimeout(timer.current);cancelAnimationFrame(frame)}
 },[config,mode,request,working])
 async function apply(action,name){
  if(working||!config)return
  clearTimeout(timer.current);dirty.current=false;revision.current++;W(true);E('')
  const r=await request(action,JSON.stringify(config),name)
  if(!mounted.current)return
  W(false)
  if(r.error){E(r.error);return}
  if(action==='panel_save'){back();return}
  C(r.result.config);P(r.result.image);dirty.current=true
 }
 if(!meta||!config)return <section aria-busy={!error}>{error||t('Загружаю оформление…','Loading appearance…')}<Action onClick={back}>{t('Назад','Back')}</Action></section>
 const sizes=Array.from({length:6},(_,i)=>config.modeScale?.[i]||config.scale)
 const changeSize=(_,v)=>patch({modeScale:sizes.map((x,i)=>i===mode?v:x)})
 const modes=[t('Ожидание','Idle'),t('Уведомление','Notification'),t('Список уведомлений','Notification list'),t('Передача файла','File transfer'),t('Мини-плеер','Mini player'),t('Плеер','Player')]
 return <div className="appearance">
  <section className="preview-card">
   <div className="preview-head"><h2><Monitor/>{t('Предпросмотр','Preview')}</h2><small className="live-dot">{t('На рабочем столе','Live on desktop')}</small></div>
   <div className="modes" role="group" aria-label={t('Режим предпросмотра','Preview mode')}>{modes.map((x,i)=>{const Icon=[Minus,Bell,Layers,FileUp,Music,Play][i];return <button data-mode={i} key={i} disabled={working} aria-pressed={mode===i} onClick={()=>choose(i)}><Icon/>{x}</button>})}</div>
   {demo?<MessageDemo t={t} config={config}/>:<div className="preview-frame" key={mode+config.theme+!!config.floating}>{preview&&<img src={preview} alt={t('Внешний вид панели','Panel appearance')}/>}</div>}
   <div className="demo-tools"><Action aria-pressed={demo} onClick={()=>{if(!demo)choose(1);showDemo(!demo)}} icon={<Bell/>}>{demo?t('К схеме панели','Panel layout'):t('Пример сообщения','Sample message')}</Action>
   <small>{t('Изменения видны сразу. Нажми «Сохранить», чтобы оставить их.','Changes are live. Select Save to keep them.')}</small></div>
  </section>
  <div className="editor-tabs">{[t('Форма и цвет','Shape and colour'),t('Стекло и тени','Glass and shadows'),t('Индикатор','Indicator'),t('Телефон','Phone')].map((x,i)=><button key={i} aria-pressed={i===tab} onClick={()=>changeTab(i)}>{x}</button>)}</div>
  {tab===3&&<PhoneWidgets t={t} c={config} patch={patch} working={working}/>}
  {tab===1&&<Effects t={t} c={config} update={update} patch={patch} working={working}/>}
  {tab===2&&<Setting title={t('Индикатор связи','Connection indicator')} icon={<Radio/>}>
  <button className="switch" role="switch" aria-checked={!!config.markCustom} onClick={()=>patch(config.markCustom?{markCustom:false}:{markCustom:true,markWidth:config.markWidth||26,markHeight:config.markHeight||4,markColor:config.markWidth?config.markColor:0x78d5a5})}>{t('Свой стиль индикатора','Custom indicator')}<i/></button>
  {config.markCustom&&<>
  <RangeRow label={t('Ширина','Width')} field="markWidth" config={config} min={4} max={34} unit="px" onChange={update}/>
  <RangeRow label={t('Толщина','Thickness')} field="markHeight" config={config} min={1} max={6} unit="px" onChange={update}/>
  <ColorRow label={t('Цвет линии','Line colour')} color={config.markColor} onChange={v=>update('markColor',v)}/>
  </>}
  <small>{t('Индикатор виден при подключённом телефоне, если он включён в настройках панели.','The indicator appears when enabled and your phone is connected.')}</small>
  </Setting>}
  <div className="grid appearance-grid" hidden={tab!==0}>
   <Setting title={t('Размер и положение','Size and position')} icon={<Monitor/>}>
    <RangeRow key={mode} label={t('Размер · ','Size · ')+modes[mode]} field="scale" config={{scale:sizes[mode]}} min={50} max={140} unit="%" onChange={changeSize}/>
    <div className="sizes" role="group" aria-label={t('Размеры элементов','Element sizes')}>{sizes.map((x,i)=><button key={i} data-size={i} aria-pressed={i===mode} onClick={()=>choose(i)}><span>{modes[i]}</span><b>{x}%</b></button>)}</div>
    <Action disabled={working||sizes.every(v=>v===sizes[mode])} onClick={()=>patch({scale:sizes[mode],modeScale:Array(6).fill(0)})}>{t('Применить размер ко всем','Apply size to all')}</Action>
    <RangeRow label={t('Непрозрачность','Opacity')} field="opacity" config={config} min={45} max={100} unit="%" onChange={update}/>
    <RangeRow label={t('Горизонтальное положение','Horizontal position')} field="position" config={config} min={0} max={100} unit="%" onChange={update}/>
    <RangeRow label={t('Отступ сверху','Top offset')} field="offset" config={config} min={0} max={32} unit="px" onChange={update}/>
    <div className="displays" role="group" aria-label={t('Экран панели','Panel display')}><small>{t('Экран панели','Panel display')}</small>{meta.monitors.map(m=><button data-display={m.ID} key={m.ID} aria-pressed={(config.primaryMonitor?'primary':config.monitor||'')===m.ID} onClick={()=>updateMonitor(m.ID)}><Monitor/><span>{m.Label}</span>{(config.primaryMonitor?'primary':config.monitor||'')===m.ID&&<Check/>}</button>)}</div>
   </Setting>
   <Setting title={t('Тема и анимация','Theme and motion')} icon={<Palette/>}>
    <div className="tones" role="group" aria-label={t('Тема','Theme')}>{meta.themes.map(name=><button data-theme={name} disabled={working} aria-pressed={config.theme===name} key={name} onClick={()=>apply('panel_preset',name)}><span style={{background:dockTones[name]||'var(--a)'}}/>{name}</button>)}</div>
    <div className="shapes">{[false,true].map(f=><button key={String(f)} aria-pressed={!!config.floating===f} onClick={()=>{update('floating',f);if(f&&!config.offset)update('offset',8)}}><span/>{f?t('Капсула','Capsule'):t('У края','Attached')}</button>)}</div>
    <RangeRow label={t('Скругления','Corner radius')} field="corners" config={config} min={0} max={100} unit="%" onChange={update}/>
    <RangeRow label={t('Скорость переходов','Animation speed')} field="speed" config={config} min={50} max={200} unit="%" onChange={update}/>
    <ColorRow label={t('Фон','Background')} color={config.background} onChange={v=>update('background',v)}/>
    <ColorRow label={t('Акцент и кнопки','Accent and buttons')} color={config.accent} onChange={v=>update('accent',v)}/>
    <ColorRow label={t('Текст','Text')} color={config.text} onChange={v=>update('text',v)}/>
    <Readability config={config} update={update} t={t}/>
   </Setting>
  </div>
  {error&&<div role="alert" className="error">{error}</div>}
  {createPortal(<div className="editor-actions"><Action disabled={working} icon={<RefreshCw/>} onClick={()=>apply('panel_reset','1')}>{t('Сбросить','Reset')}</Action><div className="spacer"/><Action onClick={back}>{t('Отмена','Cancel')}</Action><Action primary disabled={working} icon={<Check/>} onClick={()=>apply('panel_save',String(mode))}>{t('Сохранить','Save')}</Action></div>,document.getElementById('editorfooter'))}
 </div>
}
function BrowserSettings({request,t}){
 const [path,P]=useState(''),[message,M]=useState('')
 useEffect(()=>{let alive=true;request('browser_prepare').then(r=>{if(alive){P(r.result||'');M(r.error||'')}});return()=>{alive=false}},[request])
 async function run(a,v){const r=await request(a,v);M(r.error||r.result||'')}
 return <Setting title={t('Подключение браузера','Connect browser')} icon={<Globe/>}>
  <p>{t('Открой расширения браузера, включи режим разработчика, выбери «Загрузить распакованное расширение» и вставь путь.','Open the browser’s extensions, enable developer mode, select Load unpacked and paste the path.')}</p>
  <div className="row"><Action primary disabled={!path} onClick={()=>run('browser_open','chrome')}>Chrome</Action><Action primary disabled={!path} onClick={()=>run('browser_open','edge')}>Edge</Action></div>
  <input className="standalone" aria-label={t('Путь расширения','Extension path')} value={path} readOnly onFocus={e=>e.target.select()}/>
  <div className="row"><Action icon={<Clipboard/>} disabled={!path} onClick={()=>run('browser_copy')}>{t('Копировать путь','Copy path')}</Action><Action icon={<FolderOpen/>} disabled={!path} onClick={()=>run('browser_folder')}>{t('Открыть папку','Open folder')}</Action></div>
  <small>{t('Путь не зависит от версии Nexora. Для уже установленного расширения нажми «Обновить» в браузере.','The path is stable across versions. For an installed extension, select Reload in the browser.')}</small>{message&&<div role="status">{message}</div>}
 </Setting>
}
function Diagnostics({request,t,busy,progress}){
 const [info,I]=useState(null),[error,E]=useState('')
 const refresh=useCallback(async()=>{const r=await request('diag');if(r.error)E(r.error);else I(r.result)},[request])
 useEffect(()=>{refresh()},[refresh,busy])
 return <><Setting title={t('Состояние соединения','Connection status')} icon={<Radio/>}>
  {(info?.lines||[]).map((x,i)=><small key={i}>{x}</small>)}<p>{info?.direct}</p>
  <div className="row"><Action icon={<Wifi/>} primary disabled={busy} onClick={()=>request('test_network')}>{t('Проверить Wi-Fi · 2 МБ','Test Wi-Fi · 2 MB')}</Action><Action icon={<RefreshCw/>} onClick={refresh}>{t('Обновить','Refresh')}</Action></div>{busy&&<small>{progress}</small>}{error&&<div className="error">{error}</div>}
 </Setting><Setting title={t('Последняя передача','Last transfer')}><pre>{info?.trace}</pre></Setting></>
}
function Graphics({request,t}){
 const [info,I]=useState(null),[error,E]=useState(''),[working,W]=useState(false)
 const refresh=async(action='renderer_info',value='')=>{W(true);const r=await request(action,value);W(false);E(r.error||'');if(r.result)I(r.result)}
 useEffect(()=>{refresh()},[])
 return <Setting title={t('Отрисовка верхней панели','Top panel renderer')} icon={<Monitor/>}>
  {info&&<><small>{t('Текущий режим','Current mode')} · {info.gpu?'GPU · Direct2D / DirectComposition':'CPU'}</small><small>{t('Подготовка и отправка кадра','Frame preparation and submission')} · {Number(info.milliseconds||0).toFixed(2)} ms ({info.frames})</small></>}
  <p>{t('Выбери режим отрисовки. Настройка сохраняется после перезапуска.','Select the renderer. The setting is saved after restart.')}</p>
  <div className="row"><Action disabled={working||!info||info.gpu} primary={!!info?.gpu} onClick={()=>refresh('renderer_set','gpu')}>GPU</Action><Action disabled={working||!info||!info.gpu} primary={!!info&&!info.gpu} onClick={()=>refresh('renderer_set','cpu')}>CPU</Action></div>
  <Action icon={<RefreshCw/>} disabled={working} onClick={()=>refresh()}>{t('Обновить','Refresh')}</Action>{error&&<div className="error">{error}</div>}
 </Setting>
}
function Pairing({request,t,mode,bound,back}){
 const [data,D]=useState(null),[error,E]=useState('')
 useEffect(()=>{let alive=true;request(mode==='pair-lan'?'lan':'bt').then(r=>{if(alive){D(r.result);E(r.error||'')}});return()=>{alive=false}},[request,mode])
 return <Setting title={mode==='pair-lan'?t('Локальная сеть','Local network'):'Bluetooth + Wi-Fi'} icon={<Smartphone/>}>
 {error?<div className="error" role="alert">{error}</div>:!data?<p>{t('Подготовка соединения…','Preparing connection…')}</p>:<div className="pair-wrap">
  {bound?<p>{t('Телефон подключён','Phone paired')}</p>:<><p>{data.instructions}</p><img className="qr" src={data.image} alt="QR"/><small>{t('Код содержит ключ. Не пересылай его.','This code contains a key. Do not share it.')}</small></>}
  {!data.network&&<Action onClick={()=>request('bluetooth_settings')}>{t('Настройки Bluetooth Windows','Windows Bluetooth settings')}</Action>}
 </div>}
 <Action onClick={back}>{t('Готово','Done')}</Action></Setting>
}
function Confirm({title,message,confirm,cancel,t,onConfirm,danger=true}){
 return <Setting title={title} icon={<AlertCircle/>}><p>{message}</p><div className="row"><Action onClick={cancel}>{t('Отмена','Cancel')}</Action><Action className={danger?'danger':''} onClick={onConfirm}>{confirm}</Action></div></Setting>
}
const dockTones={MD3:'#cec0fb',Air:'#f4f6fb',Graphite:'#383838',Adwaita:'#83baff',Nord:'#88c0d0',Latte:'#cdb1ff','Tokyo Night':'#91b3ff',Orbit:'#66d4ff',Aurora:'#78edc8',Dusk:'#ffc28a',Obsidian:'#c3d1e8',Frost:'#cee5fa',Smoke:'#aac7e8',Crystal:'#9bd5ff',Ink:'#a6c8ff',Pearl:'#f7f0e5',Adaptive:'#c1ebd2',Mono:'#eee'}
const skins=[
 ['orbit','Orbit','#66d4ff','#161e29'],['mist','Mist','#87ebca','#22413f'],
 ['dusk','Dusk','#ffc28a','#413044'],['iris','Iris','#b4a9ff','#2e2853'],
 ['air','Air','#79b6ff','#f4f6fb'],['graphite','Graphite','#868686','#181818'],['adwaita','Adwaita','#3584e4','#242424'],
 ['nord','Nord','#88c0d0','#2e3440'],['latte','Latte','#b494fa','#eff1f5'],['tokyo','Tokyo Night','#789afa','#1a1b26']
]
function Updates({u,t,act,banner=false}){
 const [later,defer]=useState('')
 if(!u)return null
 const v=u.version, loading=u.phase==='loading', waiting=loading||u.phase==='checking'
 const msg={
 checking:t('Проверяем GitHub…','Checking GitHub…'),current:t('Установлена последняя версия','Up to date'),
 available:t('Доступна Nexora ','Nexora available · ')+v,
 loading:t('Загрузка и проверка… Затем Nexora перезапустится.','Downloading and verifying… Nexora will restart.'),
 busy:t('Дождись завершения передачи и закрой редактор дока.','Finish transfers and close the dock editor.'),
 error:t('Не удалось получить обновление. Повтори попытку.','Could not fetch the update. Try again.'),
 unsafe:t('Проверка обновления не пройдена. Установка отменена.','Verification failed. Installation stopped.')
 }[u.phase]||t('Обновления из GitHub Releases','Updates via GitHub Releases')
 const issue={
 rate_limit:t('Лимит запросов GitHub исчерпан. Повтори позже.','GitHub rate limit reached. Try later.'),
 timeout:t('GitHub не ответил вовремя.','GitHub did not respond in time.'),
 dns:t('Не удалось найти api.github.com. Проверь DNS.','Cannot resolve api.github.com. Check DNS.'),
 tls:t('Не удалось проверить TLS-сертификат GitHub. Проверь дату и время.','GitHub TLS verification failed. Check date and time.'),
 network:t('Нет соединения с GitHub. Проверь интернет, VPN или прокси.','Cannot connect to GitHub. Check internet, VPN or proxy.')
 }[u.detail]||(/^http_[0-9]{3}$/.test(u.detail||'')?'GitHub HTTP '+u.detail.slice(5):'')
 const offer=v&&!waiting&&u.phase!=='unsafe'&&u.phase!=='error'
 const install=offer&&<Action primary onClick={()=>act('update_install',v)}>{t('Обновить и перезапустить','Update and restart')}</Action>
 if(banner)return v&&(loading||later!==v)?<div className="notice release" role="status"><span>{msg}</span>{install}{!loading&&<Action onClick={()=>defer(v)}>{t('Позже','Later')}</Action>}</div>:null
 return <Setting title={t('Обновления','Updates')} icon={<RefreshCw/>}>
 <small role="status">{issue&&u.phase==='error'?issue:msg}</small>{install}
 <button className="switch" role="switch" aria-checked={u.auto} onClick={()=>act('update_auto')}>{t('Автопроверка на GitHub','Check GitHub automatically')}<i/></button>
 <Action disabled={waiting} onClick={()=>act('update_check')}>{t('Проверить обновления','Check for updates')}</Action><Action onClick={()=>act('update_releases')}>{t('Открыть GitHub Releases','Open GitHub Releases')}</Action></Setting>
}
function WindowButtons({t}){
 const [max,setMax]=useState(false)
 useEffect(()=>{
  let alive=true, timer
  function sync(){clearTimeout(timer);timer=setTimeout(async()=>{try{const v=await api().Maximised();if(alive)setMax(v)}catch{}},75)}
  sync();window.addEventListener('resize',sync)
  return ()=>{alive=false;clearTimeout(timer);window.removeEventListener('resize',sync)}
 },[])
 const restore=max?t('Восстановить','Restore'):t('Развернуть','Maximise')
 return <div className="window-buttons" onDoubleClick={e=>e.stopPropagation()}>
 <Action aria-label={t('Свернуть окно','Minimise')} title={t('Свернуть окно','Minimise')} icon={<Minus/>} onClick={()=>api()?.Minimise()}/>
 <Action aria-label={restore} title={restore} icon={max?<Copy/>:<Square/>} onClick={()=>api()?.ToggleMaximise()}/>
 <Action className="window-close" aria-label={t('Закрыть окно','Close window')} title={t('Закрыть окно · синхронизация останется в трее','Close window · keep syncing in the tray')} icon={<X/>} onClick={()=>api()?.Hide()}/>
 </div>
}
function RemoteConsent({prompt,t,finish}){
 const ref=useRef(null)
 useLayoutEffect(()=>{
  const el=ref.current
  el.showModal()
  el.querySelector('button').focus()
  const timer=setTimeout(()=>finish(false),90000)
  return ()=>{clearTimeout(timer);el.close()}
 },[prompt])
 const always=prompt.mode==='always'
 return <dialog className="remote-permission" ref={ref} aria-labelledby="grant-title" aria-describedby="grant-scope" onCancel={e=>{e.preventDefault();finish(false)}}>
  <div className="remote-peer"><Smartphone/><div><small>Screen</small><strong dir="auto">{prompt.phone||t('Сопряжённый телефон','Paired phone')}</strong></div></div>
  <h2 id="grant-title">{always?t('Всегда разрешать управление ПК?','Always allow PC control?'):t('Разрешить доступ на 15 минут?','Allow access for 15 minutes?')}</h2>
  <p id="grant-scope">{t("Телефон увидит весь основной экран, включая уведомления Nexora и личные данные, и сможет управлять мышью и вводить текст. ","The phone can see your entire primary screen including Nexora notifications and private data, use the mouse and enter text. ")}{always?t("Разрешение сохранится после перезапуска.","Permission persists after restart."):t("Доступ на 15 минут.","Access lasts 15 minutes.")}</p>
  <p className="grant-detail">{t('Доступ работает, пока Nexora запущена и Windows разблокирована. UAC и защищённые окна недоступны. Отозвать доступ можно здесь или в трее.','Requires Nexora and an unlocked PC. UAC and protected windows stay private. Revoke here or from the system tray.')}</p>
  <div className="row"><Action onClick={()=>finish(false)}>{t('Отмена','Cancel')}</Action><Action primary onClick={()=>finish(true)}>{always?t('Разрешить постоянно','Always allow'):t('Разрешить на 15 минут','Allow for 15 minutes')}</Action></div>
 </dialog>
}
function App(){
 const [prompt,setPrompt]=useState(null)
 const askRemote=async mode=>{const r=await act('remote_prepare',mode);if(r.result?.nonce&&r.result.mode===mode)setPrompt(r.result)}
 const finishRemote=allow=>{if(!prompt)return;setPrompt(null);act('remote_toggle',allow?prompt.mode:'cancel',prompt.nonce)}

 const [skin,setSkin]=useState(()=>{try{const id=localStorage.getItem('nexora.skin');if(skins.some(x=>x[0]===id))return id}catch{}return 'orbit'})
 const [still,setStill]=useState(()=>{try{return localStorage.getItem('nexora.still')==='1'}catch{return false}})
 useLayoutEffect(()=>{document.documentElement.dataset.skin=skin;document.documentElement.dataset.still=String(still);try{localStorage.setItem('nexora.skin',skin);localStorage.setItem('nexora.still',still?'1':'0')}catch{}},[skin,still])

 const [s,S]=useState(null),[route,G]=useState('home'),[small,F]=useState(false),[url,U]=useState(''),[ip,I]=useState(null),[reply,R]=useState(''),[text,T]=useState(''),[toast,B]=useState(''),[picking,K]=useState(false)
 const scroll=useRef(null),queue=useRef(Promise.resolve()),pending=useRef(0),lastNav=useRef(-1),lastState=useRef('')
 const request=useCallback((action='',value='',id='')=>{
  pending.current++
  const work=async()=>{
   try{
    if(!api())throw new Error('Nexora UI bridge unavailable')
    const raw=await api().Request(action,value,id)
    const r=JSON.parse(raw)
    if(r.state){
     const key=JSON.stringify(r.state)
     if(key!==lastState.current){lastState.current=key;S(r.state)}
    }
    return r
   }catch(e){return {error:String(e.message||e)}}
   finally{pending.current--}
  }
  const task=queue.current.then(work,work);queue.current=task.then(()=>{},()=>{})
  return task
 },[])
 const act=async(a,v='',id='')=>{const r=await request(a,v,id);if(r.error)B(r.error);else if(typeof r.result==='string')B(r.result);return r}
 useEffect(()=>{
  let alive=true,timer=0
  const schedule=delay=>{
   clearTimeout(timer)
   if(alive&&!document.hidden)timer=setTimeout(poll,delay)
  }
  async function poll(){
   if(!alive||document.hidden)return
   if(pending.current){schedule(400);return}
   const r=await request()
   if(!alive)return
   if(r.error)B(r.error)
   const busy=r.state?.busy||['loading','checking'].includes(r.state?.update?.phase)
   schedule(busy?400:1500)
  }
  const visibility=()=>{clearTimeout(timer);if(!document.hidden)poll()}
  document.addEventListener('visibilitychange',visibility)
  poll()
  return()=>{alive=false;clearTimeout(timer);document.removeEventListener('visibilitychange',visibility)}
 },[request])
 useEffect(()=>{
  if(!s||s.navigation===lastNav.current)return
  lastNav.current=s.navigation
  if(s.route)G(s.route)
 },[s])
 useLayoutEffect(()=>{if(scroll.current)scroll.current.scrollTop=0;B('')},[route])
 const chooseFile=async()=>{
  if(picking)return;K(true)
  try{const p=await api().ChooseFile(s.en?'Choose a file':'Выбрать файл');if(p)await act('file',p)}catch(e){B(String(e.message||e))}finally{K(false)}
 }
 if(!s)return <div className="loading"><div className="loading-top"><WindowButtons t={(a,b)=>a}/></div><Layers/><b>Nexora</b><small>{toast||'…'}</small></div>
 const t=(a,b)=>s.en?b:a
 const names={home:t('Главная','Home'),history:t('История','History'),settings:t('Настройки','Settings'),appearance:t('Верхний док','Top dock'),browser:t('Расширение браузера','Browser extension'),diag:t('Диагностика','Diagnostics'),graphics:t('Графика панели','Panel graphics'),'pair-lan':t('Подключение телефона','Pair phone'),'pair-bt':t('Подключение телефона','Pair phone'),reset:t('Сброс связи','Reset pairing'),exit:t('Выход','Exit')}
 const cards=s.cards||[],isSub=!homePages.includes(route),active=isSub?'settings':route
 const go=page=>{G(page)}
 const back=()=>go('settings')
 const button=(a,label,icon,cls='',value='')=><Action className={cls} icon={icon} onClick={()=>act(a,value)}>{label}</Action>
 const nav=(page,label,icon)=><Action icon={icon} className="nav-action" onClick={()=>go(page)}>{label}<ChevronRight/></Action>
 const toggle=(a,label)=><button className="switch" role="switch" aria-checked={!!s[a]} onClick={()=>act('toggle',a)}>{label}<i/></button>
 const folder=button('folder',t('Открыть папку','Open folder'),<FolderOpen/>)
 return <div className={small?'shell small':'shell'}>
 <aside><strong onDoubleClick={()=>api().ToggleMaximise()}><Layers/> <span>Nexora</span></strong>
 {[PanelsTopLeft,History,Settings].map((Icon,i)=><button key={homePages[i]} title={names[homePages[i]]} className={active===homePages[i]?'on':''} onClick={()=>go(homePages[i])}><Icon/><span>{names[homePages[i]]}</span></button>)}
 <footer><button title={t('Свернуть меню','Toggle menu')} onClick={()=>F(!small)}><PanelLeft/><span>{t('Свернуть','Collapse')}</span></button><span>1.4.0</span></footer></aside>
 <main><header onDoubleClick={e=>{if(!e.target.closest('button'))api().ToggleMaximise()}}><div className="header-title">{isSub&&<Action className="back" title={t('Назад','Back')} icon={<ArrowLeft/>} onClick={back}/>}<h1>{names[route]||names.settings}</h1></div><WindowButtons t={t}/></header>
 <Updates u={route==='settings'||isSub?null:s.update} t={t} act={act} banner/>
 {(toast||s.notice)&&<div className="notice" role="status"><span>{toast||s.notice}</span><Action title={t('Закрыть','Dismiss')} icon={<X/>} onClick={()=>{B('');request('notice_clear')}}/></div>}
 <div className="scroll-area" ref={scroll}><div key={route} className="enter">
 {route==='home'?<>
  <div className="hero"><Smartphone/><div><b>{s.status}</b><small><em className={s.online?'online':''}/>{s.lan?t('Локальная сеть','Local network'):s.phone?.ble?'BLE':'Bluetooth + Wi-Fi'}{s.phone?.eco?' · '+t('По событиям','Event mode'):''}</small>
 {s.phone&&<small>{s.phone.percent>=0&&s.phone.percent<=100?s.phone.percent+'% · ':''}{s.phone.charging?t('Зарядка · ','Charging · '):''}{s.phone.locked?t('Заблокирован','Locked'):t('Разблокирован','Unlocked')}</small>}</div>
  <svg className="wave" viewBox="0 0 400 110" preserveAspectRatio="none">{Array.from({length:24},(_,i)=><path key={i} d={`M0 75 Q90 ${-60+i*6} 195 58 T400 ${38+i*3}`}/>)}</svg></div>
  <div className="grid"><div>
  <Setting title={t("Экран ПК","PC screen")} icon={<Smartphone/>}>
   <small>{s.remoteTrusted?t('Этому телефону разрешён постоянный доступ, пока Nexora запущена и ПК разблокирован.','This phone has standing permission while Nexora is running and the PC is unlocked.'):s.remoteEnabled?t('Временный доступ включён.','Temporary sharing is on.'):t('Выберите, как сопряжённый телефон сможет видеть экран и управлять ПК.','Choose how your paired phone can view and control this PC.')}{s.remoteEnabled&&s.remoteShortcut?' · Ctrl+Alt+F9':''}</small>
   <div className="row">{s.remoteEnabled?<Action primary onClick={()=>act('remote_toggle','off')}>{t('Отозвать доступ','Revoke access')}</Action>:<Action disabled={!s.bound} onClick={()=>askRemote('on')}>{t('На 15 минут','For 15 minutes')}</Action>}{!s.remoteTrusted&&<Action primary disabled={!s.bound} onClick={()=>askRemote('always')}>{t('Всегда разрешать этому телефону','Always allow this phone')}</Action>}</div>
   {s.remoteEnabled&&<small>{t("На телефоне откройте «Обзор» → «Экран ПК».","On your phone open Overview → PC screen.")}</small>}
  </Setting>
  <Setting title={t('На телефон','To phone')} icon={<ArrowUpRight/>}>
  <div className="row"><Action primary disabled={picking||s.busy} icon={<FileUp/>} onClick={chooseFile}>{t('Выбрать файл','Choose file')}</Action><Action disabled={s.busy} icon={<Clipboard/>} onClick={()=>act('clip')}>{t('Из буфера','Clipboard')}</Action></div>
  <form onSubmit={e=>{e.preventDefault();act('url',url)}}><Link2/><input value={url} onChange={e=>U(e.target.value)} placeholder="https://…" required type="url"/><button disabled={s.busy} title={t('Отправить','Send')}><ArrowRight/></button></form>
  <small>{s.progress}</small>{s.clipboard&&<small>{s.clipboard}</small>}{s.busy&&button('cancel',t('Отменить','Cancel'))}</Setting>
  <Setting title={t('С телефона','From phone')} icon={<Inbox/>}><small>{s.incoming}</small>{s.receiving&&button('abort',t('Отменить','Cancel'))}{folder}{s.link&&<Action className="link" icon={<Link2/>} onClick={()=>act('link')}>{s.link}</Action>}</Setting></div>
  <section className="feed"><h2><Bell/>{t('Уведомления','Notifications')}{cards.length>0&&<Action title={t('Очистить','Clear')} icon={<Trash2/>} onClick={()=>act('clear')}/>}</h2>
  {!cards.length&&<center><Bell/>{t('Пока нет уведомлений','No notifications yet')}</center>}
  {cards.map(([app,title,body,time,id],i)=><article key={id||i}><small>{app} · {time}</small><b>{title}</b><div>{body}</div>{id&&(reply===id?<form onSubmit={async e=>{e.preventDefault();await act('reply',text,id);T('');R('')}}><input required autoFocus maxLength="1000" value={text} onChange={e=>T(e.target.value)}/><button><Send/></button></form>:<Action onClick={()=>{R(id);T('')}}>{t('Ответить','Reply')}</Action>)}</article>)}
  {s.feedback&&cards.length>0&&<small>{s.feedback}</small>}</section></div></>
 :route==='history'?<Setting title={t('Получено за сеанс','Received this session')} icon={<History/>}>{folder}{(s.recent||[]).map((x,i)=><article key={i}>{x}</article>)}{!s.recent?.length&&<center><Inbox/>{t('Новых файлов и ссылок нет','No files or links yet')}</center>}</Setting>
 :route==='appearance'?<Appearance t={t} request={request} back={back}/>
 :route==='browser'?<BrowserSettings t={t} request={request}/>
 :route==='graphics'?<Graphics t={t} request={request}/>
 :route==='diag'?<Diagnostics t={t} request={request} busy={s.busy} progress={s.progress}/>
 :route==='pair-lan'||route==='pair-bt'?<Pairing t={t} request={request} mode={route} bound={s.bound} back={back}/>
 :route==='reset'?<Confirm t={t} title={names.reset} message={t('Заменить ключ связи? Телефон потребуется привязать заново.','Replace the pairing key? The phone will need to be paired again.')} cancel={back} confirm={t('Сбросить связь','Reset pairing')} onConfirm={async()=>{const r=await act('reset');if(!r.error){I(null);back()}}}/>
 :route==='exit'?<Confirm t={t} title={names.exit} message={t('Передача ещё выполняется. Отменить её и закрыть Nexora?','A transfer is in progress. Cancel it and exit Nexora?')} cancel={()=>go('home')} confirm={t('Выйти','Exit')} onConfirm={()=>act('exit_confirm')}/>
 :<div className="grid settings-grid"><div>
  <Setting title={t('Оформление окна','Window style')} icon={<Palette/>}>
   <div className="skins">{skins.map(([id,name,tone,base])=><button type="button" key={id} aria-pressed={skin===id} style={{'--tone':tone,'--base':base}} onClick={()=>setSkin(id)}><span className="mini">{skin===id&&<Check/>}</span>{name}</button>)}</div>
   <button className="switch" role="switch" aria-checked={!still} onClick={()=>setStill(!still)}>{t('Анимации окна','Window animations')}<i/></button>
  </Setting>
  <Updates u={s.update} t={t} act={act}/>
  <Setting title={t('Приложение','Application')} icon={<Settings/>}>{toggle('auto',t('Автозапуск в трее','Start in tray'))}
   <div className="languages" role="group" aria-label={t('Язык','Language')}>{['ru','en'].map(code=><button key={code} aria-pressed={(s.language||(s.en?'en':'ru'))===code} onClick={()=>act('language',code)}>{code==='ru'?'Русский':'English'}</button>)}</div>
   <Action className="danger" icon={<X/>} onClick={()=>act('exit_request')}>{t('Выйти из Nexora','Exit Nexora')}</Action>
   {s.language&&s.language!==(s.en?'en':'ru')&&<small>{t('Перезапусти Nexora для смены языка.','Restart Nexora to change language.')}</small>}
  </Setting>
 </div><div>
  <Setting title={t('Верхний док','Top dock')} icon={<Monitor/>}>
   {toggle('indicator',t('Индикатор связи','Connection indicator'))}{toggle('hide',t('Скрывать текст уведомлений','Hide notification text'))}
   <Action primary icon={<Palette/>} onClick={()=>go('appearance')}>{t('Внешний вид','Appearance')}<ChevronRight/></Action>
   <div className="row">{button('test',t('Проверить','Test'))}{button('zone',t('Область передачи','Transfer area'))}</div>{nav('graphics',t('Графика панели','Panel graphics'),<Monitor/>)}
  </Setting>
  <Setting title={t('Браузер','Browser')} icon={<Globe/>}>{nav('browser',t('Расширение Chrome и Edge','Chrome and Edge extension'),<Globe/>)}</Setting>
  <Setting title={t('Подключение','Connection')} icon={<Radio/>}>
   <small>{s.status}</small>
   <Action className={s.lan?'on':''} icon={<Wifi/>} onClick={()=>go('pair-lan')}>{t('Локальная сеть','Local network')}</Action><Action className={!s.lan?'on':''} icon={<Bluetooth/>} onClick={()=>go('pair-bt')}>Bluetooth + Wi-Fi</Action>
   {!s.lan&&toggle('direct',t('Подготовка Wi-Fi Direct','Prepare Wi-Fi Direct'))}
   <details><summary>{t('Дополнительно','Advanced')}</summary><form onSubmit={async e=>{e.preventDefault();const r=await act('ip',ip??s.ip);if(!r.error)I(null)}}><input placeholder={t('IP телефона','Phone IP')} maxLength="15" value={ip??s.ip} onChange={e=>I(e.target.value)}/><button>{t('Сохранить','Save')}</button></form>
   {nav('diag',t('Диагностика','Diagnostics'),<Radio/>)}<Action className="danger" onClick={()=>go('reset')}>{t('Сбросить связь','Reset pairing')}</Action></details>
  </Setting>
 </div></div>}
 </div></div><div id="editorfooter"/></main>{prompt&&<RemoteConsent prompt={prompt} t={t} finish={finishRemote}/>}</div>
}
createRoot(document.getElementById('root')).render(<App/>)
