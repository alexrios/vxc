import { afterAll, beforeAll, describe, expect, test } from "bun:test";
import { GlobalRegistrator } from "@happy-dom/global-registrator";
import { renderToString } from "react-dom/server";
import { join } from "node:path";
import { readAcceptance } from "../app/lib/acceptance";
import { railModel } from "../app/lib/rail";
import { railCopy } from "../app/lib/rail-copy";
import { buildStrip, type Strip, type StripRow } from "../app/lib/strip";
import { ui } from "../app/lib/ui";
import { isToolListed, isToolShown } from "../src/visibility";

beforeAll(() => GlobalRegistrator.register({ width: 1280, height: 800 }));
afterAll(() => GlobalRegistrator.unregister());

type Lang = "en" | "pt-br";

const acceptance = readAcceptance(join(import.meta.dir, "../../benchmarks"));
const real = buildStrip({ acceptance, race: [], shown: isToolShown });
const format: StripRow = { tool: "vxfmt", scenario: "runs", peer: "golangci-lint fmt", version: null, href: "/docs/guide/benchmarks", measure: { median: 3.4, lo: 2, hi: 5.5, repos: 5 } };
const measured: Strip = { ...real, rows: [...real.rows.filter((row) => row.tool === "vxlint"), format] };
const IDS = ["vxlint", "vxfmt", "vxtest", "loader", "parser", "kit"];

async function element(lang: Lang, strip: Strip) {
  const React = await import("react");
  const { ToolRail } = await import("../app/components/tool-rail");
  const { MemoryRouter, StaticRouter } = await import("react-router");
  const t = ui[lang];
  const model = railModel({ copy: railCopy[lang], tools: t.tools.filter((tool) => isToolListed(tool.id)), strip, p: lang === "en" ? "" : "/pt-br" });
  const rail = () => React.createElement(ToolRail, { model, lang, t: { label: railCopy[lang].label, guide: t.suite.guide, preview: t.status.preview, strip: t.strip } });
  return {
    make: () => React.createElement(MemoryRouter, null, rail()),
    serve: () => React.createElement(StaticRouter, { location: "/" }, rail()),
    model,
  };
}

async function mount(lang: Lang = "en", strip: Strip = measured) {
  const React = await import("react");
  const { createRoot } = await import("react-dom/client");
  const { act } = await import("react");
  (globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;
  const proto = HTMLElement.prototype as unknown as { animate?: () => unknown };
  const realAnimate = Object.getOwnPropertyDescriptor(proto, "animate");
  proto.animate = () => ({});
  const { make, model } = await element(lang, strip);
  const host = document.createElement("div");
  document.body.append(host);
  const root = createRoot(host);
  await act(() => root.render(make()));
  void React;
  const q = <T extends Element = HTMLElement>(selector: string) => host.querySelector<T>(selector)!;
  const tabs = () => [...host.querySelectorAll<HTMLElement>(".rail-list [role='tab']")];
  const active = () => tabs().findIndex((tab) => tab.getAttribute("aria-selected") === "true");
  const fire = (target: Element, event: Event) => act(() => void target.dispatchEvent(event));
  const key = (name: string) => fire(tabs()[active()]!, new KeyboardEvent("keydown", { key: name, bubbles: true }));
  const over = (index: number) => fire(tabs()[index]!, new Event("pointerover", { bubbles: true }));
  const out = (index: number) => fire(tabs()[index]!, new Event("pointerout", { bubbles: true }));
  const end = () => fire(q(".rail-fill"), new Event("animationend", { bubbles: true }));
  const finish = async () => {
    await act(() => root.unmount());
    host.remove();
    if (realAnimate) Object.defineProperty(proto, "animate", realAnimate);
    else delete proto.animate;
  };
  return { host, act, q, tabs, active, key, over, out, end, finish, model };
}

describe("the rail of tools", () => {
  test("is a vertical tab list of the six items beside one tab panel, wired by id, with a roving tab stop", async () => {
    const { host, q, tabs, finish } = await mount();
    const list = q(".rail-list");
    expect(list.getAttribute("role")).toBe("tablist");
    expect(list.getAttribute("aria-orientation")).toBe("vertical");
    expect(tabs().map((tab) => tab.textContent!.replace(/Preview$/, ""))).toEqual(["vxlint .", "vxfmt -w .", "vxtest", "kit/load", "parser", "kit"]);
    expect(tabs().map((tab) => tab.getAttribute("aria-selected"))).toEqual(["true", "false", "false", "false", "false", "false"]);
    expect(tabs().map((tab) => tab.tabIndex)).toEqual([0, -1, -1, -1, -1, -1]);
    const panels = host.querySelectorAll('[role="tabpanel"]');
    expect(panels).toHaveLength(1);
    const panel = panels[0]!;
    for (const tab of tabs()) expect(tab.getAttribute("aria-controls")).toBe(panel.id);
    expect(panel.getAttribute("aria-labelledby")).toBe(tabs()[0]!.id);
    expect(new Set(tabs().map((tab) => tab.id)).size).toBe(6);
    await finish();
  });

  test("holds each label in the tab once and marks only vxtest with the Preview chip", async () => {
    const { tabs, finish } = await mount();
    for (const tab of tabs()) expect(tab.querySelectorAll("[data-label]")).toHaveLength(1);
    const chips = tabs().flatMap((tab) => [...tab.querySelectorAll(".badge")].map((chip) => [tab.textContent, chip.textContent]));
    expect(chips).toEqual([["vxtestPreview", "Preview"]]);
    await finish();
  });

  test("has a segmented control for narrow screens, driving the same one panel, with ids of its own", async () => {
    const { host, q, tabs, active, act, finish } = await mount();
    const control = q('[data-component="segmented"]');
    expect(control.getAttribute("role")).toBe("tablist");
    expect(control.className).toContain("segmented");
    const small = [...control.querySelectorAll<HTMLElement>('[role="tab"]')];
    expect(small.map((tab) => tab.textContent)).toEqual(["vxlint .", "vxfmt -w .", "vxtest (Preview)", "kit/load", "parser", "kit"]);
    const panel = host.querySelector('[role="tabpanel"]')!;
    for (const tab of small) expect(tab.getAttribute("aria-controls")).toBe(panel.id);
    const ids = [...small, ...tabs()].map((tab) => tab.id);
    expect(new Set(ids).size).toBe(12);
    expect(control.closest(".rail-seg")).not.toBeNull();
    await act(() => small[4]!.click());
    expect(active()).toBe(4);
    expect(small.map((tab) => tab.getAttribute("aria-selected"))).toEqual(["false", "false", "false", "false", "true", "false"]);
    await finish();
  });

  test("slides one indicator by changing a variable, and keeps the very same element", async () => {
    const { q, host, tabs, act, finish } = await mount();
    expect(host.querySelectorAll(".rail-indicator")).toHaveLength(1);
    const indicator = q(".rail-indicator");
    const fill = q(".rail-fill");
    const list = q(".rail-list");
    expect(list.style.getPropertyValue("--i")).toBe("0");
    await act(() => tabs()[3]!.click());
    expect(list.style.getPropertyValue("--i")).toBe("3");
    await act(() => tabs()[1]!.click());
    expect(list.style.getPropertyValue("--i")).toBe("1");
    expect(q(".rail-indicator")).toBe(indicator);
    expect(q(".rail-fill")).toBe(fill);
    expect(host.querySelectorAll(".rail-indicator")).toHaveLength(1);
    expect(indicator.getAttribute("aria-hidden")).toBe("true");
    await finish();
  });

  test("keeps the very same panel through every selection, and changes only what it holds", async () => {
    const { q, host, tabs, act, finish } = await mount();
    const panel = q('[role="tabpanel"]');
    const descriptions = [...host.querySelectorAll(".rail-what > p")];
    const term = q(".rail-term");
    const bench = q(".rail-bench");
    const seen = new Set<string>();
    for (const [index, tab] of tabs().entries()) {
      await act(() => tab.click());
      expect(q('[role="tabpanel"]')).toBe(panel);
      expect(q(".rail-term")).toBe(term);
      expect(q(".rail-bench")).toBe(bench);
      expect([...host.querySelectorAll(".rail-what > p")]).toEqual(descriptions);
      expect(panel.getAttribute("aria-labelledby")).toBe(tab.id);
      const shown = descriptions.filter((p) => p.hasAttribute("data-on"));
      expect(shown).toHaveLength(1);
      expect(shown[0]).toBe(descriptions[index]);
      expect(descriptions.filter((p) => p.getAttribute("aria-hidden") === "true")).toHaveLength(5);
      seen.add(term.textContent!);
    }
    expect(seen.size).toBe(6);
    await finish();
  });

  test("shows each item's own block: the lines its guide prints, the prompt apart from the command", async () => {
    const { q, host, tabs, act, finish, model } = await mount();
    for (const [index, tab] of tabs().entries()) {
      await act(() => tab.click());
      const lines = [...host.querySelectorAll(".rail-term .rail-line")];
      expect(lines).toHaveLength(model.items[index]!.sample.length);
      expect(lines.length).toBeLessThanOrEqual(model.lines);
      expect(q(".rail-term").classList.contains("bubble")).toBe(true);
    }
    await act(() => tabs()[0]!.click());
    expect(q(".rail-term .rail-prompt").getAttribute("aria-hidden")).toBe("true");
    expect(q(".rail-term .rail-line").textContent).toBe("$ vxlint .");
    await act(() => tabs()[1]!.click());
    expect(q(".rail-term .rail-note").textContent).toContain("# list the files that would change");
    await finish();
  });

  test("moves with ArrowDown and ArrowUp, which wrap, and with Home and End, and keeps the focus on the chosen tab", async () => {
    const { tabs, active, key, finish } = await mount();
    await key("ArrowDown");
    expect(active()).toBe(1);
    expect(document.activeElement).toBe(tabs()[1]);
    await key("End");
    expect(active()).toBe(5);
    await key("ArrowDown");
    expect(active()).toBe(0);
    await key("ArrowUp");
    expect(active()).toBe(5);
    await key("Home");
    expect(active()).toBe(0);
    expect(document.activeElement).toBe(tabs()[0]);
    expect(tabs().map((tab) => tab.tabIndex)).toEqual([0, -1, -1, -1, -1, -1]);
    await finish();
  });

  test("ignores the other keys and the arrows of the other axis", async () => {
    const { active, key, finish } = await mount();
    for (const name of ["ArrowRight", "ArrowLeft", "a", "Tab"]) await key(name);
    expect(active()).toBe(0);
    await finish();
  });

  test("previews the hovered item with the indicator and returns on leave, with the chosen item untouched", async () => {
    const { q, tabs, active, over, out, act, finish } = await mount();
    const list = q(".rail-list");
    const indicator = q(".rail-indicator");
    await over(4);
    expect(list.style.getPropertyValue("--i")).toBe("4");
    expect(list.hasAttribute("data-preview")).toBe(true);
    expect(active()).toBe(0);
    expect(tabs()[4]!.getAttribute("aria-selected")).toBe("false");
    await over(2);
    expect(list.style.getPropertyValue("--i")).toBe("2");
    await out(2);
    expect(list.style.getPropertyValue("--i")).toBe("0");
    expect(list.hasAttribute("data-preview")).toBe(false);
    expect(active()).toBe(0);
    await act(() => tabs()[3]!.click());
    await over(3);
    expect(list.hasAttribute("data-preview")).toBe(false);
    expect(q(".rail-indicator")).toBe(indicator);
    await finish();
  });

  test("moves to the next item when the progress fill ends, wrapping at the last, and restarts the cycle on the fill alone", async () => {
    const { q, tabs, active, end, act, finish } = await mount();
    const fill = q(".rail-fill");
    const panel = q('[role="tabpanel"]');
    expect(fill.getAttribute("data-cycle")).toBe("a");
    await end();
    expect(active()).toBe(1);
    expect(fill.getAttribute("data-cycle")).toBe("b");
    await end();
    expect(active()).toBe(2);
    expect(fill.getAttribute("data-cycle")).toBe("a");
    await act(() => tabs()[5]!.click());
    expect(fill.getAttribute("data-cycle")).toBe("b");
    await end();
    expect(active()).toBe(0);
    expect(q(".rail-fill")).toBe(fill);
    expect(q('[role="tabpanel"]')).toBe(panel);
    expect(q(".rail-list").style.getPropertyValue("--i")).toBe("0");
    await finish();
  });

  test("restarts the cycle on a click of another item, and leaves it alone on a click of the chosen one", async () => {
    const { q, tabs, act, finish } = await mount();
    const fill = q(".rail-fill");
    await act(() => tabs()[0]!.click());
    expect(fill.getAttribute("data-cycle")).toBe("a");
    await act(() => tabs()[2]!.click());
    expect(fill.getAttribute("data-cycle")).toBe("b");
    await act(() => tabs()[2]!.click());
    expect(fill.getAttribute("data-cycle")).toBe("b");
    await finish();
  });

  test("ignores an animation that ends on something other than the fill", async () => {
    const { q, active, act, finish } = await mount();
    await act(() => void q(".rail-indicator").dispatchEvent(new Event("animationend", { bubbles: true })));
    await act(() => void q(".rail-list").dispatchEvent(new Event("animationend", { bubbles: true })));
    expect(active()).toBe(0);
    await finish();
  });

  test("shows a speedup only where the strip measured one, equal to the strip's median, and keeps the area in the panel for the others", async () => {
    const { host, q, tabs, act, finish } = await mount();
    const bench = q(".rail-bench");
    const expected: Record<string, number[]> = {
      vxlint: measured.rows.filter((row) => row.tool === "vxlint" && row.measure).map((row) => row.measure!.median),
      vxfmt: [format.measure!.median],
      vxtest: [],
      loader: [],
      parser: [],
      kit: [],
    };
    expect(expected.vxlint!.length).toBe(1);
    for (const [index, tab] of tabs().entries()) {
      await act(() => tab.click());
      expect(q(".rail-bench")).toBe(bench);
      expect([...host.querySelectorAll<HTMLElement>(".rail-stat")].map((stat) => Number(stat.dataset.ratio))).toEqual(expected[IDS[index]!]!);
    }
    await act(() => tabs()[0]!.click());
    expect(q(".rail-stat .rail-figure").textContent).toMatch(/^\d+(\.\d)?× faster vs golangci-lint/);
    expect(q(".rail-stat .rail-detail").textContent).toContain("median of");
    await finish();
  });

  test("shows no speedup for a tool whose row is still being measured", async () => {
    const pending: Strip = { ...real, rows: real.rows.map((row) => (row.tool === "vxfmt" || row.tool === "vxtest" ? { ...row, measure: null } : row)) };
    const { host, tabs, act, finish } = await mount("en", pending);
    await act(() => tabs()[1]!.click());
    expect(host.querySelectorAll(".rail-stat")).toHaveLength(0);
    expect(host.querySelector(".rail-bench")).not.toBeNull();
    await act(() => tabs()[2]!.click());
    expect(host.querySelectorAll(".rail-stat")).toHaveLength(0);
    await finish();
  });

  test("sets the sizes that fix the panel height from the longest sample and the most speedups", async () => {
    const { q, model, finish } = await mount();
    const root = q(".rail-tabs");
    expect(root.style.getPropertyValue("--rail-lines")).toBe(String(model.lines));
    expect(root.style.getPropertyValue("--rail-rows")).toBe("1");
    expect(root.getAttribute("data-component")).toBe("rail-tabs");
    await finish();
  });

  test("links the guide of the chosen item under the language prefix", async () => {
    const { q, tabs, act, finish } = await mount();
    expect(q(".tool-links a").getAttribute("href")).toBe("/docs/guide/linter");
    await act(() => tabs()[3]!.click());
    expect(q(".tool-links a").getAttribute("href")).toBe("/docs/learn/architecture#package-loading");
    expect(q(".tool-links a").textContent).toBe("Read the guide");
    await finish();
  });

  test("speaks Portuguese in the Portuguese site, with the strip's words and the language prefix", async () => {
    const { host, q, tabs, act, finish } = await mount("pt-br");
    expect(host.querySelector(".rail-list")!.getAttribute("aria-label")).toBe("Ferramentas e camadas");
    expect(q(".rail-what > p[data-on]").textContent).toBe(ui["pt-br"].tools[0]!.what);
    expect(q(".rail-figure").textContent).toContain("mais rápido contra");
    expect(q(".rail-detail").textContent).toContain("mediana de");
    expect(q(".tool-links a").getAttribute("href")).toBe("/pt-br/docs/guide/linter");
    expect(q(".tool-links a").textContent).toBe("Ler o guia");
    await act(() => tabs()[4]!.click());
    expect(q(".rail-what > p[data-on]").textContent).toBe(railCopy["pt-br"].layers.parser);
    await act(() => tabs()[1]!.click());
    expect(q(".rail-term").textContent).toContain("vxfmt -w .");
    await act(() => tabs()[5]!.click());
    expect(q(".rail-term").textContent).toContain("Contrato: Finding, File, Report, SyntaxRule, Clock");
    expect(host.querySelector(".badge")!.textContent).toBe(ui["pt-br"].status.preview);
    await finish();
  });
});

describe("the rail on the server", () => {
  test("is correct before any script runs: the first item chosen, the indicator at its place, the fill not yet running", async () => {
    const { serve } = await element("en", measured);
    const html = renderToString(serve());
    expect(html).toContain('class="rail-list"');
    expect(html).toMatch(/class="rail-list"[^>]*style="[^"]*--i:0/);
    expect(html).toMatch(/id="[^"]*-rail-tab-vxlint"[^>]*aria-selected="true"/);
    expect(html).toContain('data-cycle="a"');
    expect(html).not.toContain("data-ready");
    expect((html.match(/class="rail-indicator"/g) ?? []).length).toBe(1);
    expect((html.match(/role="tabpanel"/g) ?? []).length).toBe(1);
    expect(html).toContain("--rail-lines");
  });

  test("hydrates without a mismatch, and only then starts the fill", async () => {
    const { make, serve } = await element("en", measured);
    const { hydrateRoot } = await import("react-dom/client");
    const { act } = await import("react");
    (globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;
    const host = document.createElement("div");
    host.innerHTML = renderToString(serve());
    document.body.append(host);
    const before = host.innerHTML;
    const problems: string[] = [];
    let root: ReturnType<typeof hydrateRoot> | undefined;
    await act(() => {
      root = hydrateRoot(host, make(), { onRecoverableError: (error) => problems.push(String(error).slice(0, 160)) });
    });
    expect(problems).toEqual([]);
    expect(host.querySelector(".rail-tabs")!.hasAttribute("data-ready")).toBe(true);
    expect(host.innerHTML.replace(' data-ready="true"', "")).toBe(before);
    await act(() => root!.unmount());
    host.remove();
  });
});
