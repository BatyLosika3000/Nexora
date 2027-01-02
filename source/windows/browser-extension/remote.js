// An explicit click opens one native port for one PC-approved session.
// Never pass raw URLs, query strings, incognito tabs or form values to the PC.
let remotePort = null;
function remoteTab(t) {
 if (!t || !Number.isInteger(t.id) || t.id <= 0 || t.incognito) return null;
 const u = web(t.url);
 if (!u || u.hostname.length > 150) return null;
 const sensitive = /password|passkey|парол|код подтверждения|sign in|вход в аккаунт|credentials|private browsing|incognito|bitwarden|1password|authentication/i;
 const title = String(t.title || u.hostname).slice(0,94);
 if (sensitive.test(title) || sensitive.test(u.hostname) || /^(accounts|login|auth|signin|vault)\./i.test(u.hostname)) return null;
 return {Tab:t.id, Title:title, Host:u.hostname, Active:!!t.active};
}
async function controlTab(cmd) {
 const {op,tab:id,url,host} = cmd;
 if (op==='newtab') {
  if(!web(url))throw Error();
  await chrome.tabs.create({url});return;
 }
 const current=remoteTab(await chrome.tabs.get(id));
 if (!current || current.Host!==host)throw Error();
 switch(op){
 case 'activate': {
  const tab=await chrome.tabs.update(id,{active:true});
  await chrome.windows.update(tab.windowId,{focused:true});break;
 }
 case 'navigate':if(!web(url))throw Error();await chrome.tabs.update(id,{url});break;
 case 'tabclose':await chrome.tabs.remove(id);break;
 case 'back':await chrome.tabs.goBack(id);break;
 case 'forward':await chrome.tabs.goForward(id);break;
 case 'reload':await chrome.tabs.reload(id);break;
 case 'video':case 'rewind':case 'skip': {
  const result=await chrome.scripting.executeScript({target:{tabId:id},args:[op,host],func:async (action,hostname)=>{
   if(location.hostname!==hostname||document.querySelector('input[type="password"]'))return false;
   const all=[...document.querySelectorAll('video,audio')];
   const p=all.find(v=>!v.paused)||all[0];if(!p)return false;
   if(action==='video'){if(p.paused)await p.play();else p.pause();}
   else p.currentTime=Math.max(0,Math.min(p.duration||Infinity,p.currentTime+(action==='skip'?10:-10)));
   return true;
  }});
  if(!result[0]?.result)throw Error();break;
 }
 default:throw Error();
 }
}
function connectRemote(tab) {
 if(!tab||tab.incognito)return;
 if(remotePort){const prev=remotePort;prev._stopRemote();prev.disconnect();return;}
 const port=chrome.runtime.connectNative(host);
 remotePort=port;
 let timer,active=false,seq=0;
 const events=['onUpdated','onActivated','onRemoved','onCreated','onAttached','onDetached','onMoved'];
 async function publish(){
  if(!active)return;
  const n=++seq,tabs=await chrome.tabs.query({windowType:'normal'});
  if(!active||seq!==n)return;
  const data=[];let size=0;
  for(const entry of tabs){
   const info=remoteTab(entry);if(!info)continue;
   size+=new TextEncoder().encode(JSON.stringify(info)).length+1;
   if(size>24000||data.length>=75)break;
   data.push(info);
  }
  port.postMessage({kind:'tabs',payload:data});
 }
 function changed(){clearTimeout(timer);timer=setTimeout(()=>publish().catch(()=>{}),160);}
 function clear(){
  active=false;clearTimeout(timer);if(remotePort===port)remotePort=null;
  for(const event of events)chrome.tabs[event].removeListener(changed);
 }
 port.onDisconnect.addListener(()=>{const msg=chrome.runtime.lastError;if(!active)badge(tab.id,false,"Remote Apps · Enable on PC");clear();});
 port.onMessage.addListener(async m=>{
  if(m.kind==='ready'&&m.ok&&!active){
   active=true;
   for(const event of events)chrome.tabs[event].addListener(changed);
   badge(tab.id,true,"Remote Apps");
   return publish();
  }
  if(m.kind!=='remote'||!active)return;
  let ok=false;
  try {await controlTab(m.payload);ok=true;await publish();}catch{}
  if(active)port.postMessage({kind:'reply',ticket:m.ticket,ok});
 });
 port.postMessage({kind:'remote-connect'});
 port.onDisconnect.addListener(()=>{if(remotePort===port)clear();});
 // Chrome doesn't dispatch onDisconnect on the side which calls disconnect().
 port._stopRemote=clear;
}
