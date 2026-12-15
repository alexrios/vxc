import { afterAll, beforeAll, describe, expect, test } from "bun:test";
import { GlobalRegistrator } from "@happy-dom/global-registrator";
import { readFileSync } from "node:fs";
import { join } from "node:path";

beforeAll(() => GlobalRegistrator.register({ width: 390, height: 800 }));
afterAll(() => GlobalRegistrator.unregister());

const css = readFileSync(join(import.meta.dir, "../app/app.css"), "utf8");
const source = readFileSync(join(import.meta.dir, "../app/components/install-tabs.tsx"), "utf8");
const TABS = { go: "go install", mise: "mise", script: "Install script", brew: "Homebrew", agent: "Set up with your agent" };
const NAMES = Object.keys(TABS);

function rulesOf(text: string, selector: string): string[] {
  const escaped = selector.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
  return [...text.matchAll(new RegExp(`(?:^|[}\\n])\\s*${escaped}\\s*\\{([^{}]*)\\}`, "g"))].map((match) => match[1]!);
}

function styleProblems(text: string): string[] {
  const problems: string[] = [];
  const agent = rulesOf(text, ".command[data-kind='agent'] code").join(";");
  if (!/overflow:\s*hidden/.test(agent) || !/text-overflow:\s*ellipsis/.test(agent)) problems.push("the agent line can wrap or scroll instead of ending in an ellipsis");
  if (!/visibility:\s*hidden/.test(rulesOf(text, ".swap[data-off]").join(";"))) problems.push("the hidden copy action leaves the flow");
  if (/\.install-panel\[data-on\]|\.install-panels\b|\.install-coming|\.command-agent|\.agent-line|--agent-lines?\b|\.agent-text|\.agent-more/.test(text)) problems.push("the styles still carry the panels of the old install block");
  if (/\.install-panel[^{]*\{[^}]*animation/.test(text)) problems.push("the install panel runs an animation of its own");
  return problems;
}

async function mount() {
  const React = await import("react");
  const { createRoot } = await import("react-dom/client");
  const { act } = await import("react");
  const { InstallTabs } = await import("../app/components/install-tabs");
  (globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;
  const host = document.createElement("div");
  document.body.append(host);
  const root = createRoot(host);
  await act(() => root.render(React.createElement(InstallTabs, { lang: "en", label: "Install", tabs: TABS, coming: "Coming soon.", copy: "Copy", copied: "Copied" })));
  const choose = (name: string) => act(() => host.querySelector<HTMLElement>(`[data-value="${name}"]`)!.click());
  const finish = async () => {
    await act(() => root.unmount());
    host.remove();
  };
  return { host, choose, finish, act };
}

describe("the install block", () => {
  test("has one panel with one box, whose styles keep the agent line to one line and the hidden action in its place", () => {
    expect(styleProblems(css)).toEqual([]);
  });

  test("is caught by the guard when the agent line can wrap or a panel animates in again", () => {
    expect(styleProblems(css.replace("text-overflow: ellipsis;\n}\n.command[data-kind='coming']", "}\n.command[data-kind='coming']"))).toEqual(["the agent line can wrap or scroll instead of ending in an ellipsis"]);
    expect(styleProblems(`${css}\n.install-panel { animation: results-in 0.3s; }`)).toEqual(["the install panel runs an animation of its own"]);
    expect(styleProblems(`${css}\n.install-panels { display: grid; }`)).toEqual(["the styles still carry the panels of the old install block"]);
  });

  test("keeps the very same panel, box, text element and copy button through every tab change, so nothing remounts", async () => {
    const { host, choose, finish } = await mount();
    const panel = host.querySelector(".install-panel");
    const box = host.querySelector(".install-panel .command");
    const code = box!.querySelector("code");
    const copy = box!.querySelector("button");
    expect(host.querySelectorAll(".install-panel")).toHaveLength(1);
    for (const chosen of [...NAMES, ...[...NAMES].reverse()]) {
      await choose(chosen);
      expect(host.querySelectorAll(".install-panel")).toHaveLength(1);
      expect(host.querySelector(".install-panel")).toBe(panel);
      expect(host.querySelector(".install-panel .command")).toBe(box);
      expect(box!.querySelector("code")).toBe(code);
      expect(box!.querySelector("button")).toBe(copy);
    }
    await finish();
  });

  test("swaps only the text and the copy label: the command, the note and the one-line agent prompt, each from its tab", async () => {
    const { host, choose, finish } = await mount();
    const box = () => host.querySelector(".install-panel .command")!;
    const text = () => box().querySelector("code")!.textContent;
    await choose("go");
    expect(text()).toContain("go install vxc.versatile.sh/cmd/vxc@latest");
    await choose("mise");
    expect(text()).toContain("mise use -g go:vxc.versatile.sh/cmd/vxc@latest");
    await choose("script");
    expect(text()).toContain("curl -fsSL vxc.versatile.sh/install | sh");
    expect(box().getAttribute("data-kind")).toBe("command");
    expect(box().querySelector<HTMLButtonElement>("button")!.disabled).toBe(false);
    await choose("brew");
    expect(text()).toBe("Coming soon.");
    expect(box().getAttribute("data-kind")).toBe("coming");
    expect(box().querySelector<HTMLButtonElement>("button")!.disabled).toBe(true);
    expect(box().querySelector("button")!.getAttribute("aria-hidden")).toBe("true");
    await choose("agent");
    expect(text()).toBe("Copy a setup prompt for your coding agent");
    expect(box().querySelector(".swap .idle")?.textContent).toBe("Copy");
    expect(box().querySelector<HTMLButtonElement>("button")!.disabled).toBe(false);
    await choose("go");
    expect(box().querySelector(".swap .idle")?.textContent).toBe("Copy");
    await finish();
  });

  test("points every tab at the one panel and names the chosen tab as its label", async () => {
    const { host, choose, finish } = await mount();
    const panel = host.querySelector<HTMLElement>(".install-panel")!;
    expect(panel.getAttribute("role")).toBe("tabpanel");
    for (const chosen of NAMES) {
      await choose(chosen);
      const tab = host.querySelector<HTMLElement>(`[data-value="${chosen}"]`)!;
      expect(tab.getAttribute("aria-controls")).toBe(panel.id);
      expect(panel.getAttribute("aria-labelledby")).toBe(tab.id);
      expect(panel.hasAttribute("inert")).toBe(false);
      expect(panel.hasAttribute("aria-hidden")).toBe(false);
    }
    await finish();
  });

  test("runs no effect of its own on mount, so a tab change re-runs nothing", () => {
    expect(source).not.toMatch(/useEffect|useLayoutEffect/);
    expect(source).not.toMatch(/\bkey=\{/);
  });

  test("draws every kind of text in the one command box, never a second box for the note", async () => {
    const React = await import("react");
    const { renderToStaticMarkup } = await import("react-dom/server");
    const { InstallTabs } = await import("../app/components/install-tabs");
    const html = renderToStaticMarkup(React.createElement(InstallTabs, { lang: "en", label: "Install", tabs: TABS, coming: "Coming soon.", copy: "Copy", copied: "Copied" }));
    expect(html.match(/class="install-panel"/g)).toHaveLength(1);
    expect(html.match(/class="command bubble"/g)).toHaveLength(1);
    expect(html).not.toContain("install-coming");
  });

  test("renders the same segmented control as the hero card's tabs", async () => {
    const { host, finish } = await mount();
    expect(host.querySelector('[role="tablist"]')!.getAttribute("data-component")).toBe("segmented");
    await finish();
  });
});
