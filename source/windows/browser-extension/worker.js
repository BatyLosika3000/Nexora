const nexoraMsg=(key,fallback)=>chrome.i18n?.getMessage(key)||fallback;
const host = 'local.phonebridge.tabs';
const active = new Set();
const native = message => chrome.runtime.sendNativeMessage(host,message);
importScripts('handoff.js');
async function badge(id,ok,reason){
 try {
  await chrome.action.setBadgeBackgroundColor({tabId:id,color:ok?'#137956':'#a54334'});
  await chrome.action.setBadgeText({tabId:id,text:ok?'✓':'!'});
  await chrome.action.setTitle({tabId:id,title:reason});
  setTimeout(()=>chrome.action.setBadgeText({tabId:id,text:''}).catch(()=>{}),4000);
 }catch{}
}
async function checkBridge(id){
 try {
  const reply=await native({kind:'health'});
  await badge(id,!!reply?.ok,reply?.ok?nexoraMsg('bridge_ok',"Nexora connection on PC is working"):nexoraMsg('start_pc',"Start Nexora on PC"));
 }catch{await badge(id,false,nexoraMsg('tray_extension',"Open Nexora in the tray → Chrome and Edge extension"));}
}
async function send(id,ticket='',explicit=''){
 if(active.has(id))return;
 active.add(id);
 try{
  const tab=await chrome.tabs.get(id);
  if(ticket&&!tab.active)return;
  const u=web(explicit||tab.url);
  if(!u||tab.incognito)return badge(id,false,nexoraMsg('normal_url',"Open a regular HTTP or HTTPS page to send"));
  let state=null,started=Date.now();
  if(!explicit){
   try{state=(await chrome.scripting.executeScript({target:{tabId:id},func:capturePage,args:[tab.url,null]}))[0]?.result;}catch{}
   if(state&&!state.media&&!state.blockedMedia){
    try{
     const frames=await chrome.scripting.executeScript({target:{tabId:id,allFrames:true},func:captureFrameMedia});
     const media=frames.map(x=>x.result).filter(Boolean).sort((a,b)=>b.score-a.score)[0];
     if(media)state={...state,media:{...media,embedded:true}};
    }catch{}
   }
  }
  const transfer=handoffURL(u,state);
  const link=wireURL(transfer);
  const r=await native({kind:ticket?'drop':'send',ticket,url:link});
  if(r?.reason==='offline')return badge(id,false,nexoraMsg('start_pc',"Start Nexora on PC"));
  if(!r?.ok)return badge(id,false,r?.reason==='busy'?nexoraMsg('busy',"A transfer is already in progress"):nexoraMsg('check_phone',"Check phone connection and Nexora on PC"));
  if(transfer.resumed&&state?.media?.playing&&!state.media.embedded){
   try{await chrome.scripting.executeScript({target:{tabId:id},func:capturePage,args:[tab.url,{position:state.media.position,duration:state.media.duration,limit:(Date.now()-started)/500+2}]});}catch{}
  }
  await badge(id,true,!transfer.resumed&&transfer.position!==null?nexoraMsg('position_manual',"Link and video position sent · seek manually"):nexoraMsg('link_received',"Link received by phone"));
 }catch{await badge(id,false,nexoraMsg('tray_extension',"Open Nexora in the tray → Chrome and Edge extension"));}
 finally{active.delete(id);}
}
async function moved(id){
 const time=Date.now();
 try {
  // The probe carries no tab contents. Only a recent release on the strip authorizes a drop.
  const r=await native({kind:'probe',time});
  if(r?.ok&&r.ticket)await send(id,r.ticket);
 }catch{}
}
chrome.tabs.onMoved.addListener(id=>moved(id));
chrome.tabs.onAttached.addListener(id=>moved(id));
chrome.action.onClicked.addListener(tab=>send(tab.id));
chrome.runtime.onInstalled.addListener(()=>{
 chrome.contextMenus.removeAll(()=>{
  chrome.contextMenus.create({id:'health',title:nexoraMsg('health',"Check Nexora connection on PC"),contexts:['action','page']});
  chrome.contextMenus.create({id:'share',title:nexoraMsg('share',"Send link to phone"),contexts:['link']});
  chrome.contextMenus.create({id:'tab',title:nexoraMsg('tab',"Continue on phone"),contexts:['page','video']});
  chrome.contextMenus.create({id:'card',title:nexoraMsg('card',"Show drag card"),contexts:['page']});
  chrome.contextMenus.create({id:'allow-handoff',title:nexoraMsg('permission',"Allow drag handoff on all sites"),contexts:['page']});
 });
});
chrome.contextMenus.onClicked.addListener((info,tab)=>{
 if(info.menuItemId==='health')return checkBridge(tab.id);
 if(info.menuItemId==='allow-handoff'){
  // Browser consent is optional. No host access is requested on startup.
  chrome.permissions.request({origins:['http://*/*','https://*/*']}).then(ok=>badge(tab.id,ok,ok?nexoraMsg('permission_ok',"Tab handoff allowed"):nexoraMsg('permission_no',"You can use the extension button on each tab"))).catch(()=>{});
 }else if(info.menuItemId==='card'){
  if(web(tab.url)&&!tab.incognito)chrome.scripting.executeScript({target:{tabId:tab.id},files:['handoff.js','card.js']}).catch(()=>badge(tab.id,false,nexoraMsg('card_unavailable',"Card unavailable on this page")));
 }else if(info.menuItemId==='share'&&info.linkUrl)send(tab.id,'',info.linkUrl);
 else if(info.menuItemId==='tab')send(tab.id);
});
