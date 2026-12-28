const vm=require('node:vm'),fs=require('node:fs'),path=require('node:path'),assert=require('node:assert/strict');
const root=path.join(__dirname,'..','browser-extension');
const ev={addListener(){}},noop=()=>{};
let messages=[],accepted=true,allowed=true,canInject=true,injections=0,article=null,anchors=[],videos=[],password=false,embedded=null;
const rect=(top=90,width=600,height=200)=>({top,bottom:top+height,width,height,left:0,right:width});
const v={currentTime:87.97,paused:false,pause(){this.paused=true},duration:600,readyState:4,ended:false,getBoundingClientRect:()=>rect(),tagName:'VIDEO'};
const tab={id:11,url:'https://www.youtube.com/watch?v=abc&t=3&list=PL&index=2',active:true};
const ctx={URL,URLSearchParams,setTimeout:noop,console,location:{href:tab.url},innerHeight:900,innerWidth:1000,scrollY:0,getComputedStyle:()=>({visibility:'visible',display:'block'}),
 document:{
  querySelector(s){
   if(s.includes('ad-showing'))return null;
   if(s.includes('ytd-reel')||s.includes('movie_player'))return videos[0]||null;
   if(s.includes('password'))return password?{}:null;
   if(s==='article')return article;
   if(s.includes('role="main"'))return {querySelectorAll:()=>anchors};
   return null;
  },
  querySelectorAll:()=>videos,
 },
 chrome:{
 runtime:{onInstalled:ev,sendNativeMessage:async(h,m)=>{messages.push(m);return m.kind==='probe'?{ok:allowed,ticket:allowed?'release':''}:{ok:accepted}}},
 tabs:{onAttached:ev,onMoved:ev,get:async id=>tab},scripting:{executeScript:async({target,func,args})=>{injections++;if(!canInject)throw new Error('missing permission');if(target.allFrames)return [{result:null},{result:embedded}];return [{result:func(...args)}]}},
 contextMenus:{onClicked:ev},action:{onClicked:ev,setBadgeBackgroundColor:noop,setBadgeText:noop,setTitle:noop}
 }};
ctx.importScripts=file=>vm.runInContext(fs.readFileSync(path.join(root,file),'utf8'),ctx);
vm.createContext(ctx);
vm.runInContext(fs.readFileSync(path.join(root,'worker.js'),'utf8'),ctx);
const switchTab=url=>{tab.url=url;ctx.location.href=url;ctx.scrollY=0;article=null;anchors=[];videos=[];password=false;};
const el=(id,text,top)=>({id,innerText:text,getBoundingClientRect:()=>rect(top,500,40),closest:()=>null});
(async()=>{
 await ctx.checkBridge(11);
 assert.equal(JSON.stringify(messages.pop()),'{"kind":"health"}');
 assert.equal(injections,0);
 videos=[v];
 allowed=false;await ctx.moved(11);assert.deepEqual(messages.map(x=>x.kind),['probe']);assert(!messages[0].url);assert.equal(injections,0);
 allowed=true;await ctx.moved(11);assert.equal(messages.at(-1).kind,'drop');assert.equal(messages.at(-1).url,'https://www.youtube.com/watch?v=abc&list=PL&index=2&t=87s');assert(v.paused);
 v.paused=false;accepted=false;await ctx.send(11);assert(!v.paused);
 accepted=true;await ctx.send(11,'','https://example.net/doc?q=a#sec');assert.equal(messages.at(-1).url,'https://example.net/doc?q=a#sec');assert(!v.paused);
 assert.equal(ctx.mediaResumeURL(new URL('https://youtube.com/shorts/x'),3.9).href,'https://www.youtube.com/watch?v=x&t=3s');
 assert.equal(ctx.mediaResumeURL(new URL('https://youtu.be/x?t=50'),null),null);
 assert.equal(ctx.mediaResumeURL(new URL('https://vimeo.com/123#t=5s&share=copy'),87.9).href,'https://vimeo.com/123#t=1m27s&share=copy');
 assert.equal(ctx.mediaResumeURL(new URL('https://www.twitch.tv/videos/987'),3663).href,'https://www.twitch.tv/videos/987?t=1h1m3s');
 assert.equal(ctx.mediaResumeURL(new URL('https://example.net/video.mp4?token=abc'),9.9).href,'https://example.net/video.mp4?token=abc#t=9');
 assert.equal(ctx.mediaResumeURL(new URL('https://rutube.ru/play/embed/abcdef/'),42).href,'https://rutube.ru/play/embed/abcdef/?bmstart=42');
 assert.equal(ctx.mediaResumeURL(new URL('https://example.net/watch'),42),null);
 switchTab('https://example.net/lesson?step=3');ctx.scrollY=700;
 anchors=[el('intro','Introduction',-300),el('chapter-3','Chapter 3',145),el('chapter-4','Chapter 4',540)];
 await ctx.send(11);assert.equal(messages.at(-1).url,'https://example.net/lesson?step=3#chapter-3');
 switchTab('https://example.net/article');ctx.scrollY=900;article={querySelectorAll:()=>[el('','The current paragraph contains readable public article text.',150)]};
 await ctx.send(11);assert.equal(messages.at(-1).url,'https://example.net/article#:~:text=The%20current%20paragraph%20contains%20readable%20public%20article%20text.');
 password=true;await ctx.send(11);assert.equal(messages.at(-1).url,'https://example.net/article');
 switchTab('https://example.net/app#/checkout/step/2');ctx.scrollY=900;anchors=[el('next','Next',110)];
 await ctx.send(11);assert.equal(messages.at(-1).url,'https://example.net/app#/checkout/step/2');
 switchTab('https://m.vk.ru/im?peer=123');ctx.scrollY=500;anchors=[el('msg','private',120)];
 await ctx.send(11);assert.equal(messages.at(-1).url,'https://m.vk.ru/im?peer=123');
 switchTab('https://example.net/watch');videos=[v];v.paused=false;await ctx.send(11);assert.equal(messages.at(-1).url,tab.url+'#phonebridge-media-v1=87');assert(!v.paused);
 switchTab('https://example.net/app?token=abc#/video/2');videos=[v];await ctx.send(11);assert.equal(messages.at(-1).url,tab.url+'#phonebridge-media-v1=87');
 switchTab('https://example.net/lesson');embedded={position:550.9,duration:900,score:1e9,playing:true};await ctx.send(11);assert.equal(messages.at(-1).url,tab.url+'#phonebridge-media-v1=550');embedded=null;
 assert.equal(ctx.wireURL(ctx.handoffURL(new URL('https://example.net/watch'),{media:{position:0}})),'https://example.net/watch#phonebridge-media-v1=0');
 assert.equal(ctx.wireURL(ctx.handoffURL(new URL('https://example.net/watch#x'),{media:{position:99999999}})),'https://example.net/watch#x');
 switchTab('https://vimeo.com/123');videos=[v];v.paused=false;await ctx.send(11);assert.equal(messages.at(-1).url,'https://vimeo.com/123#t=1m27s');assert(v.paused);
 switchTab('https://example.net/doc');canInject=false;await ctx.send(11);assert.equal(messages.at(-1).url,tab.url);
 canInject=true;
 for(const s of ['file:///a','javascript:alert(1)','https://name:secret@example.com'])assert(!ctx.web(s));
 const n=messages.length,k=injections;tab.incognito=true;await ctx.send(11);assert.equal(messages.length,n);assert.equal(injections,k);
 console.log('OK: timestamp, playlist, shorts, gesture, ACK, privacy, links, scroll anchor, text fragment, SPA routes, unsupported media and optional host permission');
})().catch(err=>{console.error(err);process.exitCode=1});
