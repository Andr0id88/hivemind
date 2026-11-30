import { service } from "./rpc";
const B = service("BrowserService");
export const openWebURL = (url: string): Promise<void> => B("OpenURL", url);
