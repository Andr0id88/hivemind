// The overview, a panel visit and a retry can request the same data in
// parallel. Each resource keeps its latest result, including a failed read.
export function latestReads(errors: Record<string, string>, describe: (error: unknown) => string) {
  const current = new Map<string, symbol>();
  return async function read<T>(key: string, fetch: () => Promise<T>, accept: (data: T) => void) {
    const token = Symbol(key);
    current.set(key, token);
    try {
      const data = await fetch();
      if (current.get(key) !== token) return;
      accept(data);
      delete errors[key];
    } catch (error) {
      if (current.get(key) === token) errors[key] = describe(error);
    }
  };
}
