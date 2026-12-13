import { describe, expect, test } from "bun:test";
import { readFileSync, readdirSync } from "node:fs";
import { join } from "node:path";

const app = join(import.meta.dir, "../app");

type Source = { name: string; text: string };

const sources: Source[] = readdirSync(app, { recursive: true, encoding: "utf8" })
  .filter((name) => /\.tsx?$/.test(name))
  .map((name) => ({ name, text: readFileSync(join(app, name), "utf8") }));

const REMAINING: Record<string, { effects: number; why: string }> = {
  "components/motion.tsx": { effects: 3, why: "document listeners and an observer that live as long as the page" },
  "components/christmas-slot.tsx": { effects: 1, why: "reads the theme set by the platform script before downloading the seasonal artwork" },
  "components/christmas-train.tsx": { effects: 1, why: "an intersection observer pauses the entire scene outside the viewport" },
  "components/footer-wordmark.tsx": { effects: 1, why: "an observer that draws the wordmark when it is first seen" },
  "components/mark.tsx": { effects: 1, why: "an observer that draws the block when it is first seen" },
  "components/tooltip.tsx": { effects: 1, why: "a document Escape listener while a tip is open" },
  "components/select.tsx": { effects: 2, why: "a document pointer listener while the list is open, and the scroll of the active option into view" },
  "components/tool-stack.tsx": { effects: 1, why: "an observer that reveals each card when it is first seen" },
  "components/pet.tsx": { effects: 3, why: "window and document listeners that measure the brims, and the one that announces where the brim cuts the headline" },
  "components/playground/playground.tsx": { effects: 3, why: "reads the URL fragment the server never sees, loads the WebAssembly engine, and writes the fragment after a pause" },
  "components/site-header.tsx": { effects: 1, why: "document listeners while the Tools menu is open" },
  "routes/docs.tsx": { effects: 1, why: "an idle preload of the other pages" },
  "lib/use-copy.ts": { effects: 1, why: "clears the feedback timer when the button goes away" },
};

const SETS_STATE_ONLY = /useEffect\(\(\) => (?:\{\s*)?set[A-Z]\w*\(/;

function violations(files: Source[]): string[] {
  const out: string[] = [];
  for (const file of files) {
    if (/useLayoutEffect/.test(file.text)) out.push(`${file.name}: useLayoutEffect; measure with CSS or in an event handler`);
    if (SETS_STATE_ONLY.test(file.text)) out.push(`${file.name}: an effect that only sets state; derive it, or use useSyncExternalStore`);
    const count = (file.text.match(/useEffect\(/g) ?? []).length;
    const allowed = REMAINING[file.name]?.effects ?? 0;
    if (count !== allowed) out.push(`${file.name}: ${count} useEffect, ${allowed} allowed; a new effect needs a reason in REMAINING`);
  }
  return out;
}

describe("the effects of the site", () => {
  test("are only the ones that talk to the outside of React, each with its reason", () => {
    expect(violations(sources)).toEqual([]);
  });

  test("have a reason for every file that keeps one", () => {
    for (const [name, entry] of Object.entries(REMAINING)) {
      expect(sources.some((file) => file.name === name)).toBe(true);
      expect(entry.why.length).toBeGreaterThan(10);
    }
  });

  test("are caught by the guard when one slips in", () => {
    const file = (text: string) => [{ name: "components/x.tsx", text }];
    expect(violations(file("useLayoutEffect(() => measure(), []);"))).toHaveLength(1);
    expect(violations(file("useEffect(() => setReady(true), []);"))).toHaveLength(2);
    expect(violations(file("useEffect(() => {\n  setOpen(false);\n}, [path]);"))).toHaveLength(2);
    expect(violations(file("useEffect(() => { document.title = x; }, [x]);"))).toHaveLength(1);
    expect(violations(file("const ready = useHydrated();"))).toEqual([]);
  });
});
