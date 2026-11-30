#!/usr/bin/python3
"""Real GTK4/WebKit6 fixture; no Hivemind services, files or CLI agents."""
import gi,json,os,sys,time
gi.require_version('Gtk','4.0');gi.require_version('WebKit','6.0')
from gi.repository import Gtk,WebKit,GLib
Gtk.init()
window=Gtk.Window();window.set_default_size(1100,1000)
view=WebKit.WebView();window.set_child(view)
loop=GLib.MainLoop();results=[];modes=iter(['off','calm','reduce','calm','off']);started=False;pending=False;finishing=False;baseline=0;begin=0;deadline=time.monotonic()+100
# Count only this native fixture and its WebKit descendants, never the display browser.
def cpu():
 rows={}
 for entry in os.listdir('/proc'):
  if not entry.isdigit():continue
  try:
   text=open('/proc/'+entry+'/stat').read();tail=text[text.rindex(')')+2:].split();rows[int(entry)]=(int(tail[1]),int(tail[11])+int(tail[12]))
  except (OSError,ValueError):pass
 children={os.getpid()};previous=set()
 while children!=previous:
  previous=set(children);children.update(pid for pid,(parent,_) in rows.items() if parent in children)
 return sum(rows.get(pid,(0,0))[1] for pid in children)/os.sysconf('SC_CLK_TCK')
def evaluate(script,callback):
 def done(obj,result):
  try: callback(obj.evaluate_javascript_finish(result).to_string())
  except Exception as e:
   print(json.dumps({'error':str(e)}),flush=True);loop.quit()
 view.evaluate_javascript(script,-1,None,None,None,done)
def next_phase():
 global baseline,begin,finishing
 try: mode=next(modes)
 except StopIteration:
  # Hidden-window cancellation: start visible work then hide this fixture window.
  finishing=True
  evaluate("window.motionFixture.motion('calm').then(()=>{document.documentElement.dataset.motion='full';window.motionFixture.run();}); 'started'",lambda _:GLib.timeout_add(60,verify_active));return
 baseline=cpu();begin=time.monotonic()
 evaluate("window.motionResult=null;window.startMotionBenchmark("+json.dumps(mode)+"); 'started'",lambda _:None)
def verify_active():
 evaluate("JSON.stringify({active:document.getAnimations().filter(a=>a.id==='hivemind-feedback-completion').length})",active_checked)
 return False
def active_checked(raw):
 if not json.loads(raw).get('active'):
  print(json.dumps({'error':'no active animation before hidden-window check'}),flush=True);loop.quit();return
 hide()
def hide():
 window.set_visible(False)
 GLib.timeout_add(200,check_hidden)
 return False
def check_hidden():
 evaluate("JSON.stringify({hidden:document.hidden,animations:document.getAnimations().filter(a=>a.id.startsWith('hivemind-feedback-')).length})",finish)
 return False
def finish(raw):
 print(json.dumps({'engine':f'WebKit {WebKit.get_major_version()}.{WebKit.get_minor_version()}.{WebKit.get_micro_version()}','phases':results,'hidden':json.loads(raw)}),flush=True);loop.quit()
def tick():
 global started,pending
 if time.monotonic()>deadline:print(json.dumps({'error':'native fixture timed out'}),flush=True);loop.quit();return False
 if pending or finishing:return True
 pending=True
 def got(raw):
  global started,pending
  pending=False;state=json.loads(raw)
  if not started and state.get('ready'):
   started=True;next_phase()
  elif state.get('result'):
   result=state['result'];elapsed=time.monotonic()-begin;result['nativeCPUSeconds']=round(cpu()-baseline,3);result['nativeCPUPercent']=round(100*(cpu()-baseline)/elapsed,2);results.append(result)
   evaluate('window.motionResult=null; "cleared"',lambda _:next_phase())
 evaluate('JSON.stringify({ready:!!window.motionFixture&&!!window.startMotionBenchmark,result:window.motionResult||null})',got)
 return True
view.load_uri(sys.argv[1]);window.present();GLib.timeout_add(100,tick);loop.run();window.destroy()
if not results:sys.exit(1)
