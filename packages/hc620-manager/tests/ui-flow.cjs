// Run with node tests/ui-flow.cjs. No network or disk operations.
const assert=require("node:assert/strict"), fs=require("node:fs"), vm=require("node:vm");
const web=__dirname+"/../server/web/";
class Element {
  constructor(tag){this.tag=tag;this.dataset={};this.children=[];this.classList={toggle(){}};this.value=""}
  append(...nodes){this.children.push(...nodes)}
  replaceChildren(...nodes){this.children=nodes}
  addEventListener(type,fn){this["on"+type]=fn}
  setAttribute(){}
  focus(){this.focused=true}
  showModal(){this.open=true}
  close(){this.open=false;this.onclose?.()}
  createTHead(){return this}
  createTBody(){return this}
  insertRow(){const row=new Element("tr");this.append(row);return row}
  insertCell(){return this.insertRow()}
  querySelectorAll(tag){return this.children.flatMap(c=>c.tag===tag?[c]:c.querySelectorAll(tag))}
}
for (const file of [web+"index.html", __dirname+"/../prototype/index.html"]) {
  const html=fs.readFileSync(file,"utf8");
  assert.deepEqual([...html.matchAll(/name="duration" value="([^"]+)"/g)].map(m=>m[1]),["once","five"]);
}
const nodes=Object.fromEntries([...fs.readFileSync(web+"index.html","utf8").matchAll(/ id="([^"]+)"/g)].map(m=>[m[1],new Element(m[1])]));
const document={documentElement:{id:"hc620-manager"},getElementById:id=>nodes[id],createElement:t=>new Element(t),querySelectorAll:()=>[]};
const disks=["A","B"].map(serial=>({serial,wwid:"id"+serial,state:"available",bytes:14e12}));
let active=false,locked=false,expired=false;
const posts=[],reads=[];
async function fetch(url,options={}){
  const path=decodeURIComponent(url.split("path=")[1]||"token");
  if(!options.body)reads.push(path);
  if(options.body)posts.push([path,JSON.parse(options.body)]);
  if(expired && path==="/service/status")return {ok:false,status:401,json:async()=>({reason:"session_required"})};
  if(path==="/api/login")expired=false;
  if(locked && path==="/api/login" && JSON.parse(options.body).Password==="example") locked=false;
  if(path==="/desktop/identity") return {ok:true,json:async()=>({user:"desktop-admin"})};
  if(locked && path==="/desktop/disks")return {ok:false,status:503,json:async()=>{throw SyntaxError("HTML")}};
  if((locked && !["/health","/service/status"].includes(path)) || path==="/api/session") return {ok:false,status:401,json:async()=>({error:"DSM administrator login required"})};
  if(path==="/setup")active=true;
  if(path==="/service/control"){
    const a=JSON.parse(options.body);
    if(a.Action==="preview-removal")return {ok:true,json:async()=>({revision:"rev",volumes:disks})};
    assert.equal(a.Revision,"rev");
    assert.equal(a.Confirm,true);
    active=false;
    return {ok:true,json:async()=>({ok:true})};
  }
  const data={
    token:{success:true,data:{synotoken:"token"}},
    "/health":{user:locked?"desktop-admin":"admin"},"/service/status":{installed:active,state:active?"active":"not-installed"},
    "/desktop/names":{idA:{name:"Photos",label:"Photos",readable:true},idB:{name:"HC620",readable:true}},
    "/desktop/disks":disks,"/api/disks":disks,"/setup":{},"/api/login":{user:"admin",csrf:"x"},
    "/api/authorize":{expires:new Date(Date.now()+300000).toISOString()},"/api/operations":{done:true}
  }[path];
  assert.ok(data,path);
  return {ok:true,json:async()=>data};
}
const tick=()=>new Promise(resolve=>setImmediate(resolve));
const watchdog=setTimeout(()=>{throw Error("Unfinished authentication flow")},5000);
(async()=>{
  await vm.runInNewContext(fs.readFileSync(web+"hc620-manager.js","utf8"),{document,fetch,location:{pathname:"/3rdparty/hc620/"},setTimeout:(fn,ms)=>setTimeout(fn,ms).unref(),clearTimeout,TextEncoder});
  assert.equal(nodes.total.textContent,2);
  assert.equal(nodes["service-state"].textContent,"尚未安装");
  assert.equal(nodes.mounted.textContent,0);
  assert.equal(nodes["activity-view"],undefined);
  nodes.all.onchange({target:{checked:true}});
  await nodes.enable.onclick();
  nodes.cancel.onclick();
  assert.equal(posts.length,0);
  await nodes.enable.onclick();
  const inputs=nodes["name-fields"].querySelectorAll("input");
  assert.equal(inputs.length,2);
  assert.deepEqual(inputs.map(n=>n.value),["Photos","HC620"]);
  inputs[1].value="photos";
  await nodes.accept.onclick();
  assert.equal(nodes.confirm.open,true);
  assert.equal(posts.length,0);
  inputs[1].value="backup";
  const done=nodes.accept.onclick();
  await tick();
  assert.equal(nodes.confirm.open,false);
  assert.equal(nodes["service-dialog"].open,true);
  nodes["service-password"].value="example";
  nodes["service-form"].onsubmit({preventDefault(){}});
  await done;
  assert.deepEqual(posts.map(p=>p[0]),["/setup","/api/login","/api/authorize","/api/operations"]);
  assert.deepEqual(posts.at(-1)[1].names,{idA:"Photos",idB:"backup"});
  assert.equal(nodes.toast.hidden,true);
  assert.equal(nodes["service-state"].textContent,"运行中");
  assert.equal(nodes["service-dot"].className,"dot green");
  disks.forEach(d=>d.state="mounted");
  nodes.all.onchange({target:{checked:true}});
  nodes.disable.onclick();
  await nodes.accept.onclick();
  assert.equal(posts.length,5);
  assert.equal(posts.at(-1)[1].action,"disable");
  assert.equal(nodes["remove-service"].hidden,false);
  expired=true;
  const cancel=nodes["remove-service"].onclick();
  await tick();
  assert.equal(posts.at(-2)[0],"/api/login");
  assert.equal(posts.at(-1)[1].Action,"preview-removal");
  assert.equal(nodes["removal-volumes"].children.length,2);
  nodes["removal-cancel"].onclick();
  await cancel;
  assert.equal(posts.at(-1)[1].Action,"preview-removal");
  assert.equal(active,true);
  const uninstall=nodes["remove-service"].onclick();
  await tick();
  nodes["removal-confirm"].onclick();
  await uninstall;
  assert.equal(posts.at(-1)[1].Action,"remove");
  assert.equal(nodes["remove-service"].hidden,true);
  assert.match(nodes["removal-status"].textContent,/套件中心/);
  nodes["service-user"].value="";
  locked=true; active=false; posts.length=0;
  const startup=vm.runInNewContext(fs.readFileSync(web+"hc620-manager.js","utf8"),{document,fetch,location:{pathname:"/3rdparty/hc620/"},setTimeout:(fn,ms)=>setTimeout(fn,ms).unref(),clearTimeout,TextEncoder});
  await tick();
  assert.equal(nodes["service-title"].textContent,"授权查看硬盘");
  assert.equal(nodes["service-user"].value,"desktop-admin");
  assert.equal(nodes["service-password"].focused,true);
  for (const pass of ["wrong","example"]) {
    nodes["service-password"].value=pass;
    nodes["service-form"].onsubmit({preventDefault(){}});
    await tick();
    if(pass==="wrong") assert.ok(nodes["service-auth-error"].textContent);
  }
  await startup;
  assert.equal(reads.includes("/api/jobs"),false);
  assert.equal(nodes.error.hidden,true);
  assert.equal(nodes.total.textContent,2);
  assert.equal(nodes["service-password"].value,"");
  assert.deepEqual(posts.map(p=>p[0]),["/api/login","/api/login"]);
  for (const duration of ["once","five"]) await checkCache(duration);
})().catch(e=>{console.error(e);process.exitCode=1}).finally(()=>clearTimeout(watchdog));

async function checkCache(duration) {
  let now=new Date(2026,11,24,10,30).getTime(),timer=null;
  class Clock extends Date {static now(){return now}}
  const dialogs=nodes["service-dialog"], user=nodes["service-user"], password=nodes["service-password"], otp=nodes["service-otp"];
  const post=[];
  let logged=false,jobReads=0;
  const reply=(data,status=200)=>({json:async()=>data,ok:status===200,status});
  const request=async(url,options={})=>{
    const path=decodeURIComponent(url.split("path=")[1]||"token");
    const body=JSON.parse(options.body||"{}");
    if (options.body) post.push([path,body]);
    if(path==="token") return reply({success:true,data:{synotoken:"demo"}});
    if(path==="/desktop/identity")return reply({user:"demo"});
    if(path==="/api/login"){
      if(!body.OTP) return reply({reason:"otp_required"},401);
      if(body.OTP==="bad") return reply({reason:"otp_invalid"},401);
      logged=true;return reply({user:"demo",csrf:"x"});
    }
    if(!logged)return reply({},401);
    if(path==="/service/status")return reply({installed:true,state:"active"});
    if(path==="/api/disks")return reply(disks);
    if(path==="/api/authorize")return reply({expires:new Date(now+300000).toISOString()});
    if(path==="/api/operations")return reply({done:true});
    if(path==="/api/jobs"){jobReads++;return reply([])}
    if(path==="/service/control")return body.Action==="preview-removal"?reply({volumes:[],revision:"rev"}):reply({error:"volume busy"},409);
    throw Error(path);
  };
  const submit=async value=>{
    otp.value=value;
    nodes["service-form"].onsubmit({preventDefault(){}});
    await tick();
  };
  user.value="";
  const start=vm.runInNewContext(fs.readFileSync(web+"hc620-manager.js","utf8"),{
    document,fetch:request,location:{pathname:"/3rdparty/hc620/"},Date:Clock,TextEncoder,
    setTimeout:(fn,ms)=>timer={fn,ms},clearTimeout:()=>{timer=null}
  });
  await tick();
  assert.ok(nodes["save-five"].checked);
  assert.equal(nodes["save-once"].checked,false);
  for(const opt of ["once","five"])nodes["save-"+opt].checked=duration===opt;
  password.value="demo-password";
  await submit("");
  assert.ok(otp.required);
  assert.equal(password.value,"demo-password");
  await submit("bad");
  assert.ok(nodes["service-auth-error"].textContent);
  assert.equal(otp.value,"");
  await submit("111111");
  await start;
  assert.equal(jobReads,1);
  assert.equal(password.value,"");
  assert.equal(timer?.ms??0,{once:0,five:300000}[duration]);
  nodes.all.onchange({target:{checked:true}});
  nodes.disable.onclick();
  const done=nodes.accept.onclick();
  await tick();
  assert.ok(dialogs.open);
  assert.equal(user.value,"demo");
  assert.ok(otp.required);
  assert.equal(otp.value,"");
  assert.equal(password.value,duration==="once"?"":"demo-password");
  if(duration==="once")password.value="demo-password";
  await submit("222222");
  await done;
  assert.equal(post.find(([path])=>path==="/api/authorize")[1].OTP,"222222");
  assert.equal(post.at(-1)[0],"/api/operations");
  if(duration==="five"){
    const cleanup=nodes["remove-service"].onclick();
    await tick();
    assert.equal(password.value,"demo-password");
    await submit("333333");
    nodes["removal-confirm"].onclick();
    await tick();
    assert.equal(otp.value,"");
    assert.equal(password.value,"demo-password");
    await submit("444444");
    await cleanup;
    assert.equal(post.at(-1)[1].OTP,"444444");
    assert.match(nodes["removal-status"].textContent,/volume busy/);
    assert.equal(nodes["remove-service"].disabled,false);
  }
  if(timer){now+=timer.ms;timer.fn()}
  nodes.all.onchange({target:{checked:true}});
  nodes.disable.onclick();
  const retry=nodes.accept.onclick();
  await tick();
  assert.ok(dialogs.open);
  assert.equal(password.value,"");
  nodes["service-cancel"].onclick();
  await retry;
}

// A host document must not start the app or receive global variables.
const desktop={document:{documentElement:{id:"dsm-desktop"}}};
vm.runInNewContext(fs.readFileSync(web+"hc620-manager.js","utf8"),desktop);
assert.deepEqual(Object.keys(desktop),["document"]);
