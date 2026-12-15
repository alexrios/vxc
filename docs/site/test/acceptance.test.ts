import { describe, expect, test } from "bun:test";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { acceptanceRun, readAcceptance } from "../app/lib/acceptance";
import { aheadOnAll, fill, metrics, phases, provenAhead, runTokens, type Acceptance } from "../app/lib/acceptance-model";
import { ui } from "../app/lib/ui";

const dir = join(import.meta.dir, "../../benchmarks");
const root = join(import.meta.dir, "../../..");
const run = readAcceptance(dir);
const summary = JSON.parse(readFileSync(join(dir, "acceptance", acceptanceRun, "bench-summary.json"), "utf8"));
const verdictKey = { faster: "vxcFaster", tie: "tie", slower: "vxcSlower", unassessed: "notAssessed" } as const;

describe("readAcceptance", () => {
  test("keeps every comparable repository and only those", () => {
    expect(run.rows.length).toBe(summary.overall.comparableRepos);
    expect(run.comparable).toBe(summary.overall.comparableRepos);
    expect(run.total).toBe(summary.overall.totalRepos);
  });

  test("gives each phase and metric the median and the verdict counts the run reports", () => {
    for (const p of phases)
      for (const m of metrics) {
        const want = summary.overall[p][m];
        const got = run.spread[p][m];
        expect(got.median).toBeCloseTo(want.stats.median, 4);
        expect(got.min).toBeCloseTo(want.stats.min, 4);
        expect(got.max).toBeCloseTo(want.stats.max, 4);
        for (const [v, key] of Object.entries(verdictKey)) expect(got.count[v as keyof typeof verdictKey]).toBe(want[key]);
      }
  });

  test("names a reason for every repository without a ratio", () => {
    const named = run.notTimed.flatMap((g) => g.repos);
    expect(named.length).toBe(run.total - run.comparable);
    expect(new Set(named)).toEqual(new Set(summary.notComparableRepos.map((r: { repo: string }) => r.repo)));
    if (run.run.waves > 1) expect(run.notTimed.map((g) => g.reason)).not.toContain("missing");
  });

  test("publishes a one-run preview only with the lead that says it has no noise band", () => {
    if (run.run.waves !== 1) return;
    expect(ui.en.acceptance.leadOneRun).toContain("One run has no noise band");
    expect(ui["pt-br"].acceptance.leadOneRun).toContain("Uma execução não tem faixa de ruído");
  });

  test("states the parity headline of the same release as the committed parity run", () => {
    const parity = JSON.parse(readFileSync(join(dir, "acceptance", acceptanceRun, "parity.json"), "utf8"));
    const committed = JSON.parse(readFileSync(join(root, parity.summary), "utf8"));
    expect(run.parity.paths).toEqual(committed.headline);
    expect(parity.repos).toEqual(committed.repos.map((r: { repo: string; path: string; verdict: string }) => ({ repo: r.repo, path: r.path, verdict: r.verdict })));
    expect(parity.vxcCommit).toBe(summary.meta.vxcCommit);
    expect(run.run.vxc).toBe(summary.meta.vxcCommit);
  });
});

describe("provenAhead", () => {
  const worse = (a: Acceptance, phase: "cold" | "edit", ratio: number, verdict: "faster" | "slower" | "tie" | "unassessed"): Acceptance => {
    const s = a.spread[phase].wall;
    return { ...a, spread: { ...a.spread, [phase]: { ...a.spread[phase], wall: { ...s, min: ratio, count: { ...s.count, [verdict]: s.count[verdict] + 1 } } } } };
  };

  test("holds for this run: every comparable repository ahead in wall and CPU time, cold and after an edit", () => {
    expect(provenAhead(run)).toBe(true);
  });

  describe("when one repository is slower beyond the noise band", () => {
    test("does not hold", () => {
      expect(provenAhead(worse(run, "edit", 0.8, "slower"))).toBe(false);
    });
  });

  describe("when one repository's ratio is at or below 1 without a verdict", () => {
    test("does not hold", () => {
      expect(aheadOnAll(worse(run, "cold", 0.97, "unassessed").spread.cold.wall)).toBe(false);
      expect(provenAhead(worse(run, "cold", 1, "tie"))).toBe(false);
    });
  });
});

describe("the landing copy of the run", () => {
  test("names as faster only the repositories beyond the noise band, and counts the ones not judged, in wall and CPU time, cold and after an edit", () => {
    const comparable = summary.repos.filter((r: { comparable: boolean }) => r.comparable);
    const counts = (verdict: string) =>
      (["cold", "edit"] as const).flatMap((p) => (["wall", "cpu"] as const).map((m) => comparable.filter((r: Record<string, { verdict: Record<string, string> }>) => r[p]!.verdict[m] === verdict).length));
    expect(runTokens(run).faster).toBe(String(Math.min(...counts("vxc faster"))));
    expect(runTokens(run).unjudged).toBe(String(Math.max(...counts("not assessed"))));
    expect(Number(runTokens(run).faster) + Number(runTokens(run).unjudged)).toBe(run.comparable);
  });

  test("names no number by hand: every placeholder is filled from the run", () => {
    for (const lang of ["en", "pt-br"] as const) {
      const t = ui[lang].acceptance;
      for (const text of [...t.lines, ...t.fallback, t.lead, t.leadFallback]) {
        expect(fill(text, runTokens(run))).not.toMatch(/\{\w+\}/);
        expect(text.replace(/\{\w+\}/g, "")).not.toMatch(/\d/);
      }
    }
  });
});
