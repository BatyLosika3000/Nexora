(() => {
 const nexoraMsg=(key,fallback)=>chrome.i18n?.getMessage(key)||fallback;

 const id="phonebridge-handoff-card";
 const prev=document.getElementById(id);
 if(prev){prev.remove();return;}
 function link(forTransfer=false){
  const url=web(location.href);
  if(!url)return location.href;
  try{const transfer=handoffURL(url,capturePage(location.href,null));return forTransfer?wireURL(transfer):transfer.url;}catch{return url.href;}
 }
 const host=document.createElement("div");host.id=id;
 Object.assign(host.style,{position:"fixed",right:"24px",top:"24px",zIndex:"2147483647"});
 const root=host.attachShadow({mode:"closed"});
 const css=document.createElement("style");css.textContent=`
 :host{color-scheme:light dark;font:14px 'Segoe UI',system-ui,sans-serif}
 *{box-sizing:border-box} .panel{width:326px;border:1px solid #454545;background:#202020;color:#f5f5f5;padding:16px;border-radius:12px;box-shadow:0 12px 40px #0007}
 header{display:flex;align-items:center;justify-content:space-between;font-size:16px;font-weight:600;margin-bottom:12px} button{cursor:pointer;background:#303030;border:1px solid #4d4d4d;color:inherit;border-radius:6px;padding:8px 11px;font:inherit}
 button:hover{background:#3a3a3a} a{display:block;color:inherit;text-decoration:none;padding:14px;background:#2d2d2d;border:1px solid #60cdff;border-radius:8px;cursor:grab} a:active{cursor:grabbing}
 .name{display:block;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;font-weight:600}.domain{display:block;color:#a6a6a6;font-size:12px;margin-top:5px}
 p{margin:12px 0;color:#d0d0d0;line-height:1.45} .actions{display:flex;justify-content:space-between;align-items:center}
 @media(prefers-color-scheme:light){.panel{background:#f3f3f3;color:#1b1b1b;border-color:#ccc}a,button{background:#fff;border-color:#ccc}a{border-color:#005fb8}.domain,p{color:#555}button:hover{background:#eee}}
 `;
 root.append(css);
 const panel=document.createElement("section");panel.className="panel";
 const header=document.createElement("header");header.textContent=nexoraMsg('card_header',"Send to phone");
 const close=document.createElement("button");close.textContent=nexoraMsg('close',"Close");close.addEventListener("click",()=>host.remove());header.append(close);panel.append(header);
 const a=document.createElement("a");a.href=link();a.draggable=true;
 const name=document.createElement("span");name.className="name";name.textContent=document.title||location.hostname;
 const domain=document.createElement("span");domain.className="domain";domain.textContent=location.hostname;
 a.append(name,domain);a.addEventListener("click",e=>e.preventDefault());
 a.addEventListener("dragstart",e=>{const url=link(true);a.href=url;e.dataTransfer.setData("text/uri-list",url);e.dataTransfer.setData("text/plain",url);e.dataTransfer.effectAllowed="copy";});
 panel.append(a);
 const desc=document.createElement("p");desc.textContent=nexoraMsg('drag_hint',"Drag the card to the top center of the screen and drop it on the Nexora panel.");panel.append(desc);
 const actions=document.createElement("div");actions.className="actions";
 const copy=document.createElement("button");copy.textContent=nexoraMsg('copy',"Copy link");copy.onclick=async()=>{try{await navigator.clipboard.writeText(link());copy.textContent=nexoraMsg('copied',"Copied");}catch{copy.textContent=nexoraMsg('copy_failed',"Could not copy");}};
 actions.append(copy);panel.append(actions);root.append(panel);document.documentElement.append(host);
})();
