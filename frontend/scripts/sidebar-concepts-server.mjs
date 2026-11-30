import {createServer} from 'vite';
import fs from 'node:fs/promises';
import {fileURLToPath} from 'node:url';
const root=fileURLToPath(new URL('../',import.meta.url));
const mock=await fs.readFile(new URL('./fixtures/sidebar-concepts-rpc.ts',import.meta.url),'utf8');
const server=await createServer({root,plugins:[{name:'isolated-sidebar-rpc',enforce:'pre',load(id){if(id.endsWith('/src/lib/api/rpc.ts'))return mock;}}],server:{host:'127.0.0.1',port:Number(process.env.PORT||9258),strictPort:true,fs:{allow:[root]}}});
await server.listen();
console.log('Sidebar concepts: http://127.0.0.1:'+server.config.server.port+'/scripts/fixtures/sidebar-concepts.html');
for(const signal of ['SIGINT','SIGTERM'])process.on(signal,async()=>{await server.close();process.exit(0);});
