import type { BuildRevisionPlan } from './api/development';
// A reviewed, one-shot selection from Development settings. Closing/reopening
// the ordinary rebuild action never silently reuses a previous branch choice.
export const buildSelection = $state<{plan:BuildRevisionPlan|null}>({plan:null});
