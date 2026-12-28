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
let active=false,locked=false,expired=false,upgradeRequired=false,grantExpires;
const posts=[],reads=[];
async function fetch(url,options={}){
  if(url==="/webapi/entry.cgi"){
    assert.equal(options.headers["X-SYNO-TOKEN"],"token");
    assert.equal(options.body.has("_sid"),false);
    const key=options.body.get("api");
    assert.ok(["SYNO.Storage.CGI.Storage","SYNO.Storage.CGI.Spare"].includes(key));
    reads.push(key);
    return {ok:true,json:async()=>({success:true,data:key.endsWith("Spare")?{hotSpares:[]}:{disks:[],storagePools:[]}})};
  }
  const path=decodeURIComponent(url.split("path=")[1]||"token");
  if(path.startsWith("/api/preview/")){
    assert.equal(options.headers["X-CSRF-Token"],"x");
    assert.deepEqual(JSON.parse(options.body),{storage:{disks:[],storagePools:[]},spare:{hotSpares:[]}});
    reads.push(path);
    return {ok:true,json:async()=>path.endsWith("disks")?disks:{idA:{name:"Photos",label:"Photos",readable:true},idB:{name:"HC620",readable:true}}};
  }
  if(!options.body)reads.push(path);
  if(options.body)posts.push([path,JSON.parse(options.body)]);
  assert.notEqual(path,"/api/login");
  if(path==="/desktop/session") {
    assert.equal(options.headers["X-SYNO-TOKEN"],"token");
    if(locked)return {ok:false,status:401,json:async()=>({error:"DSM administrator login required"})};
    expired=false;
    return {ok:true,json:async()=>({user:"admin",csrf:"x",grantExpires})};
  }
  if(expired && path==="/service/status")return {ok:false,status:401,json:async()=>({reason:"session_required"})};
  if(path==="/setup"){active=true;upgradeRequired=false}
  if(path==="/api/authorize")grantExpires=new Date(Date.now()+300000).toISOString();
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
    "/health":{user:locked?"desktop-admin":"admin"},"/service/status":{installed:active,upgradeRequired,state:active?"active":"not-installed"},
    "/api/names":{idA:{name:"Photos",label:"Photos",readable:true},idB:{name:"HC620",readable:true}},
    "/desktop/disks":disks,"/api/disks":disks,"/setup":{},"/api/logout":{},
    "/api/authorize":{expires:new Date(Date.now()+300000).toISOString()},"/api/operations":{done:true}
  }[path];
  assert.ok(data,path);
  return {ok:true,json:async()=>data};
}
const tick=()=>new Promise(resolve=>setImmediate(resolve));
const watchdog=setTimeout(()=>{throw Error("Unfinished authentication flow")},5000);
(async()=>{
  await vm.runInNewContext(fs.readFileSync(web+"hc620-manager.js","utf8"),{document,fetch,location:{pathname:"/3rdparty/hc620/"},setTimeout:(fn,ms)=>setTimeout(fn,ms).unref(),clearTimeout,TextEncoder,URLSearchParams});
  assert.deepEqual(reads.slice(-3),["SYNO.Storage.CGI.Storage","SYNO.Storage.CGI.Spare","/api/preview/disks"]);
  assert.equal(nodes.total.textContent,2);
  assert.equal(nodes["service-state"].textContent,"尚未安装");
  assert.deepEqual(nodes.rows.querySelectorAll("button").map(b=>b.textContent),["检查格式","检查格式"]);
  assert.equal(nodes.rows.querySelectorAll("small").filter(s=>s.textContent==="待检测").length,2);
  const inspect=nodes.rows.querySelectorAll("button")[0].onclick();
  await tick();
  assert.match(nodes["service-title"].textContent,/安装并启动/);
  nodes["service-cancel"].onclick();
  await inspect;
  assert.deepEqual(posts,[]);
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
  assert.deepEqual(posts.map(p=>p[0]),["/setup","/api/authorize","/api/operations"]);
  assert.deepEqual(posts.at(-1)[1].names,{idA:"Photos",idB:"backup"});
  assert.equal(nodes.toast.hidden,true);
  assert.equal(nodes["service-state"].textContent,"运行中");
  assert.equal(nodes["service-dot"].className,"dot green");
  disks.forEach(d=>d.state="mounted");
  nodes.all.onchange({target:{checked:true}});
  nodes.disable.onclick();
  await nodes.accept.onclick();
  assert.equal(posts.length,4);
  assert.equal(posts.at(-1)[1].action,"disable");
  assert.equal(nodes["remove-service"].hidden,false);
  expired=true;
  const cancel=nodes["remove-service"].onclick();
  await tick();
  assert.equal(posts.at(-2)[0],"/api/operations");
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
  await nodes.logout.onclick();
  assert.equal(posts.at(-1)[0],"/api/logout");
  assert.equal(nodes.total.textContent,0);
  locked=true; active=false; posts.length=0;
  await nodes.refresh.onclick();
  assert.match(nodes.error.textContent,/DSM/);
  assert.equal(nodes["service-dialog"].open,false);
  assert.deepEqual(posts,[]);
  locked=false; active=true; upgradeRequired=true;
  await nodes.refresh.onclick();
  assert.equal(nodes.total.textContent,2);
  nodes.all.onchange({target:{checked:true}});
  nodes.disable.onclick();
  const upgrade=nodes.accept.onclick();
  await tick();
  assert.equal(nodes["service-title"].textContent,"升级后台磁盘服务");
  assert.match(nodes["auth-hint"].textContent,/暂时卸载/);
  assert.equal(nodes["service-password"].value,"");
  nodes["service-cancel"].onclick();
  await upgrade;
  assert.deepEqual(posts,[]);
  nodes.disable.onclick();
  const confirmed=nodes.accept.onclick();
  await tick();
  nodes["service-password"].value="example";
  nodes["service-form"].onsubmit({preventDefault(){}});
  await confirmed;
  assert.deepEqual(posts.map(p=>p[0]),["/setup","/api/authorize","/api/operations"]);
  assert.equal(posts[0][1].Confirm,true);
  const sample={state:"available",layout:"native",serial:"SERIAL01",wwid:"idC",fingerprint:"b".repeat(64)};
  disks.push(sample,{state:"available",layout:"unknown",wwid:"idD"});
  await nodes.refresh.onclick();
  assert.equal(nodes.available.textContent,0);
  nodes.all.onchange({target:{checked:true}});
  assert.equal(nodes.enable.disabled,true);
  assert.equal(nodes.rows.querySelectorAll("button").length,1);
  const formatButton=nodes.rows.querySelectorAll("button")[0];
  assert.equal(formatButton.textContent,"初始格式化");
  await formatButton.onclick();
  assert.match(nodes["dialog-text"].textContent,/清除该盘全部数据/);
  assert.equal(nodes.accept.disabled,true);
  const serial=nodes["format-serial"], before=posts.length;
  serial.value="wrong";serial.oninput();
  await nodes.accept.onclick();
  assert.equal(nodes.accept.disabled,true);
  assert.equal(posts.length,before);
  nodes.cancel.onclick();
  await formatButton.onclick();
  assert.equal(serial.value,"");
  serial.value=sample.serial;serial.oninput();
  assert.equal(nodes.accept.disabled,false);
  const formatting=nodes.accept.onclick();
  await tick();
  if(nodes["service-dialog"].open){
    nodes["service-password"].value="example";
    nodes["service-form"].onsubmit({preventDefault(){}});
  }
  await formatting;
  assert.deepEqual(posts.at(-1),["/api/operations",{action:"format",ids:[sample.wwid],serial:sample.serial,fingerprint:sample.fingerprint}]);
  sample.layout="foreign";
  for (const filesystem of ["", "F2FS"]) {
    sample.filesystem=filesystem;
    await nodes.refresh.onclick();
    const [forceButton]=nodes.rows.querySelectorAll("button");
    assert.equal(forceButton.textContent,"强制格式化");
    await forceButton.onclick();
    assert.ok(nodes["dialog-text"].textContent.includes(filesystem||"未知文件系统"));
    assert.match(nodes["dialog-text"].textContent,/清除该盘全部数据/);
    assert.equal(nodes["force-label"].hidden,false);
    const confirm=nodes["force-confirm"], previous=posts.length;
    assert.equal(confirm.checked,false);
    serial.value=sample.serial;serial.oninput();
    assert.equal(nodes.accept.disabled,true);
    await nodes.accept.onclick();
    assert.equal(posts.length,previous);
    confirm.checked=true;confirm.onchange();
    assert.equal(nodes.accept.disabled,false);
    if(!filesystem) {nodes.cancel.onclick(); continue;}
    await nodes.accept.onclick();
    assert.deepEqual(posts.at(-1),["/api/operations",{action:"format",ids:[sample.wwid],serial:sample.serial,fingerprint:sample.fingerprint,force:true}]);
  }
  sample.layout="dmz";
  await nodes.refresh.onclick();
  assert.equal(nodes.rows.querySelectorAll("button").length,0);
  assert.equal(nodes.available.textContent,1);
  disks.splice(2);
  // Reinstall with two previously used disks. Inspection must never submit a disk operation.
  await nodes.logout.onclick();
  active=false; grantExpires=undefined; posts.length=0;
  disks.forEach(d=>{d.state="available";d.layout="unknown";});
  await nodes.refresh.onclick();
  const checks=nodes.rows.querySelectorAll("button");
  assert.deepEqual(checks.map(b=>b.textContent),["检查格式","检查格式"]);
  const checking=checks[0].onclick();
  await tick();
  disks[0].layout="dmz"; disks[1].layout="read_error";
  nodes["service-password"].value="example";
  nodes["service-form"].onsubmit({preventDefault(){}});
  await checking;
  assert.deepEqual(posts.map(p=>p[0]),["/setup","/api/authorize"]);
  assert.equal(nodes.available.textContent,1);
  const retry=nodes.rows.querySelectorAll("button");
  assert.deepEqual(retry.map(b=>b.textContent),["重新检测"]);
  disks[1].layout="dmz";
  await retry[0].onclick();
  assert.equal(nodes.available.textContent,2);
  assert.equal(nodes.rows.querySelectorAll("button").length,0);
  assert.equal(posts.length,2);
  disks.forEach(d=>d.state="mounted");
  for (const duration of ["once","five"]) await checkCache(duration);
})().catch(e=>{console.error(e);process.exitCode=1}).finally(()=>clearTimeout(watchdog));

async function checkCache(duration) {
  let now=new Date(2026,11,24,10,30).getTime(),timer=null;
  class Clock extends Date {static now(){return now}}
  const dialogs=nodes["service-dialog"], user=nodes["service-user"], password=nodes["service-password"], otp=nodes["service-otp"];
  const post=[];
  let jobReads=0;
  const reply=(data,status=200)=>({json:async()=>data,ok:status===200,status});
  const request=async(url,options={})=>{
    const path=decodeURIComponent(url.split("path=")[1]||"token");
    const body=JSON.parse(options.body||"{}");
    if (options.body) post.push([path,body]);
    if(path==="token") return reply({success:true,data:{synotoken:"demo"}});
    assert.notEqual(path,"/api/login");
    if(path==="/desktop/session")return reply({user:"demo",csrf:"x"});
    if(path==="/api/authorize"){
      if(!body.OTP) return reply({reason:"otp_required"},401);
      if(body.OTP==="bad") return reply({reason:"otp_invalid"},401);
    }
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
  await start;
  assert.equal(jobReads,1);
  nodes.all.onchange({target:{checked:true}});
  nodes.disable.onclick();
  const first=nodes.accept.onclick();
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
  await first;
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
  assert.equal(post.findLast(([path])=>path==="/api/authorize")[1].OTP,"222222");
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
