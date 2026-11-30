// Bumped each time the shell hears that a scan read something new (and on
// its slow safety poll), so a view showing cached data can read it again
// without a timer of its own.
export const fresh = $state({ rev: 0 });
