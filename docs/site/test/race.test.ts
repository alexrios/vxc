import { describe, expect, test } from "bun:test";
import { copyFileSync, mkdtempSync, readFileSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { acceptanceRun } from "../app/lib/acceptance";
import { buildRace, buildSavings, raceSpec, savingSpec } from "../app/lib/race";
import { defaultTeam, project } from "../app/lib/race-model";
import { readRecords } from "../../benchmarks/src/records.mjs";

const dir = join(import.meta.dir, "../../benchmarks");
const race = buildRace(dir, "en", () => true);
const records = new Map(readRecords(join(dir, "history.jsonl")).map((r) => [r.id, r]));
const big = new Set(["golangci-lint", "go vet", "staticcheck", "gofmt", "goimports", "golangci-lint fmt", "go test", "gotestsum", "go list", "go/packages"]);

describe("buildRace", () => {
  test("shows one tab per tool, headline first, against the most used peers only", () => {
    expect(race.map((t) => t.tool)).toEqual(["vxlint", "vxfmt", "kit/load"]);
    for (const tab of race) for (const p of tab.pairs) expect(big.has(p.peer)).toBe(true);
    expect(race[0]!.pairs[0]!.measured!.ratio).toBeGreaterThan(1000);
  });

  test("pairs each vxc record with the baseline it names, in the same session, corpus, mode and note", () => {
    for (const tab of race)
      for (const p of tab.pairs.filter((x) => x.measured && !x.measured.source)) {
        const ours = records.get(p.measured!.ours.id)!;
        const peer = records.get(p.measured!.peer.id)!;
        expect(peer.tool).toBe(ours.baseline_tool);
        for (const k of ["session", "corpus", "mode", "note"]) expect(peer[k]).toEqual(ours[k]);
        expect(p.measured!.ratio).toBe(ours.ratio as number);
      }
  });

  test("uses the records results.md cites for the same rows", () => {
    const results = readFileSync(join(dir, "results.md"), "utf8");
    const editor = race[0]!.pairs[1]!.measured!;
    expect(results).toContain(`\`${editor.ours.id}\` / \`${editor.peer.id}\``);
  });

  test("keeps a peer with no record as measuring, never a number", () => {
    const vet = race[0]!.pairs.find((p) => p.peer === "go vet")!;
    expect(vet.measured).toBeNull();
  });

  describe("when a correction marks a vxc record invalid", () => {
    test("leaves the pair as measuring instead of drawing it", () => {
      const scratch = mkdtempSync(join(tmpdir(), "race-"));
      for (const f of ["tables.json"]) copyFileSync(join(dir, f), join(scratch, f));
      const fresh = race[0]!.pairs[0]!.measured!.ours.id;
      const correction = JSON.stringify({ source: "correction", invalid: true, corrects: [fresh], note: "test" });
      writeFileSync(join(scratch, "history.jsonl"), `${readFileSync(join(dir, "history.jsonl"), "utf8").trimEnd()}\n${correction}\n`);
      expect(buildRace(scratch, "en", () => true)[0]!.pairs[0]!.measured).toBeNull();
      expect(buildSavings(scratch, "en", () => true).steps.find((s) => s.id === "lint")!.options.map((o) => o.id)).not.toContain("fresh");
    });
  });

  describe("when the records are of an older binary or peer", () => {
    test("draws no record pair and marks each recorded one re-measuring, the calculator with no option but the ones that stand on every record", () => {
      const stale = buildRace(dir, "en", () => false);
      for (const [t, tab] of stale.entries())
        for (const [i, p] of tab.pairs.entries()) {
          if (raceSpec.find((s) => s.id === tab.id)!.pairs[i]!.acceptance) continue;
          expect(p.measured).toBeNull();
          expect(p.remeasuring).toBe(race[t]!.pairs[i]!.measured !== null);
        }
      for (const s of buildSavings(dir, "en", () => false).steps) {
        const everyRecord = new Set(savingSpec.find((spec) => spec.id === s.id)!.options.filter((o) => o.recorded).map((o) => o.id));
        expect(s.options.filter((o) => !o.measured.source && !everyRecord.has(o.id))).toEqual([]);
        expect(s.remeasuring).toBe(true);
      }
    });
  });

  describe("when a pair comes from the published acceptance run", () => {
    test("draws both tools of that repository and phase with the run's own ratio, whatever the records say", () => {
      const stale = buildRace(dir, "en", () => false);
      const run = stale[0]!.pairs.filter((p) => p.measured?.source);
      expect(run.map((p) => p.measured!.mode)).toEqual(["cold", "edit"]);
      for (const p of run) {
        expect(p.measured!.ours.tool).toBe("vxlint");
        expect(p.measured!.peer.tool).toBe("golangci-lint");
        expect(p.measured!.ratio).toBeGreaterThan(1);
        expect(p.measured!.source!.data).toBe(`docs/benchmarks/acceptance/${acceptanceRun}/bench-summary.json`);
      }
    });

    test("marks both sides preliminary while the run holds fewer than three waves", () => {
      const waves = JSON.parse(readFileSync(join(dir, "acceptance", acceptanceRun, "bench-summary.json"), "utf8")).meta.runsRequested;
      for (const p of buildRace(dir, "en", () => false)[0]!.pairs.filter((q) => q.measured?.source)) {
        expect(p.measured!.ours.preliminary).toBe(waves < 3);
        expect(p.measured!.peer.preliminary).toBe(waves < 3);
      }
    });

    test("shows it as measuring when the run's data is not there", () => {
      const scratch = mkdtempSync(join(tmpdir(), "race-"));
      for (const f of ["tables.json", "history.jsonl"]) copyFileSync(join(dir, f), join(scratch, f));
      for (const p of buildRace(scratch, "en", () => true)[0]!.pairs.filter((_, i) => raceSpec[0]!.pairs[i]!.acceptance)) expect(p.measured).toBeNull();
    });
  });

  test("labels every pair in both languages", () => {
    for (const tab of raceSpec) for (const p of tab.pairs) expect(p.setup["pt-br"]).not.toBe(p.setup.en);
  });
});

describe("project", () => {
  const savings = buildSavings(dir, "en", () => true);
  const chosen = savings.steps.map((s) => s.options[0]!.measured);

  test("costs every pipeline with the recorded seconds each step saves", () => {
    const team = { ...defaultTeam, usdPerMinute: savings.usdPerMinute };
    const p = project(team, chosen, savings.wattsPerCpu);
    const wall = chosen.reduce((sum, m) => sum + m.peer.s - m.ours.s, 0);
    expect(p.prRuns).toBe(100 * 1.5 * 4 * 21);
    expect(p.pipelines).toBe(p.prRuns + 20 * 21);
    expect(p.ciMinutes).toBeCloseTo((p.pipelines * wall) / 60, 6);
    expect(p.usd).toBeCloseTo(p.ciMinutes * 0.012, 6);
    expect(p.waitHours).toBeCloseTo((p.prRuns * wall) / 3600, 6);
  });

  describe("with no engineers and no deploys", () => {
    test("saves nothing", () => {
      const p = project({ engineers: 0, prsPerDay: 1.5, runsPerPr: 4, deploysPerDay: 0, days: 21, usdPerMinute: 0.012 }, chosen, savings.wattsPerCpu);
      expect(p.ciMinutes).toBe(0);
      expect(p.kwh).toBe(0);
    });
  });
});
