// Connected workers retain a quiet standby display. Only busy workers get
// full-speed rain and activity signals; permission keeps its amber warning.
export const busy = (state: string) => state === "working" || state === "pending";
export function screenMotion(state: string, enabled: boolean) {
  const speed = busy(state) ? 1 : state === "permission" ? .15 : .24;
  return { speed: enabled ? speed : 0, opacity: busy(state) ? 1 : state === "permission" ? .55 : .48 };
}
