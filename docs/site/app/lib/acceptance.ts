import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { benchmarksDir } from './bench';
import { metrics, phases, type Acceptance, type Cell, type Metric, type NotTimed, type ParityPath, type Phase, type Row, type Spread, type Verdict } from './acceptance-model';

/** The folder under docs/benchmarks/acceptance of the run the site publishes. */
export const acceptanceRun = '2026-12-15';

type Stat = { median: number };
type Side = { wallS: Stat; cpuS: Stat; memMiB: Stat };
type PhaseData = { golangci: Side; vxc: Side; ratio: Record<Metric, number | null>; verdict: Record<Metric, string | null>; cohort: { vcpus: number; goVersion: string } };
type RepoData = { repo: string; commit: string; goFiles: number; config: string; configVersion?: string; comparable: boolean } & Partial<Record<Phase, PhaseData>>;
type Summary = {
  meta: { runUrl: string; vxcCommit: string; goVersion: string; golangciVersion: string; runsRequested: number; generatedAt: string };
  hardware: { totalJobs: number; globalModalVcpus: number; cpuBreakdown: { cpuModel: string; jobs: number }[] };
  aa: { noiseBand: Record<Phase, Record<Metric, number>> };
  overall: { totalRepos: number; comparableRepos: number };
  repos: RepoData[];
  notComparableRepos: { repo: string; kind: string; reason: string }[];
};
type ParityData = { run: string; summary: string; excluded: number; headline: ParityPath[]; repos: { repo: string }[] };

const field: Record<Metric, keyof Side> = { wall: 'wallS', cpu: 'cpuS', mem: 'memMiB' };

const verdicts: Record<string, Verdict> = { 'vxc faster': 'faster', tie: 'tie', 'vxc slower': 'slower', 'not assessed': 'unassessed' };

const median = (values: number[]) => {
  const v = [...values].sort((a, b) => a - b);
  const mid = v.length >> 1;
  return v.length % 2 ? v[mid]! : (v[mid - 1]! + v[mid]!) / 2;
};

function cell(p: PhaseData, m: Metric): Cell {
  const ratio = p.ratio[m];
  const verdict = verdicts[p.verdict[m] ?? ''];
  if (ratio === null || !verdict) throw new Error(`acceptance: a comparable repository has no ${m} ratio or verdict`);
  return { peer: p.golangci[field[m]].median, ours: p.vxc[field[m]].median, ratio, verdict };
}

function spread(rows: Row[], phase: Phase, m: Metric): Spread {
  const cells = rows.map((r) => r.cells[phase][m]);
  const ratios = cells.map((c) => c.ratio);
  const count: Record<Verdict, number> = { faster: 0, tie: 0, slower: 0, unassessed: 0 };
  for (const c of cells) count[c.verdict]++;
  return { median: median(ratios), min: Math.min(...ratios), max: Math.max(...ratios), below: ratios.filter((x) => x < 1).length, count };
}

function reasonOf(entry: { repo: string; kind: string; reason: string }, repo: RepoData | undefined): NotTimed['reason'] {
  if (entry.kind === 'missing') return repo?.configVersion === '1' ? 'v1-config' : 'missing';
  if (/typecheck/.test(entry.reason)) return 'typecheck';
  if (/parity run failed/.test(entry.reason)) return 'tool-failed';
  if (/diagnostics differ/.test(entry.reason)) return 'diagnostics';
  if (/verdict is known/.test(entry.reason)) return 'known';
  throw new Error(`acceptance: no reason class for ${entry.repo}: ${entry.kind}, ${entry.reason}`);
}

const goOf = (v: string) => /go(\d+\.\d+(?:\.\d+)?)/.exec(v)?.[1] ?? '';

const versions = (rows: Row[]) => [...new Set(rows.map((r) => r.go))].sort();

const order: NotTimed['reason'][] = ['typecheck', 'v1-config', 'tool-failed', 'diagnostics', 'known', 'missing'];

/** Reads the published acceptance run: the benchmark summary of vxlint against golangci-lint and the parity headline of the same release. */
export function readAcceptance(dir: string = benchmarksDir(), run: string = acceptanceRun): Acceptance {
  const base = join(dir, 'acceptance', run);
  const s = JSON.parse(readFileSync(join(base, 'bench-summary.json'), 'utf8')) as Summary;
  const parity = JSON.parse(readFileSync(join(base, 'parity.json'), 'utf8')) as ParityData;
  const rows: Row[] = s.repos
    .filter((r) => r.comparable)
    .map((r) => ({
      repo: r.repo,
      commit: r.commit,
      goFiles: r.goFiles,
      config: r.config,
      go: goOf(r.cold!.cohort.goVersion),
      cells: Object.fromEntries(phases.map((phase) => [phase, Object.fromEntries(metrics.map((m) => [m, cell(r[phase]!, m)]))])) as Row['cells'],
    }))
    .sort((a, b) => b.goFiles - a.goFiles || a.repo.localeCompare(b.repo));
  const byRepo = new Map(s.repos.map((r) => [r.repo, r]));
  const groups = new Map<NotTimed['reason'], string[]>();
  for (const e of s.notComparableRepos) {
    const reason = reasonOf(e, byRepo.get(e.repo));
    groups.set(reason, [...(groups.get(reason) ?? []), e.repo]);
  }
  const runId = /\/runs\/(\d+)/.exec(s.meta.runUrl)?.[1] ?? '';
  return {
    run: {
      id: runId,
      data: `docs/benchmarks/acceptance/${run}/bench-summary.json`,
      date: s.meta.generatedAt.slice(0, 10),
      vxc: s.meta.vxcCommit,
      peer: /version (\d+\.\d+\.\d+)/.exec(s.meta.golangciVersion)?.[1] ?? '',
      go: goOf(s.meta.goVersion),
      vcpus: s.hardware.globalModalVcpus,
      waves: s.meta.runsRequested,
      jobs: s.hardware.totalJobs,
      cpus: s.hardware.cpuBreakdown.map((c) => c.cpuModel),
    },
    toolchains: { judged: versions(rows.filter((r) => r.cells.cold.wall.verdict !== 'unassessed')), unjudged: versions(rows.filter((r) => r.cells.cold.wall.verdict === 'unassessed')) },
    total: s.overall.totalRepos,
    comparable: s.overall.comparableRepos,
    bands: s.aa.noiseBand,
    spread: Object.fromEntries(phases.map((phase) => [phase, Object.fromEntries(metrics.map((m) => [m, spread(rows, phase, m)]))])) as Acceptance['spread'],
    rows,
    notTimed: order.flatMap((reason) => (groups.has(reason) ? [{ reason, repos: groups.get(reason)!.sort((a, b) => a.localeCompare(b)) }] : [])),
    parity: { run: parity.run, data: parity.summary, repos: new Set(parity.repos.map((r) => r.repo)).size, excluded: parity.excluded, paths: parity.headline },
  };
}
