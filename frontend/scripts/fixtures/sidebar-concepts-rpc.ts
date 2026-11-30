// Used only by the local concept server. No backend transport or persistent writes.
const values:Record<string,unknown>={'sidebar.theme':'living','sidebar.width':180,'sidebar.mode':'pinned','sidebar.selection_effect':'wire','ui.scale':1,'ui.density':'roomy','ui.workspace_background':'live','ui.theme':'obsidian','ui.motion':'full'};
export function service(name:string){
 return async <T>(method:string,...args:unknown[]):Promise<T>=>{
  const key=name+'.'+method;
  let result:unknown;
  switch(key){
   case 'SettingsService.All':result={values:Object.fromEntries(Object.entries(values).map(([k,value])=>[k,{value,source:'ui'}])),problems:[],path:'/fixture/config.toml'};break;
   case 'SettingsService.Schema':result=[];break;
   case 'SettingsService.Set':values[String(args[0])]=args[1];break;
   case 'SettingsService.Focus':case 'SettingsService.Reset':break;
   case 'UpdateService.Status':result={version:'sidebar-preview',phase:'idle',newer:false,dev:true,canRestart:false,pendingRestart:false,targets:[],replaced:[]};break;
   case 'SessionsService.LiveDiscovery':result={error:'',observedAt:new Date().toISOString(),stale:false,limited:false};break;
   case 'InboxService.Get':case 'SessionsService.UnlinkedTerminals':result=[];break;
   case 'BoardService.Get':result={started:false,items:[],concurrency:1};break;
   case 'PreviewService.History':result={sets:[],problems:[]};break;
   case 'PreviewService.List':result=[];break;
   default:throw new Error('This sidebar study only previews navigation and appearance. '+key+' is not connected.');
  }
  return result as T;
 };
}
export const errText=(e:unknown)=>e instanceof Error?e.message:String(e);
