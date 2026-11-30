import type {Window} from './api/overview';
import {dur} from './format.ts';

/** Reset metadata is independent of quota freshness; never infer a new window. */
export function agentReset(window:Window, now:number, retained=false):{text:string;at:string;iso:string} {
  const reset=Date.parse(window.resetsAt??'');
  if(!Number.isFinite(reset))return {text:'Reset time unavailable',at:'',iso:''};
  const delta=reset-now;
  const reported=retained||window.state!=='live';
  const noun=window.unlimited?'count reset':'reset';
  const text=delta<=0?`Reported ${noun} passed`:
    `${reported?`Reported ${noun}`:window.unlimited?'Counts reset':'Resets'} in ${delta<60000?'<1m':dur(delta)}`;
  // Always include the clock time, even when a weekly/monthly reset is far away.
  const at=new Date(reset).toLocaleString([], {month:'short',day:'numeric',hour:'2-digit',minute:'2-digit',hourCycle:'h23'});
  return {text,at,iso:window.resetsAt!};
}
