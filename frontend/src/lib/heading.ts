// Optical positions for the open letterforms. Every gap is measured from
// visible ink, so an I does not occupy the full cell of an M or W.
export const letters: Record<string, string> = {
    A: "M1 23 9 1h4l8 22M5 15h12", B: "M2 23V1h13l5 5-5 6H2m13 0 6 5-6 6H2",
    C: "M21 1H7L2 6v12l5 5h14", D: "M2 1h12l7 6v10l-7 6H2Z",
    E: "M21 1H2v22h19M2 12h15", F: "M21 1H2v22M2 12h15",
    G: "M21 1H7L2 6v12l5 5h14V12h-9", H: "M2 1v22M21 1v22M2 12h19",
    I: "M11 1v22", J: "M21 1v17l-5 5H7l-5-5v-4",
    K: "M2 1v22M21 1 2 14m7-5 12 14", L: "M2 1v22h19",
    M: "M2 23V1l10 12L22 1v22", N: "M2 23V1l19 22V1",
    O: "M7 1h9l5 5v12l-5 5H7l-5-5V6Z", P: "M2 23V1h14l5 5v4l-5 5H2",
    Q: "M7 1h9l5 5v12l-5 5H7l-5-5V6ZM14 16l9 9", R: "M2 23V1h14l5 5v4l-5 5H2m11 0 9 8",
    S: "M21 1H7L2 6v3l5 3h9l5 4v2l-5 5H2", T: "M1 1h22M12 1v22",
    U: "M2 1v17l5 5h9l5-5V1", V: "M1 1 10 23h3l9-22",
    W: "M1 1 5 23h3l4-12 4 12h3l4-22", X: "M2 1 21 23M21 1 2 23",
    Y: "M1 1 12 12 23 1M12 12v11", Z: "M2 1h19L2 23h19",
    "&": "M20 23 4 7V4l3-3h7l3 3v3L2 18v2l3 3h11l6-11",
    "-": "M3 12h17", "/": "M20 1 3 23",
  };
const bounds: Record<string, [number, number]> = {
  I: [11,11], A: [1,21], M: [2,22], Q: [2,23], R: [2,22], T: [1,23],
  V: [1,22], W: [1,23], Y: [1,23], "&": [2,22], "-": [3,20], "/": [3,20],
};
const tight = new Set(["AV", "VA", "AW", "WA", "AT", "TA", "AY", "YA", "LT", "LV", "LY"]);
export function headingLayout(text: string) {
  let cursor = 0, end = 0, previous = "";
  const glyphs: { d: string; x: number; left: number; right: number; char: string }[] = [];
  for (const char of text.trim().toUpperCase()) {
    if (char === " ") { cursor += 10; previous = ""; continue; }
    if (!letters[char]) return null; // normal text is safer than missing glyphs
    const [left, right] = bounds[char] ?? [2,21];
    if (tight.has(previous + char)) cursor -= 2;
    const x = cursor - left;
    glyphs.push({ d: letters[char], x, left: x + left, right: x + right, char });
    end = cursor + right - left;
    cursor = end + 6;
    previous = char;
  }
  return glyphs.length ? { glyphs, width: end } : null;
}
