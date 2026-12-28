// Opt-in regression for a DSM test NAS with a desktop shortcut. Requires
// Google Chrome and Playwright. Supply the test account password on stdin.
// No installation, service control, authorization or disk changes.
const assert = require("node:assert/strict");
const fs = require("node:fs");
const {chromium} = require("playwright");
const {DSM_URL, DSM_USER, DSM_CERT_SPKI} = process.env;
const build = Number(process.env.DSM_SPK_BUILD || process.env.DSM_SPK_RELEASE);

async function test() {
  assert(DSM_URL && DSM_USER && Number.isInteger(build) && build > 0, "Set DSM_URL, DSM_USER and DSM_SPK_BUILD");
  const origin = new URL(DSM_URL).origin;
  assert(origin.startsWith("https://"), "Use the HTTPS desktop");
  const password = fs.readFileSync(0, "utf8").replace(/\r?\n$/, "");
  assert(password, "Supply a password on stdin");
  const args = DSM_CERT_SPKI ? ["--ignore-certificate-errors-spki-list="+DSM_CERT_SPKI] : [];
  const browser = await chromium.launch({channel:"chrome", args});
  try {
    const context = await browser.newContext({viewport:{width:1440,height:940}});
    context.setDefaultTimeout(15000);
    const page = await context.newPage();
    const icon = page.getByText("瓜盘桥接器", {exact:true}).first();
    const desktopID = async () => (await context.cookies(origin)).find(c=>c.name==="id")?.value;
    await page.goto(origin);
    assert.equal(new URL(page.url()).origin, origin);
    const name = page.locator("input[name=username]:visible").first();
    await name.fill(DSM_USER);
    await name.press("Enter");
    const pass = page.locator("input[type=password]:visible").first();
    await pass.waitFor();
    assert.equal(new URL(page.url()).origin, origin);
    await pass.fill(password);
    await pass.press("Enter");
    await icon.waitFor();
    const id = await desktopID();
    assert(id, "Missing DSM desktop cookie");
    let logout = false;
    context.on("request", req=>{
      const url = new URL(req.url());
      if (!url.pathname.startsWith("/webapi/")) return;
      const form = new URLSearchParams(req.postData() || url.search);
      if (form.get("api")==="SYNO.API.Auth" && form.get("method")==="logout") logout=true;
    });
    const verify = async () => {
      assert(!logout && id===await desktopID(), "DSM session changed");
      assert(await icon.isVisible(), "Lost the DSM desktop");
    };
    async function open() {
      const popup = page.waitForEvent("popup");
      await icon.dblclick();
      const app = await popup;
      await app.waitForURL(origin+"/webman/3rdparty/HC620Manager/index.html?v="+build);
      await app.waitForFunction(()=>document.querySelector("#refresh")?.disabled===false &&
        document.querySelector("#total")?.textContent && document.querySelector("#service-state")?.textContent!=="—");
      assert.equal(await app.locator("#error").innerText(),"");
      assert.equal(await app.locator("script[src*='manager']").getAttribute("src"),"hc620-manager.js?v="+build);
      return app;
    }
    const app = await open();
    async function read(path, action) {
      const response = app.waitForResponse(r=>{
        const route = new URL(r.url()).searchParams.get("path");
        return route==="/api/"+path || route==="/api/preview/"+path;
      });
      await action();
      const res = await response;
      assert.equal(res.status(),200);
      return res.json();
    }
    for(let i=0;i<3;i++) {
      const disks = await read("disks",()=>app.locator("#refresh").click());
      assert(Array.isArray(disks));
      await app.waitForFunction(n=>!document.querySelector("#refresh").disabled &&
        document.querySelector("#rows").children.length===n,disks.length);
      if (i===0) console.log("Chrome",browser.version(),"r"+build,"disks",disks.length);
    }
    await app.locator("#all").check();
    if (await app.locator("#enable").isEnabled()) {
      await read("names",()=>app.locator("#enable").click());
      await app.locator("#cancel").click();
      console.log("Name preview passed");
    }
    await page.bringToFront();
    // A valid initial response alone misses DSM's subsequent forced logout.
    for(let i=0;i<2;i++) {
      const poll = await page.waitForResponse(r=>{
        const url=new URL(r.url());
        if(!url.pathname.startsWith("/webapi/"))return false;
        const params=new URLSearchParams(r.request().postData() || url.search);
        return params.get("api")==="SYNO.Entry.Request" && params.get("method")==="request";
      },{timeout:45000});
      assert((await poll.json()).success, "DSM poll failed");
      await verify();
      console.log("Desktop poll",i+1,"passed");
    }
    await app.bringToFront();
    await read("logout",()=>app.locator("#logout").click());
    await app.close();
    await page.bringToFront();
    await verify();
    await page.reload();
    await icon.waitFor();
    await verify();
    const reopened=await open();
    await reopened.close();
    await page.bringToFront();
    await verify();
    console.log("Application logout, desktop reload and reopen passed. Original DSM session intact.");
  } finally {
    await browser.close();
  }
}
test().catch(e=>{console.error(e.name,e.message.split("\n")[0]);process.exitCode=1});
