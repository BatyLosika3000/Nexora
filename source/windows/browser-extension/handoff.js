// Handoff data is created only after the user deliberately shares this tab.
// No cookies, storage, form values, screenshots, or playback URLs are copied.
function web(raw) {
 try {
  const u=new URL(raw);
  return /^https?:$/.test(u.protocol)&&!u.username&&!u.password&&u.href.length<=4096 ? u : null;
 } catch {return null;}
}
function clipID(u) {
 if(!u)return '';
 const parts=u.pathname.split('/');
 if(u.hostname==='youtu.be')return parts[1]||'';
 if(!/^(www\.|m\.|music\.)?youtube\.com$/.test(u.hostname))return '';
 if(u.pathname==='/watch')return u.searchParams.get('v')||'';
 return ['shorts','embed','live'].includes(parts[1])?parts[2]||'':'';
}
function timecode(t) {
 const h=Math.floor(t/3600),m=Math.floor(t%3600/60),s=t%60;
 return (h?h+'h':'')+(m?m+'m':'')+s+'s';
}
function mediaResumeURL(source,position) {
 if(!Number.isFinite(position)||position<0||position>604800)return null;
 const n=Math.floor(position),id=clipID(source);
 const u=new URL(source.href);
 if(id){
  const y=new URL('https://www.youtube.com/watch');
  y.searchParams.set('v',id);
  for(const key of ['list','index'])if(source.searchParams.has(key))y.searchParams.set(key,source.searchParams.get(key));
  y.searchParams.set('t',n+'s');return y;
 }
 if((/^(www\.)?vimeo\.com$/.test(u.hostname)&&/\/\d+(?:\/|$)/.test(u.pathname))||
    (u.hostname==='player.vimeo.com'&&/^\/video\/\d+(?:\/|$)/.test(u.pathname))){
  // Vimeo uses the fragment timecode. Preserve compatible existing parameters.
  if(u.hash&&!/^#(?:t=|share=|end=)/.test(u.hash))return null;
  const old=new URLSearchParams(u.hash.slice(1));old.delete('t');old.delete('end');
  u.hash='t='+timecode(n)+(old.size?'&'+old.toString():'');return u;
 }
 if(/^(www\.|m\.)?twitch\.tv$/.test(u.hostname)&&/^\/videos\/\d+\/?$/.test(u.pathname)){
  u.searchParams.set('t',timecode(n));return u;
 }
 if(/^(www\.)?dailymotion\.com$/.test(u.hostname)&&/^\/video\/[a-zA-Z0-9]+(?:\/|$)/.test(u.pathname)){
  u.searchParams.set('start',String(n));return u;
 }
 if(u.hostname==='rutube.ru'&&/^\/play\/embed\/[a-zA-Z0-9]+(?:\/|$)/.test(u.pathname)){
  u.searchParams.set('bmstart',String(n));return u;
 }
 if(/\.(mp4|webm|ogv|m4v|mov|mp3|ogg|wav|m4a)$/i.test(u.pathname)&&(!u.hash||/^#t=/.test(u.hash))){
  u.hash='t='+n;return u;
 }
 return null;
}
function fragmentEncode(s){return encodeURIComponent(s).replace(/-/g,'%2D');}
function handoffURL(source,state) {
 let u=null, resumed=false, position=null;
 if(state?.media&&Number.isFinite(state.media.position)&&state.media.position>=0&&state.media.position<=604800){
  position=Math.floor(state.media.position);
  u=mediaResumeURL(source,position);resumed=!!u;
  // Unknown players: retain URL (including SPA routes and signed queries)
  // and transfer the timestamp as separate local-only metadata.
  if(!u)u=new URL(source.href);
 }
 if(!u){
  u=new URL(source.href);
  // A pre-existing hash may be a SPA route, a chat, or a specific step.
  // Never overwrite it with an arbitrary scroll fragment.
  if(!u.hash&&state?.anchor&&/^[\p{L}\p{N}_.:-]{1,100}$/u.test(state.anchor)&&!state.anchor.includes(':~:')){
   u.hash=encodeURIComponent(state.anchor);
  }else if(!u.hash&&state?.text&&state.text.length<=110&&source.protocol==='https:'){
   try{u.hash=':~:text='+fragmentEncode(state.text);}catch{}
  }
 }
 if(!web(u.href))return {url:source.href,resumed:false,position:null};
 return {url:u.href,resumed,position};
}
// The local native host strips this suffix and sends the position separately.
// No unknown site receives an invented seek parameter. This also works for
// drag/drop of the extension card, which accepts only URL-shaped data.
function wireURL(transfer){
 if(transfer.resumed||!Number.isInteger(transfer.position))return transfer.url;
 const decorated=transfer.url+'#phonebridge-media-v1='+transfer.position;
 return web(decorated)?decorated:transfer.url;
}
// Optional frame probe, run only during deliberate transfer. It returns
// only playback time and a size score, not media source URLs or page text.
function captureFrameMedia(){
 if(window===window.top)return null;
 let best=null,score=-1;
 for(const v of Array.from(document.querySelectorAll('video,audio')).slice(0,100)){
  if(v.readyState<1||!Number.isFinite(v.duration)||v.duration<=0||v.ended||!Number.isFinite(v.currentTime)||v.currentTime<0||v.currentTime>604800)continue;
  const r=v.getBoundingClientRect(),style=getComputedStyle(v);
  if(style.visibility==='hidden'||style.display==='none'||(v.paused&&(r.width<1||r.height<1)))continue;
  const q=(v.paused?0:1e9)+Math.min(r.width,innerWidth)*Math.min(r.height,innerHeight);
  if(q>score){best={position:v.currentTime,playing:!v.paused,duration:v.duration,score:q};score=q;}
 }
 return best;
}
// Self-contained: Chrome serializes this function into the active page.
// It is used in the top frame only; nothing is injected continuously.
function capturePage(expected,pause) {
 if(location.href!==expected)return null;
 const u=new URL(expected);
 const youtube=/^(www\.|m\.|music\.)?youtube\.com$/.test(u.hostname)||u.hostname==='youtu.be';
 const playingAd=youtube&&document.querySelector('.ad-showing,.ad-interrupting');
 const visible=e=>{
  const r=e.getBoundingClientRect();
  const style=getComputedStyle(e);
  return r.width>0&&r.height>0&&r.bottom>0&&r.top<innerHeight&&r.right>0&&r.left<innerWidth&&style.visibility!=='hidden'&&style.display!=='none';
 };
 let v=null;
 if(!playingAd){
  if(youtube)v=document.querySelector('ytd-reel-video-renderer[is-active] video')||document.querySelector('#movie_player video.html5-main-video');
  if(!v){
   const videos=Array.from(document.querySelectorAll('video,audio')).slice(0,100).filter(x=>x.readyState>=1&&Number.isFinite(x.duration)&&x.duration>0&&!x.ended&&(visible(x)||((x.tagName||'').toLowerCase()==='audio'&&!x.paused)));
   videos.sort((a,b)=>{
    const score=x=>{const r=x.getBoundingClientRect();return (x.paused?0:1e9)+Math.min(r.width,innerWidth)*Math.min(r.height,innerHeight);};
    return score(b)-score(a);
   });v=videos[0]||null;
  }
 }
 const media=v&&v.readyState>=1&&Number.isFinite(v.duration)&&v.duration>0&&!v.ended&&Number.isFinite(v.currentTime)
   ?{position:v.currentTime,playing:!v.paused,duration:v.duration}:null;
 if(!pause&&playingAd)return {media:null,blockedMedia:true};
 if(pause){
  if(media&&media.playing&&Math.abs(media.duration-pause.duration)<2&&Math.abs(media.position-pause.position)<pause.limit)v.pause();
  return null;
 }
 const nativeSite=/(^|\.)(vk\.com|vk\.ru|vkvideo\.ru|youtube\.com|youtu\.be|telegram\.org|t\.me|mail\.google\.com|docs\.google\.com)$/.test(u.hostname);
 const pathPrivate=/(?:^|[\/.\-])(?:login|signin|auth|account|profile|mail|chat|messages|bank|checkout|payment|admin)(?:[\/.\-]|$)/i.test(u.hostname+u.pathname);
 if(u.hash||scrollY<32||nativeSite||pathPrivate||document.querySelector('input[type="password"]'))return {media};
 // Prefer author-defined semantic anchors close to the visible reading position.
 const root=document.querySelector('main,article,[role="main"]')||document.body;
 if(!root)return {media};
 const y=Math.min(160,innerHeight*.25),maxDistance=Math.max(160,innerHeight*.65);
 let anchor='',distance=maxDistance+1;
 for(const el of Array.from(root.querySelectorAll('h1[id],h2[id],h3[id],h4[id],h5[id],h6[id],p[id],li[id],section[id],article[id]')).slice(0,5000)){
  const id=el.id,r=el.getBoundingClientRect();
  if(!/^[\p{L}\p{N}_.:-]{1,100}$/u.test(id)||id.includes(':~:')||r.width<=0||r.height<=0||el.closest('form,[contenteditable],[role="textbox"],[role="dialog"]'))continue;
  const d=Math.abs(r.top-y);
  if(d<distance&&d<=maxDistance&&r.top<innerHeight){anchor=id;distance=d;}
 }
 if(anchor)return {media,anchor};
 // Text-fragment fallback is deliberately restricted to article content. Never
 // read inputs, editable elements, mail/chat/account pages or a whole page.
 if(u.protocol!=='https:'||/^(localhost|\d+\.\d+\.\d+\.\d+)$/.test(u.hostname)||u.hostname.includes(':'))return {media};
 const article=document.querySelector('article');
 if(!article)return {media};
 let text='',nearest=maxDistance+1;
 for(const el of Array.from(article.querySelectorAll('h1,h2,h3,h4,h5,h6,p')).slice(0,4000)){
  if(el.closest('form,[contenteditable],[role="textbox"],[role="dialog"],nav,aside')||!visible(el))continue;
  const r=el.getBoundingClientRect(),d=Math.abs(r.top-y);
  if(d>=nearest)continue;
  const value=(el.innerText||'').replace(/\s+/g,' ').trim();
  if(value.length<18||value.includes('@')||/\d{6,}/.test(value))continue;
  const line=value.split(' ').slice(0,12).join(' ');
  if(line.length<18||line.length>110)continue;
  text=line;nearest=d;
 }
 return {media,text};
}
