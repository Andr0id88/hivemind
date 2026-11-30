// Run under an isolated HOME/net/PID namespace. Requires GTK4 Broadway and GI WebKit6.
import fs from 'node:fs/promises';import {spawn} from 'node:child_process';import {fileURLToPath} from 'node:url';import assert from 'node:assert/strict';import {createServer} from 'vite';
const {chromium}=await import(process.env.PLAYWRIGHT_MODULE||'playwright');const out=process.env.MOTION_REVIEW_DIR||'/tmp/hivemind-feedback-native';await fs.mkdir(out,{recursive:true});await fs.mkdir('/tmp/motion-runtime',{recursive:true,mode:0o700});
const server=await createServer({root:fileURLToPath(new URL('../',import.meta.url)),logLevel:'error',server:{host:'127.0.0.1',port:0}});await server.listen();
const env={...process.env,HOME:'/tmp/motion-home',XDG_RUNTIME_DIR:'/tmp/motion-runtime',XDG_CONFIG_HOME:'/tmp/motion-home/config',XDG_DATA_HOME:'/tmp/motion-home/data',XDG_CACHE_HOME:'/tmp/motion-home/cache',GDK_BACKEND:'broadway',BROADWAY_DISPLAY:':91',LIBGL_ALWAYS_SOFTWARE:'1'};delete env.DISPLAY;delete env.WAYLAND_DISPLAY;
const broadway=spawn('/usr/bin/gtk4-broadwayd',['--address=127.0.0.1','--port=18091',':91'],{env,stdio:['ignore','ignore','pipe']});let logs='';broadway.stderr.on('data',b=>logs+=b);
let browser,native;
try{
 for(let i=0;i<50;i++){try{await fetch('http://127.0.0.1:18091/');break;}catch{await new Promise(r=>setTimeout(r,100));}}
 browser=await chromium.launch({executablePath:process.env.BROWSER_BIN||'/usr/bin/microsoft-edge-stable',headless:true,args:['--no-sandbox']});const page=await browser.newPage({viewport:{width:1200,height:1100}});await page.goto('http://127.0.0.1:18091/');
 native=spawn('/usr/bin/python3',[fileURLToPath(new URL('./feedback-motion.native.py',import.meta.url)),`http://127.0.0.1:${server.httpServer.address().port}/scripts/fixtures/feedback-motion.html`],{env,stdio:['ignore','pipe','pipe']});let output='';native.stdout.on('data',b=>output+=b);native.stderr.on('data',b=>logs+=b);
 const done=new Promise(resolve=>native.once('exit',resolve));
 await page.waitForTimeout(3000);await page.screenshot({path:out+'/native-busy.png'});
 const code=await done;await fs.writeFile(out+'/native.log',logs);await fs.writeFile(out+'/native.json',output);assert.equal(code,0,logs);const result=JSON.parse(output.trim());assert(!result.error,output);assert.equal(result.phases.length,5);assert(result.phases.every(p=>p.frames.count>100));assert.equal(result.hidden.hidden,true);assert.equal(result.hidden.animations,0);console.log(JSON.stringify(result));
}finally{native?.kill();broadway.kill();await browser?.close();await server.close();}
