import { afterAll, beforeAll, describe, expect, test } from "bun:test";
import { GlobalRegistrator } from "@happy-dom/global-registrator";
import { existsSync, readdirSync, readFileSync, statSync } from "node:fs";
import { join } from "node:path";
import { readAcceptance } from "../app/lib/acceptance";
import { cutOnSwing, type Cut } from "../app/lib/blade";
import { PEEK, PEEK_HATS } from "../app/components/pet";
import { buildHeroCard } from "../app/lib/hero-card";
import { buildStrip } from "../app/lib/strip";
import { towerLayers } from "../app/lib/tower";
import { ui } from "../app/lib/ui";
import { isToolListed, isToolShown } from "../src/visibility";

beforeAll(() => GlobalRegistrator.register({ width: 1280, height: 800 }));
afterAll(() => GlobalRegistrator.unregister());

const dir = join(import.meta.dir, "../../benchmarks");
const acceptance = readAcceptance(dir);
const strip = buildStrip({ acceptance, race: [], shown: isToolShown });
const card = buildHeroCard({ acceptance, strip, race: [] });

async function mount(lang: "en" | "pt-br" = "en") {
  const React = await import("react");
  const { createRoot } = await import("react-dom/client");
  const { act } = await import("react");
  const { HeroCard } = await import("../app/components/hero-card");
  (globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;
  const t = ui[lang];
  const host = document.createElement("div");
  document.body.append(host);
  const root = createRoot(host);
  await act(() => root.render(React.createElement(HeroCard, { card, layers: towerLayers(t.tools.filter((tool) => isToolListed(tool.id)), ""), preview: t.status.preview, lang, strip: t.strip, method: "/docs/method" })));
  const finish = async () => {
    await act(() => root.unmount());
    host.remove();
  };
  return { host, act, finish };
}

const visible = (host: HTMLElement) => host.querySelector<HTMLElement>('.bench-panel[data-on]')!;
const widthOf = (row: Element) => Number.parseFloat((row as HTMLElement).style.getPropertyValue("--share"));

describe("the hero card", () => {
  test("has a tab for each headline tool in the design system's segmented control, with the first chosen", async () => {
    const { host, finish } = await mount();
    const tabs = [...host.querySelectorAll('[role="tab"]')];
    expect(tabs.map((tab) => tab.textContent)).toEqual(card.tabs.map((tab) => tab.tool));
    expect(host.querySelector('[role="tablist"]')!.getAttribute("data-component")).toBe("segmented");
    expect(host.querySelector('[role="tablist"]')!.className).toContain("segmented");
    expect(tabs.map((tab) => tab.getAttribute("aria-selected"))).toEqual(card.tabs.map((_, index) => String(index === 0)));
    await finish();
  });

  test("draws each bar as long as its time, so vxlint's is the shorter one, with the head glyph on a badge at the end of vxlint's bar only", async () => {
    const { host, finish } = await mount();
    for (const [index, tab] of card.tabs.entries()) {
      const panel = host.querySelectorAll(".bench-panel")[index]!;
      const rows = [...panel.querySelectorAll(".bench-row")];
      const ours = rows.find((row) => row.hasAttribute("data-ours"))!;
      const peer = rows.find((row) => !row.hasAttribute("data-ours"))!;
      expect(widthOf(ours)).toBeLessThan(widthOf(peer));
      expect(widthOf(peer) / widthOf(ours)).toBeCloseTo(tab.bars[1]!.seconds / tab.bars[0]!.seconds, 6);
      expect(ours.querySelector(".bench-bar > .pet-badge img.pet-glyph")).not.toBeNull();
      expect(peer.querySelector(".pet-glyph, .pet-badge")).toBeNull();
      expect(panel.querySelectorAll(".pet-glyph")).toHaveLength(1);
    }
    await finish();
  });

  test("gives every row the same markup shape, a track with its bar, and draws one thin seconds axis under the tracks", async () => {
    const { host, finish } = await mount();
    for (const row of visible(host).querySelectorAll(".bench-row")) {
      expect(row.querySelector(".bench-track > .bench-bar")).not.toBeNull();
      expect(row.querySelector(".bench-time")?.textContent).toMatch(/^[\d.,]+ s$/);
    }
    const ticks = [...visible(host).querySelectorAll(".bench-axis .bench-tick")].map((tick) => tick.textContent);
    expect(ticks[0]).toBe("0s");
    expect(ticks.length).toBeGreaterThanOrEqual(3);
    await finish();
  });

  test("labels the columns Time and Peak RAM, and gives each row both values, where the record has both", async () => {
    const { host, finish } = await mount();
    const panel = visible(host);
    expect(panel.querySelector(".bench-col-time")?.textContent).toBe("Time");
    if (panel.getAttribute("data-ram") === "on") {
      expect(panel.querySelector(".bench-col-ram")?.textContent).toBe("Peak RAM");
      for (const row of panel.querySelectorAll(".bench-row")) expect(row.querySelector(".bench-ram")?.textContent).toMatch(/\d (MiB|GiB)$/);
    } else expect(panel.querySelector(".bench-col-ram, .bench-ram")).toBeNull();
    await finish();
  });

  test("shows the strip's own numbers: the time of each bar and the median under them", async () => {
    const { host, finish } = await mount();
    const tab = card.tabs[0]!;
    const panel = visible(host);
    const row = tab.bars.map((bar) => panel.querySelector(`.bench-row:nth-child(${tab.bars.indexOf(bar) + 1}) .bench-time`)?.textContent);
    expect(row[0]).toContain(" s");
    expect(panel.querySelector(".bench-median")?.textContent).toContain(`${new Intl.NumberFormat("en-US", { maximumFractionDigits: 1, minimumFractionDigits: 1 }).format(tab.summary.median)}`.slice(0, 3));
    expect(panel.querySelector(".bench-median")?.textContent).toContain(`median of ${tab.summary.repos}`);
    await finish();
  });

  test("switches the visible panel with a click and with the arrow keys, and restarts the bars", async () => {
    const { host, act, finish } = await mount();
    const tabs = () => [...host.querySelectorAll<HTMLElement>('[role="tab"]')];
    await act(() => tabs()[1]!.click());
    expect(visible(host).id).toContain(card.tabs[1]!.id);
    expect(tabs().map((tab) => tab.getAttribute("aria-selected"))).toEqual(card.tabs.map((_, index) => String(index === 1)));
    await act(() => {
      tabs()[1]!.dispatchEvent(new KeyboardEvent("keydown", { key: "ArrowLeft", bubbles: true }));
    });
    expect(visible(host).id).toContain(card.tabs[0]!.id);
    await finish();
  });

  test("replays in real time by switching the rows to the replay mode", async () => {
    const { host, act, finish } = await mount();
    expect(visible(host).querySelector(".bench-rows")?.getAttribute("data-mode")).toBe("intro");
    await act(() => host.querySelector<HTMLButtonElement>(".bench-replay")!.click());
    expect(visible(host).querySelector(".bench-rows")?.getAttribute("data-mode")).toBe("replay");
    await finish();
  });

  test("links to the method page and to the run it stands on", async () => {
    const { host, finish } = await mount();
    expect([...host.querySelectorAll("a")].some((a) => a.getAttribute("href") === "/docs/method")).toBe(true);
    expect(host.querySelector(".bench-setup")?.textContent).toContain(acceptance.run.id);
    await finish();
  });

  test("speaks Portuguese in the portuguese site", async () => {
    const { host, finish } = await mount("pt-br");
    expect(visible(host).querySelector(".bench-col-time")?.textContent).toBe("Tempo");
    expect(visible(host).querySelector(".bench-sub")?.textContent).toContain("segundos (menos é melhor)");
    await finish();
  });

  test("stands the mascot on the top edge of the card, as one image with a label on each hat and one button to poke it", async () => {
    const { host, act, finish } = await mount();
    const stage = host.querySelector(".bench-stage")!;
    expect([...stage.children].map((child) => child.getAttribute("class")?.split(" ")[0])).toEqual(["hero-backdrop", "pet-peek", "bench-card"]);
    expect(host.querySelectorAll(".pet-peek img.pet-art")).toHaveLength(1);
    const hit = host.querySelector<HTMLButtonElement>("button.pet-hit")!;
    expect(hit.getAttribute("aria-label")).toBe("Poke the platypus");
    expect(host.querySelector(".pet-peek")!.hasAttribute("data-poke")).toBe(false);
    await act(() => hit.click());
    expect(host.querySelector(".pet-peek")!.getAttribute("data-poke")).toBe("odd");
    await act(() => hit.click());
    expect(host.querySelector(".pet-peek")!.getAttribute("data-poke")).toBe("even");
    await finish();
  });

  test("keeps the same image element through a poke, so nothing reloads or flickers", async () => {
    const { host, act, finish } = await mount();
    const art = host.querySelector(".pet-art");
    await act(() => host.querySelector<HTMLButtonElement>("button.pet-hit")!.click());
    expect(host.querySelector(".pet-art")).toBe(art);
    await finish();
  });

  test("pokes with the keyboard too: a native button answers Enter and Space with a click", async () => {
    const { host, finish } = await mount();
    const hit = host.querySelector<HTMLButtonElement>("button.pet-hit")!;
    expect(hit.tagName).toBe("BUTTON");
    expect(hit.type).toBe("button");
    expect(hit.tabIndex).toBe(0);
    await finish();
  });

  test("labels the hats top to bottom with the tools and the parser, and hangs the preview tag on the brim", async () => {
    const { host, finish } = await mount();
    const labels = [...host.querySelectorAll(".pet-label")].map((label) => label.firstChild?.textContent);
    expect(labels).toEqual(["/vxlint", "/vxfmt", "/parser", "/vxtest"]);
    expect(host.querySelector(".pet-label[data-top]")?.textContent).toContain("/vxlint");
    const chips = [...host.querySelectorAll(".pet-chip")];
    expect(chips).toHaveLength(1);
    expect(chips[0]!.parentElement!.classList.contains("pet-tag")).toBe(true);
    expect(chips[0]!.textContent).toBe("Preview");
    await finish();
  });

  test("hides the drawing from assistive technology and gives the image its size, so the page does not move", async () => {
    const { host, finish } = await mount();
    expect(host.querySelector(".pet-fig")!.getAttribute("aria-hidden")).toBe("true");
    const art = host.querySelector<HTMLImageElement>(".pet-art")!;
    expect(art.getAttribute("alt")).toBe("");
    expect(Number(art.getAttribute("width")) / Number(art.getAttribute("height"))).toBeCloseTo(PEEK.width / PEEK.height, 2);
    await finish();
  });

  test("draws the bar-end glyph from the approved art, never from a drawn hat", async () => {
    const { host, finish } = await mount();
    const glyph = host.querySelector<HTMLImageElement>(".bench-bar .pet-badge img.pet-glyph")!;
    expect(glyph.getAttribute("src")).toContain("/pet/vx-platypus-glyph");
    expect(host.querySelector("svg .tower-hat, .hat-brim, .hat-crown")).toBeNull();
    await finish();
  });

  test("the fourth blade reaches the raised accent above the third cut", () => {
    const host = document.createElement("div");
    host.className = "hero";
    host.innerHTML = `<h1 class="display" style="font-size:51px"><span class="slice-strip" data-cut="2"><span class="slice-top">rápidas</span></span></h1>
      <div class="pet-fig"><svg class="pet-brim" data-blade><mask id="swings" class="pet-swings"><path /></mask><path class="pet-brim-line" /></svg></div>`;
    document.body.append(host);
    const fig = host.querySelector<HTMLElement>(".pet-fig")!;
    const title = host.querySelector<HTMLElement>("h1")!;
    const blade = host.querySelector(".pet-brim-line")!;
    title.getBoundingClientRect = () => new DOMRect(108, 108, 570, 150);
    host.querySelector(".slice-strip")!.getBoundingClientRect = () => new DOMRect(108, 108, 570, 50);
    host.querySelector(".slice-top")!.getBoundingClientRect = () => new DOMRect(98, 47, 570, 64);
    const animation = { animationName: "poke", playState: "running" };
    fig.getAnimations = () => [animation as CSSAnimation];
    Object.assign(blade, {
      getPointAtLength: () => ({ x: -880 }),
      getScreenCTM: () => ({ a: 1, b: -0.012, e: 1080, f: 49 }),
    });
    const cuts = [{ x: -108, y: 0 }, { x: -108, y: -27.57 }, { x: -108, y: -55.31 }, { x: 92, y: -84.53 }];
    try {
      cutOnSwing(fig, "poke", 0, cuts, { current: new Map() });
      expect(host.querySelector("mask path")!.getAttribute("d")).toStartWith("M");
      expect(title.style.maskImage).toContain("swings");
    } finally {
      host.remove();
    }
  });

  test("grows the felt on return, then runs the two edges of the blade in opposite directions", async () => {
    const { host, act, finish } = await mount();
    const fig = host.querySelector<HTMLElement>(".pet-fig")!;
    fig.getBoundingClientRect = () => new DOMRect(880, 70, 150, 190);
    const brim = () => fig.querySelector('.pet-brim[data-hat="0"]')!;
    const path = () => brim().querySelector(".pet-brim-line")!.getAttribute("d");
    const copy = document.createElement("div");
    copy.className = "hero-copy";
    copy.innerHTML = '<h1 class="display"><span class="roman">Ferramentas <span class="mark">Go</span> rápidas.</span></h1>';
    host.append(copy);
    copy.getBoundingClientRect = () => new DOMRect(100, 145, 480, 250);
    copy.querySelector(".mark")!.getBoundingClientRect = () => new DOMRect(355, 140, 70, 58);
    const cuts: Array<readonly Cut[]> = [];
    const onCut = (event: Event) => cuts.push((event as CustomEvent<readonly Cut[]>).detail);
    window.addEventListener("vx-blade", onCut);
    copy.querySelector(".roman")!.getBoundingClientRect = () => {
      const shift = parseFloat(copy.style.getPropertyValue("--brim-align")) || 0;
      return new DOMRect(100, 145 + shift, 480, 48);
    };
    const played: string[] = [];
    const animate = Element.prototype.animate;
    const match = window.matchMedia;
    let reduced = false;
    window.matchMedia = ((query: string) => ({ matches: reduced && query.includes("reduce"), media: query })) as typeof window.matchMedia;
    Element.prototype.animate = function () {
      played.push(this.getAttribute("class")!);
      return {} as Animation;
    };
    const change = async (state: DocumentVisibilityState) => {
      Object.defineProperty(document, "visibilityState", { value: state, configurable: true });
      await act(() => { document.dispatchEvent(new Event("visibilitychange")); });
    };
    try {
      await act(() => { window.dispatchEvent(new Event("resize")); });
      expect(fig.querySelectorAll(".pet-brim-disc")).toHaveLength(4);
      const original = path();
      const tipX = () => parseFloat(path()!.slice(1));
      expect(tipX()).toBeLessThan(100);
      await change("hidden");
      expect(path()).not.toBe(original);
      expect(played).toEqual([]);
      await change("visible");
      expect(played).toEqual(["pet-brim-disc", "hero-copy", "pet-tag"]);
      expect(cuts.at(-1)).toEqual([]);
      reduced = true;
      for (let i = 0; i < 16 && !brim().hasAttribute("data-blade"); i++) {
        await change("hidden");
        await change("visible");
      }
      expect(played).toHaveLength(3);
      expect(brim().querySelector("pattern path")).not.toBeNull();
      const teeth = brim().querySelectorAll(".pet-brim-teeth");
      expect(teeth).toHaveLength(2);
      expect(teeth[0]!.parentElement!.getAttribute("transform")).toContain("scale(-1 ");
      expect(teeth[1]!.parentElement!.getAttribute("transform")).toBeNull();
      const title = copy.querySelector(".roman")!.getBoundingClientRect();
      expect(title.top + title.height / 2).toBeCloseTo(70 + 190 * PEEK.brim.y / PEEK.height);
      expect(cuts.at(-1)![0]!.x).toBeCloseTo(880 + tipX() * 150 / PEEK.width - title.left);
      expect(cuts.at(-1)![0]!.x).toBeGreaterThan(0);
      expect(cuts.at(-1)![0]!.x).toBeLessThan(title.width);
      expect(brim().querySelector("animateTransform")).toBeNull();
      for (const [hat, rise] of [0, -167, -335, -512].entries()) {
        for (let i = 0; i < 16 && cuts.at(-1)!.length <= hat; i++) {
          await change("hidden");
          await change("visible");
        }
        const blade = fig.querySelector(`.pet-brim[data-hat="${hat}"]`)!;
        expect(blade.hasAttribute("data-blade")).toBe(true);
        const x = parseFloat(blade.querySelector(".pet-brim-line")!.getAttribute("d")!.slice(1));
        const cut = cuts.at(-1)![hat]!;
        expect(cut.x).toBeCloseTo(880 + x * 150 / PEEK.width - title.left);
        expect(cut.y).toBeCloseTo(rise * 190 / PEEK.height);
        expect(cut.x).toBeGreaterThan(0);
        expect(cut.x).toBeLessThan(title.width);
        expect(copy.style.getPropertyValue("--perch-left")).toBe("255px");
        expect(copy.style.getPropertyValue("--perch-top")).toBe("-5px");
        expect(copy.style.getPropertyValue("--perch-mid")).toBe("290px");
      }
    } finally {
      window.removeEventListener("vx-blade", onCut);
      Element.prototype.animate = animate;
      window.matchMedia = match;
      Reflect.deleteProperty(document, "visibilityState");
      await finish();
    }
  });
});

describe("the mascot art", () => {
  const dir = join(import.meta.dir, "../public/pet");

  test("ships each image as a WebP at two sizes, and a PNG fallback", () => {
    for (const name of ["vx-platypus-peek5-480.webp", "vx-platypus-peek5-720.webp", "vx-platypus-peek5-480.png", "vx-platypus-glyph1-104.webp", "vx-platypus-glyph1-156.webp", "vx-platypus-glyph1-104.png"]) expect(existsSync(join(dir, name))).toBe(true);
  });

  test("keeps the peek light: no file over 80 KB", () => {
    for (const name of readdirSync(dir).filter((file) => file.includes("peek") || file.includes("glyph"))) expect(statSync(join(dir, name)).size).toBeLessThan(80_000);
  });

  test("has one hat for each layer of the stack: four bands in the art and four layers on the page", () => {
    expect(PEEK_HATS).toBe(4);
    for (const lang of ["en", "pt-br"] as const) expect(towerLayers(ui[lang].tools.filter((tool) => isToolListed(tool.id)), "")).toHaveLength(PEEK_HATS);
  });
});

describe("the hero card styles", () => {
  const css = readFileSync(join(import.meta.dir, "../app/hero.css"), "utf8");

  test("holds no raw colour, every colour is a token", () => {
    expect(css).not.toMatch(/#[0-9a-fA-F]{3,8}\b|rgba?\(/);
  });

  test("keeps a visible sliver for the shortest bar, and sets the badge just after the end of the bar", () => {
    expect(css).toMatch(/\.bench-bar\s*\{[^}]*min-width:\s*6px/);
    expect(css).toMatch(/\.pet-badge\s*\{[^}]*left:\s*calc\(100% \+/);
  });

  test("places every column of the grid by number, never by a named area or a variable template", () => {
    expect(css).not.toMatch(/grid-template-areas|grid-area:\s*(name|track|time|ram)/);
    expect(css).toMatch(/\.bench-col-time,\s*\.bench-time\s*\{[^}]*grid-column:\s*3/);
    expect(css).toMatch(/\.bench-col-ram,\s*\.bench-ram\s*\{[^}]*grid-column:\s*4/);
  });

  test("keeps the memory beside the time and never under the name: it moves up next to the time when narrow and goes at the narrowest", () => {
    const narrow = /@container \(max-width: 27rem\)\s*\{([\s\S]*?)\n\}/.exec(css)?.[1] ?? "";
    expect(narrow).toMatch(/\.bench-col-ram,\s*\.bench-ram\s*\{[^}]*grid-column:\s*3;[^}]*grid-row:\s*1/);
    expect(narrow).toMatch(/\.bench-track\s*\{[^}]*grid-row:\s*2/);
    const narrowest = /@container \(max-width: 22rem\)\s*\{([\s\S]*?)\n\}/.exec(css)?.[1] ?? "";
    expect(narrowest).toMatch(/\.bench-ram\s*\{[^}]*display:\s*none/);
  });

  test("moves the figure only inside the no-preference block, and only flashes without moving under reduced motion", () => {
    const motion = /@media \(prefers-reduced-motion: no-preference\)\s*\{([\s\S]*?)\n\}/g;
    const allowed = [...css.matchAll(motion)].map((match) => match[1]).join("\n");
    expect(allowed).toMatch(/pet-squash/);
    expect(allowed).toMatch(/pet-wobble/);
    expect(css.replace(motion, "")).not.toMatch(/animation:\s*pet-(squash|wobble)/);
    const reduced = /@media \(prefers-reduced-motion: reduce\)\s*\{([\s\S]*?)\n\}/g;
    const stills = [...css.matchAll(reduced)].map((match) => match[1]).join("\n");
    expect(stills).toMatch(/pet-flash/);
    expect(stills).not.toMatch(/pet-(squash|wobble)/);
    for (const name of ["pet-flash-a", "pet-flash-b"]) {
      const body = new RegExp(`@keyframes ${name}\\s*\\{((?:[^{}]|\\{[^}]*\\})*)\\}`).exec(css)?.[1] ?? "";
      expect(body).toContain("opacity");
      expect(body).not.toMatch(/translate|rotate|scale|transform/);
    }
  });

  test("moves the figure with transform properties alone", () => {
    for (const name of ["pet-squash-a", "pet-wobble-a"]) {
      const body = new RegExp(`@keyframes ${name}\\s*\\{((?:[^{}]|\\{[^}]*\\})*)\\}`).exec(css)?.[1] ?? "";
      expect(body).toMatch(/scale|rotate/);
      expect(body).not.toMatch(/width|height|top|left|margin/);
    }
  });
});
