import {service} from './rpc';
import type {Pane} from './overview';
export interface TerminalSnapshot {text:string;columns:number;rows:number;capturedAt:string;unavailable?:string;busy?:boolean}
const sessions=service('SessionsService');
export const terminalSnapshot=(agent:string,session:string):Promise<TerminalSnapshot>=>sessions('TerminalSnapshot',agent,session);
export interface UnlinkedTerminal {id:string;agent:string;project:string;pane:Pane}
export const unlinkedTerminals=():Promise<UnlinkedTerminal[]|null>=>sessions('UnlinkedTerminals');
export const unlinkedTerminalSnapshot=(id:string):Promise<TerminalSnapshot>=>sessions('UnlinkedTerminalSnapshot',id);
export const jumpUnlinkedTerminal=(id:string):Promise<void>=>sessions('JumpUnlinkedTerminal',id);
