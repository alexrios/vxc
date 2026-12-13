import { describe, expect, test } from "bun:test";
import { join } from "node:path";
import { buildBench } from "../app/lib/bench";
import { backRow, loadGrid, readGridFile, readRecords } from "../app/lib/grid";
import { defaultSort, filterRows, firstDirection, gridFileSchema, groupOf, isFastestFirst, modes, noFilters, organize, pctBetter, rowSchema, sortRows, takeaway, type RowInput } from "../app/lib/grid-model";

const dir = join(import.meta.dir, "../../benchmarks");
const bench = buildBench(dir);
const records = readRecords(dir);
const grid = loadGrid(bench, dir, () => true);

const ours = records.byId.get("fcc41d79bd")!;
const peer = records.byId.get("fa01134c5b")!;

const input: RowInput = {
  id: "t:cobra:warm",
  tool: "vxlint",
  tier: "S",
  peer_tier: "T",
  use_case: "rules",
  case: "case-1",
  scope: null,
  corpus: "cobra",
  corpus_commit: "adbc881",
  records: { ours: ours.id, peer: peer.id },
  unbacked: null,
  mode: "warm",
  peer: "golangci-lint",
  peer_version: "2.15.0",
  wall_s: { ours: ours.median_s!, peer: peer.median_s! },
  cpu_s: { ours: ours.cpu_s!, peer: peer.cpu_s! },
  rss_mb: { ours: ours.rss_mb!, peer: peer.rss_mb! },
  ratio: ours.ratio,
  pct_better: pctBetter(ours.ratio!),
  rank: { place: 1, of: 2 },
  n: 20,
  equal_output: true,
  findings: 3,
  binary_commit: null,
  prelim: false,
  cache: null,
  load: null,
};

describe("the row schema", () => {
  test("accepts a row built from two records of history.jsonl", () => {
    expect(rowSchema.safeParse(input).success).toBe(true);
  });

  test("rejects a pct_better that is not 100 * (1 - 1/ratio), a typed rule against a syntactic peer, a stray field and a row with neither records nor a reason", () => {
    expect(rowSchema.safeParse({ ...input, pct_better: 50 }).success).toBe(false);
    expect(rowSchema.safeParse({ ...input, tier: "T", peer_tier: "S" }).success).toBe(false);
    expect(rowSchema.safeParse({ ...input, wall: 1 }).success).toBe(false);
    expect(rowSchema.safeParse({ ...input, records: { ours: null, peer: null } }).success).toBe(false);
    expect(rowSchema.safeParse({ ...input, records: { ours: null, peer: null }, unbacked: "raw files only" }).success).toBe(true);
  });

  test("no grid.json ships, and an unknown field of one names its path", () => {
    expect(readGridFile(dir)).toBeNull();
    const bad = gridFileSchema.safeParse({ schema: 1, generated: "x", prices: { usd_per_ci_minute: 0.012, source: "s", accessed: "d" }, rows: [{ ...input, speed: 2 }] });
    expect(bad.success).toBe(false);
  });
});

describe("a row of grid.json against history.jsonl", () => {
  test("takes the commit and the hashes from the records and is legacy while its records are", () => {
    const row = backRow(input, records)!;
    expect(row.backing).toBe("legacy");
    expect(row.binary_commit).toBe("4240f68");
  });

  test("throws on a record id that is not in history.jsonl and on numbers that are not the record's medians", () => {
    expect(() => backRow({ ...input, records: { ours: "0000000000", peer: peer.id } }, records)).toThrow("not in history.jsonl");
    expect(() => backRow({ ...input, wall_s: { ours: 0.001, peer: input.wall_s.peer } }, records)).toThrow("must be their medians");
  });

  test("is dropped when a correction marks one of its records invalid", () => {
    const [bad] = [...records.invalid];
    const rec = records.byId.get(bad!)!;
    const row = { ...input, records: { ours: rec.id, peer: peer.id }, wall_s: { ours: rec.median_s!, peer: peer.median_s! }, cpu_s: { ours: rec.cpu_s!, peer: peer.cpu_s! }, rss_mb: { ours: rec.rss_mb!, peer: peer.rss_mb! } };
    expect(backRow(row, records)).toBeNull();
  });
});

describe("the grid read from the benchmark data", () => {
  test("every row with records carries the medians of those records", () => {
    const backed = grid.rows.filter((r) => r.records.ours && r.records.peer);
    expect(backed.length).toBeGreaterThan(5);
    for (const r of backed) {
      const o = records.byId.get(r.records.ours!)!;
      const p = records.byId.get(r.records.peer!)!;
      expect([r.wall_s.ours, r.wall_s.peer, r.cpu_s.ours, r.cpu_s.peer, r.rss_mb.ours, r.rss_mb.peer]).toEqual([o.median_s!, p.median_s!, o.cpu_s!, p.cpu_s!, o.rss_mb!, p.rss_mb!]);
      expect(r.binary_commit).toBe(o.vxlint_commit || o.gvlint_commit || null);
    }
  });

  test("no row rests on an invalid record, and the invalid kubernetes full run is not drawn", () => {
    for (const r of grid.rows) for (const id of [r.records.ours, r.records.peer]) expect(records.invalid.has(id ?? "")).toBe(false);
    expect(grid.rows.filter((r) => r.use_case === "full-run")).toEqual([]);
  });

  test("marks the rows of the same-work case and the inner loop legacy, and leaves out the pull-request replay, which has no record, as re-measuring", () => {
    const by = (use: string) => grid.rows.filter((r) => r.use_case === use);
    expect(by("rules").length).toBe(6);
    expect(by("inner-loop").length).toBe(2);
    for (const r of [...by("rules"), ...by("inner-loop")]) expect(r.backing).toBe("legacy");
    expect(by("pr-ci")).toEqual([]);
    expect(grid.remeasuring).toBe(2);
  });

  describe("when no record is of the current binary", () => {
    test("shows no row and counts every one as re-measuring", () => {
      const stale = loadGrid(bench, dir, () => false);
      expect(stale.rows).toEqual([]);
      expect(stale.remeasuring).toBe(grid.rows.length + grid.remeasuring);
      expect(stale.summary).toBeNull();
    });
  });

  test("puts golangci-lint on syntax rules in the group of a peer that pays for types, with the ratios results.md publishes", () => {
    expect(new Set(grid.rows.map(groupOf))).toEqual(new Set(["types-unneeded"]));
    const warm = (corpus: string) => grid.rows.find((r) => r.use_case === "rules" && r.corpus === corpus && r.mode === "warm")!;
    expect(warm("cobra").ratio!.toFixed(1)).toBe("14.1");
    expect(warm("prometheus").ratio!.toFixed(1)).toBe("27.8");
    expect(warm("prometheus").rank).toEqual({ place: 1, of: 2 });
    expect(warm("cobra").economics!.usd_saved_1k).toBeCloseTo((1000 * (warm("cobra").wall_s.peer - warm("cobra").wall_s.ours) * 0.012) / 60, 9);
  });

  test("has no summary while the projection's basis row has no current record", () => {
    expect(grid.summary).toBeNull();
  });

  test("every case on the grid has an explanation card in both languages, and nothing names an internal tool", () => {
    for (const id of new Set(grid.rows.map((r) => r.case))) {
      const c = grid.cases[id]!;
      expect(c, id).toBeDefined();
      for (const text of [c.title, c.about, c.finds, c.peer, c.identical]) expect(text.en.length && text["pt-br"].length).toBeGreaterThan(0);
      expect(c.example.length).toBeGreaterThan(0);
    }
    expect(JSON.stringify(grid)).not.toMatch(/\b(vlint|go-lint|oxlint|oxc)\b/);
  });
});

describe("sorting, filtering and grouping", () => {
  test("sorts by a column in either direction, rows with no value last, ties in order", () => {
    const rows = grid.rows.filter((r) => r.use_case === "rules");
    const desc = sortRows(rows, { key: "ratio", dir: "desc" }).map((r) => r.ratio!);
    expect(desc).toEqual([...desc].sort((a, b) => b - a));
    const asc = sortRows(rows, { key: "latency", dir: "asc" }).map((r) => r.wall_s.ours);
    expect(asc).toEqual([...asc].sort((a, b) => a - b));
    const gap = [{ ...rows[0]!, id: "a", ratio: null, pct_better: null }, ...rows];
    expect(sortRows(gap, { key: "ratio", dir: "desc" }).at(-1)!.id).toBe("a");
    expect(sortRows(gap, { key: "ratio", dir: "asc" }).at(-1)!.id).toBe("a");
  });

  test("filters by tool, tier, use case and repository, and organizes into groups and cases without empty ones", () => {
    expect(filterRows(grid.rows, { ...noFilters, corpus: "cobra" }).every((r) => r.corpus === "cobra")).toBe(true);
    expect(filterRows(grid.rows, { ...noFilters, tier: "T" })).toEqual([]);
    const blocks = organize(grid.rows, { key: "ratio", dir: "desc" });
    expect(blocks.map((b) => b.group)).toEqual(["types-unneeded"]);
    expect(blocks[0]!.cases.map((c) => c.id)).toEqual(["case-1", "inner-loop"]);
  });

  test("filters by scenario", () => {
    const present = [...new Set(grid.rows.map((r) => r.mode))];
    expect(present.length).toBeGreaterThan(0);
    for (const mode of present) expect(filterRows(grid.rows, { ...noFilters, mode }).every((r) => r.mode === mode)).toBe(true);
    expect(present.reduce((sum, mode) => sum + filterRows(grid.rows, { ...noFilters, mode }).length, 0)).toBe(grid.rows.length);
    expect(filterRows(grid.rows, { ...noFilters, mode: "all" }).length).toBe(grid.rows.length);
  });

  test("orders by scenario and by tool, the faster row first within each, and by nothing else changing the rows", () => {
    const byScenario = sortRows(grid.rows, { key: "scenario", dir: "asc" });
    const positions = byScenario.map((r) => modes.indexOf(r.mode));
    expect(positions).toEqual([...positions].sort((a, b) => a - b));
    for (const mode of modes) {
      const ratios = byScenario.filter((r) => r.mode === mode).map((r) => r.ratio ?? -1);
      expect(ratios).toEqual([...ratios].sort((a, b) => b - a));
    }
    const tools = sortRows(grid.rows, { key: "tool", dir: "asc" }).map((r) => r.tool);
    expect(tools).toEqual([...tools].sort((a, b) => a.localeCompare(b)));
    expect(sortRows(grid.rows, { key: "tool", dir: "desc" }).map((r) => r.tool)).toEqual([...tools].reverse());
    expect(sortRows(grid.rows, { key: "scenario", dir: "asc" }).map((r) => r.id).sort()).toEqual(grid.rows.map((r) => r.id).sort());
  });

  test("arranges the cases by tool or scenario but keeps the data's order under speedup", () => {
    const base = grid.rows[0]!;
    const rows = [
      { ...base, id: "a", case: "z-case", tool: "vxlint", mode: "cold" as const, ratio: 2, pct_better: pctBetter(2) },
      { ...base, id: "b", case: "a-case", tool: "vxfmt", mode: "warm" as const, ratio: 9, pct_better: pctBetter(9) },
    ];
    const ids = (key: "ratio" | "tool" | "scenario", dir: "asc" | "desc") => organize(rows, { key, dir })[0]!.cases.map((c) => c.id);
    expect(ids("ratio", "desc")).toEqual(["z-case", "a-case"]);
    expect(ids("ratio", "asc")).toEqual(["z-case", "a-case"]);
    expect(ids("tool", "asc")).toEqual(["a-case", "z-case"]);
    expect(ids("tool", "desc")).toEqual(["z-case", "a-case"]);
    expect(ids("scenario", "asc")).toEqual(["a-case", "z-case"]);
  });

  test("the default sort is fastest first, and only it", () => {
    expect(isFastestFirst(defaultSort)).toBe(true);
    expect(isFastestFirst({ key: "ratio", dir: "asc" })).toBe(false);
    expect(isFastestFirst({ key: "tool", dir: firstDirection.tool })).toBe(false);
  });

  test("the takeaway ranges and the equality count follow the rows", () => {
    const k = takeaway(grid.rows.filter((r) => r.case === "case-1"));
    expect(k.faster![0]).toBeCloseTo(14.09, 1);
    expect(k.faster![1]).toBeCloseTo(1961.88, 1);
    expect(k.differ).toBe(0);
    expect(takeaway([{ ...grid.rows[0]!, equal_output: false }]).differ).toBe(1);
  });
});
