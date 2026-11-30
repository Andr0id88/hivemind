// The saved-prompt blank grammar, as internal/prompts/blanks.go has it:
// {{name}} or {{name=default}}; \{{x}} and ${{x}} are text. Both read
// internal/prompts/testdata/blanks.json in their tests.

export interface Blank { name: string; default: string }

const BLANK = /(\\|\$)?\{\{([^{}]*)\}\}/g;
const NAME = /^[A-Za-z0-9][A-Za-z0-9_ -]{0,39}$/;
const EDGE = " \t\r\n";

// A blank sits tight against its braces: {{ end }}, {{- if }} and
// {{ .Name }} are template code, and stay as written.
function parse(inner: string): Blank | null {
  if (!inner || EDGE.includes(inner[0]) || EDGE.includes(inner[inner.length - 1])) return null;
  const i = inner.indexOf("=");
  const name = (i < 0 ? inner : inner.slice(0, i)).trim();
  if (!NAME.test(name)) return null;
  return { name, default: i < 0 ? "" : inner.slice(i + 1).trim() };
}

export function blanks(text: string): Blank[] {
  const out: Blank[] = [];
  for (const m of text.matchAll(BLANK)) {
    if (m[1]) continue;
    const b = parse(m[2]);
    if (!b) continue;
    const had = out.find((x) => x.name === b.name);
    if (!had) out.push(b);
    else if (!had.default) had.default = b.default;
  }
  return out;
}

export function fill(text: string, values: Record<string, string>): { out: string; empty: string[] } {
  const defaults = new Map(blanks(text).map((b) => [b.name, b.default]));
  const empty: string[] = [];
  const out = text.replace(BLANK, (s, pre: string | undefined, inner: string) => {
    if (pre === "\\") return s.slice(1);
    if (pre === "$") return s;
    const b = parse(inner);
    if (!b) return s;
    const v = (values[b.name] ?? "").trim() || defaults.get(b.name) || "";
    if (!v && !empty.includes(b.name)) empty.push(b.name);
    return v;
  });
  return { out, empty };
}
