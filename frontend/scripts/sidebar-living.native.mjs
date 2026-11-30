import fs from 'node:fs/promises';
import {spawn} from 'node:child_process';
import {fileURLToPath} from 'node:url';
import assert from 'node:assert/strict';
const {chromium}=await import(process.env.PLAYWRIGHT_MODULE||'playwright');
const out=process.env.SIDEBAR_REVIEW_DIR||'/tmp/hivemind-living-native';
await fs.mkdir(out,{recursive:true});
const home=await fs.mkdtemp('/tmp/sidebar-native-');await fs.mkdir(home+'/runtime',{mode:0o700});
const env={...process.env,HOME:home,XDG_RUNTIME_DIR:home+'/runtime',XDG_CONFIG_HOME:home+'/config',XDG_DATA_HOME:home+'/data',XDG_CACHE_HOME:home+'/cache',GDK_BACKEND:'broadway',BROADWAY_DISPLAY:':167',LIBGL_ALWAYS_SOFTWARE:'1',WEBKIT_DISABLE_DMABUF_RENDERER:'1'};
delete env.DISPLAY;delete env.WAYLAND_DISPLAY;delete env.TMUX;delete env.TMUX_PANE;
const broadway=spawn('/usr/bin/gtk4-broadwayd',['--address=127.0.0.1','--port=18167',':167'],{env,stdio:['ignore','ignore','pipe']});
let logs='',browser,native,timeout;
broadway.stderr.on('data',data=>logs+=data);
try {
 for(let i=0;i<50;i++){try{await fetch('http://127.0.0.1:18167/');break}catch{await new Promise(r=>setTimeout(r,100))}}
 assert.equal(broadway.exitCode,null,'dedicated Broadway display must start');
 browser=await chromium.launch({executablePath:process.env.BROWSER_BIN||'/usr/bin/microsoft-edge-stable',headless:true,args:['--no-sandbox'],env});
 const page=await browser.newPage({viewport:{width:1400,height:1050}});await page.goto('http://127.0.0.1:18167/');
 native=spawn('/usr/bin/python3',[fileURLToPath(new URL('./sidebar-living.native.py',import.meta.url)),process.env.CONCEPT_URL||'http://127.0.0.1:9258/scripts/fixtures/sidebar-concepts.html'],{env,stdio:['ignore','pipe','pipe']});
 let output='';native.stdout.on('data',data=>output+=data);native.stderr.on('data',data=>logs+=data);
 const done=new Promise((resolve,reject)=>{native.on('error',reject);native.once('exit',resolve)});
 timeout=setTimeout(()=>native.kill(),85000);
 await page.waitForTimeout(4500);await page.screenshot({path:out+'/native-sidebar.png'});
 const code=await done;
 await fs.writeFile(out+'/native.log',logs);await fs.writeFile(out+'/native.json',output);
 assert.equal(code,0,output+'\n'+logs);const result=JSON.parse(output.trim());assert(result.ok);console.log(JSON.stringify(result));
} finally {clearTimeout(timeout);native?.kill();broadway.kill();await browser?.close()}
