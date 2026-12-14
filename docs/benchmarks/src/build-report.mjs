/** Builds index.html from report.html, data.json, i18n.json and history.jsonl, plus test counts from git ls-files.
 * data.json `market[tool]`, all optional: {title, notes, accessed, landscape, bigCompanies, borrow, peers:{direct,reference}, protocol, completeness}; see README. */
import { readRecords } from "./records.mjs";
import { execFileSync } from "node:child_process";
import { readFileSync, writeFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const here = dirname(fileURLToPath(import.meta.url));
const fonts = join(here, "..", "..", "assets", "src", "node_modules", "@fontsource");
const faces = [
  ["Space Grotesk", 500, "space-grotesk/files/space-grotesk-latin-500-normal.woff2"],
  ["Space Grotesk", 700, "space-grotesk/files/space-grotesk-latin-700-normal.woff2"],
  ["Noto Sans", 400, "noto-sans/files/noto-sans-latin-400-normal.woff2"],
  ["Noto Sans", 600, "noto-sans/files/noto-sans-latin-600-normal.woff2"],
  ["JetBrains Mono", 400, "jetbrains-mono/files/jetbrains-mono-latin-400-normal.woff2"],
  ["JetBrains Mono", 500, "jetbrains-mono/files/jetbrains-mono-latin-500-normal.woff2"],
  ["JetBrains Mono", 700, "jetbrains-mono/files/jetbrains-mono-latin-700-normal.woff2"],
];

const css = faces
  .map(([family, weight, file]) => {
    const b64 = readFileSync(join(fonts, file)).toString("base64");
    return `@font-face{font-family:"${family}";font-weight:${weight};font-style:normal;font-display:swap;src:url(data:font/woff2;base64,${b64}) format("woff2")}`;
  })
  .join("\n");

const inline = (file) => JSON.stringify(JSON.parse(readFileSync(join(here, file), "utf8"))).replace(/</g, "\\u003c");
const keys = (o, p = "") => Object.entries(o).flatMap(([k, v]) => (v && typeof v === "object" ? keys(v, `${p}${k}.`) : [`${p}${k}`]));
const i18n = JSON.parse(inline("i18n.json"));
const want = keys(i18n.messages[i18n.default].ui).sort().join("\n");
for (const l of i18n.locales) {
  if (keys(i18n.messages[l.tag].ui).sort().join("\n") !== want) throw new Error(`i18n.json: the ui keys of ${l.tag} differ from ${i18n.default}`);
}
const mascot = join(here, "..", "..", "assets", "mascot");
const hats = JSON.stringify(Object.fromEntries([1, 2, 3, 4, 5, 6, 7, 8, 9].flatMap((n) => ["light", "dark"].map((k) => [`${k}${n}`, `data:image/png;base64,${readFileSync(join(mascot, `vx-platypus-hat-0${n}.png`)).toString("base64")}`]))));
const data = inline("data.json");
const history = JSON.stringify(
  readRecords(join(here, "..", "history.jsonl")).map(({ samples, env, command, provenance, ...row }) => row),
).replace(/</g, "\\u003c");
const root = join(here, "..", "..", "..");
const tracked = execFileSync("git", ["ls-files", "-z"], { cwd: root, encoding: "utf8", maxBuffer: 64 * 1024 * 1024 }).split("\0").filter(Boolean);
const tests = tracked.filter((f) => f.endsWith("_test.go")).map((f) => ({ f, src: readFileSync(join(root, f), "utf8") }));
const kinds = { Test: /^func Test[A-Z_]\w*\(/gm, Fuzz: /^func Fuzz[A-Z_]\w*\(/gm, Benchmark: /^func Benchmark[A-Z_]\w*\(/gm };
const funcs = (src, kind) => (src.match(kinds[kind]) || []).length;
const sum = (list, kind) => list.reduce((n, t) => n + funcs(t.src, kind), 0);
const parityTagged = tests.filter((t) => /^\/\/go:build parity\b/m.test(t.src));
const module = (dir) => {
  const own = tests.filter((t) => t.f.startsWith(`${dir}/`));
  return { tests: sum(own, "Test"), fuzz: sum(own, "Fuzz"), benchmarks: sum(own, "Benchmark"), files: own.length, fixtures: tracked.filter((f) => f.startsWith(`${dir}/`) && f.includes("/testdata/")).length };
};
const bite = tests.find((t) => t.f === "lint/internal/bite/bite_test.go");
const operators = bite ? (bite.src.match(/var operators = map\[string\]string\{([^}]*)\}/) || ["", ""])[1].match(/^\s*"\w+":/gm) || [] : [];
const rules = tracked.filter((f) => /^lint\/rules\/([^/]+)\/\1\.go$/.test(f)).length;
const scale = JSON.stringify({
  modules: { lint: module("lint"), bench: module("bench"), kit: module("kit"), fmt: module("fmt"), parser: module("parser"), test: module("test") },
  parity: { files: parityTagged.length, tests: sum(parityTagged, "Test") },
  bite: { rules, operators: operators.length, checks: rules * operators.length },
  breaking: { tests: sum(tests.filter((t) => t.f.startsWith("lint/internal/breaking/")), "Test") },
});
const html = readFileSync(join(here, "report.html"), "utf8")
  .replace('<style id="fonts"></style>', () => `<style>${css}</style>`)
  .replace('<script type="application/json" id="i18n"></script>', () => `<script type="application/json" id="i18n">${inline("i18n.json")}</script>`)
  .replace('<script type="application/json" id="hats"></script>', () => `<script type="application/json" id="hats">${hats}</script>`)
  .replace('<script type="application/json" id="data"></script>', () => `<script type="application/json" id="data">${data}</script>`)
  .replace('<script type="application/json" id="scale"></script>', () => `<script type="application/json" id="scale">${scale}</script>`)
  .replace('<script type="application/json" id="history"></script>', () => `<script type="application/json" id="history">${history}</script>`);

writeFileSync(join(here, "..", "index.html"), html);
console.log(`docs/benchmarks/index.html: ${(html.length / 1024).toFixed(0)} KiB`);
