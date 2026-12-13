import { existsSync, mkdirSync, mkdtempSync, readdirSync, readFileSync, rmSync, statSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join, relative } from "node:path";
import { spawnSync } from "node:child_process";
import { hiddenTools, isToolShown } from "../src/visibility";
import { withoutBenchName } from "../src/hidden-names";
import { escapeMdx, goOnly, neutralNames, rewriteLinks, sections, stripTitle, stripComments } from "../src/markdown";
import { usageTable } from "./vxlint-usage";
import { releasesPage, writePartials } from "./changes";
import { linterMeta, linterReferences } from "./linter-reference";
import { rulesPt } from "./linter-rules-pt";
import { assemble, readSource } from "../src/i18n";

const repo = join(import.meta.dir, "../../..");
const out = join(import.meta.dir, "../content/docs");
const read = (path: string) => readFileSync(join(repo, path), "utf8");
const written: string[] = [];

type Fields = { title: string; description: string; status?: string; draft?: boolean };

const hiddenName = new RegExp(`\\b(${hiddenTools.join("|")})\\b`, "i");
const hiddenListed = new RegExp(`(,| and| or)\\s*(\`(${hiddenTools.join("|")})[^\`]*\`|\\b(${hiddenTools.join("|")})\\b)(?![\\w'-])(\\s*\\([^)]*\\))?|\`[^\`]*(${hiddenTools.join("|")})[^\`]*\`,\\s*|\\b(${hiddenTools.join("|")}),\\s*`, "gi");
const hiddenColumn = new Set(hiddenTools.map((tool) => tool.replace(/^vx/, "")));

/** Prose that names a hidden tool, as source text → site text per page; a sentence is never dropped by itself, and an entry that no longer matches fails the generator. */
const proseRewrites: Record<string, Array<[string, string]>> = {
  "guide/linter/configuration": [
    ["up to the module root, vxfmt from the current directory up to the filesystem root, vxtest from the run directory up to the repository root.", "up to the module root and vxfmt from the current directory up to the filesystem root."],
    ["test:\n  granularity: test\n  vet: auto\n  ignore: [docs/**, '*.md']\n", ""],
  ],  "contribute/index": [],
  "guide/usecases": [
    ["The same edits through the formatter and test incumbents,", "The same edits through the formatter incumbents,"],
    ["This pass measured the lint pair only; vxfmt and vxtest are measured in their own sections.", "This pass measured the lint pair only; vxfmt is measured in its own section."],
  ],
  "learn/benchmark-methodology": [
    ["[same-work cases](#same-work-cases)", "[same-work cases](https://github.com/versatile-sh/vxc/blob/main/docs/benchmarks/methodology.md#same-work-cases)"],
    ["[Statistics of a case](#statistics-of-a-case)", "[Statistics of a case](https://github.com/versatile-sh/vxc/blob/main/docs/benchmarks/methodology.md#statistics-of-a-case)"],
    ["`studies/go-versatile-lint/notes/vxtest-market.md`, ", ""],
    ["The gofmt, goimports and `go test` runs of the same edit are recorded beside it, with no vxc side until vxfmt and vxtest ship", "The gofmt and goimports runs of the same edit are recorded beside it, with no vxc side in this pass"],
    ["its formatter and test rows hold the incumbent's time only. vxfmt and vxtest against their incumbents are measured in their own sections of results.md.", "its formatter rows hold the incumbent's time only. vxfmt against its incumbents is measured in its own section of results.md."],
    ["shown), and vxtest's as its own process against the go command, test binaries excluded (design decisions I1 and I6, 2026-11-22).", "shown; design decisions I1, 2026-11-22)."],
  ],
};

/** Sections that belong to a hidden tool though their heading does not name it, per page. */
const hiddenSections: Record<string, string[]> = {
  "learn/architecture": ["Test selection"],
  "learn/benchmark-methodology": ["Reproduce", "Same-work cases"],
};

/** Table rows and column headers of a hidden tool that do not name it, per page. */
const hiddenRows: Record<string, RegExp> = {
  "learn/architecture": /^\| (`test` )?\| `test\//,
};
const hiddenColumnHeaders: Record<string, string[]> = {
  "guide/usecases": ["`go test`"],
  "guide/benchmarks": ["`go test`"],
};

const unresolvedProse: string[] = [];

function applyRewrites(body: string, path: string): string {
  let text = body;
  for (const [from, to] of proseRewrites[path] ?? []) {
    if (!text.includes(from)) fail(`proseRewrites["${path}"] no longer matches the source: ${from.slice(0, 80)}`);
    text = text.replace(from, () => to);
  }
  return text;
}

function dropHidden(body: string, path: string): string {
  const out: string[] = [];
  body = applyRewrites(body, path);
  let fenced = false;
  let skipLevel = 0;
  let columns: number[] = [];
  let item = false;
  for (const rawLine of body.split("\n")) {
    if (/^\s*```/.test(rawLine)) fenced = !fenced;
    const line = fenced || /^\s*(```|#{1,6}\s)/.test(rawLine) ? rawLine : withoutBenchName(rawLine);
    const heading = !fenced && /^(#{1,6})\s/.exec(line);
    if (heading) {
      item = false;
      if (skipLevel && heading[1].length > skipLevel) continue;
      skipLevel = 0;
      if (hiddenName.test(line) || hiddenSections[path]?.includes(line.replace(/^#+\s+/, "").trim())) {
        skipLevel = heading[1].length;
        continue;
      }
    }
    if (skipLevel) continue;
    if (fenced || /^\s*```/.test(line)) {
      if (!hiddenName.test(line)) out.push(line);
      continue;
    }
    if (/^\s*\|/.test(line)) {
      const cells = line.trim().replace(/^\||\|$/g, "").split("|");
      const hiddenHeader = (c: string) => hiddenColumn.has(c.trim()) || (hiddenColumnHeaders[path] ?? []).some((h) => c.trim().startsWith(h));
      if (!columns.length && cells.some(hiddenHeader)) {
        columns = cells.map((c, i) => (hiddenHeader(c) ? i : -1)).filter((i) => i >= 0);
      }
      if (hiddenRows[path]?.test(line)) continue;
      if (columns.length) {
        out.push(`|${cells.filter((_, i) => !columns.includes(i)).join("|")}|`);
        continue;
      }
      const row = line.replace(hiddenListed, "");
      if (!hiddenName.test(row)) out.push(row);
      continue;
    }
    columns = [];
    if (/^\s*([-*]|\d+\.)\s/.test(line)) {
      item = hiddenName.test(line);
      if (!item) out.push(line);
      continue;
    }
    if (item && /^\s+\S/.test(line)) continue;
    item = false;
    if (!hiddenName.test(line)) {
      out.push(line);
      continue;
    }
    unresolvedProse.push(`${path}\n  ${line}`);
  }
  return out.join("\n").replace(/\n{3,}/g, "\n\n");
}

function page(path: string, fm: Fields, body: string, from: string, pt?: { fm: Fields; body: string }) {
  const lines = ["---", `title: ${JSON.stringify(fm.title)}`, `description: ${JSON.stringify(fm.description)}`];
  if (fm.status) lines.push(`status: ${fm.status}`);
  if (fm.draft) lines.push("draft: true");
  lines.push(`source: ${JSON.stringify(from)}`, "---", "", dropHidden(body, path).trim(), "");
  const file = join(out, `${path}.mdx`);
  mkdirSync(dirname(file), { recursive: true });
  if (/^(guide\/linter\/|guide\/benchmarks$|learn\/benchmark-methodology$|learn\/performance$)/.test(path) && internal.test(body)) fail(`${path} names an internal tool`);
  const en = lines.join("\n");
  writeFileSync(file, en);
  written.push(relative(out, file));
  if (pt) writeFileSync(file.replace(/\.mdx$/, ".pt-br.mdx"), twin(en, pt, path, from));
}

function twin(en: string, pt: { fm: Fields; body: string }, path: string, from: string): string {
  const source = readSource(en);
  const ptLines = ["---", `title: ${JSON.stringify(pt.fm.title)}`, `description: ${JSON.stringify(pt.fm.description)}`, `source: ${JSON.stringify(from)}`, "---", "", pt.body.trim(), ""];
  const translated = readSource(ptLines.join("\n"));
  if (translated.sections.length !== source.sections.length) fail(`${path}: the pt-br text has ${translated.sections.length} sections, the English ${source.sections.length}`);
  const done = new Map<string, string>([[source.meta.hash, translated.meta.text]]);
  source.sections.forEach((sec, i) => done.set(sec.hash, translated.sections[i]!.text));
  return assemble(source, done);
}

function fromRepo(source: string, text: string): string {
  return escapeMdx(rewriteLinks(stripComments(text), source));
}

const config = read("docs/configuration.md");
const parts = sections(config, 2);
const take = (...names: string[]) => names.map((n) => parts.get(n) ?? fail(`docs/configuration.md has no section "${n}"`)).join("\n\n");

function fail(message: string): never {
  throw new Error(message);
}

const binDir = mkdtempSync(join(tmpdir(), "vxlint-"));
process.on("exit", () => rmSync(binDir, { recursive: true, force: true }));
const bin = join(binDir, "vxlint");
const built = spawnSync("go", ["build", "-o", bin, "./lint/cmd/vxlint"], { cwd: repo, encoding: "utf8" });
if (built.status !== 0) fail(`go build ./lint/cmd/vxlint: ${built.stderr}`);
const demos = join(import.meta.dir, "../testdata");

function session(dir: string, ...commands: string[]): string {
  const lines = commands.flatMap((args) => {
    const cache = mkdtempSync(join(tmpdir(), "vxlint-cache-"));
    const r = spawnSync("sh", ["-c", `"$0" ${args} 2>&1`, bin], { cwd: join(demos, dir), encoding: "utf8", env: { ...process.env, GOFLAGS: "", GOWORK: "off", XDG_CACHE_HOME: cache } });
    rmSync(cache, { recursive: true, force: true });
    if (r.status === null) fail(`vxlint ${args} in testdata/${dir} did not exit`);
    return [`$ vxlint ${args}`, ...(r.stdout.trimEnd() ? [r.stdout.trimEnd()] : []), "$ echo $?", String(r.status)];
  });
  return ["```text", ...lines, "```"].join("\n");
}

function shown(dir: string, file: string, lang: string): string {
  return [`\`\`\`${lang} title="${file}"`, readFileSync(join(demos, dir, file), "utf8").trimEnd(), "```"].join("\n");
}

function migrated(dir: string): string {
  const cache = mkdtempSync(join(tmpdir(), "vxlint-cache-"));
  const r = spawnSync(bin, ["migrate", "-format", "json", "."], { cwd: join(demos, dir), encoding: "utf8", env: { ...process.env, GOFLAGS: "", GOWORK: "off", XDG_CACHE_HOME: cache } });
  rmSync(cache, { recursive: true, force: true });
  const config = (JSON.parse(r.stdout || "{}") as { config?: string }).config;
  if (!config) fail(`vxlint migrate -format json in testdata/${dir} proposed no config: ${r.stderr}`);
  return config.trimEnd();
}

const internal = /\b(vlint|go-lint)\b/;

page(
  "contribute/adding-rules",
  { title: "Adding rules", description: "Write a vxlint rule: the SyntaxRule contract, the folder layout and the four kinds of test." },
  fromRepo("docs/rules/authoring.md", stripTitle(read("docs/rules/authoring.md"))),
  "docs/rules/authoring.md",
);

function contributingBody(): string {
  const parts = sections(neutralNames(stripTitle(read("CONTRIBUTING.md"))), 2);
  const keep = ["Build, test and lint", "Code style", "Commits", "Pull requests", "Changelog fragments", "Licences", "Security"];
  return [
    "Set up the toolchain first: [Development](/docs/contribute/development). Every change passes `mise run check`. By taking part you agree to the [Code of Conduct](https://github.com/versatile-sh/vxc/blob/main/CODE_OF_CONDUCT.md).",
    ...keep.map((name) => parts.get(name) ?? fail(`CONTRIBUTING.md has no section "${name}"`)),
  ].join("\n\n");
}

page(
  "contribute/index",
  { title: "Contributing", description: "The check every change passes, the code rules, the commit style and how a pull request is merged." },
  fromRepo("CONTRIBUTING.md", contributingBody()),
  "CONTRIBUTING.md",
);

page(
  "contribute/security",
  { title: "Security policy", description: "How to report a vulnerability in vxc, and what vxc runs on your machine." },
  fromRepo("SECURITY.md", stripTitle(read("SECURITY.md"))),
  "SECURITY.md",
);

page(
  "learn/architecture",
  { title: "Architecture", description: "The tiers, the Tier S engine and the code layout of vxc." },
  fromRepo("ARCHITECTURE.md", neutralNames(stripTitle(read("ARCHITECTURE.md")))),
  "ARCHITECTURE.md",
);

const results = sections(goOnly(stripTitle(read("docs/benchmarks/results.md"))), 2);
/** Which tool each results.md section belongs to; a section no tool claims and `benchDropped` does not list is left out of the page. */
const benchTools: { id: string; lead: string; component: string; sections: RegExp }[] = [
  { id: "vxlint", lead: "vxlint against golangci-lint and the other Go linters: the same rules, the same findings, then the time.", component: '<AcceptanceRun />\n\n<ToolBenchmarks tool="vxlint" compact />', sections: /^(Same work as golangci-lint|Preliminary scoreboard|Go: the same rule|vxlint performance|Market use cases)/ },
  { id: "vxfmt", lead: "vxfmt against gofmt, gofumpt, goimports, gci and golangci-lint fmt: the same profile, the same unformatted files, then the time.", component: '<ToolBenchmarks tool="vxfmt" />', sections: /^vxfmt/ },
  { id: "vxtest", lead: "vxtest against go test and gotestsum on real etcd commits: the same test results, then the CPU.", component: '<ToolBenchmarks tool="vxtest" />', sections: /^vxtest/ },
  { id: "Parser", lead: "The parser inside vxlint, against go/parser on the same files.", component: '<ToolBenchmarks tool="parser" />', sections: /^$^/ },
  { id: "Resolver", lead: "kit/load, the package loader inside vxlint, against go list: the same packages and fields, then the time.", component: '<ToolBenchmarks tool="resolver" />', sections: /^Package loading/ },
];
const benchHidden = (name: string) => hiddenTools.some((tool) => name.startsWith(tool));
const verdictsIntro = "One line per vxc tool and peer doing the same work: whether the result is the same, then the ratios of the peer over vxc as a range over the measured corpora. Rows marked `pending`, `partial` or `re-measuring` carry no ratio. Targets and reasons: [Benchmark methodology](/docs/learn/benchmark-methodology#verdict-targets).";
const benchSection = (name: string, body: string) => {
  if (name !== "Verdicts") return fromRepo("docs/benchmarks/results.md", body);
  if (!/\nOne line per vxc tool[^\n]*\n/.test(body)) fail("results.md Verdicts section lost its intro paragraph");
  return fromRepo("docs/benchmarks/results.md", body.replace(/\nOne line per vxc tool[^\n]*\n/, `\n${verdictsIntro}\n`));
};

const benchDropped = /^(Preliminary scoreboard|vxlint performance round|Market use cases and savings|vxlint typed tier|vxfmt paired re-measure|vxfmt token check|vxfmt cost breakdown|Lint result cache|Same-work cases|Re-measure list|Scanner SIMD|Measurement backlog|TypeScript linters)/;
const benchHeadline = (re: RegExp) => [...results].filter(([name, body]) => name !== "" && re.test(name) && !benchDropped.test(name) && !benchHidden(name) && !internal.test(body)).map(([name, body]) => benchSection(name, body));

page(
  "guide/benchmarks",
  { title: "Benchmarks", description: "Measured results of vxlint, vxfmt and the package loader against their peers, with corpus and method. A ratio appears only after the same result is proven." },
  [
    fromRepo(
      "docs/benchmarks/results.md",
      [
        "67 of 100 public Go repositories give the same findings under vxlint and golangci-lint 2.15.0, so only those carry a ratio. vxlint was faster on all 67, the lowest at 1.2x, 52 of them beyond the noise band: median 6.80x with empty caches, 2.57x after a one-file edit. The method is in [Benchmark methodology](/docs/learn/benchmark-methodology). Superseded rounds and the cost breakdown stay in [`results.md`](https://github.com/versatile-sh/vxc/blob/main/docs/benchmarks/results.md).",
        "",
        "A ratio is the peer over vxc and appears only where both gave the same result first. Jump to [vxlint](#vxlint), [vxfmt](#vxfmt) or the [resolver](#resolver).",
        "",
        "## How to read the tables",
        "",
        "| Term | Means |",
        "|---|---|",
        "| Same findings | Both tools reported the same findings, checked line by line before timing. Only these rows carry a ratio |",
        "| Warm | The Go build cache is full, as on a developer machine |",
        "| Cold | Build cache and linter cache deleted before each run, as on a CI runner. vxlint has no cache, so warm and cold do the same work |",
        "| `median (min)` | The median run, then the fastest in brackets |",
        "| `Nx, 95% CI [low, high]` | The ratio of the medians and its 95% confidence range |",
        "| `p` | The chance a difference this large is noise (two-sided Mann\u2013Whitney); below 0.05 counts |",
        "| No ratio | Different work: context, not a speedup |",
        "| Inside the noise band | A ratio inside the A/A noise band of its phase and metric is a tie, not a win |",
      ].join("\n"),
    ),
    ...benchHeadline(/^Verdicts$/),
    ...benchTools.filter((t) => isToolShown(t.id)).flatMap((t) => [`## ${t.id}\n\n${t.lead}\n\n${t.component}`, ...benchHeadline(t.sections)]),
  ].join("\n\n"),
  "docs/benchmarks/results.md",
);

page(
  "guide/usecases",
  { title: "Use cases & savings", description: "vxlint against golangci-lint where companies pay for linting: the inner loop, pull-request CI, the monorepo full run, nightlies and the merge queue, then the money and energy." },
  fromRepo(
    "docs/benchmarks/results.md",
    [
      (sections(read("docs/benchmarks/results.md"), 2).get("Market use cases and savings") ?? fail("docs/benchmarks/results.md has no section \"Market use cases and savings\"")).replace(/^## .*\n/, ""),
      "",
      "## Method",
      "",
      "The scripts, the cache state of each case, the prices and the formulas are in [Benchmark methodology](/docs/learn/benchmark-methodology#market-use-cases).",
    ].join("\n"),
  ),
  "docs/benchmarks/results.md",
);

page(
  "learn/benchmark-methodology",
  { title: "Benchmark methodology", description: "The procedure every published number follows: equal work, pinned cores, warm-up, medians and the statistics." },
  fromRepo("docs/benchmarks/methodology.md", goOnly(stripTitle(read("docs/benchmarks/methodology.md"))) + "\n\n## Cases\n\nThe same-work cases (each one job, its peers, five corpora and two scenarios, with their parity and statistics) are written out in [`methodology.md`](https://github.com/versatile-sh/vxc/blob/main/docs/benchmarks/methodology.md#same-work-cases)."),
  "docs/benchmarks/methodology.md",
);

writePartials();

page(
  "guide/releases",
  { title: "Releases", description: "Every notable change to vxc, newest first, in the Keep a Changelog format." },
  releasesPage(read("CHANGELOG.md")),
  "CHANGELOG.md",
);

function usage(...args: string[]) {
  return usageTable(bin, args, repo);
}
const firstClause = (t: string) => {
  const def = /\(default[: ][^)]*\)\s*$/.exec(t)?.[0] ?? "";
  let head = t.replace(/\s*\(default[: ][^)]*\)\s*$/, "").split(/;|\. /)[0]!.replace(/\.$/, "");
  if (head.split(" ").length > 10 && !head.includes(":")) head = head.replace(/^((?:\S+ ){5,}?\S+?)(, | \(| even ).*$/, "$1");
  return def && def.length <= 24 ? `${head} ${def}` : head;
};
const shortRows = (lines: string[]) =>
  lines.map((l) => {
    const m = /^(\| `[^|]*` \| [^|]*\| )(.*) \|$/.exec(l);
    return m && !m[1]!.startsWith("| `-typed-off`") ? `${m[1]}${firstClause(m[2]!)} |` : l;
  });
const splitSentences = (t: string) => t.split(/(?<=[.!?])\s+(?=[A-Z`(])/);
const cap = (cell: string) => {
  const t = cell.trim();
  if (t.length <= 60) return cell;
  let c = t.split(/;|\. /)[0]!.replace(/\.$/, "");
  if (c.length > 70) {
    const stop = /\b(and|or|to|the|of|a|an|in|as|by|with|for|that|is)$/;
    for (const m of c.matchAll(/, | \(|: /g)) {
      const head = c.slice(0, m.index);
      if (m[0] === ", " && c[m.index! + 2] === "`") continue;
      if (head.length >= 30 && head.split(" ").length >= 5) {
        if (!stop.test(head)) c = head;
        break;
      }
    }
  }
  if ((c.match(/\(/g) ?? []).length > (c.match(/\)/g) ?? []).length) c = c.slice(0, c.lastIndexOf("(")).trim();
  if ((c.match(/`/g) ?? []).length % 2) c = c.slice(0, c.lastIndexOf("`")).trim();
  c = c.replace(/\s+(and|or|to|the|of|a|an|in|as|by|with|for|that|is)$/, "");
  return ` ${c} `;
};

/** Cuts source prose for a short page: keeps `n` sentences per paragraph and list item, caps table cells at their first clause, and keeps headings and code whole. */
function slim(text: string, n = 2, middle = false): string {
  let fenced = false;
  return text
    .split(/\n{2,}/)
    .map((block) => {
      if (fenced || /^```/.test(block)) {
        fenced = (block.match(/^```/gm) ?? []).length % 2 === 1 ? !fenced : fenced;
        return block;
      }
      if (/^#{1,6}\s/.test(block)) return block;
      if (block.startsWith("|")) return block.split("\n").map((l) => (l.startsWith("|---") ? l : l.split(/(?<!\\)\|/).map((c, i, a) => (i === a.length - (middle ? 3 : 2) ? cap(c) : c)).join("|"))).join("\n");
      if (/^\s*([-*]|\d+\.)\s/.test(block)) return block.split("\n").map((l) => (/^\s*([-*]|\d+\.)\s/.test(l) ? splitSentences(l).slice(0, n).join(" ") : l)).join("\n");
      return splitSentences(block.replace(/\n/g, " ")).slice(0, n).join(" ");
    })
    .join("\n\n");
}
const dropBlocks = (text: string, ...starts: string[]) => text.split(/\n{2,}/).filter((b) => !starts.some((s) => b.startsWith(s))).join("\n\n");
const noTitle = (t: string) => t.replace(/^## .*\n+/, "");

page(
  "guide/linter/configuration",
  { title: "Configuration", description: "Configure vxlint with a .vxlint.yml: rule levels, options, overrides and excluded files.", status: "available" },
  fromRepo(
    "docs/configuration.md",
    [
      "Reference for `.vxlint.yml`, or the `lint:` section of `vxc.yml`. With no file, vxlint runs golangci-lint's default set. Every key, its type and an example: [Config file reference](/docs/guide/linter/config-file-reference).",
      "",
      slim(dropBlocks(take("Where the file is"), "A linter the config enables", "Add this line", "```yaml\n# yaml-language-server: $schema=https://raw.githubusercontent.com/versatile-sh/vxc/main/docs/vxlint.schema.json"), 1).replace("## Where the file is", "## File location"),
      "",
      slim(dropBlocks(take("One file for the suite: vxc.yml"), "No other top-level", "`run.modules-download-mode`", "Typos fail"), 1),
      "",
      "## Keys",
      "",
      "Every key is described in the [Config file reference](/docs/guide/linter/config-file-reference).",
      "",
      slim(dropBlocks(noTitle(take("Keys")), "|", "A rule that is `off`"), 1),
      "",
      "### Result cache",
      "",
      slim(noTitle(take("Result cache")).split(/\n{2,}/)[0]!, 1) + " See [Cache](/docs/guide/linter/cache).",
      "",
      slim(dropBlocks(take("Categories", "Extends", "Overrides", "Settings", "Globs"), "That is `clock-seam`"), 2),
      "",
      slim(dropBlocks(take("Options"), "The default `deny-import`", "```yaml\noptions:\n  deny-import:"), 2, true),
      "",
      slim(take("Precedence"), 2),
    ].join("\n").replace("(#migrating)", "(/docs/guide/linter/migrate)").replace("[Memory](#memory)", "[Memory](/docs/guide/linter/config-file-reference#memory)"),
  ),
  "docs/configuration.md",
);

page(
  "guide/linter/ignore-comments",
  { title: "Inline ignore comments", description: "Silence a finding with a //nolint comment, with the semantics of golangci-lint.", status: "available" },
  fromRepo("docs/configuration.md", slim(noTitle(take("nolint directives")), 1)) +
    "\n\n" +
    [
      "## Example",
      "",
      shown("shop", "internal/quiet/quiet.go", "go"),
      "",
      "`Stamp`, `Dump` and `init` are silent. In `Home`, the directive covers the `home :=` statement only. In `Log`, it names the wrong rule:",
      "",
      session("shop", "internal/quiet"),
      "",
      "With `nolint-unused` on, a directive that silences nothing is reported once `clock-seam` is out of the run:",
      "",
      shown("shop", "unused.yml", "yaml"),
      "",
      session("shop", "-config unused.yml -rules env-root,nolint-unused internal/quiet"),
      "",
      "## What a directive cannot do",
      "",
      "- Change a rule's options or level: use [`overrides`](/docs/guide/linter/configuration#overrides).",
      "- Turn on a rule that is `off`.",
      "- Span a range: put the directive on the declaration, or before `package` for the whole file.",
    ].join("\n"),
  "docs/configuration.md",
);

page(
  "guide/linter/migrate",
  { title: "Migrate", description: "vxlint migrate reads a golangci-lint, revive or staticcheck config and writes the .vxlint.yml that reproduces it.", status: "available" },
  fromRepo(
    "docs/configuration.md",
    slim(
      noTitle(take("Migrating"))
        .replace(/ A golangci config generated by `vlint golangci` .*? overlay\./, "")
        .split("\n")
        .filter((l) => !internal.test(l))
        .join("\n"),
      1,
    ),
  ) +
    "\n\n" +
    [
      "## Example",
      "",
      shown("legacy", ".golangci.yml", "yaml").replace(' title=".golangci.yml"', ' tab=".golangci.yml"'),
      "",
      ["```yaml tab=\".vxlint.yml\"", migrated("legacy"), "```"].join("\n"),
      "",
      session("legacy", "migrate ."),
      "",
      "## JSON report",
      "",
      "`-format json` prints one object: `sources`, one `items` entry per setting with its `status` (`migrated`, `partial` or `unsupported`), `counts`, the `target` path, the proposed `config` and whether it was `written`.",
      "",
      "## Steps",
      "",
      "1. Run `vxlint migrate .` and read the Partial and Unsupported lists.",
      "2. Run `vxlint migrate -write .`, then `vxlint -full-parse .`, and compare the findings with the old linter.",
      "3. Keep the old linter for the unsupported linters only, and turn the migrated ones off in its config.",
      "4. Leave the `//nolint` comments as they are.",
    ].join("\n"),
  "docs/configuration.md",
);

page(
  "guide/linter/new-code",
  { title: "New code only", description: "Report only the findings on lines a change adds, so a team can adopt vxlint on a codebase with old findings.", status: "available" },
  fromRepo("docs/configuration.md", slim(noTitle(take("New code only")), 2).replace("(see Keys)", "(see [Keys](/docs/guide/linter/configuration#keys))")),
  "docs/configuration.md",
);

const paras = (t: string) => t.trim().split(/\n{2,}/);
const lead = (t: string, n: number, from = 0) => t.split(/(?<=[.!?])\s+(?=[A-Z`(])/).slice(from, from + n).join(" ");
const block = (ps: string[], prefix: string) => ps.find((p) => p.startsWith(prefix)) ?? fail(`docs/configuration.md has no paragraph starting ${JSON.stringify(prefix)}`);
const bullets = (b: string, n = 1) => b.split("\n").map((l) => (l.startsWith("- ") ? `- ${lead(l.slice(2), n)}` : l)).join("\n");
const cutCol = (t: string, col: number) =>
  t
    .split("\n")
    .map((l) => {
      if (!l.startsWith("|") || /^\|[-| ]+\|$/.test(l)) return l;
      const cells = l.slice(2, -2).split(" | ");
      if (cells.length > col) cells[col] = firstClause(cells[col]!);
      return `| ${cells.join(" | ")} |`;
    })
    .join("\n");
const exitRow = (l: string) => {
  const m = /^(\| \d \| )(.*) \|$/.exec(l);
  if (!m) return l;
  const cell = m[2]!.replace(/, as golangci-lint 2\.15\.0 exits/, "").replace(/, as it exits/, "").replace(/: see below/, "").split("; ")[0]!;
  return `${m[1]}${cell}${m[1] === "| 2 | " ? " (see [Failures](#failures))" : ""} |`;
};
const resultCache = take("Result cache").replace(/^## Result cache\n+/, "");
const resultParts = paras(resultCache);
const typedParts = sections(parts.get("Typed analyzers") ?? fail('docs/configuration.md has no section "Typed analyzers"'), 3);
const typedPart = (name: string) => (typedParts.get(name) ?? fail(`"Typed analyzers" of docs/configuration.md has no subsection "${name}"`)).replace(/^### .*\n+/, "");
const engineParts = paras(typedPart("Where the typed engine runs"));
const limitBullets = typedPart("Limits");
const gen = (text: string) => fromRepo("docs/configuration.md", text);
page(
  "guide/linter/cache",
  { title: "Cache", description: "How vxlint caches findings and typed packages, what a key holds, how to share the cache between machines, and where the typed engine runs.", status: "available" },
  [
    "`vxlint` replays the findings of unchanged files instead of parsing them. A run where nothing changed costs the folder walk and one `stat` per file. Output is byte-identical with and without the cache.",
    "",
    "```sh\nvxlint cache stats\nvxlint cache clean\nvxlint -remote-cache s3://bucket/prefix ./...\n```",
    "",
    "## Where it lives",
    "",
    gen(lead(resultParts[0]!, 2)),
    "",
    gen(bullets(block(resultParts, "- `-no-cache`"))),
    "",
    gen(block(resultParts, "The summary line")),
    "",
    "## What a key holds",
    "",
    gen([block(resultParts, "A file's entry"), "", block(resultParts, "- the hash of its bytes"), "", lead(block(resultParts, "So editing"), 1)].join("\n")),
    "",
    "## Typed cache",
    "",
    gen(lead(typedPart("Cache"), 3, 1).replace("neither read nor write it", "neither read nor write `typed/`")),
    "",
    "## Where the typed engine runs",
    "",
    gen(block(engineParts, "Where the typed analyzers run")),
    "",
    gen(block(engineParts, "| `typed-engine`")),
    "",
    gen(block(engineParts, "Five binaries")),
    "",
    gen(block(engineParts, "| Binary")),
    "",
    gen(lead(block(engineParts, "The typed engine executable"), 2)),
    "",
    gen(lead(block(engineParts, "`-loader kit`"), 1)),
    "",
    gen(lead(block(engineParts, "`-typed-off`"), 1) + " Every lever: [CLI reference](/docs/guide/linter/cli)."),
    "",
    "## Share the cache between machines",
    "",
    gen(lead(block(engineParts, "`-remote-cache URL`"), 3)),
    "",
    gen(lead(block(engineParts, "What the remote cache trusts"), 1)),
    "",
    "In CI:",
    "",
    gen(bullets(engineParts[engineParts.findIndex((p) => p.startsWith("Recommended setup")) + 1]!)),
    "",
    "## Limits",
    "",
    gen(bullets(limitBullets)),
  ].join("\n"),
  "docs/configuration.md",
);

const output = take("Output and exit codes").replace(/^## Output and exit codes\n+/, "");
const [formats, codes] = [output.slice(0, output.indexOf("| Exit code")), output.slice(output.indexOf("| Exit code"))];
const formatParts = paras(formats);
const codeParts = paras(codes);
page(
  "guide/linter/exit-codes",
  { title: "Exit codes", description: "What each exit status of vxlint means, and what counts as a failure." },
  [
    "Read the exit status to decide pass or fail.",
    "",
    "```sh\nvxlint ./... ; echo $?\n```",
    "",
    gen(block(codeParts, "| Exit code").split("\n").map(exitRow).join("\n")),
    "",
    gen(lead(block(codeParts, "A golangci-lint config read directly sets"), 2)),
    "",
    "## Failures",
    "",
    gen(lead(block(codeParts, "A failure is reported"), 1)),
    "",
    gen(bullets(block(codeParts, "- A bad flag"))),
    "",
    gen(lead(block(codeParts, "A file that does not parse"), 1)),
    "",
    "## Examples",
    "",
    session("shop", "-rules no-init internal/store"),
    "",
    session("shop", "-format xml ."),
    "",
    "## The totals line",
    "",
    "`errors=` in the totals counts files that failed to load, not findings at `error` level. To count findings by level, read `severity` in [JSON](/docs/guide/linter/output-formats#json).",
    "",
    "## Not available",
    "",
    "A threshold flag other than `-max-warnings N`, and a flag that turns warnings into a failure. To make a rule fail the run, set it to `error`.",
  ].join("\n"),
  "docs/configuration.md",
);

const sarifExcerpt = (() => {
  const r = spawnSync(bin, ["-rules", "clock-seam", "-format", "sarif", "internal/store"], { cwd: join(demos, "shop"), encoding: "utf8", env: { ...process.env, GOFLAGS: "", GOWORK: "off", XDG_CACHE_HOME: mkdtempSync(join(tmpdir(), "vxlint-cache-")) } });
  const log = JSON.parse(r.stdout) as { version: string; runs: Array<{ tool: { driver: { name: string; rules: Array<Record<string, unknown>> } }; results: unknown[] }> };
  const run = log.runs[0]!;
  const rule = run.tool.driver.rules[0]!;
  return JSON.stringify({ version: log.version, runs: [{ tool: { driver: { name: run.tool.driver.name, rules: [{ id: rule.id, helpUri: rule.helpUri, defaultConfiguration: rule.defaultConfiguration, properties: rule.properties }] } }, results: run.results }] }, null, 2);
})();
page(
  "guide/linter/output-formats",
  { title: "Output formats", description: "Text, JSON, SARIF 2.1.0 and GitHub Actions annotations: what -format prints, with real output." },
  [
    "`-format` selects the output on standard output; the totals go to standard error.",
    "",
    "```sh\nvxlint -format json ./...\n```",
    "",
    "| Format | Shape | For |",
    "|---|---|---|",
    "| `text` | `file:line:col: message`, one line per finding | People, editors, `grep` |",
    "| `json` | One array of finding objects | Scripts and coding agents |",
    "| `sarif` | SARIF 2.1.0 log | Code-scanning tools |",
    "| `github` | `::error` and `::warning` workflow commands | Annotations in GitHub Actions |",
    "",
    "Findings are sorted by file, line and column in every format, whatever `-workers` is. Paths are relative to the current folder.",
    "",
    "## golangci-lint config output",
    "",
    gen(lead(block(formatParts, "With a golangci-lint config"), 2)),
    "",
    "The examples below run two rules on one file of an example module.",
    "",
    "## Text",
    "",
    session("shop", "-rules clock-seam,env-root internal/store"),
    "",
    "A finding at `warn` level has `warning:` after the position. The text format does not print the rule id: use `json`.",
    "",
    "## JSON",
    "",
    session("shop", "-rules clock-seam,env-root -format json internal/store"),
    "",
    "| Field | Type | Value |",
    "|---|---|---|",
    "| `file` | string | Path relative to the current folder |",
    "| `line`, `col` | number | 1-based; the column counts bytes |",
    "| `rule` | string | Rule id |",
    "| `severity` | string | `error` or `warning` |",
    "| `message` | string | The finding |",
    "",
    "Standard output is always one valid JSON array: `[]` when nothing is found, and still an array when the run fails. The failure goes to standard error.",
    "",
    "## SARIF",
    "",
    gen(lead(block(formatParts, "The SARIF log"), 1)),
    "",
    "Excerpt of `vxlint -rules clock-seam -format sarif internal/store`, key fields only:",
    "",
    "```json\n" + sarifExcerpt + "\n```",
    "",
    "## GitHub Actions",
    "",
    session("shop", "-rules clock-seam,env-root -format github internal/store"),
    "",
    "vxlint does not detect GitHub Actions by itself: pass `-format github`. See [CI](/docs/guide/linter/ci).",
    "",
    "## Totals only",
    "",
    "`-count` prints the totals line and no finding, with the same exit status:",
    "",
    session("shop", "-count ."),
    "",
    "`files` counts Go files found after `exclude` globs and the skipped folders, `excluded` those left out by build constraints, `bytes` the source read, `findings` every finding printed, `errors` files that failed to load and `warnings` findings at `warn` level.",
  ].join("\n"),
  "docs/configuration.md",
);

page(
  "guide/linter/cli",
  { title: "CLI reference", description: "Every flag of vxlint, read from the binary's own help." },
  fromRepo(
    "README.md",
    [
      "```text",
      `usage: vxlint [run] [flags] [dir]`,
      "```",
      "",
      "`dir` defaults to the current folder. Several paths lint each of them in one run, sharing one load: `vxlint ./cmd ./internal` reports the findings under those two folders only. A path that holds the others stands for all of them.",
      "",
      "Descriptions are cut at the first clause; `vxlint -h` prints the full text.",
      "",
      ...shortRows(usage()),
      "",
      "## golangci-lint command lines",
      "",
      "A leading `run` is accepted and does nothing; the golangci-lint flags with a vxlint name map to it. Any other golangci-lint flag stops the run with exit 2. Full mapping: [Migrate from golangci-lint](/docs/guide/linter/migrate-from-golangci-lint).",
      "",
      rewriteLinks(take("Coming from golangci-lint"), "docs/configuration.md").split("\n").filter((l) => l.startsWith("| golangci-lint command line") || l.startsWith("|---") || (l.startsWith("|") && /Not supported|Different|Works, but/.test(l))).join("\n"),
      "",
      "## Environment",
      "",
      "| Variable | Effect |",
      "|---|---|",
      "| `GOOS`, `GOARCH` | The platform whose build constraints select the files |",
      "| `CGO_ENABLED` | With cgo off, files that import `C` are skipped |",
      "| `GOFLAGS` | Its `-tags` apply unless `-tags` is given |",
      "",
      "Exit statuses: [Exit codes](/docs/guide/linter/exit-codes). Config file: [Configuration](/docs/guide/linter/configuration).",
      "",
      "## vxlint migrate",
      "",
      "```text",
      "usage: vxlint migrate [flags] [dir]",
      "```",
      "",
      ...shortRows(usage("migrate")),
      "",
      "Exit 0 done, 1 nothing to migrate, 2 error (including an existing `.vxlint.yml` without `-force`). See [Migrate](/docs/guide/linter/migrate).",
    ].join("\n"),
  ),
  "vxlint -h",
);

type Node = { description?: string; type?: string; enum?: string[]; default?: unknown; $ref?: string; items?: Node; properties?: Record<string, Node>; propertyNames?: { enum: string[] }; additionalProperties?: Node | boolean; required?: string[] };
type Schema = { properties: Record<string, Node>; definitions: Record<string, Node> & { levels: { propertyNames: { enum: string[] } } } };
const schema = JSON.parse(read("docs/vxlint.schema.json")) as Schema;
const ruleIds = schema.definitions.levels.propertyNames.enum;
const deref = (n: Node): Node => (n.$ref ? deref(schema.definitions[n.$ref.split("/").pop()!]!) : n);
const named = (n: Node): Node => ({ ...deref(n), description: n.description ?? deref(n).description });

function typeOf(raw: Node): string {
  const n = deref(raw);
  if (raw.$ref?.endsWith("/level")) return "`off` \\| `warn` \\| `error`";
  if (raw.$ref?.endsWith("/levels")) return "map of rule id to level";
  if (n.enum) return n.enum.map((v) => `\`${v}\``).join(" \\| ");
  if (n.type === "array") return n.items && deref(n.items).type === "object" ? "list of objects" : "list of strings";
  if (n.type === "object") return "map";
  return n.type ?? "";
}

function keyTable(props: Record<string, Node>, required: string[] = []): string[] {
  return ["| Key | Type | Description |", "|---|---|---|", ...Object.entries(props).map(([k, v]) => `| \`${k}\`${required.includes(k) ? " (required)" : ""} | ${typeOf(v)} | ${(named(v).description ?? "").replace(/\|/g, "\\|")} |`)];
}

const keyExamples: Record<string, string> = {
  extends: "extends: [vxc:recommended, ./lint/base.yml]",
  categories: "categories:\n  restriction: warn\n  pedantic: off",
  settings: "settings:\n  module-prefixes: [github.com/acme]",
  rules: "rules:\n  doc-comment: warn\n  nolint-unused: warn",
  options: "options:\n  clock-seam:\n    allow-dirs: [app, cmd, wiring]",
  overrides: 'overrides:\n  - files: ["internal/legacy/**"]\n    rules: {doc-comment: off}\n    options:\n      forbid-call: {exclude-dirs: [app, cmd, legacy]}',
  severities: 'severities:\n  - path: "_test\\\\.go$"\n    level: warn',
  "full-parse": "full-parse: true",
  cache: "cache: false",
  generated: "generated: strict",
  new: "new: true",
  "new-from-rev": "new-from-rev: origin/main",
  "new-from-merge-base": "new-from-merge-base: origin/main",
  "new-from-patch": "new-from-patch: changes.patch",
  "whole-files": "new: true\nwhole-files: true",
  typed: "typed: [govet, staticcheck]",
  "typed-options": "typed-options:\n  errcheck: {check-type-assertions: true}\n  unused: {field-writes-are-uses: false}",
  "typed-engine": "typed-engine: subprocess",
  "typed-executable": "typed-executable: ../bin/vxlint-typed",
  "uniq-by-line": "uniq-by-line: false",
  "max-same-issues": "max-same-issues: 3",
  "max-issues-per-linter": "max-issues-per-linter: 50",
  "build-tags": "build-tags: [integration]",
  exclude: 'exclude:\n  - vendor/**\n  - "*.pb.go"',
  "exclude-regexp": 'exclude-regexp:\n  - "_gen\\.go$"\n  - "^third_party/"',
  exclusions: 'exclusions:\n  - linters: [errcheck]\n    path: "_test\\.go$"\n  - linters: [errcheck]\n    text: "os\\.Remove"',
  memory: "memory:\n  gc_percent: 200\n  limit: 4GiB",
};

page(
  "guide/linter/config-file-reference",
  { title: "Config file reference", description: "Every key of .vxlint.yml with its type and an example, read from the JSON Schema that editors use." },
  fromRepo(
    "docs/vxlint.schema.json",
    [
      "`.vxlint.yml` is YAML; unknown keys are errors. Add the schema line for editor completion:",
      "",
      "```yaml",
      "# yaml-language-server: $schema=https://raw.githubusercontent.com/versatile-sh/vxc/main/docs/vxlint.schema.json",
      "```",
      "",
      ...Object.entries(schema.properties).flatMap(([key, raw]) => {
        const n = named(raw);
        const extra: string[] = [];
        if (key === "categories") extra.push("Categories: " + n.propertyNames!.enum.map((c) => `\`${c}\``).join(", ") + ". Which rule is in which: [Rules](/docs/guide/linter/rules).", "");
        if (key === "settings") extra.push(...keyTable(n.properties!), "");
        if (key === "overrides") extra.push(...keyTable(deref(n.items!).properties!, deref(n.items!).required), "");
        if (key === "options") extra.push("Each rule's options, types and defaults: its page under [Rules](/docs/guide/linter/rules).", "");
        return [`## \`${key}\``, "", `${typeOf(raw)}. ${["rules", "new", "exclusions", "severities"].includes(key) ? n.description ?? "" : `${firstClause(n.description ?? "")}.`}`, "", ...extra, "```yaml", keyExamples[key] ?? fail(`no example for key ${key}`), "```", ""];
      }),
      "Merging and precedence: [Configuration](/docs/guide/linter/configuration).",
    ].join("\n"),
  ),
  "docs/vxlint.schema.json",
);

const optionRows = (id: string) =>
  (parts.get("Options") ?? "")
    .split("\n")
    .filter((l) => l.startsWith("| `") && l.split("|")[1]!.includes(`\`${id}\``))
    .map((l) => {
      const [, , what, def] = l.split(/(?<!\\)\|/).map((c) => c.trim());
      const at = what!.indexOf(": ");
      const text = what!.slice(at + 2);
      return `| ${what!.slice(0, at)} | ${text.charAt(0).toUpperCase()}${text.slice(1)} | ${def} |`;
    });
const categoryOf = (id: string) => {
  const row = (parts.get("Categories") ?? "").split("\n").map((l) => l.split("|").map((c) => c.trim())).find((c) => c[1] === `\`${id}\``);
  return row?.[2]?.replace(/`/g, "") ?? fail(`docs/configuration.md Categories has no row for ${id}`);
};
const recommendedBlock = /vxc:recommended` turns on[\s\S]*?```yaml\n([\s\S]*?)```/.exec(parts.get("Extends") ?? "")?.[1] ?? fail("docs/configuration.md Extends has no vxc:recommended block");
const recommended = new Map([...recommendedBlock.matchAll(/^\s+(\w+): (off|warn|error)$/gm)].map((m) => [m[1]!, m[2]!]));
const optIn = ["nolint-unused", "max-line-length", "blank-assign", "named-result", "import-policy", "file-header", "decl-groups"];
const defaultOf = (id: string) => (optIn.includes(id) || categoryOf(id) === "perf" ? "off" : "error");
const recommendedOf = (id: string) => recommended.get(categoryOf(id)) ?? fail(`vxc:recommended sets no level for ${categoryOf(id)}`);

const upstream: Record<string, { name: string; url: string }> = {
  "no-init": { name: "gochecknoinits", url: "https://github.com/leighmcculloch/gochecknoinits" },
  "forbid-call": { name: "forbidigo", url: "https://github.com/ashanbrown/forbidigo" },
  "deny-import": { name: "depguard", url: "https://github.com/OpenPeeDeeP/depguard" },
  "import-policy": { name: "depguard", url: "https://github.com/OpenPeeDeeP/depguard" },
  "max-line-length": { name: "lll", url: "https://golangci-lint.run/docs/linters/configuration/#lll" },
  "blank-assign": { name: "dogsled", url: "https://golangci-lint.run/docs/linters/configuration/#dogsled" },
  "named-result": { name: "nonamedreturns", url: "https://golangci-lint.run/docs/linters/configuration/#nonamedreturns" },
  "file-header": { name: "goheader", url: "https://golangci-lint.run/docs/linters/configuration/#goheader" },
  "decl-groups": { name: "grouper", url: "https://golangci-lint.run/docs/linters/configuration/#grouper" },
  "nolint-unused": { name: "nolintlint", url: "https://github.com/golangci/golangci-lint/tree/main/pkg/golinters/nolintlint" },
};

type Rule = { id: string; pkg: string; detail: string };

function goDoc(text: string, anchor: RegExp): string {
  const lines = text.split("\n");
  const at = lines.findIndex((l) => anchor.test(l));
  const doc: string[] = [];
  for (let i = at - 1; i >= 0 && lines[i]!.startsWith("//"); i--) doc.unshift(lines[i]!.replace(/^\/\/ ?/, ""));
  return doc.join(" ");
}

const firstSentence = (text: string) => text.split(/(?<=\.)\s/)[0]!.replace(/; the zero value.*$/, ".");

const rules: Rule[] = readdirSync(join(repo, "lint/rules"))
  .filter((d) => statSync(join(repo, "lint/rules", d)).isDirectory() && !["internal", "testdata"].includes(d) && existsSync(join(repo, "lint/rules", d, `${d}.go`)))
  .map((pkg) => {
    const text = read(`lint/rules/${pkg}/${pkg}.go`);
    const id = /^const Name = "([^"]+)"/m.exec(text)?.[1] ?? fail(`lint/rules/${pkg} has no Name`);
    return { id, pkg, detail: firstSentence(goDoc(text, /^type Rule /).replace(/^Rule reports/, "Reports")) };
  });

for (const id of ruleIds) if (id !== "nolint-unused" && !rules.some((r) => r.id === id)) fail(`schema rule ${id} has no package under lint/rules`);

function ruleDoc(id: string) {
  const path = `docs/rules/${id}.md`;
  const doc = sections(read(path), 2);
  const why = doc.get("Why")?.replace(/^## Why\n+/, "") ?? fail(`${path} has no Why section`);
  const fixtures = [...(doc.get("Examples") ?? "").matchAll(/^- (incorrect|correct): (\S+)$/gm)].map((m) => ({ kind: m[1]!, ref: m[2]! }));
  return { why, options: doc.get("Options")?.replace(/^## Options\n+/, ""), fixtures };
}

function fixtureCode(ref: string) {
  const [path, range] = ref.split(":") as [string, string | undefined];
  const all = readFileSync(join(repo, path), "utf8").trimEnd().split("\n");
  const [from, to] = range ? range.split("-").map(Number) as [number, number] : [1, all.length];
  if (!from || !to || to > all.length) fail(`${ref}: bad line range`);
  const want: { line: number; messages: string[] }[] = [];
  const code = all.slice(from - 1, to).map((line, i) => {
    const m = /^(.*?)\s*\/\/ want (.+)$/.exec(line);
    if (!m) return line;
    want.push({ line: from + i, messages: [...m[2]!.matchAll(/`([^`]+)`/g)].map((x) => x[1]!.replace(/\\(.)/g, "$1")) });
    return m[1]!;
  });
  const title = `${path.replace(/^lint\/rules\/[^/]+\/testdata\//, "")}${range ? `, lines ${from} to ${to}` : ""}`;
  return { block: [`\`\`\`go title="${title}"`, ...code, "```"].join("\n"), want, path };
}

type RuleLang = "en" | "pt";

const ruleText = {
  en: {
    category: "Category", level: "Default level", recommended: "In `vxc:recommended`", upstream: "golangci-lint", none: "None", alias: "also accepted in `//nolint`",
    why: "Why", example: "Example", incorrect: "Incorrect", correct: "Correct", options: "Options", use: "Use", line: "Line", finding: "Finding (pattern)", run: "Run with",
    details: "More", reason: "the reason",
  },
  pt: {
    category: "Categoria", level: "Nível padrão", recommended: "Em `vxc:recommended`", upstream: "golangci-lint", none: "Nenhum", alias: "também aceito em `//nolint`",
    why: "Por quê", example: "Exemplo", incorrect: "Incorreto", correct: "Correto", options: "Opções", use: "Uso", line: "Linha", finding: "Achado (padrão)", run: "Rodando com",
    details: "Mais", reason: "the reason",
  },
} as const;

/** A Why text cut to its first three sentences; a paragraph ending in a colon keeps the block after it. */
function shortWhy(text: string): string {
  const blocks = text.split(/\n\n+/);
  const first = blocks[0]!;
  return first.endsWith(":") && blocks[1] ? `${first}\n\n${blocks[1]}` : first.split(/(?<=[.!?])\s+(?=[A-Z`$"(\[])/)[0]!;
}

function shortCell(line: string): string {
  const cells = line.split(/(?<!\\)\|/);
  if (cells.length < 5 || /^\|[-| ]+\|$/.test(line) || /^\| (Option|Opção) /.test(line)) return line;
  const words = cells[2]!.trim().split(/;|\. |: /)[0]!.split(/\s+/).slice(0, 10);
  while (words.length > 3 && (/^(a|an|the|of|to|if|that|with|for|in|on|by|and|or|de|do|da|para|que|com|em|e|ou)$/i.test(words[words.length - 1]!) || /[,:(]$/.test(words[words.length - 1]!))) words.pop();
  const what = words.join(" ").replace(/[,:]$/, "");
  cells[2] = ` ${what} `;
  return cells.join("|");
}

/** Keeps the tables, the code blocks and the paragraphs that introduce a block; other prose is dropped. */
function optionsBlocks(text: string): string {
  const out: string[] = [];
  let buf: string[] = [];
  let fence = false;
  const flush = () => {
    const block = buf.join("\n").trim();
    buf = [];
    if (block.startsWith("|")) out.push(block.split("\n").map(shortCell).join("\n"));
    else if (block.startsWith("```") && block.split("\n").length <= 9) out.push(block);
  };
  for (const line of text.split("\n")) {
    if (line.startsWith("```")) {
      if (!fence) flush();
      fence = !fence;
      buf.push(line);
      if (!fence) flush();
      continue;
    }
    if (!fence && !line.trim()) flush();
    else buf.push(line);
  }
  flush();
  return out.join("\n\n");
}

function exampleBlock(doc: ReturnType<typeof ruleDoc>, lang: RuleLang, hot: string | undefined): string[] {
  const t = ruleText[lang];
  const smallest = (kind: string) => doc.fixtures.filter((f) => f.kind === kind).map((f) => ({ f, c: fixtureCode(f.ref) })).filter((x) => kind === "correct" || x.c.want.length).sort((x, y) => x.c.block.length - y.c.block.length)[0];
  const bad = smallest("incorrect")?.f;
  const good = smallest("correct")?.f;
  if (!bad) fail("a rule has no incorrect fixture");
  const b = fixtureCode(bad.ref);
  const g = good ? fixtureCode(good.ref) : undefined;
  if (!b.want.length) fail(`an incorrect example has no // want line: ${bad.ref}`);
  if (g?.want.length) fail(`a correct example has a // want line: ${good!.ref}`);
  return [
    ...(hot ? [`${t.run} ${hot}.`, ""] : []),
    `### ${t.incorrect}`,
    "",
    b.block,
    "",
    ...(g ? [`### ${t.correct}`, "", g.block, ""] : []),
  ];
}

function ruleFacts(id: string, lang: RuleLang): string[] {
  const t = ruleText[lang];
  const up = upstream[id];
  return [`${t.category}: [\`${categoryOf(id)}\`](/docs/guide/linter/configuration#categories). ${t.level}: \`${defaultOf(id)}\`. ${t.recommended}: \`${id === "nolint-unused" ? "off" : recommendedOf(id)}\`.${up ? ` ${t.upstream}: [\`${up.name}\`](${up.url}).` : ""}`];
}

function ruleUse(id: string, lang: RuleLang, tail: string[]): string[] {
  return [`## ${ruleText[lang].use}`, "", "```yaml", "rules:", `  ${id}: ${id === "nolint-unused" ? "warn" : "error"}`, "```", "", ...tail];
}

function ruleBody(r: Rule, lang: RuleLang): string {
  const t = ruleText[lang];
  const pt = rulesPt[r.id] ?? (lang === "pt" ? fail(`scripts/linter-rules-pt.ts has no ${r.id}`) : undefined);
  const doc = ruleDoc(r.id);
  const options = optionRows(r.id);
  const why = lang === "en" ? doc.why : pt!.why;
  const hot = /`hot: \[[^`]*\]`/.exec(why)?.[0];
  const optionsText = !options.length ? "" : lang === "en" ? [["| Option | What it does | Default |", "|---|---|---|", ...options].join("\n"), doc.options ?? fail(`docs/rules/${r.id}.md has options in docs/configuration.md but no Options section`)].join("\n\n") : pt!.options;
  return [
    ...ruleFacts(r.id, lang),
    "",
    `## ${t.why}`,
    "",
    `${shortWhy(why)} [${t.details}](https://github.com/versatile-sh/vxc/blob/main/docs/rules/${r.id}.md).`,
    "",
    `## ${t.example}`,
    "",
    ...exampleBlock(doc, lang, hot),
    ...(options.length ? [`## ${t.options}`, "", optionsBlocks(optionsText), ""] : []),
    ...ruleUse(r.id, lang, ["```go", `//nolint:${r.id} // ${t.reason}`, "```"]),
  ].join("\n");
}

for (const r of rules) {
  page(
    `guide/linter/rules/${r.id}`,
    { title: r.id, description: r.detail },
    fromRepo(`lint/rules/${r.pkg}`, ruleBody(r, "en")),
    `lint/rules/${r.pkg}`,
    { fm: { title: r.id, description: rulesPt[r.id]!.description }, body: fromRepo(`lint/rules/${r.pkg}`, ruleBody(r, "pt")) },
  );
}

const nolintUnusedText = {
  en: {
    detail: "Reports a `//nolint` directive that silences nothing. Off by default.",
    reports: "A named directive is judged only for a linter that ran. A bare `//nolint` or `//nolint:all` is judged only when a `.golangci.yml` is read and none of its linters is delegated to golangci-lint.",
    why: "",
    example: "Line 35 holds `//nolint:env-root`, which silences nothing. It is not reported here because `clock-seam` reports on the same line; with `-rules env-root,nolint-unused` it is. The file: [Inline ignore comments](/docs/guide/linter/ignore-comments#example).",
    withConfig: "In an example module, with this config:",
    table: ["| Option | What it does | Default |", "|---|---|---|", "| `allow-unused` | Stops the report of a directive that silences nothing | `false` |", "| `require-explanation` | Reports a directive with no `// reason` | `false` |", "| `require-specific` | Reports a bare directive or one that starts with `all` | `false` |", "| `allow-no-explanation` | Linter names that may go without an explanation, written as in the directive | `[]` |"],
    lead: "Read from `linters.settings.nolintlint` of a `.golangci.yml`:",
    only: "Only the configuration file turns it on: `-rules` does not accept it.",
  },
  pt: {
    detail: "Reporta uma diretiva `//nolint` que não silencia nada. Desligada por padrão.",
    reports: "Uma diretiva com nome só é avaliada para um linter que rodou. Um `//nolint` sem nome ou `//nolint:all` só é avaliado quando um `.golangci.yml` é lido e nenhum de seus linters é delegado ao golangci-lint.",
    why: "Um `//nolint:regra` que não silencia nada sobrou de um código que mudou. Ele esconde o próximo achado real naquela linha e diz ao leitor que uma regra dispara onde não dispara. A regra reporta cada diretiva assim para que seja apagada.",
    example: "A linha 35 tem `//nolint:env-root`, que não silencia nada. Ela não é reportada aqui porque o `clock-seam` reporta na mesma linha; com `-rules env-root,nolint-unused` é. O arquivo: [Comentários de ignore inline](/docs/guide/linter/ignore-comments#example).",
    withConfig: "Em um módulo de exemplo, com esta configuração:",
    table: ["| Opção | O que faz | Padrão |", "|---|---|---|", "| `allow-unused` | Para o relatório de uma diretiva que não silencia nada | `false` |", "| `require-explanation` | Reporta uma diretiva sem `// motivo` | `false` |", "| `require-specific` | Reporta uma diretiva sem nome ou que começa com `all` | `false` |", "| `allow-no-explanation` | Nomes de linter que podem ficar sem explicação, escritos como na diretiva | `[]` |"],
    lead: "Lidas de `linters.settings.nolintlint` de um `.golangci.yml`:",
    only: "Só o arquivo de configuração a liga: `-rules` não a aceita.",
  },
} as const;

function nolintUnusedBody(lang: RuleLang): string {
  const t = ruleText[lang];
  const n = nolintUnusedText[lang];
  return [
    n.detail,
    "",
    ...ruleFacts("nolint-unused", lang),
    "",
    n.reports,
    "",
    `## ${t.why}`,
    "",
    lang === "en" ? ruleDoc("nolint-unused").why : n.why,
    "",
    `## ${t.example}`,
    "",
    n.withConfig,
    "",
    shown("shop", "unused.yml", "yaml"),
    "",
    session("shop", "-config unused.yml internal/quiet"),
    "",
    n.example,
    "",
    `## ${t.options}`,
    "",
    ...n.table,
    "",
    n.lead,
    "",
    "```yaml",
    "options:",
    "  nolint-unused:",
    "    require-specific: true",
    "    require-explanation: true",
    "```",
    "",
    ...ruleUse("nolint-unused", lang, [n.only]),
  ].join("\n");
}

page(
  "guide/linter/rules/nolint-unused",
  { title: "nolint-unused", description: "Reports a //nolint directive that silences nothing. Off by default." },
  fromRepo("docs/configuration.md", nolintUnusedBody("en")),
  "docs/configuration.md",
  { fm: { title: "nolint-unused", description: "Reporta uma diretiva //nolint que não silencia nada. Desligada por padrão." }, body: fromRepo("docs/configuration.md", nolintUnusedBody("pt")) },
);

const ordered = [...rules].sort((a, b) => ruleIds.indexOf(a.id) - ruleIds.indexOf(b.id));
const indexText = {
  en: {
    head: "| Rule | Category | Default | `vxc:recommended` | Options | golangci-lint | Reports |",
    yes: "Yes", no: "No",
    intro: (n: number) => `vxlint ships ${n} rules. With no configuration file none of them runs; levels and options are in [Configuration](/docs/guide/linter/configuration).`,
    note: "`//nolint:<golangci-lint name>` works too, except for `nolint-unused`. No rule has an automatic fix. [Ignore comments](/docs/guide/linter/ignore-comments). [Adding rules](/docs/contribute/adding-rules).",
    categories: "Categories",
    lead: "`categories: {restriction: warn}` sets a whole category; a rule's own entry wins.",
    cols: "| Category | Holds | Rules |",
    none: "None yet",
    names: [["correctness", "Code that is wrong"], ["suspicious", "Code that is probably wrong or hides an input"], ["style", "How code is written, with no change in behaviour"], ["perf", "Code that is slower than it needs to be"], ["restriction", "A construct or a dependency the project bans"], ["pedantic", "Strict checks that can flag valid code"]],
    nolint: "A `//nolint` directive that silences nothing.",
  },
  pt: {
    head: "| Regra | Categoria | Padrão | `vxc:recommended` | Opções | golangci-lint | Reporta |",
    yes: "Sim", no: "Não",
    intro: (n: number) => `O vxlint traz ${n} regras. Sem arquivo de configuração nenhuma roda; níveis e opções estão em [Configuração](/docs/guide/linter/configuration).`,
    note: "`//nolint:<nome do golangci-lint>` também funciona, exceto para `nolint-unused`. Nenhuma regra tem correção automática. [Comentários de ignore](/docs/guide/linter/ignore-comments). [Adicionando regras](/docs/contribute/adding-rules).",
    categories: "Categorias",
    lead: "`categories: {restriction: warn}` define uma categoria inteira; a entrada própria de uma regra vence.",
    cols: "| Categoria | Reúne | Regras |",
    none: "Nenhuma ainda",
    names: [["correctness", "Código que está errado"], ["suspicious", "Código que provavelmente está errado ou esconde uma entrada"], ["style", "Como o código é escrito, sem mudança de comportamento"], ["perf", "Código mais lento do que precisa ser"], ["restriction", "Uma construção ou dependência que o projeto proíbe"], ["pedantic", "Checagens rigorosas que podem marcar código válido"]],
    nolint: "Uma diretiva `//nolint` que não silencia nada.",
  },
} as const;

function rulesIndexBody(lang: RuleLang): string {
  const t = indexText[lang];
  const row = (id: string, reports: string, options: boolean) =>
    `| [\`${id}\`](/docs/guide/linter/rules/${id}) | \`${categoryOf(id)}\` | \`${defaultOf(id)}\` | \`${id === "nolint-unused" ? "off" : recommendedOf(id)}\` | ${options ? t.yes : t.no} | ${upstream[id] ? `\`${upstream[id]!.name}\`` : ""} | ${reports} |`;
  return [
    t.intro(ordered.length + 1),
    "",
    t.head,
    "|---|---|---|---|---|---|---|",
    ...ordered.map((r) => row(r.id, lang === "en" ? r.detail : rulesPt[r.id]!.detail, optionRows(r.id).length > 0)),
    row("nolint-unused", t.nolint, true),
    "",
    t.note,
    "",
    `## ${t.categories}`,
    "",
    t.lead,
    "",
    t.cols,
    "|---|---|---|",
    ...t.names.map(([c, what]) => `| \`${c}\` | ${what} | ${[...ordered.map((r) => r.id), "nolint-unused"].filter((id) => categoryOf(id) === c).map((id) => `\`${id}\``).join(", ") || t.none} |`),
  ].join("\n");
}

page(
  "guide/linter/rules/index",
  { title: "Rules", description: "Every rule vxlint ships: category, default level, options and what it reports." },
  fromRepo("lint/rules", rulesIndexBody("en")),
  "lint/rules",
  { fm: { title: "Regras", description: "Todas as regras que o vxlint traz: categoria, nível padrão, opções e o que reporta." }, body: fromRepo("lint/rules", rulesIndexBody("pt")) },
);

const rulesMeta = { title: "Rules", pages: [...ordered.map((r) => r.id), "nolint-unused"] };
writeFileSync(join(out, "guide/linter/rules/meta.json"), `${JSON.stringify(rulesMeta, null, 2)}\n`);
writeFileSync(join(out, "guide/linter/rules/meta.pt-br.json"), `${JSON.stringify({ ...rulesMeta, title: "Regras" }, null, 2)}\n`);

for (const r of linterReferences()) page(r.path, r.en, r.en.body, "lint/coverage", { fm: r.pt, body: r.pt.body });
writeFileSync(join(out, "guide/linter/linters/meta.json"), `${JSON.stringify(linterMeta(), null, 2)}\n`);
writeFileSync(join(out, "guide/linter/linters/meta.pt-br.json"), `${JSON.stringify(linterMeta(), null, 2)}\n`);

const stale = readdirSync(join(out, "guide/linter/rules")).filter((f) => f.endsWith(".mdx") && !f.endsWith(".pt-br.mdx") && !written.includes(`guide/linter/rules/${f}`));
for (const f of stale) rmSync(join(out, "guide/linter/rules", f));


type Data = {
  roadmap: { title: string; status: string; text: string }[];
  decisions: { title: string; text: string }[];
  tactics: { name: string; hypothesis: string; before: string; after: string; method: string; status: string; why: string }[];
};
const data = JSON.parse(read("docs/benchmarks/src/data.json")) as Data;
const cell = (s: string) => s.replace(/\|/g, "\\|").replace(/\n/g, " ");

page(
  "guide/roadmap",
  { title: "Roadmap", description: "What ships, what is planned and what is only research, as the benchmark report records it.", draft: true },
  fromRepo(
    "docs/benchmarks/src/data.json",
    ["| Item | Status | What |", "|---|---|---|", ...data.roadmap.map((r) => `| ${cell(r.title)} | ${cell(r.status)} | ${cell(r.text)} |`),].join("\n"),
  ),
  "docs/benchmarks/src/data.json",
);

page(
  "learn/performance",
  { title: "Performance", description: "Every optimization tried on vxlint, kept or reverted, with the numbers, and the design patterns behind the engine." },
  fromRepo(
    "docs/benchmarks/src/data.json",
    [
      "Each change to the engine is measured the way [Benchmark methodology](/docs/learn/benchmark-methodology) says, against the previous binary, with identical findings. Reverted levers stay listed: a measured no is a result.",
      "",
      "## How to read a tactic",
      "",
      "| Field | Holds |",
      "|---|---|",
      "| Status | Kept, reverted or not built, and why |",
      "| Hypothesis | What the change should save, and where the time went before it |",
      "| Before, After | The measurement of the previous binary and of the changed one, same corpus, same findings |",
      "| Method | The command, the cores, the number of runs and the statistic |",
      "",
      "A change is kept only when it is faster beyond the noise of the machine and the findings stay byte-identical.",
      "",
      "## Optimization tactics",
      "",
      ...data.tactics.flatMap((t) => [`### ${t.name}`, "", `**${t.status}.** ${t.why}`, "", `- Hypothesis: ${t.hypothesis}`, `- Before: ${t.before}`, `- After: ${t.after}`, `- Method: ${t.method}`, ""]),
      "## Design decisions",
      "",
      ...data.decisions.flatMap((d) => [`### ${d.title}`, "", d.text, ""]),
    ].join("\n"),
  ),
  "docs/benchmarks/src/data.json",
);
console.log(`generated ${written.length} pages in total`);

if (unresolvedProse.length) fail(`prose that names a hidden tool needs an entry in proseRewrites:\n${unresolvedProse.join("\n")}`);
