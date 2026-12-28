(() => {
"use strict";
if (document.documentElement.id !== "hc620-manager") return;
const messages = {
  "zh-CN": {
    removeService:"卸载后台服务", removePreview:"查看卸载影响范围", removeConfirm:"确认卸载",
    removeWarning:"将停止后台服务，安全卸载受管卷，移除自动挂载配置和本应用创建的共享。磁盘数据和操作日志将保留。请先关闭对这些共享的访问。",
    removeCount:n=>"受影响的卷共 "+n+" 个", removing:"正在卸载后台服务并核验清理结果，请勿关闭窗口…",
    removed:"后台服务已卸载。请前往 DSM 套件中心卸载「瓜盘桥接器」。", removeFailed:"未能确认清理完成，请排查后重试。",
    duration:"密码保存时长", once:"一次性", five:"5分钟",
    memoryHint:"账号和密码仅保存在当前页面内存中。刷新、关闭或退出后清除。验证码不保存。",
    otpHint:"此账号已开启两步验证，请输入最新验证码。", badOTP:"验证码错误或已过期，请输入最新验证码。",
    sessionLost:"请在 DSM 桌面确认管理员登录状态，然后刷新列表。", sshFailed:"本机 SSH 认证失败，请检查账号的 SSH 登录权限及认证方式。",
    upgrade:"升级后台磁盘服务", upgradeHint:"升级会暂时卸载受管卷并重启服务。请先关闭共享文件，再输入当前管理员的 SSH 和 sudo 凭据确认升级。",
    service:"后台磁盘服务", serviceStart:"启动服务", serviceStop:"停止服务", serviceSetup:"安装并启动后台磁盘服务（root）",
    serviceAuth:"请输入 DSM 管理员凭据以执行服务操作，需要 SSH 和 sudo 权限。",
    servicePaused:"已暂停", serviceRunning:"运行中", serviceStopped:"已停止", serviceMissing:"尚未安装", serviceOther:"其他状态",
    disks:"硬盘管理", suiteHome:"套件主页", language:"语言", logout:"退出应用授权",
    loginHint:"请输入 DSM 管理员凭据以授权本次磁盘操作。", account:"DSM 账号", password:"密码",
    otp:"验证码（如已启用双重验证）", login:"授权磁盘操作", intro:"管理 HM-SMR 硬盘挂载与开机自动挂载。",
    refresh:"刷新列表", total:"可管理硬盘", mounted:"已挂载", available:"可启用", offline:"已启用 · 离线", attention:"已挂载 · 共享需检查",
    filter:"仅显示通过 DSM 存储清单和系统占用检查的 HM-SMR 硬盘。", list:"硬盘列表",
    selected:n=>`已选择 ${n} 块硬盘`, enable:"开启所选", disable:"关闭所选",
    device:"序列号/型号", identity:"容量 / WWID", mount:"挂载目录", state:"状态", slot:n=>`硬盘 ${n}`,
    foot:"自动挂载需要 dm-zoned 上的 Btrfs 卷。格式化会清除所选硬盘的全部数据。",
    forceFormat:"强制格式化", foreign:"未知文件系统", unsupported:"无法直接挂载",
    forceWarning:fs=>"当前检测结果为「"+fs+"」。强制格式化会清除该盘全部数据，无法撤销。请先备份。完成后将创建 dm-zoned 和普通 Btrfs 卷。",
    forceConfirm:"我已核对目标硬盘，确认清空该盘的全部数据。",
    native:"原生 Btrfs Zoned", blank:"未检测到卷标识", unknown:"格式未确认", needsFormat:"需要初始化", format:"初始格式化",
    formatText:"此操作会清除该盘全部数据，包括已有文件系统。请先备份。完成后将创建 dm-zoned 和普通 Btrfs 卷，自动挂载需另行开启。",
    formatPrompt:s=>"输入硬盘序列号 "+s+" 确认清除数据", erase:"清除数据并格式化",
    formatted:"格式化完成。请勾选该硬盘，点击“开启所选”以启用自动挂载。", formatting:"正在格式化，请勿断电或拔盘…",
    pending:"待检测", inspect:"检查格式", inspectHint:"需要后台服务检查磁盘格式",
    readError:"检测失败", retry:"重新检测",
    cancel:"关闭", confirm:"确认", shareUser:"共享读写权限的 DSM 用户",
    enableTitle:"开启所选硬盘", disableTitle:"关闭自动挂载",
    enableText:"挂载以下硬盘并启用开机自动挂载。", disableText:"正常卸载以下卷并关闭自动挂载；清理空挂载目录，保留其中已有内容和磁盘数据。",
    working:"正在设置中…", success:"成功", failed:"失败", noName:"未配置", adminPassword:"重新输入当前 DSM 管理员密码",
    noDisks:"没有符合条件的 HM-SMR 硬盘。"
  },
  en: {
    sessionLost:"Check your administrator session on the DSM desktop, then refresh the list.", sshFailed:"Local SSH authentication failed. Check SSH access and authentication methods.",
    removeService:"Uninstall background service", removePreview:"Review affected volumes", removeConfirm:"Confirm uninstall",
    removeWarning:"Close open files first. This stops the service, safely unmounts managed volumes and removes automatic mounts and app-created shares. Disk data and logs are kept.",
    removeCount:n=>"Affected volumes: "+n, removing:"Removing the service and checking the result. Keep this window open…",
    removed:"Background service removed. Uninstall 瓜盘桥接器 in DSM Package Center.", removeFailed:"Cleanup could not be verified. Check the issue and retry.",
    duration:"Remember password for", once:"Once", five:"5 minutes",
    memoryHint:"In memory until reload, close or sign out. Codes are never saved.",
    otpHint:"Enter the latest two-step verification code.", badOTP:"Code incorrect or expired. Enter a fresh code.",
    upgrade:"Upgrade disk service", upgradeHint:"The upgrade temporarily unmounts managed volumes and restarts the service. Close shared files, then enter your SSH and sudo credentials to confirm.",
    service:"Background disk service", serviceStart:"Start service", serviceStop:"Stop service", serviceSetup:"Install and start the root disk service",
    serviceAuth:"Enter DSM administrator credentials. SSH and sudo access are required.",
    servicePaused:"Paused", serviceRunning:"Running", serviceStopped:"Stopped", serviceMissing:"Not installed", serviceOther:"Other state",
    disks:"Disk management", suiteHome:"Package home", language:"Language", logout:"End app session",
    loginHint:"Authorize this disk operation with DSM administrator credentials.", account:"DSM account", password:"Password",
    otp:"Verification code (if enabled)", login:"Authorize disk operation", intro:"Manage HM-SMR drive mounts and automatic mounting at startup.",
    refresh:"Refresh", total:"Manageable", mounted:"Mounted", available:"Available", offline:"Enabled · offline", attention:"Mounted · check share",
    filter:"Only HM-SMR disks that pass DSM inventory and device usage checks are shown.", list:"Disk list",
    selected:n=>`${n} disk(s) selected`, enable:"Enable selected", disable:"Disable selected",
    device:"Serial / model", identity:"Capacity / WWID", mount:"Mount directory", state:"Status", slot:n=>`Drive ${n}`,
    foot:"Automatic mounting requires Btrfs on dm-zoned. Formatting erases all data on the selected disk.",
    forceFormat:"Force format", foreign:"Unknown filesystem", unsupported:"Cannot mount directly",
    forceWarning:fs=>"Detected "+fs+". Force formatting permanently erases all data on this disk. Back up first. A new Btrfs volume will be created on dm-zoned.",
    forceConfirm:"I verified the target disk and confirm erasing all data on it.",
    native:"Native Btrfs Zoned", blank:"No volume signature found", unknown:"Unrecognized layout", needsFormat:"Initialization required", format:"Initial format",
    formatText:"This erases all data and existing filesystems on this disk. Back up first. A new Btrfs volume will be created on dm-zoned. Enable automatic mounting separately.",
    formatPrompt:s=>"Type the disk serial "+s+" to confirm erasure", erase:"Erase and format",
    formatted:"Format complete. Select the disk and click Enable selected to turn on automatic mounting.", formatting:"Formatting. Keep the disk connected and powered on…",
    pending:"Not checked", inspect:"Check format", inspectHint:"Disk service required to check format",
    readError:"Check failed", retry:"Retry",
    cancel:"Close", confirm:"Confirm", shareUser:"DSM user with read and write share access",
    enableTitle:"Enable selected disks", disableTitle:"Disable selected",
    enableText:"Mount these disks and enable automatic mounting.", disableText:"Unmount these volumes and disable automatic mounting. Empty mount directories are removed; existing contents and disk data are retained.",
    working:"Processing…", success:"Success", failed:"Failed", noName:"Not configured", adminPassword:"Re-enter your DSM administrator password",
    noDisks:"No eligible HM-SMR disks found."
  }
};
const $ = id => document.getElementById(id);
let lang="zh-CN", session=null, disks=[], selected=new Set(), pending=null, busy=false;
try { lang=localStorage.getItem("hc620-language") || lang; } catch {}
if (!messages[lang]) lang="zh-CN";
const t=key=>messages[lang][key] || key;
const nativeDSM=document.documentElement.dataset?.preview==="true" || location.pathname.includes("/3rdparty/");
const apiURL=path=>nativeDSM ? "api.cgi?path="+encodeURIComponent("/api/"+path) : "/api/"+path;
let dsmTokenPromise;
function dsmToken() {
  if (!dsmTokenPromise) {
    dsmTokenPromise=fetch("/webapi/entry.cgi?api=SYNO.API.Auth&version=6&method=token",{cache:"no-store"})
      .then(r=>r.json()).then(data=>{
        const token=data.data?.synotoken || data.data?.SynoToken;
        if (!data.success || !token) throw Error("无法获取 DSM 会话令牌 / DSM session token unavailable");
        return token;
      }).catch(e=>{dsmTokenPromise=null;throw e;});
  }
  return dsmTokenPromise;
}
const diskLabel=d=>d.serial || d.wwid;
function el(tag,text,cls) {
  const node=document.createElement(tag);
  if (text!==undefined) node.textContent=text;
  if (cls) node.className=cls;
  return node;
}
function translate() {
  document.documentElement.lang=lang;
  document.querySelectorAll("[data-text]").forEach(n=>{ n.textContent=t(n.dataset.text); });
  $("language").value=lang;
  renderService();
  $("copyright-text").textContent=`Copyright © ${new Date().getFullYear()} 地瓜真好吃. ${lang==="en"?"All rights reserved.":"版权所有"}`;
  $("enable").title=lang==="en"?"Enable automatic mounting for selected disks":"将勾选的硬盘开启自动挂载";
  $("disable").title=lang==="en"?"Disable automatic mounting for selected disks":"将勾选的硬盘关闭自动挂载";
  render();
}
function showError(message) {
  $("error").textContent=message || "";
  $("error").hidden=!message;
}
function signedOut() {
  resetCredentials(); dsmTokenPromise=null;
  session=null; grantUntil=0; $("logout").hidden=true;
}
async function responseData(response) {
  try { return await response.json(); }
  catch {
    const message=lang==="en"?"DSM returned a non-JSON response":"DSM 返回了非 JSON 响应";
    throw Object.assign(Error(message+" (HTTP "+response.status+")"),{status:response.status});
  }
}
async function api(path,body,headers={}) {
  if (nativeDSM) headers["X-SYNO-TOKEN"]=await dsmToken();
  if (body!==undefined) {
    headers["Content-Type"]="application/json";
    if (session) headers["X-CSRF-Token"]=session.csrf;
  }
  const response=await fetch(apiURL(path),{method:body===undefined?"GET":"POST",headers,
    body:body===undefined?undefined:JSON.stringify(body),credentials:"same-origin"});
  const data=await responseData(response);
  if (!response.ok) {
    if (response.status===401 && (path!=="authorize" || !data.reason)) {
      signedOut();
      throw Object.assign(Error(t("sessionLost")),{status:401,reason:"session_required"});
    }
    throw Object.assign(new Error(data.error || response.statusText),{status:response.status,reason:data.reason});
  }
  return data;
}
function signedIn(s) {
  grantUntil=Date.parse(s.grantExpires || "")-5000 || 0;
  session=s; $("service-user").value=s.user; $("logout").hidden=false;
  $("legacy-warning").hidden=!s.legacy;
  $("legacy-warning").textContent=lang==="en"
    ? "Legacy HC620 service is active. Disk changes are disabled until migration."
    : "旧版 HC620 服务仍存在。请完成迁移后再执行磁盘操作。";
  $("share-user").value=s.user;
}
async function waitJob(job) {
  busy=true; render(); toast(t(job.action==="format"?"formatting":"working"));
  try {
    while (!job.done) {
      await new Promise(resolve=>setTimeout(resolve,1000));
      job=await api("jobs/"+job.id);
    }
    await refresh();
    const failures=(job.results || []).filter(r=>r.error);
    if (!failures.length && job.action==="format") {
      $("format-status").textContent=t("formatted"); $("format-status").hidden=false;
    }
    if (failures.length) showError(failures.map(r=>r.id+": "+r.error).join("\n"));
  } finally {
    busy=false; toast(""); render();
  }
}
async function resumeJob() {
  try {
    const jobs=await api("jobs");
    const active=jobs.find(job=>!job.done);
    if (active) await waitJob(active);
  } catch(e) { showError(e.message); }
}
const needsFormat=d=>d.state==="available" && ["native","blank","foreign"].includes(d.layout);
const layoutName=d=>d.layout==="foreign" && d.filesystem ? d.filesystem : t(d.layout);
const selectable=d=>d.state!=="available" || !d.layout || d.layout==="dmz";
function actions() {
  $("remove-service").disabled=busy;
  $("logout").disabled=busy;
  const eligible=disks.filter(selectable), chosen=eligible.filter(d=>selected.has(d.wwid));
  $("selected").textContent=t("selected")(chosen.length);
  $("enable").disabled=busy || session?.legacy || !chosen.some(d=>d.state==="available");
  $("disable").disabled=busy || session?.legacy || !chosen.some(d=>d.state!=="available");
  $("all").checked=eligible.length>0 && chosen.length===eligible.length;
  $("all").indeterminate=chosen.length>0 && chosen.length<eligible.length;
  $("all").disabled=busy || eligible.length===0;
}
function render() {
  const rows=$("rows"); rows.replaceChildren();
  if (!disks.length) {
    const row=el("tr"), cell=el("td",t("noDisks"));
    cell.colSpan=5; row.append(cell); rows.append(row);
  }
  for (const d of disks) {
    const row=el("tr"); row.classList.toggle("selected",selected.has(d.wwid));
    const check=el("input"); check.type="checkbox"; check.checked=selected.has(d.wwid); check.disabled=busy || !selectable(d);
    check.setAttribute("aria-label",d.wwid);
    check.addEventListener("change",()=>{
      if (check.checked) selected.add(d.wwid); else selected.delete(d.wwid);
      row.classList.toggle("selected",check.checked); actions();
    });
    const choice=el("td"); choice.append(check);
    const device=el("td"); device.append(el("strong",diskLabel(d)),el("small",[d.model,d.dsm_id].filter(Boolean).join(" · ")));
    const identity=el("td"); identity.append(el("strong",d.bytes?(d.bytes/1e12).toFixed(2)+" TB":"—"),el("small",d.wwid,"mono"));
    const mount=el("td",d.name?"/volume1/"+d.name:t("noName"),"mono");
    const state=el("td");
    const preview=d.state==="available" && nativeDSM && (!serviceInfo?.installed || serviceInfo?.state!=="active" || serviceInfo.upgradeRequired);
    if (preview) {
      const button=el("button",t("inspect"),"secondary");
      button.disabled=busy || !!session?.legacy;
      button.title=t("inspectHint"); button.onclick=inspectFormat;
      state.append(button,el("small",t("pending")));
    } else if (needsFormat(d)) {
      const force=d.layout==="foreign";
      mount.textContent=layoutName(d);
      state.append(el("span",t(force?"unsupported":"needsFormat"),"badge attention"));
      if (d.serial && d.fingerprint) {
        const button=el("button",t(force?"forceFormat":"format"),"format-button");
        button.disabled=busy || !!session?.legacy;
        button.onclick=()=>ask("format",d);
        state.append(button);
      }
    } else if (d.state==="available" && d.layout==="unknown") {
      state.append(el("span",t("unknown"),"badge attention"));
    } else if (d.state==="available" && d.layout==="read_error") {
      const button=el("button",t("retry"),"secondary");
      button.disabled=busy; button.onclick=refresh;
      state.append(button,el("small",t("readError")));
    } else state.append(el("span",t(d.state),"badge "+d.state));
    row.append(choice,device,identity,mount,state); rows.append(row);
  }
  $("total").textContent=disks.length;
  for (const state of ["mounted","available","offline"]) $(state).textContent=disks.filter(d=>selectable(d) && d.state===state || state==="mounted" && d.state==="attention").length;
  actions();
}
// A DSM desktop session must stay in the browser. A preview cannot be used
// by the privileged worker, which performs its own checks before each write.
async function storageRead(api,method) {
  const response=await fetch("/webapi/entry.cgi",{
    method:"POST",cache:"no-store",credentials:"same-origin",redirect:"error",
    headers:{"X-SYNO-TOKEN":await dsmToken()},
    body:new URLSearchParams({api,method,version:"1"})
  });
  const result=await responseData(response);
  if (!response.ok || !result.success || !result.data) {
    throw Error(lang==="en"?"Could not verify DSM storage inventory.":"无法核对 DSM 存储清单。");
  }
  return result.data;
}
async function inventoryRequest(path,headers={}) {
  if (!nativeDSM || (serviceInfo?.state==="active" && !serviceInfo.upgradeRequired)) {
    return api(path,undefined,headers);
  }
  const preview={};
  try {
    preview.storage=await storageRead("SYNO.Storage.CGI.Storage","load_info");
  } catch {
    preview.disks=await storageRead("SYNO.Core.Storage.Disk","list");
    preview.pools=await storageRead("SYNO.Core.Storage.Pool","list");
  }
  preview.spare=await storageRead("SYNO.Storage.CGI.Spare","list");
  return api("preview/"+path,preview,headers);
}
// A desktop session is borrowed. Only DSM can sign the user in or out.
async function connectDesktop() {
  let current;
  try { current=await desktop("/desktop/session"); }
  catch(e) {
    if (![401,403].includes(e.status)) throw e;
    signedOut();
    throw Object.assign(Error(t("sessionLost")),{status:e.status});
  }
  if (session && (current.user!==session.user || current.csrf!==session.csrf)) {
    signedOut();
    throw Error(t("sessionLost"));
  }
  signedIn(current);
}
async function inspectFormat() {
  if (busy || session?.legacy) return;
  busy=true; render(); showError("");
  try {
    await connectDesktop();
    if (await serviceStatus() || await verifyCredentials(false)) await refresh();
  } catch(e) { showError(e.message); }
  finally { busy=false; render(); }
}
async function refresh() {
  $("format-status").hidden=true;
  $("refresh").disabled=true;
  try {
    showError("");
    for (let attempt=0;;attempt++) {
      try {
        if (nativeDSM) {
          if (!session) await connectDesktop();
          await serviceStatus();
        }
        disks=await inventoryRequest("disks");
        break;
      } catch(e) {
        if (!nativeDSM || ![401,403].includes(e.status)) throw e;
        signedOut();
        if (attempt) throw Error(t("sessionLost"));
      }
    }
    selected.clear(); render();
  } catch (e) { disks=[]; selected.clear(); render(); showError(e.message); }
  finally { $("refresh").disabled=false; }
}
$("logout").addEventListener("click",async()=>{
  try { if (session) await api("logout",{}); }
  catch(e) { showError(e.message); }
  finally {
    signedOut(); serviceInfo=null; disks=[]; selected.clear(); renderService(); render();
  }
});
$("refresh").addEventListener("click",refresh);
$("all").addEventListener("change",e=>{
  selected.clear(); if (e.target.checked) disks.filter(selectable).forEach(d=>selected.add(d.wwid)); render();
});
function nextName(base,used) {
  let name=base, i=1;
  while (used.has(name.toLowerCase())) name=base+"-"+i++;
  used.add(name.toLowerCase());
  return name;
}
async function ask(action,disk) {
  const format=action==="format";
  if (format && (!disk || !needsFormat(disk) || !disk.fingerprint || !disk.serial || session?.legacy)) return;
  const targets=format?[disk]:disks.filter(d=>selectable(d) && selected.has(d.wwid) && (action==="enable"?d.state==="available":d.state!=="available"));
  if (!targets.length) return;
  if (busy) return;
  let suggestions={};
  if (action==="enable") {
    busy=true; $("refresh").disabled=true; showError(""); render(); toast(lang==="en"?"Reading volume labels…":"正在读取卷标…");
    try {
      const headers={"X-HC620-Selection":targets.map(d=>d.wwid).join(",")};
      suggestions=await inventoryRequest("names",headers);
    } catch(e) {
      if (e.status===401 || e.status===403) {showError(e.message);return;}
    } finally {busy=false; $("refresh").disabled=false; render(); toast("");}
  }
  const force=format && disk.layout==="foreign";
  pending={action,targets,force};
  $("dialog-title").textContent=t(force?"forceFormat":format?"format":action==="enable"?"enableTitle":"disableTitle");
  $("dialog-text").textContent=force?t("forceWarning")(layoutName(disk)):t(format?"formatText":action==="enable"?"enableText":"disableText");
  $("force-label").hidden=!force;
  $("force-confirm").checked=false;
  $("format-label").hidden=!format;
  $("format-serial").value="";
  $("accept").disabled=format;
  $("accept").textContent=t(format?"erase":"confirm");
  $("accept").classList.toggle("erase",format);
  if (format) $("format-prompt").textContent=t("formatPrompt")(disk.serial);
  $("targets").replaceChildren(...targets.map(d=>el("li",[diskLabel(d),d.wwid,...(format?[d.model,d.bytes?(d.bytes/1e12).toFixed(2)+" TB":"",layoutName(d)]:[])].filter(Boolean).join(" · "))));
  const fields=$("name-fields");
  fields.replaceChildren();
  $("targets").hidden=action==="enable";
  $("share-label").hidden=action!=="enable";
  if (action==="enable") {
    const table=el("table"), head=table.createTHead().insertRow(), body=table.createTBody();
    for (const title of lang==="en"?["Serial","Capacity","Mount directory name"]:["序列号","容量","挂载目录名"]) head.append(el("th",title));
    const used=new Set(disks.filter(d=>d.name).map(d=>d.name.toLowerCase()));
    for (const d of targets) {
      const row=body.insertRow(), input=el("input");
      const suggestion=suggestions[d.wwid];
      input.value=nextName(suggestion?.name || "HC620",used);
      input.dataset.wwid=d.wwid;
      input.required=true;
      input.setAttribute("aria-label",diskLabel(d)+" "+t("mount"));
      row.insertCell().textContent=diskLabel(d);
      row.insertCell().textContent=d.bytes?(d.bytes/1e12).toFixed(2)+" TB":"—";
      const cell=row.insertCell();
      cell.append(input);
      if (!suggestion?.readable) cell.append(el("small",lang==="en"?"Label unavailable. Check the suggested name.":"暂时无法读取卷标，请核对默认名称。"));
      else if (suggestion.label && input.value!==suggestion.label) cell.append(el("small","Label · "+suggestion.label));
    }
    fields.append(table);
  }
  $("confirm").showModal();
}
$("enable").addEventListener("click",()=>ask("enable"));
$("disable").addEventListener("click",()=>ask("disable"));
$("cancel").addEventListener("click",()=>$("confirm").close());
$("confirm").addEventListener("close",()=>{ pending=null; });
function formatConfirmed() {
  return pending?.action==="format" && pending.targets.length===1 &&
    $("format-serial").value===pending.targets[0].serial && (!pending.force || $("force-confirm").checked);
}
$("force-confirm").onchange=$("format-serial").oninput=()=>{
  if (pending?.action==="format") $("accept").disabled=!formatConfirmed();
};
$("accept").addEventListener("click",async()=>{
  if (!pending || busy) return;
  const {action,targets,force}=pending, user=$("share-user").value.trim();
  const serial=$("format-serial").value;
  if (action==="format" && !formatConfirmed()) return;
  const names=Object.fromEntries([...$("name-fields").querySelectorAll("input")].map(n=>[n.dataset.wwid,n.value.trim()]));
  const used=new Set(disks.filter(d=>d.name).map(d=>d.name.toLowerCase()));
  for (const input of $("name-fields").querySelectorAll("input")) {
    const name=names[input.dataset.wwid], key=name.toLowerCase();
    if (!name || used.has(key) || [".",".."].includes(name) || /[\\/\x00-\x1f\x7f]/.test(name) || new TextEncoder().encode(name).length>200) {
      $("dialog-text").textContent=lang==="en"?"Enter a valid, unique directory name for each disk.":"请为每块硬盘填写有效且不重复的挂载目录名。";
      input.focus(); return;
    }
    used.add(key);
  }
  $("confirm").close();
  busy=true; render(); showError(""); toast(t("working"));
  try {
    if (nativeDSM) await connectDesktop();
    const running=!nativeDSM || await serviceStatus();
    if (!running || !session || !cachedCredentials() || Date.now()>=grantUntil) {
      if (!await verifyCredentials(running)) return;
    }
    const job=await api("operations",action==="format"
      ? {action,ids:[targets[0].wwid],serial,fingerprint:targets[0].fingerprint,...(force?{force:true}:{})}
      : {action,ids:targets.map(d=>d.wwid),user:user||session.user,names});
    await waitJob(job);
  } catch(e) { grantUntil=0; showError(e.message); }
  finally { busy=false; toast(""); render(); }
});
$("language").addEventListener("change",e=>{
  lang=e.target.value; try { localStorage.setItem("hc620-language",lang); } catch {} translate();
});
let serviceInfo=null, grantUntil=0;
function toast(message) {
  $("toast").textContent=message; $("toast").hidden=!message;
}
async function desktop(path,body) {
  const headers={};
  const options={cache:"no-store",headers};
  try { headers["X-SYNO-TOKEN"]=await dsmToken(); } catch { /* Some DSM versions accept the session cookie alone. */ }
  if (body) {
    options.method="POST";
    headers["Content-Type"]="application/json";
    headers["X-Setup-Token"]=serviceInfo.token;
    options.body=JSON.stringify(body);
  }
  const response=await fetch("api.cgi?path="+encodeURIComponent(path),options);
  const data=await responseData(response);
  if (!response.ok) throw Object.assign(Error(data.error || response.statusText),{status:response.status,reason:data.reason});
  return data;
}
function renderService() {
  const state=serviceInfo?.state;
  const color=state==="active"?"green":state==="paused"?"amber":state==="failed"?"failed":"neutral";
  $("service-dot").className="dot "+color;
  if (!serviceInfo) {
    $("service-state").textContent="—";
    $("remove-service").hidden=true;
  }
  if (serviceInfo) {
    $("remove-service").hidden=!(serviceInfo.cleanupNeeded || serviceInfo.installed);
    if (serviceInfo.installed && $("removal-status").textContent===t("removed")) $("removal-status").textContent="";
    const running=serviceInfo.state==="active";
    $("service-state").textContent=!serviceInfo.installed?t("serviceMissing"):running?t("serviceRunning"):serviceInfo.state==="paused"?t("servicePaused"):serviceInfo.state==="inactive"?t("serviceStopped"):t("serviceOther")+" · "+serviceInfo.state;
  }
}
async function serviceStatus() {
  serviceInfo=await desktop("/service/status");
  renderService();
  return serviceInfo.state==="active" && !serviceInfo.upgradeRequired;
}
// Only SSH-backed authorization and service requests receive credentials.
let saved=null, expiryTimer=null;
const twoStepUsers=new Set();
function deadline(duration) {
  return duration==="five"?Date.now()+300000:0;
}
function forgetPassword() {
  if (expiryTimer!==null) clearTimeout(expiryTimer);
  expiryTimer=null;
  if (saved) saved.Password="";
  saved=null;
  $("service-password").value="";
  grantUntil=0;
}
function resetCredentials() {
  forgetPassword(); twoStepUsers.clear();
  $("service-user").value=$("service-otp").value="";
}
if (typeof window!=="undefined") window.addEventListener("pagehide",resetCredentials);
function cachedCredentials() {
  if (saved && (Date.now()>=saved.until || (session && saved.User!==session.user))) forgetPassword();
  return saved;
}
function remember(entry) {
  if (entry===saved) return;
  forgetPassword();
  if (entry.until<=Date.now()) return;
  saved=entry;
  expiryTimer=setTimeout(forgetPassword,entry.until-Date.now());

}
async function verifyCredentials(running) {
  let entry=cachedCredentials(), message="";
  let ask=!entry || twoStepUsers.has(entry.User) || serviceInfo?.upgradeRequired;
  for (;;) {
    let code="";
    if (ask) {
      const result=await credentials(running,message,entry);
      if (!result) return false;
      entry=result.entry; code=result.code;
      if (code) twoStepUsers.add(entry.User);
    }
    if (!session || entry.User!==session.user) throw Error(t("sessionLost"));
    try {
      if (!running) {
        const start=serviceInfo.installed && !serviceInfo.upgradeRequired;
        const body={User:entry.User,Password:entry.Password,OTP:code};
        await desktop(start?"/service/control":"/setup",start?{...body,Action:"start"}:{...body,Confirm:true});
        code="";
        for (let i=0;i<20 && !await serviceStatus() && !serviceInfo.upgradeRequired;i++) await new Promise(resolve=>setTimeout(resolve,500));
        if (serviceInfo.state!=="active") throw Error(t("serviceStopped"));
        if (serviceInfo.upgradeRequired) {
          if (!start) throw Error(t("upgrade"));
          ask=true; message=""; continue;
        }
        running=true;
      }
      if (!code && twoStepUsers.has(entry.User)) { ask=true; message=""; continue; }
      const result=await api("authorize",{Password:entry.Password,OTP:code});
      remember(entry);
      grantUntil=saved?Math.min(Date.parse(result.expires)-5000,saved.until):0;
      return true;
    } catch(e) {
      if (e.status!==401) throw e;
      ask=true;
      if (e.reason==="otp_required" || e.reason==="otp_invalid") {
        twoStepUsers.add(entry.User);
        message=e.reason==="otp_invalid"?t("badOTP"):"";
      } else if (e.reason==="ssh_auth_failed") {
        forgetPassword(); entry=null; message=t("sshFailed");
      } else {
        signedOut(); throw Error(t("sessionLost"));
      }
    }
  }
}
function credentials(running,error,entry,purpose) {
  const dialog=$("service-dialog");
  const upgrade=!running && serviceInfo.upgradeRequired;
  $("service-title").textContent=running?t("login"):upgrade?t("upgrade"):serviceInfo.installed?t("serviceStart"):t("serviceSetup");
  $("auth-hint").textContent=running?t("loginHint"):upgrade?t("upgradeHint"):t("serviceAuth");
  $("service-auth-error").textContent=error;
  if (purpose) {
    $("service-title").textContent=t(purpose);
    $("auth-hint").textContent=t("serviceAuth");
  }
  const user=$("service-user"), password=$("service-password"), otp=$("service-otp");
  user.value=session.user;
  user.readOnly=true;
  password.value=entry?.Password || "";
  otp.value="";
  const duration=entry?.duration || "five";
  for (const option of ["once","five"]) $("save-"+option).checked=duration===option;
  const hint=$("auth-hint").textContent;
  otp.required=twoStepUsers.has(user.value);
  if (otp.required) $("auth-hint").textContent=hint+" "+t("otpHint");
  return new Promise(resolve=>{
    let result=null;
    $("service-form").onsubmit=e=>{
      e.preventDefault();
      const choice=$("save-once").checked?"once":"five";
      const same=entry && entry.User===user.value.trim() && entry.Password===password.value && entry.duration===choice;
      result={entry:same?entry:{User:user.value.trim(),Password:password.value,duration:choice,until:deadline(choice)},code:otp.value.trim()};
      if (!same) forgetPassword();
      dialog.close();
    };
    dialog.onclose=()=>{
      $("service-password").value=$("service-otp").value="";
      $("service-form").onsubmit=null;
      dialog.onclose=null;
      resolve(result);
    };
    dialog.showModal();
    if (password.value && otp.required) otp.focus();
    else if ($("service-user").value) $("service-password").focus();
    else $("service-user").focus();
  });
}
$("service-cancel").onclick=()=>$("service-dialog").close();
function reviewRemoval(volumes) {
  const dialog=$("removal-dialog");
  $("removal-volumes").replaceChildren(...volumes.map(d=>el("li",
    [d.serial || d.wwid,d.bytes?(d.bytes/1e12).toFixed(2)+" TB":"","/volume1/"+d.name].filter(Boolean).join(" · "))));
  $("removal-count").textContent=t("removeCount")(volumes.length);
  return new Promise(resolve=>{
    let confirmed=false;
    $("removal-cancel").onclick=()=>dialog.close();
    $("removal-confirm").onclick=()=>{ confirmed=true; dialog.close(); };
    dialog.onclose=()=>{ dialog.onclose=null; resolve(confirmed); };
    dialog.showModal();
    $("removal-cancel").focus();
  });
}
$("remove-service").onclick=async()=>{
  if (busy || !serviceInfo) return;
  busy=true; render();
  const status=$("removal-status");
  status.textContent="";
  let entry=cachedCredentials();
  async function request(revision) {
    let ask=!entry || twoStepUsers.has(entry.User), message="";
    await connectDesktop();
    await serviceStatus();
    for (;;) {
      let code="";
      if (ask) {
        const result=await credentials(true,message,entry,revision?"removeService":"removePreview");
        if (!result) return null;
        entry=result.entry; code=result.code;
        if (code) twoStepUsers.add(entry.User);
      }
      toast(t(revision?"removing":"removePreview"));
      try {
        const action=revision?{Action:"remove",Confirm:true,Revision:revision}:{Action:"preview-removal"};
        const data=await desktop("/service/control",{...action,User:entry.User,Password:entry.Password,OTP:code});
        remember(entry);
        return data;
      } catch(e) {
        if (e.status!==401) throw e;
        ask=true;
        if (e.reason==="session_required" || e.message==="DSM administrator login required") {
          signedOut(); throw Error(t("sessionLost"));
        }
        if (["otp_required","otp_invalid"].includes(e.reason)) {
          twoStepUsers.add(entry.User);
          message=e.reason==="otp_invalid"?t("badOTP"):"";
        } else {
          if (e.reason!=="ssh_auth_failed" && !e.message.includes("SSH")) throw e;
          forgetPassword(); entry=null; message=t("sshFailed");
        }
      } finally { toast(""); }
    }
  }
  try {
    const plan=await request();
    if (!plan || !plan.revision || !await reviewRemoval(plan.volumes)) return;
    if (entry.duration!=="once") entry=cachedCredentials();
    const result=await request(plan.revision);
    if (!result?.ok) return;
    resetCredentials();
    status.textContent=t("removed");
    $("remove-service").hidden=true;
    await refresh();
  } catch(e) {
    status.textContent=t("removeFailed")+" "+e.message;
    await refresh();
  } finally { entry=null; busy=false; render(); }
};
async function startApplication() {
  translate();
  if (!nativeDSM) {
    try { signedIn(await api("session")); } catch { signedOut(); }
  }
  await refresh();
  if (session && (!nativeDSM || serviceInfo?.state==="active")) await resumeJob();
}
return startApplication().catch(e=>showError(e.message));
})();
