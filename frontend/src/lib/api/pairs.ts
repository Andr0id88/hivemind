import { service } from "./rpc";

const P = service("PairService");

/** The active pane, as the Agent menu acts on it. */
export interface Here { agent: string; session: string; dir: string; pane: string; tab: string }
export type Action = "opinion" | "review" | "pair";

export const openPartner = (action: Action, here: Here, partner: string, model: string): Promise<string> => P("Open", action, here, partner, model);
export const openCouncil = (here: Here): Promise<string> => P("Council", here);
export const handBack = (partnerPane: string): Promise<{ kind: string; id: string }> => P("HandBack", partnerPane);
export const isPartner = (pane: string): Promise<boolean> => P("IsPartner", pane);
