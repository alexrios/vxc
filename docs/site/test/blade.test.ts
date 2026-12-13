import { describe, expect, test } from "bun:test";
import { bladeStroke, stripBounds } from "../app/lib/blade";
import { paperBands } from "../app/lib/paper-fall";

describe("the blade during a poke", () => {
  const band = { left: 0, right: 500, center: 20, radius: 6 };

  test("stops at the actual tip, even partway through a word", () => {
    const edge = { a: 0.2, b: 0.01, e: 500, f: 20 };
    const cut = bladeStroke(edge, -300, 300, band, 4);
    expect(cut?.length).toBeCloseTo(60);
    expect(cut?.path.startsWith("M440 15l")).toBe(true);
    expect(bladeStroke(edge, 0, 300, band, 4)).toBeNull();
  });

  test("clips the rising and falling edges to the lettering, clear of the mascot above it", () => {
    const edge = { a: 1, b: 0.05, e: 0, f: 10 };
    expect(bladeStroke(edge, 0, 800, band, 3)?.length).toBe(240);
    expect(bladeStroke({ ...edge, b: -0.05, f: 30 }, 0, 800, band, 3)?.length).toBe(240);
    expect(bladeStroke({ ...edge, f: -40 }, 0, 800, band, 3)).toBeNull();
    expect(bladeStroke({ ...edge, f: 40 }, 0, 800, band, 3)).toBeNull();
  });

  test("does not mark an untouched line or continue beyond the crown", () => {
    const edge = { a: 1, b: 0.01, e: 40, f: 20 };
    expect(bladeStroke(edge, -100, 100, band, 4)?.length).toBe(140);
    expect(bladeStroke(edge, -100, 100, { ...band, center: 80 }, 4)).toBeNull();
  });
});

describe("stacked cuts", () => {
  const cuts = [{ x: -100, y: 0 }, { x: -100, y: -28 }, { x: -100, y: -56 }, { x: 210, y: -85 }];

  test("each new blade starts at the same tip where the strip underneath stops", () => {
    for (const [index, cut] of cuts.entries()) {
      const strip = stripBounds(cuts, index);
      if (index > 0) {
        const lower = stripBounds(cuts, index - 1);
        expect(strip.from).toEqual(cut.x);
        expect(lower.until).toEqual(cut.x);
        expect(lower.ceiling).toEqual(cut.y);
        expect(strip.floor!).toBeCloseTo(cut.y + strip.lift - lower.lift);
      }
    }
    expect(stripBounds(cuts, 3).until).toBeUndefined();
  });
});

describe("paper strips", () => {
  test("drops one continuous piece below each blade", () => {
    expect(paperBands([200, 172, 144, 115], 950)).toEqual([
      { top: 200, bottom: 950 },
      { top: 172, bottom: 200 },
      { top: 144, bottom: 172 },
      { top: 115, bottom: 144 },
    ]);
  });

  test("merges cuts above the viewport and omits empty pieces", () => {
    expect(paperBands([980, 20, -8, -36], 950)).toEqual([{ top: 20, bottom: 950 }, { top: 0, bottom: 20 }]);
  });
});
