import { service } from "./rpc";
import type { ModelChoice } from "../models";

const M = service("ModelService");

/** The model an agent starts with in a directory, the file that says so
 *  ("" for both when it is the CLI's own), and the models to offer. */
export interface ModelChoices {
  current: { model: string; source: string }; models: ModelChoice[] | null;
  /** Why the agent's own model list could not be read; the models it used are still offered. */
  catalogError?: string;
}
export const modelChoices = (agent: string, dir: string): Promise<ModelChoices> => M("Choices", agent, dir);

export type GoophyHealth = "" | "ready" | "offline" | "login" | "denied" | "missing" | "timeout"
  | "upstream" | "invalid" | "unreachable" | "config" | "unconfigured" | "disabled" | "failed";
export const goophyHealth = (model: string): Promise<GoophyHealth> => M("GoophyHealth", model);
