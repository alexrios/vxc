import { readFileSync } from "node:fs";
import { join } from "node:path";
import { escapeMdx } from "../src/markdown";
import { linters as describe, reviveRules } from "./linter-descriptions";

const repo = join(import.meta.dir, "../../..");

type Lang = "en" | "pt";
type Check = { id: string; description?: string; tags?: string[] };
type Linter = { name: string; kind: string; module: string; license: string; deprecated: boolean; status: string; vxlint: string };
export type Reference = { path: string; en: Fields; pt: Fields };
type Fields = { title: string; description: string; body: string };

const inventory = JSON.parse(readFileSync(join(repo, "lint/coverage/golangci.json"), "utf8")) as { peer: string; linters: Linter[] };
const checks = JSON.parse(readFileSync(join(repo, "lint/coverage/checks.json"), "utf8")) as Record<string, Check[]>;
const rulePath = "/docs/guide/linter/rules";
const base = "guide/linter/linters";

const text: Record<Lang, Record<string, string>> = {
  en: {
    linter: "Linter", checks: "Checks", check: "Check", id: "Id", what: "What it checks", kind: "Kind", upstream: "Upstream", licence: "Licence", native: "Native", hosted: "Hosted", tags: "Tags", note: "Note",
    deprecated: "deprecated", nonDefault: "off by default", rule: "rule",
  },
  pt: {
    linter: "Linter", checks: "Verificações", check: "Verificação", id: "Id", what: "O que verifica", kind: "Tipo", upstream: "Projeto de origem", licence: "Licença", native: "Nativo", hosted: "Hospedado", tags: "Etiquetas", note: "Nota",
    deprecated: "descontinuado", nonDefault: "desligada por padrão", rule: "regra",
  },
};

const cell = (s: string) => escapeMdx(s).replace(/\|/g, "\\|").replace(/\n/g, " ");
const stop = new Set("a an the of to if that with for in on by and or when which as is are from than inside outside into instead more less its their only not be was across between after before without de do da para que com em e ou o um uma os as no na por se mais menos sem".split(" "));
const brief = (text: string, max = 6): string => {
  const words = (text.split(/;|: | - |\. /)[0] ?? text).trim().split(/\s+/);
  if (words.length <= max) return words.join(" ");
  const cut = words.slice(0, max);
  const at = cut.findIndex((w, i) => i >= 2 && /^(that|which|when|where|because|if|with|than|inside|outside|de|que|quando|com|dentro|fora)$/i.test(w));
  if (at > 0) cut.length = at;
  while (cut.length > 3 && (stop.has(cut[cut.length - 1]!.toLowerCase()) || /,$/.test(cut[cut.length - 1]!))) cut.pop();
  return cut.join(" ").replace(/,$/, "");
};
const pick = (pair: [string, string], lang: Lang) => pair[lang === "en" ? 0 : 1];

const covered = inventory.linters.filter((l) => l.kind === "linter" && ["native", "hosted", "partial"].includes(l.status)).sort((a, b) => a.name.localeCompare(b.name));
const rules = new Set(
  readFileSync(join(repo, "docs/site/content/docs/guide/linter/rules/meta.json"), "utf8").match(/"([a-z-]+)"/g)!.map((s) => s.slice(1, -1)),
);

type Family = { linter: string; title: Record<Lang, string>; intro: Record<Lang, string>; groups?: { prefix: string; title: Record<Lang, string> }[]; columns: ("description" | "tags")[]; upstream: string; licence: string };

const families: Family[] = [
  {
    linter: "staticcheck",
    title: { en: "staticcheck checks", pt: "Verificações do staticcheck" },
    intro: { en: "Every Staticcheck check runs: `SA` bugs, `S` simplifications, `ST` style and `QF` quick fixes. A check marked off by default needs a config that enables it.", pt: "Todas as verificações do Staticcheck rodam: `SA` bugs, `S` simplificações, `ST` estilo e `QF` correções rápidas. Uma verificação marcada como desligada por padrão precisa de uma configuração que a ligue." },
    groups: [
      { prefix: "SA", title: { en: "SA: bugs and suspicious code", pt: "SA: bugs e código suspeito" } },
      { prefix: "S1", title: { en: "S: simplifications", pt: "S: simplificações" } },
      { prefix: "ST", title: { en: "ST: style", pt: "ST: estilo" } },
      { prefix: "QF", title: { en: "QF: quick fixes", pt: "QF: correções rápidas" } },
    ],
    columns: ["description"],
    upstream: "https://staticcheck.dev",
    licence: "MIT",
  },
  {
    linter: "govet",
    title: { en: "govet analyzers", pt: "Analisadores do govet" },
    intro: { en: "Every `go vet` analyzer runs; the `govet` settings `enable`, `disable`, `enable-all` and `disable-all` choose which.", pt: "Todos os analisadores do `go vet` rodam; as opções do `govet` `enable`, `disable`, `enable-all` e `disable-all` escolhem quais." },
    columns: ["description"],
    upstream: "https://pkg.go.dev/golang.org/x/tools/go/analysis/passes",
    licence: "BSD-3-Clause",
  },
  {
    linter: "gocritic",
    title: { en: "gocritic checkers", pt: "Verificadores do gocritic" },
    intro: { en: "Every go-critic checker runs. Tags: `diagnostic` likely bugs, `style` and `opinionated` taste, `performance` slow code, `experimental` may change. The `gocritic` settings `enabled-checks`, `disabled-checks`, `enabled-tags` and `disabled-tags` choose which.", pt: "Todos os verificadores do go-critic rodam. Etiquetas: `diagnostic` prováveis bugs, `style` e `opinionated` gosto, `performance` código lento, `experimental` pode mudar. As opções do `gocritic` `enabled-checks`, `disabled-checks`, `enabled-tags` e `disabled-tags` escolhem quais." },
    columns: ["description", "tags"],
    upstream: "https://github.com/go-critic/go-critic",
    licence: "MIT",
  },
  {
    linter: "gosec",
    title: { en: "gosec rules", pt: "Regras do gosec" },
    intro: { en: "Every gosec rule runs, `G1xx` to `G6xx`, plus the taint analyzers `G7xx`; the `gosec` settings `includes` and `excludes` choose which.", pt: "Todas as regras do gosec rodam, de `G1xx` a `G6xx`, mais os analisadores de fluxo contaminado `G7xx`; as opções do `gosec` `includes` e `excludes` escolhem quais." },
    columns: ["description"],
    upstream: "https://github.com/securego/gosec",
    licence: "Apache-2.0",
  },
  {
    linter: "revive",
    title: { en: "revive rules", pt: "Regras do revive" },
    intro: { en: "Every revive rule runs when the `revive` settings list it or `enable-all-rules` is on.", pt: "Toda regra do revive roda quando as opções do `revive` a listam ou `enable-all-rules` está ligado." },
    columns: ["description"],
    upstream: "https://github.com/mgechev/revive",
    licence: "MIT",
  },
];

function describeCheck(f: Family, c: Check, lang: Lang): string {
  if (f.linter === "revive") {
    const pair = reviveRules[c.id];
    if (!pair) throw new Error(`revive rule ${c.id} has no description in scripts/linter-descriptions.ts`);
    return pair[lang === "en" ? 0 : 1];
  }
  if (!c.description) throw new Error(`${f.linter} check ${c.id} has no description`);
  return c.description;
}

function familyPage(f: Family, lang: Lang): string {
  const t = text[lang];
  const list = checks[f.linter] ?? [];
  if (!list.length) throw new Error(`lint/coverage/checks.json has no checks for ${f.linter}`);
  const table = (rows: Check[]) => [
    `| ${t.id} | ${t.check} |${f.columns.includes("tags") ? ` ${t.tags} |` : ""}`,
    `|---|---|${f.columns.includes("tags") ? "---|" : ""}`,
    ...rows.map((c) => {
      const desc = cell(brief(describeCheck(f, c, lang))) + (c.tags?.includes("non-default") ? ` (${t.nonDefault})` : "");
      const tags = f.columns.includes("tags") ? ` ${(c.tags ?? []).map((x) => `\`${x}\``).join(", ")} |` : "";
      return `| \`${c.id}\` | ${desc} |${tags}`;
    }),
  ];
  const head = [`${f.intro[lang]} ${lang === "en" ? "Upstream" : "Projeto de origem"}: [${f.linter}](${f.upstream}).`];
  if (!f.groups) return [...head, "", `## ${lang === "en" ? `${list.length} checks` : `${list.length} verificações`}`, "", ...table(list)].join("\n");
  const sections = f.groups.map((g) => {
    const rows = list.filter((c) => c.id.startsWith(g.prefix));
    return [`## ${g.title[lang]} (${rows.length})`, "", ...table(rows)].join("\n");
  });
  if (f.groups.reduce((n, g) => n + list.filter((c) => c.id.startsWith(g.prefix)).length, 0) !== list.length) throw new Error(`${f.linter}: a check matches no group`);
  return [...head, "", ...sections].join("\n\n");
}

const multi = new Map(families.map((f) => [f.linter, f]));

function indexPage(lang: Lang): string {
  const t = text[lang];
  const native = covered.filter((l) => l.status === "native").length;
  const intro =
    lang === "en"
      ? `vxlint runs all ${native} linters of ${inventory.peer} natively. Each keeps its golangci-lint name, so a \`.golangci.yml\` and \`//nolint:name\` comments keep working.`
      : `O vxlint executa nativamente os ${native} linters do ${inventory.peer}. Cada um mantém o nome do golangci-lint, então um \`.golangci.yml\` e os comentários \`//nolint:nome\` continuam valendo.`;
  const rows = covered.map((l) => {
    const pair = describe[l.name];
    if (!pair) throw new Error(`linter ${l.name} has no description in scripts/linter-descriptions.ts`);
    const fam = multi.get(l.name);
    const name = fam ? `[\`${l.name}\`](/docs/${base}/${l.name})` : `\`${l.name}\``;
    const kind = l.status === "native" ? t.native : t.hosted;
    const rule = l.status === "native" && rules.has(l.vxlint) ? ` ([\`${l.vxlint}\`](${rulePath}/${l.vxlint}), ${t.rule})` : "";
    const count = fam ? `[${checks[l.name]!.length}](/docs/${base}/${l.name})` : "";
    const flag = l.deprecated ? ` (${t.deprecated})` : "";
    return `| ${name}${flag} | ${cell(brief(pick(pair, lang), 9))} | ${kind}${rule} | ${count} | ${l.license} |`;
  });
  const unknown = Object.keys(describe).filter((n) => !covered.some((l) => l.name === n));
  if (unknown.length) throw new Error(`scripts/linter-descriptions.ts describes linters that vxlint does not run: ${unknown.join(", ")}`);
  const stale = Object.keys(reviveRules).filter((n) => !checks.revive!.some((c) => c.id === n));
  if (stale.length) throw new Error(`scripts/linter-descriptions.ts describes revive rules that do not exist: ${stale.join(", ")}`);
  const note =
    lang === "en"
      ? "Descriptions are written for vxlint or come from each linter's permissive upstream. The licence column is the upstream's; a GPL upstream is reimplemented, never hosted."
      : "As descrições foram escritas para o vxlint ou vêm do projeto de origem permissivo de cada linter. A coluna de licença é a do projeto de origem; um projeto GPL é reimplementado, nunca hospedado.";
  return [
    intro,
    "",
    `## ${lang === "en" ? "All linters" : "Todos os linters"}`,
    "",
    `| ${t.linter} | ${t.what} | ${t.kind} | ${t.checks} | ${t.licence} |`,
    "|---|---|---|---|---|",
    ...rows,
    "",
    `## ${lang === "en" ? "Sources of the descriptions" : "Origem das descrições"}`,
    "",
    note,
  ].join("\n");
}

export function linterReferences(): Reference[] {
  const out: Reference[] = [
    {
      path: `${base}/index`,
      en: { title: "Linters", description: "Every golangci-lint linter vxlint runs, with its upstream and licence.", body: indexPage("en") },
      pt: { title: "Linters", description: "Todos os linters do golangci-lint que o vxlint executa, com o projeto de origem e a licença.", body: indexPage("pt") },
    },
  ];
  for (const f of families) {
    const n = checks[f.linter]!.length;
    out.push({
      path: `${base}/${f.linter}`,
      en: { title: f.title.en, description: `Every ${f.linter} check vxlint runs: ${n} checks with one line each.`, body: familyPage(f, "en") },
      pt: { title: f.title.pt, description: `Todas as verificações do ${f.linter} que o vxlint executa: ${n} verificações com uma linha cada.`, body: familyPage(f, "pt") },
    });
  }
  return out;
}

export const linterMeta = () => ({ title: "Linters", pages: families.map((f) => f.linter) });
