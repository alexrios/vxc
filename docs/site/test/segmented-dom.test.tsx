import { afterAll, beforeAll, describe, expect, test } from "bun:test";
import { GlobalRegistrator } from "@happy-dom/global-registrator";

beforeAll(() => GlobalRegistrator.register({ width: 1280, height: 800 }));
afterAll(() => GlobalRegistrator.unregister());

type Frame = Record<string, unknown>;

async function mount(reduced: boolean) {
  const React = await import("react");
  const { createRoot } = await import("react-dom/client");
  const { act } = await import("react");
  const { Segmented } = await import("../app/components/segmented");
  (globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;
  const played: Frame[][] = [];
  const proto = HTMLElement.prototype as unknown as { animate?: (frames: Frame[]) => unknown; getBoundingClientRect: () => DOMRect };
  const realAnimate = Object.getOwnPropertyDescriptor(proto, "animate");
  const realRect = Object.getOwnPropertyDescriptor(proto, "getBoundingClientRect");
  const realMatch = window.matchMedia;
  proto.animate = (frames: Frame[]) => {
    played.push(frames);
    return {};
  };
  proto.getBoundingClientRect = function (this: HTMLElement) {
    const index = Number(this.closest("[data-value]")?.getAttribute("data-index") ?? 0);
    return { left: index * 100, width: 80 + index * 10, right: index * 100 + 80, top: 0, bottom: 30, height: 30, x: 0, y: 0, toJSON: () => ({}) } as DOMRect;
  };
  window.matchMedia = ((query: string) => ({ matches: reduced && query.includes("reduce"), media: query, addEventListener() {}, removeEventListener() {} })) as unknown as typeof window.matchMedia;
  const host = document.createElement("div");
  document.body.append(host);
  const root = createRoot(host);
  const names = { a: "A", b: "B", c: "C" };
  const Control = () => {
    const [value, setValue] = React.useState<string>("a");
    return React.createElement(Segmented<string>, { label: "Choice", value, options: ["a", "b", "c"], names, onChange: setValue, tabs: true, ids: "t" });
  };
  await act(() => root.render(React.createElement(Control)));
  host.querySelectorAll("[data-value]").forEach((button, index) => button.setAttribute("data-index", String(index)));
  const finish = async () => {
    await act(() => root.unmount());
    host.remove();
    if (realAnimate) Object.defineProperty(proto, "animate", realAnimate);
    else delete proto.animate;
    if (realRect) Object.defineProperty(proto, "getBoundingClientRect", realRect);
    else delete (proto as { getBoundingClientRect?: unknown }).getBoundingClientRect;
    window.matchMedia = realMatch;
  };
  return { host, act, played, finish };
}

describe("the segmented control", () => {
  test("is the one primitive, marked as such, with tab roles and a roving tab stop", async () => {
    const { host, finish } = await mount(false);
    const list = host.querySelector('[role="tablist"]')!;
    expect(list.getAttribute("data-component")).toBe("segmented");
    const tabs = [...host.querySelectorAll<HTMLElement>('[role="tab"]')];
    expect(tabs.map((tab) => tab.getAttribute("aria-selected"))).toEqual(["true", "false", "false"]);
    expect(tabs.map((tab) => tab.tabIndex)).toEqual([0, -1, -1]);
    await finish();
  });

  test("keeps every thumb element through a change and moves only which one is on, so nothing remounts", async () => {
    const { host, act, finish } = await mount(false);
    const thumbs = () => [...host.querySelectorAll("[data-pill]")];
    const before = thumbs();
    await act(() => host.querySelector<HTMLElement>('[data-value="b"]')!.click());
    expect(thumbs()).toEqual(before);
    expect(thumbs().map((thumb) => thumb.hasAttribute("data-on"))).toEqual([false, true, false]);
    await finish();
  });

  test("glides the thumb with a transform alone, from where it was to where it is", async () => {
    const { host, act, played, finish } = await mount(false);
    await act(() => host.querySelector<HTMLElement>('[data-value="c"]')!.click());
    expect(played).toHaveLength(1);
    for (const frame of played[0]!) expect(Object.keys(frame)).toEqual(["transform"]);
    expect(String(played[0]![0]!.transform)).toContain("translateX(");
    expect(played[0]![1]!.transform).toBe("none");
    await finish();
  });

  test("moves the thumb with no animation when the reader asks for less motion", async () => {
    const { host, act, played, finish } = await mount(true);
    await act(() => host.querySelector<HTMLElement>('[data-value="c"]')!.click());
    expect(played).toHaveLength(0);
    expect(host.querySelector('[data-value="c"] [data-pill]')!.hasAttribute("data-on")).toBe(true);
    await finish();
  });

  test("steps with the arrow keys, Home and End, and wraps at the ends", async () => {
    const { host, act, finish } = await mount(false);
    const press = (key: string) => act(() => host.querySelector('[role="tablist"]')!.dispatchEvent(new KeyboardEvent("keydown", { key, bubbles: true })));
    const chosen = () => [...host.querySelectorAll<HTMLElement>('[role="tab"]')].findIndex((tab) => tab.getAttribute("aria-selected") === "true");
    await press("ArrowRight");
    expect(chosen()).toBe(1);
    await press("End");
    expect(chosen()).toBe(2);
    await press("ArrowRight");
    expect(chosen()).toBe(0);
    await press("ArrowLeft");
    expect(chosen()).toBe(2);
    await press("Home");
    expect(chosen()).toBe(0);
    await finish();
  });
});
