const test=require("node:test");
const assert=require("node:assert/strict");
const vm=require("node:vm"),fs=require("node:fs"),path=require("node:path");
function event(){
 const set=new Set();
 return {addListener:f=>set.add(f),removeListener:f=>set.delete(f),fire:(...args)=>Promise.all([...set].map(f=>f(...args))),size:()=>set.size};
}
function fixture(){
 const out=[],actions=[],initial={id:123,url:'https://example.test/a?token=redacted',title:'Article',active:true,windowId:5};
 const data=new Map([[123,initial],[124,{id:124,url:'https://private.test/',incognito:true}]]);
 const port={onMessage:event(),onDisconnect:event(),postMessage:o=>out.push(o),disconnect(){}};
 const tabs={query:async()=>[...data.values()],get:async i=>data.get(i),update:async(i,p)=>{actions.push(['update',i,p]);return initial;},
 create:async p=>actions.push(['create',p]),remove:async id=>data.delete(id)};
 for(const key of ['onActivated','onAttached','onUpdated','onRemoved','onCreated','onDetached','onMoved'])tabs[key]=event();
 for(const key of ['reload','goForward','goBack'])tabs[key]=async id=>actions.push([key,id]);
 const chrome={tabs,windows:{update:async id=>actions.push(['window',id])},runtime:{connectNative:()=>port}};
 const ctx={URL,console,chrome,TextEncoder,setTimeout,clearTimeout,host:"test",badge(){}};
 vm.createContext(ctx);
 for(const script of ['handoff.js','remote.js'])vm.runInContext(fs.readFileSync(path.join(__dirname,'..','browser-extension',script),'utf8'),ctx);
 return {ctx,out,port,actions,initial,data,tabs};
}
test('Remote Apps requires manual activation and filters protected tabs and URLs',async()=>{
 const {ctx,out,port,initial,tabs}=fixture();
 assert.equal(out.length,0);
 for(const url of ['chrome://extensions','file:///c:/foo','https://user:pass@test/','https://login.test/','javascript:alert(1)']){
  assert.equal(ctx.remoteTab({id:9,url}),null);
 }
 ctx.connectRemote(initial);assert.equal(out[0].kind,'remote-connect');
 await port.onMessage.fire({kind:'ready',ok:true});
 const t=out.at(-1).payload;assert.equal(t.length,1);assert.equal(t[0].Host,'example.test');assert.ok(!JSON.stringify(t).includes('redacted'));
 assert.equal(tabs.onCreated.size(),1);
 ctx.connectRemote(initial);assert.equal(tabs.onCreated.size(),0);
});
test('tab identity, activation, navigation, close and rejected commands',async()=>{
 const {ctx,actions}=fixture();
 for(const op of ['activate','back','forward','reload','navigate','newtab']){
  await ctx.controlTab({tab:123,op,host:'example.test',url:'https://example.test/a'});
 }
 assert.equal(actions.length,7);
 for(const arg of [{tab:999,op:'reload'},{tab:124,op:'activate'},{tab:123,op:'unknown'},{tab:123,op:'back',host:'other.test'},{op:'newtab',url:'file:///unsafe'}]){
  await assert.rejects(ctx.controlTab({host:'example.test',...arg}));
 }
 await ctx.controlTab({op:'tabclose',tab:123,host:'example.test'});
 await assert.rejects(ctx.controlTab({tab:123,op:'back',host:'example.test'}));
});
