// Offline simulation. All requests stay inside this page.
(() => {
  const disks=Array.from({length:4},(_,i)=>({
    serial:"9QDEMO0"+i, model:"HSH721414ALE6M4", bytes:14000000000000,
    wwid:"naa.5000cca01234000"+i, state:"available", name:""
  }));
  const jobs=[];
  let active=["#uninstall","#format"].includes(location.hash);
  if(location.hash==="#format"){
    Object.assign(disks[2],{layout:"native",fingerprint:"a".repeat(64)});
    Object.assign(disks[3],{layout:"blank",fingerprint:"b".repeat(64)});
  }
  if (active) disks.slice(0,2).forEach((d,i)=>Object.assign(d,{name:"Archive-"+(i+1),state:i?"offline":"mounted"}));
  const session={user:"demo",csrf:"demo"};
  const response=data=>({ok:true,json:async()=>structuredClone(data)});
  window.fetch=async (url,options={})=>{
    const path=new URL(url,location.href).searchParams.get("path") || url;
    if (url==="/webapi/entry.cgi") return response({success:true,data:{disks:[],storagePools:[],hotSpares:[]}});
    const body=JSON.parse(options.body||"{}");
    if (path==="/desktop/identity") return response({user:"demo"});
    if (location.hash==="#otp" && path==="/api/authorize" && !body.OTP) {
      return {ok:false,status:401,json:async()=>({reason:"otp_required",error:"Demo OTP"})};
    }
    switch(path) {
      case "/health": return response({user:"demo"});
      case "/service/status": return response({installed:active,state:active?"active":"not-installed"});
      case "/api/preview/names": case "/api/names": {
        const names={}, used=new Set(disks.map(d=>d.name.toLowerCase()));
        for(const id of options.headers["X-HC620-Selection"].split(",")) {
          const label=disks.find(d=>d.wwid===id)?.label || (disks.findIndex(d=>d.wwid===id)<2?"Archive":"");
          const base=label || "HC620";
          let name=base, n=0;
          while (used.has(name.toLowerCase())) name=base+"-"+(++n);
          used.add(name.toLowerCase());
          names[id]={name,label,readable:true};
        }
        return response(names);
      }
      case "/api/preview/disks": case "/api/disks": return response(disks);
      case "/desktop/logs": case "/api/logs": case "/api/jobs": return response(jobs);
      case "/setup": case "/service/control":
        await new Promise(resolve=>setTimeout(resolve,600));
        if (body.Action==="preview-removal") return response({revision:"demo",volumes:disks.filter(d=>d.name)});
        if (body.Action==="remove" && body.Confirm && body.Revision==="demo") {
          active=false;
          disks.forEach(d=>Object.assign(d,{name:"",state:"available"}));
          return response({ok:true});
        }
        active=true; return response({});
      case "/desktop/session": case "/api/session": return response(session);
      case "/api/logout": return response({});
      case "/api/authorize": return response({expires:new Date(Date.now()+300000).toISOString()});
      case "/api/operations": {
        await new Promise(resolve=>setTimeout(resolve,700));
        const results=[];
        for (const [i,d] of disks.entries()) {
          if (!body.ids.includes(d.wwid)) continue;
          if (body.action==="format") {
            if (body.ids.length!==1 || d.serial!==body.serial || !d.fingerprint || d.fingerprint!==body.fingerprint) throw Error("Invalid format confirmation");
            Object.assign(d,{layout:"dmz",fingerprint:"",label:d.serial});
          }
          const enabled=body.action==="enable";
          d.state=enabled?"mounted":"available";
          d.name=enabled?(body.names[d.wwid] || "Archive-"+(i+1)):"";
          results.push({id:d.wwid});
        }
        const job={done:true,results,actor:"demo",action:body.action,started:new Date().toISOString()};
        jobs.unshift(job);
        return response(job);
      }
      default:
        if (url.startsWith("/webapi/")) return response({success:true,data:{synotoken:"demo"}});
        throw Error("Unsupported preview request");
    }
  };
  const dialog=document.getElementById("service-dialog");
  new MutationObserver(()=>{
    if (!dialog.open) return;
    document.getElementById("auth-hint").textContent=document.getElementById("service-otp").required?"模拟两步验证，请输入任意演示验证码。":"模拟授权，请勿输入真实密码。Demo credentials only.";
    document.getElementById("service-password").value="demo";
  }).observe(dialog,{attributes:true,attributeFilter:["open"]});
})();
