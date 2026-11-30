#!/usr/bin/python3
"""GTK4/WebKit6 smoke check of the real sidebar fixture, using only mock RPC."""
import gi,json,sys,time
gi.require_version('Gtk','4.0')
gi.require_version('WebKit','6.0')
from gi.repository import Gtk,WebKit,GLib
Gtk.init()
window=Gtk.Window();window.set_default_size(1300,950)
view=WebKit.WebView();window.set_child(view)
loop=GLib.MainLoop();deadline=time.monotonic()+70
started=False;pending=False;result=None
script=r"""
(async()=>{
 const pause=ms=>new Promise(r=>setTimeout(r,ms));
 const button=name=>[...document.querySelectorAll('button')].find(b=>b.textContent.includes(name));
 const rows=[];
 try {
  for(const [id,name] of [['living','Living Spine'],['iris','Obsidian Iris'],['vault','Hive Vault'],['tidal','Tidal Glass'],['scale','Night Scale']]){
   button(name).click();await pause(220);
   const scene=document.querySelector('aside [data-living-scene]');
   const image=new Image();image.src=scene.querySelector('image').getAttribute('href');await image.decode();
   const work=[...document.querySelectorAll('aside .views button')].find(b=>b.textContent.includes('Work'));
   work.focus();work.click();await pause(120);
   const active=work.getAttribute('aria-current')==='page';
   const live=scene.dataset.live==='true';
   const opacity=getComputedStyle(scene.querySelector('.material')).opacity;
   document.documentElement.dataset.motion='reduce';await pause(80);
   const reduced=scene.querySelectorAll('.travel,.breath').length===0;
   delete document.documentElement.dataset.motion;
   button('Pause motion').click();await pause(80);
   const still=scene.dataset.live==='false'&&scene.querySelectorAll('.travel,.breath').length===0;
   button('Play motion').click();await pause(100);
   rows.push({id,decoded:image.naturalWidth,active,live,opacity,reduced,still});
   if(image.naturalWidth!==1024||!active||!live||!reduced||!still||Number(opacity)<=0)throw Error(JSON.stringify(rows));
  }
  window.nativeSidebarResult={ok:true,rows};
 }catch(error){window.nativeSidebarResult={ok:false,error:String(error),rows};}
})();
"""
def evaluate(code,callback):
 def done(obj,res):
  try:callback(obj.evaluate_javascript_finish(res).to_string())
  except Exception as error:
   print(json.dumps({'ok':False,'error':str(error)}),flush=True);loop.quit()
 view.evaluate_javascript(code,-1,None,None,None,done)
def finish(raw):
 global result
 hidden=json.loads(raw);result['hidden']=hidden
 result['engine']=f'WebKit {WebKit.get_major_version()}.{WebKit.get_minor_version()}.{WebKit.get_micro_version()}'
 result['ok']=result.get('ok',False) and hidden['hidden'] and hidden['animations']==0
 print(json.dumps(result),flush=True);loop.quit()
def check_hidden():
 evaluate("JSON.stringify({hidden:document.hidden,animations:document.querySelectorAll('aside .travel,aside .breath').length})",finish)
 return False
def tick():
 global pending,started,result
 if time.monotonic()>deadline:
  print(json.dumps({'ok':False,'error':'Native sidebar timeout'}),flush=True);loop.quit();return False
 if pending:return True
 pending=True
 def received(raw):
  global pending,started,result
  pending=False;state=json.loads(raw)
  if not started and state.get('ready'):
   started=True;evaluate(script+"; \"started\"",lambda _:None)
  elif state.get('result'):
   result=state['result']
   if not result.get('ok'):print(json.dumps(result),flush=True);loop.quit();return
   # Leave the actual window visible long enough for the runner's screenshot.
   GLib.timeout_add(1500,hide)
   GLib.source_remove(timer)
 evaluate("JSON.stringify({ready:!!document.querySelector('aside [data-live=true]'),result:window.nativeSidebarResult||null})",received)
 return True
def hide():
 window.set_visible(False);GLib.timeout_add(250,check_hidden);return False
view.load_uri(sys.argv[1]);window.present();timer=GLib.timeout_add(100,tick);loop.run();window.destroy()
sys.exit(0 if result and result.get('ok') else 1)
