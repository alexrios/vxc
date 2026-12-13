# Benchmark results

Measured on 2026-11-21 on an 8-core AMD Ryzen 7 5700X with 48 GB of RAM installed (the kernel reports a MemTotal of about 46 GiB because of reserved memory), Linux, following [methodology.md](methodology.md): four physical cores, `nice 19`, one warm-up and five runs, median (minimum). A desktop session was running on the machine.

## Same work as golangci-lint on 100 repositories (GitHub Actions, 2026-12-08)

golangci-lint 2.15.0 (built with Go 1.27.3) and vxlint at vxc `9ccb1ec9` on pinned commits of 100 public Go repositories, each on its own config, in CI run 48100731112 on GitHub-hosted 4-vCPU runners: both tools in the same job, three waves, a ratio of golangci-lint over vxlint per job and the median of the waves per repository, judged against the A/A noise band of its phase and metric. How it runs and what is left out: [the 100-repository run](methodology.md#the-100-repository-run-what-it-covers). Every number is in [`acceptance/2026-12-08/bench-summary.json`](acceptance/2026-12-08/bench-summary.json); the per-repository table is in [`acceptance/2026-12-08/bench-report.md`](acceptance/2026-12-08/bench-report.md). The parity run of the same release, CI run 48100708524, is committed in [`accept/results/2026-12-08-gha/`](../../accept/results/2026-12-08-gha/report.md).

67 of 100 repositories carry a ratio, because both tools gave the same findings there; the other 33 are listed with the reason in the methodology. With empty caches and after a one-file edit, vxlint used less wall time and less CPU time than golangci-lint on 52 of the 67 beyond the noise band, and more on none; the other 15 ran on Go 1.27.4, which has no band, and are not judged. The median wall ratio is 6.80x cold (lowest 1.32x, highest 41.46x) and 2.57x after an edit (lowest 1.27x). On kubernetes (13,980 Go files, no config), golangci-lint took a median 865.2 s cold and vxlint 45.3 s, a median same-job ratio of 19.0x; after an edit, 40.9 s and 10.7 s, 3.66x.

The unchanged rerun and memory are mixed. The median noop wall ratio is 1.97x, but 27 of the 50 judged repositories are ties inside its band (±100%). The median peak-memory ratio is 3.55x cold, 1.98x after an edit and 1.18x on the rerun, where vxlint used more memory than golangci-lint on 11 repositories beyond the band.

## Preliminary scoreboard (2026-11-22, load average 50-75)

PRELIMINARY. Measured on vxc main at 62aa088, outside the measurement lock, on a machine running other heavy work (load average 50 to 75 on 16 threads, other benchmark jobs on the same cores 12-15). Every command ran under `systemd-run --user --scope -p CPUQuota=400% -p MemoryMax=6G -p MemorySwapMax=0` with `nice -n 19 taskset -c 12-15`. CPU-s is user plus system of the whole process tree and peak RSS is the largest of the tree, both from `wait4` (the same numbers as GNU `time -f '%U %S %M'`, which this machine lacks); both stay meaningful under load. Wall time is reported but is noisy and must not be ranked. The clock behind CPU-s ticks at 10 ms, so a ratio over a vxc CPU under 0.015 s is a lower bound. Medians of n runs (n is in each table; less than 5 where the machine was too slow to finish in the time box). No p-values, no confidence intervals. Corpora at their pinned commits, read-only, with `-no-cache` and private caches (copies for the rows that edit or check out). Peers at the mise pins (golangci-lint 2.15.0, go 1.27.3). The medians are in `history.jsonl` under session `preliminary-2026-11-22` (marked `preliminary`); they are legacy records without raw per-run samples, on the re-measure list. A ratio to a vxc CPU under 0.015 s is a lower bound (the clock ticks at 10 ms); a vxc CPU of 0.00 gives no ratio.

Same work: row 1 checked parity first, with the finding lines normalised as in [methodology.md](methodology.md#how-parity-is-proven): cobra 3 findings and etcd 44 findings, equal in both tools, 0 differences. Rows 2 and 3 use the same configuration (`bench/usecases/golangci-equal.yml` against `-rules no-init,forbid-call,deny-import`).

Not measured in this pass (the golangci-lint side did not finish inside the time box on the loaded cores; its cold build of these corpora needs many CPU-minutes): row 1 on prometheus and kubernetes (warm and cold), row 1 cold with n=2 only on cobra and etcd, row 2 only the kubernetes `pkg/features` directory, row 3 vxlint side only (the three prometheus merges 097e4784abcf, 930ee31a6ea0 and 4b8e14e6180f, each with 0 new findings; golangci-lint `--new-from-rev` not timed). Row 5 is not equal work: vxc_parser keeps function bodies lazy and go/parser parses them all; the third and fourth lines are the comparable ones. A process-level number includes reading the files and one untimed warm-up pass. Row 4 `kit/load (own cache)` reads its own on-disk index, primed by one earlier run.

Against v0.3.0 (rows 1 and 2): the CPU of the syntax rules is at or below the 10 ms clock on both versions on these corpora, so no change in CPU-s can be shown yet; v0.3.0 has no cache and no `-no-cache` flag. Peak RSS of main is higher (17-23 MB against 11-12 MB). Rerun on a quiet machine with a larger corpus before claiming an improvement.

**Row 1: golangci-equal rules, cobra and etcd**

<!-- table:preliminary-row-1 -->
| Corpus | Mode | Tool | n | Wall s (noisy) | CPU s | RSS MB | CPU s over vxlint | Record |
|---|---|---|---|---|---|---|---|---|
| cobra | cold | golangci-lint | 2 | 89.61 | 28.50 | 273 | 1139.8x | `d42f6b0c87` legacy |
| cobra | cold | vxlint | 2 | 0.12 | 0.03 | 23 | 1.0x | `b52a2b9557` legacy |
| cobra | warm | golangci-lint | 5 | 5.88 | 0.69 | 122 | 34.5x | `f8e5db3f53` legacy |
| cobra | warm | vxlint | 5 | 0.13 | 0.02 | 23 | 1.0x | `ef13985c9d` legacy |
| cobra | warm | vxlint v0.3.0 | 5 | 0.27 | 0.03 | 12 | 1.5x | `d88f0438c2` legacy |
| etcd | cold | golangci-lint | 2 | 270.25 | 103.88 | 279 | 10387.5x | `53fd900de4` legacy |
| etcd | cold | vxlint | 2 | 0.06 | 0.01 | 17 | 1.0x | `5daa29716d` legacy |
| etcd | warm | golangci-lint | 5 | 5.06 | 1.50 | 220 | 75.0x | `2aabc99990` legacy |
| etcd | warm | vxlint | 5 | 0.08 | 0.02 | 17 | 1.0x | `bb39a55e33` legacy |
| etcd | warm | vxlint v0.3.0 | 5 | 0.07 | 0.01 | 11 | 0.5x | `566ca319ce` legacy |

Generated by `vxbench results` from `history.jsonl`. `legacy`: recorded before the reproduction fields (no scenario, raw samples or pins), on the re-measure list.
<!-- /table -->

**Row 2: kubernetes inner loop**

<!-- table:preliminary-row-2 -->
| Corpus | Mode | Tool | n | Wall s (noisy) | CPU s | RSS MB | CPU s over vxlint | Record |
|---|---|---|---|---|---|---|---|---|
| kubernetes | inner | golangci-lint | 5 | 2.57 | 0.60 | 100 |  | `8c7efd9b3b` legacy |
| kubernetes | inner | vxlint | 5 | 0.05 | 0.00 | 15 |  | `516fb0f996` legacy |
| kubernetes | inner | vxlint v0.3.0 | 5 | 0.12 | 0.02 | 11 |  | `e81026bf22` legacy |

Generated by `vxbench results` from `history.jsonl`. `legacy`: recorded before the reproduction fields (no scenario, raw samples or pins), on the re-measure list.
<!-- /table -->

**Row 3: prometheus, new-from-rev**

<!-- table:preliminary-row-3 -->
| Corpus | Mode | Tool | n | Wall s (noisy) | CPU s | RSS MB | CPU s over vxlint | Record |
|---|---|---|---|---|---|---|---|---|
| prometheus | new-from-rev | vxlint | 5 | 0.32 | 0.05 | 21 | 1.0x | `e83e3063db` legacy |
| prometheus | new-from-rev | vxlint | 5 | 0.58 | 0.14 | 31 | 1.0x | `6771210fbd` legacy |
| prometheus | new-from-rev | vxlint | 5 | 0.29 | 0.05 | 16 | 1.0x | `b011a8186c` legacy |

Generated by `vxbench results` from `history.jsonl`. `legacy`: recorded before the reproduction fields (no scenario, raw samples or pins), on the re-measure list.
<!-- /table -->

**Row 4: kit/load against go list**

<!-- table:preliminary-row-4 -->
| Corpus | Mode | Tool | n | Wall s (noisy) | CPU s | RSS MB | CPU s over kit/load | Record |
|---|---|---|---|---|---|---|---|---|
| cobra | warm | go list | 5 | 1.46 | 0.16 | 32 | 5.3x | `0fac0ad3fb` legacy |
| cobra | warm | kit/load | 5 | 0.49 | 0.03 | 15 | 1.0x | `7a90cadd7a` legacy |
| cobra | warm | kit/load (no cache) | 5 | 0.96 | 0.12 | 17 | 4.0x | `e59e4aa436` legacy |
| etcd | warm | go list | 5 | 5.63 | 0.58 | 65 | 3.1x | `a8c2bed93d` legacy |
| etcd | warm | kit/load | 5 | 2.59 | 0.19 | 21 | 1.0x | `71d7acb05d` legacy |
| etcd | warm | kit/load (no cache) | 5 | 3.78 | 0.49 | 19 | 2.6x | `391f86c808` legacy |
| kubernetes | warm | go list | 3 | 78.64 | 16.03 | 456 | 8.9x | `b2d395fd81` legacy |
| kubernetes | warm | kit/load | 3 | 7.06 | 1.81 | 52 | 1.0x | `4be84e1c60` legacy |
| kubernetes | warm | kit/load (no cache) | 3 | 8.31 | 1.93 | 51 | 1.1x | `54ff2a2f18` legacy |
| prometheus | warm | go list | 5 | 11.40 | 2.65 | 163 | 9.5x | `0c8f90eb79` legacy |
| prometheus | warm | kit/load | 5 | 1.17 | 0.28 | 26 | 1.0x | `707bd6485b` legacy |
| prometheus | warm | kit/load (no cache) | 5 | 5.81 | 1.28 | 31 | 4.6x | `0893cad01a` legacy |

Generated by `vxbench results` from `history.jsonl`. `legacy`: recorded before the reproduction fields (no scenario, raw samples or pins), on the re-measure list.
<!-- /table -->

**Row 5: cobra, warm**

<!-- table:preliminary-row-5-cobra -->
| Tool | n | Wall s (noisy) | CPU s | RSS MB | CPU s over vxc_parser | Record |
|---|---|---|---|---|---|---|
| go/parser (all bodies) | 5 | 0.23 | 0.05 | 17 | 2.5x | `d92c1300ed` legacy |
| shallow + go/parser (vxlint today) | 5 | 0.21 | 0.04 | 18 | 2.0x | `0c77cc1ce8` legacy |
| vxc_parser (lazy bodies) | 5 | 0.16 | 0.02 | 15 | 1.0x | `fe2735fd34` legacy |
| vxc_parser + go/ast converter | 5 | 0.14 | 0.03 | 16 | 1.5x | `287e6f5ddb` legacy |

Generated by `vxbench results` from `history.jsonl`. `legacy`: recorded before the reproduction fields (no scenario, raw samples or pins), on the re-measure list.
<!-- /table -->

**Row 5: etcd, warm**

<!-- table:preliminary-row-5-etcd -->
| Tool | n | Wall s (noisy) | CPU s | RSS MB | CPU s over vxc_parser | Record |
|---|---|---|---|---|---|---|
| go/parser (all bodies) | 5 | 1.13 | 0.36 | 44 | 2.8x | `ccd428f504` legacy |
| shallow + go/parser (vxlint today) | 5 | 0.83 | 0.26 | 41 | 2.0x | `fa4176725d` legacy |
| vxc_parser (lazy bodies) | 5 | 0.49 | 0.13 | 28 | 1.0x | `c7d3721e61` legacy |
| vxc_parser + go/ast converter | 5 | 0.70 | 0.18 | 38 | 1.4x | `e4e2b9b668` legacy |

Generated by `vxbench results` from `history.jsonl`. `legacy`: recorded before the reproduction fields (no scenario, raw samples or pins), on the re-measure list.
<!-- /table -->

**Row 5: kubernetes, warm**

<!-- table:preliminary-row-5-kubernetes -->
| Tool | n | Wall s (noisy) | CPU s | RSS MB | CPU s over vxc_parser | Record |
|---|---|---|---|---|---|---|
| go/parser (all bodies) | 4 | 20.72 | 6.09 | 559 | 2.5x | `f99b6b9e97` legacy |
| shallow + go/parser (vxlint today) | 4 | 15.32 | 4.93 | 559 | 2.1x | `a862c47abe` legacy |
| vxc_parser (lazy bodies) | 4 | 8.18 | 2.40 | 365 | 1.0x | `622df6c351` legacy |
| vxc_parser + go/ast converter | 4 | 10.38 | 3.19 | 558 | 1.3x | `46f8b2eb71` legacy |

Generated by `vxbench results` from `history.jsonl`. `legacy`: recorded before the reproduction fields (no scenario, raw samples or pins), on the re-measure list.
<!-- /table -->

**Row 5: prometheus, warm**

<!-- table:preliminary-row-5-prometheus -->
| Tool | n | Wall s (noisy) | CPU s | RSS MB | CPU s over vxc_parser | Record |
|---|---|---|---|---|---|---|
| go/parser (all bodies) | 5 | 1.81 | 0.61 | 66 | 3.2x | `bd9dd33db2` legacy |
| shallow + go/parser (vxlint today) | 5 | 1.18 | 0.43 | 62 | 2.3x | `3a45b92034` legacy |
| vxc_parser (lazy bodies) | 5 | 0.68 | 0.19 | 42 | 1.0x | `2d4b00c53e` legacy |
| vxc_parser + go/ast converter | 5 | 0.80 | 0.25 | 52 | 1.3x | `ebbb4423b8` legacy |

Generated by `vxbench results` from `history.jsonl`. `legacy`: recorded before the reproduction fields (no scenario, raw samples or pins), on the re-measure list.
<!-- /table -->

## Verdicts

One line per vxc tool and peer doing the same work: whether the result is the same, then the ratios of the peer over vxc (time, CPU time, peak memory) as the range over the measured corpora. A ratio appears only where the same result was proven before timing; `pending`, `partial` and `re-measuring` rows carry none: a ratio comes only from records of the current binary and the current peer version, and a pair whose newest records are older is `re-measuring` until it is recorded again ([methodology.md](methodology.md#now-only)). Generated by `node docs/benchmarks/src/verdicts.mjs` from `history.jsonl`, the parity data and `src/verdict-spec.json`; the targets and their reasons are in [methodology.md](methodology.md#verdict-targets).

<!-- generated: verdicts.mjs -->
| Tool | Peer | Same result | Warm | Cold | CPU | Memory | Cost per 1,000 PRs | Target | Status |
|---|---|---|---|---|---|---|---|---|---|
| vxc_parser | go/parser | yes, 6 corpora |  |  |  |  | not priced yet | none set | partial |
| vxlint | golangci-lint | yes, 5 corpora |  |  |  |  | not priced yet | warm >= 30x: unmeasured; cold >= 100x: unmeasured; cpu >= 30x: unmeasured | re-measuring |
| vxlint | revive | not proven |  |  |  |  | not priced yet | none set | re-measuring |
| vxfmt | gofmt Go 1.27.3 | yes, 5 corpora |  |  |  |  | not priced yet | none set | re-measuring |
| vxfmt | gofumpt v0.12.0 | yes, 5 corpora |  |  |  |  | not priced yet | none set | re-measuring |
| vxfmt | goimports x/tools v0.53.0 | yes, 5 corpora |  |  |  |  | not priced yet | none set | re-measuring |
| vxfmt | gci v0.14.0 | yes, 5 corpora |  |  |  |  | not priced yet | none set | re-measuring |
| vxfmt | golangci-lint fmt 2.15.0 | yes, 5 corpora |  |  |  |  | not priced yet | rerun >= 10x: unmeasured; cold >= 3x: unmeasured | re-measuring |
| kit/load | go list | yes, 5 corpora |  |  |  |  | not priced yet | warm >= 5x: unmeasured | re-measuring |
| kit/load | go list (all fields) | yes, 5 corpora |  |  |  |  | not priced yet | warm >= 5x: unmeasured | re-measuring |
| vxlint | staticcheck | not proven |  |  |  |  | not priced yet | none set | pending |
| vxlint typed tier | staticcheck | not proven |  |  |  |  | not priced yet | warm >= 5x (blocker): unmeasured; ram >= 1x (blocker): unmeasured | pending |
| vxlint typed tier | go vet | not proven |  |  |  |  | not priced yet | none set | pending |
| vxlint typed tier | golangci-lint | not proven |  |  |  |  | not priced yet | none set | pending |
| vxtest | go test | not proven |  |  |  |  | not priced yet | roadmap | pending |
| vxtest | gotestsum | not proven |  |  |  |  | not priced yet | none set | pending |
| vxtest | gta | not proven |  |  |  |  | not priced yet | none set | pending |

**vxc_parser vs go/parser.** Same result proven (a complete tree of every file with every body, in vxc's own store, the same information as go/parser's go/ast tree (I7, owner, 2026-11-22: equal work is equal information, not go/ast output; staged acceptance 4x, 6x, 10x)); not timed as equal work yet. More: Lazy function bodies; Flat node store with generated accessors and visitors. Less: Function bodies are not parsed into the store yet; No public API.

**vxlint vs golangci-lint.** Its records are of an older binary or peer version, so it shows no ratio until it is recorded again on the current one. More: No package loading and no build cache: a cold run costs what a warm run costs; Config migration from other linters. Less: Typed rules (go/types); SSA and data-flow rules; Runs existing go/analysis analyzers; Autofix; Six golangci-lint linters and formatters not covered yet (five typed linters, one formatter; docs/linters-coverage.md).

**vxlint vs revive.** Its records are of an older binary or peer version, so it shows no ratio until it is recorded again on the current one.

**vxfmt vs gofmt.** Its records are of an older binary or peer version, so it shows no ratio until it is recorded again on the current one. More: Cache of unchanged files; Bounded per-file parallelism; Import grouping and sorting.

**vxfmt vs gofumpt.** Its records are of an older binary or peer version, so it shows no ratio until it is recorded again on the current one. More: Cache of unchanged files; Import grouping and sorting; -r rewrite rules.

**vxfmt vs goimports.** Its records are of an older binary or peer version, so it shows no ratio until it is recorded again on the current one. More: Cache of unchanged files; Stricter style rules. Less: Missing-import resolution.

**vxfmt vs gci.** Its records are of an older binary or peer version, so it shows no ratio until it is recorded again on the current one. More: Cache of unchanged files; Stricter style rules; -r rewrite rules.

**vxfmt vs golangci-lint fmt.** Its records are of an older binary or peer version, so it shows no ratio until it is recorded again on the current one. More: Cache of unchanged files; -r rewrite rules. Less: Long-line shortening; Missing-import resolution.

**kit/load vs go list.** Its records are of an older binary or peer version, so it shows no ratio until it is recorded again on the current one. More: On-disk index cache of its own, kept apart from GOCACHE; Lists packages without running the go command. Less: Only the loader fields: no compiled files, export data or staleness.

**kit/load vs go list (all fields).** Its records are of an older binary or peer version, so it shows no ratio until it is recorded again on the current one. More: Lists packages without running the go command. Less: Only the loader fields: no compiled files, export data or staleness.

CPU ratios below 0.05 s of vxc CPU time are coarse: the clock that records them ticks at 10 ms. Cost stays empty until the use-case economics are merged.

## The 10x floor

vxc's target: at least 10x against every peer in every scenario, on wall time, CPU time, peak memory and, where both records hold them, instructions. A pair or metric with no record is unmeasured, which is not met. Peak memory is judged as the working set above each side's own idle process (idle_rss_mb, the same binary doing no work, measured in the same record; raw RSS stays recorded and shown), and vxtest's as its own process against the go command, test binaries excluded (design decisions I1 and I6, 2026-11-22). Each row below is one peer, corpus, scenario and metric where the ratio of the peer over vxc is under 10x; the gap is 10x over the ratio. A row counts only when both records were taken on the current binary and the current peer version; any other is stale, listed with the reason, and counts as unmeasured, never as met or below. `mise run bench:verdict` exits non-zero while any row is below, stale or unmeasured. CPU ratios marked coarse rest on under 0.05 s of vxc CPU time. Generated by `node docs/benchmarks/src/verdicts.mjs`.

0 met, 0 below 10x, 91 stale, 87 unmeasured.

<!-- generated: verdicts.mjs -->
| Pair | Corpus | Scenario | Metric | Ratio | Gap to 10x |
|---|---|---|---|---|---|

Unmeasured:

<!-- generated: verdicts.mjs -->
| Pair | Corpus | Scenario | Metric |
|---|---|---|---|
| vxlint vs golangci-lint | cobra | lint-equal-cobra-warm-vxlint | all |
| vxlint vs golangci-lint | etcd | lint-equal-etcd-warm-vxlint | all |
| vxlint vs golangci-lint | prometheus | lint-equal-prometheus-warm-vxlint | all |
| vxlint vs golangci-lint | hugo | lint-equal-hugo-warm-vxlint | all |
| vxlint vs golangci-lint | kubernetes | lint-equal-kubernetes-warm-vxlint | all |
| vxlint vs golangci-lint | cobra | lint-notypes-cobra-warm-vxlint | all |
| vxlint vs golangci-lint | cobra | lint-clock-cobra-warm-vxlint | all |
| vxlint vs golangci-lint | etcd | lint-notypes-etcd-warm-vxlint | all |
| vxlint vs golangci-lint | etcd | lint-clock-etcd-warm-vxlint | all |
| vxlint vs golangci-lint | prometheus | lint-notypes-prometheus-warm-vxlint | all |
| vxlint vs golangci-lint | prometheus | lint-clock-prometheus-warm-vxlint | all |
| vxtest vs go test | etcd-small | vxtest-small-selection-vxtest | all |
| vxtest vs go test | etcd-small | vxtest-small-default-empty-vxtest | all |
| vxtest vs go test | etcd-small | vxtest-small-default-parent-cache-vxtest | all |
| vxtest vs go test | etcd-medium | vxtest-medium-selection-vxtest | all |
| vxtest vs go test | etcd-medium | vxtest-medium-default-empty-vxtest | all |
| vxtest vs go test | etcd-medium | vxtest-medium-default-parent-cache-vxtest | all |
| vxtest vs go test | etcd-large | vxtest-large-selection-vxtest | all |
| vxtest vs go test | etcd-large | vxtest-large-default-empty-vxtest | all |
| vxtest vs go test | etcd-large | vxtest-large-default-parent-cache-vxtest | all |
| vxtest vs go test | etcd-medium | vxtest-rerun-vxtest | all |
| vxtest vs gotestsum | etcd-medium | vxtest-medium-selection-vxtest-vs-gotestsum | all |
| vxlint vs golangci-lint | prometheus | typed-sa-prometheus-warm-vxlint | all |
| vxlint vs golangci-lint | prometheus | typed-govet-prometheus-warm-vxlint | all |
| vxlint vs golangci-lint | prometheus | daily-ci-lint-prometheus-cold-vxlint | all |
| vxlint vs golangci-lint | kubernetes | daily-ci-lint-kubernetes-cold-vxlint | all |
| vxtest vs go test | etcd-medium | daily-count1-etcd-medium-vxtest | all |
| vxlint vs golangci-lint | prometheus | daily-ci-lint-prometheus-cold-vxlint-ghp | all |
| vxlint vs golangci-lint | kubernetes | daily-ci-lint-kubernetes-cold-vxlint-ghp | all |
| vxtest vs go test | etcd-small | vxtest-small-default-parent-cache-vxtest-ghp | all |
| vxtest vs go test | etcd-medium | vxtest-medium-default-parent-cache-vxtest-ghp | all |
| vxlint vs golangci-lint | prometheus | daily-ci-lint-prometheus-cold-vxlint-ghu | all |
| vxlint vs golangci-lint | kubernetes | daily-ci-lint-kubernetes-cold-vxlint-ghu | all |
| vxtest vs go test | etcd-small | vxtest-small-default-parent-cache-vxtest-ghu | all |
| vxtest vs go test | etcd-medium | vxtest-medium-default-parent-cache-vxtest-ghu | all |
| vxlint vs go vet | cobra | tier-t-vet-cobra-cold-ghp-vxlint | all |
| vxlint vs go vet | cobra | tier-t-vet-cobra-cold-ghu-vxlint | all |
| vxlint vs go vet | cobra | tier-t-vet-cobra-restored-ghp-vxlint | all |
| vxlint vs go vet | cobra | tier-t-vet-cobra-restored-ghu-vxlint | all |
| vxlint vs go vet | etcd | tier-t-vet-etcd-cold-ghp-vxlint | all |
| vxlint vs go vet | etcd | tier-t-vet-etcd-cold-ghu-vxlint | all |
| vxlint vs go vet | etcd | tier-t-vet-etcd-restored-ghp-vxlint | all |
| vxlint vs go vet | etcd | tier-t-vet-etcd-restored-ghu-vxlint | all |
| vxlint vs go vet | prometheus | tier-t-vet-prometheus-cold-ghp-vxlint | all |
| vxlint vs go vet | prometheus | tier-t-vet-prometheus-cold-ghu-vxlint | all |
| vxlint vs go vet | prometheus | tier-t-vet-prometheus-restored-ghp-vxlint | all |
| vxlint vs go vet | prometheus | tier-t-vet-prometheus-restored-ghu-vxlint | all |
| vxlint vs go vet | hugo | tier-t-vet-hugo-cold-ghp-vxlint | all |
| vxlint vs go vet | hugo | tier-t-vet-hugo-cold-ghu-vxlint | all |
| vxlint vs go vet | hugo | tier-t-vet-hugo-restored-ghp-vxlint | all |
| vxlint vs go vet | hugo | tier-t-vet-hugo-restored-ghu-vxlint | all |
| vxlint vs staticcheck | cobra | tier-t-sa-cobra-cold-ghp-vxlint | all |
| vxlint vs staticcheck | cobra | tier-t-sa-cobra-cold-ghu-vxlint | all |
| vxlint vs staticcheck | cobra | tier-t-sa-cobra-restored-ghp-vxlint | all |
| vxlint vs staticcheck | cobra | tier-t-sa-cobra-restored-ghu-vxlint | all |
| vxlint vs staticcheck | etcd | tier-t-sa-etcd-cold-ghp-vxlint | all |
| vxlint vs staticcheck | etcd | tier-t-sa-etcd-cold-ghu-vxlint | all |
| vxlint vs staticcheck | etcd | tier-t-sa-etcd-restored-ghp-vxlint | all |
| vxlint vs staticcheck | etcd | tier-t-sa-etcd-restored-ghu-vxlint | all |
| vxlint vs staticcheck | prometheus | tier-t-sa-prometheus-cold-ghp-vxlint | all |
| vxlint vs staticcheck | prometheus | tier-t-sa-prometheus-cold-ghu-vxlint | all |
| vxlint vs staticcheck | prometheus | tier-t-sa-prometheus-restored-ghp-vxlint | all |
| vxlint vs staticcheck | prometheus | tier-t-sa-prometheus-restored-ghu-vxlint | all |
| vxlint vs staticcheck | hugo | tier-t-sa-hugo-cold-ghp-vxlint | all |
| vxlint vs staticcheck | hugo | tier-t-sa-hugo-cold-ghu-vxlint | all |
| vxlint vs staticcheck | hugo | tier-t-sa-hugo-restored-ghp-vxlint | all |
| vxlint vs staticcheck | hugo | tier-t-sa-hugo-restored-ghu-vxlint | all |
| vxlint vs golangci-lint | etcd | daily-ci-lint-etcd-cold-vxlint-ghu | all |
| vxlint vs golangci-lint | cobra | daily-ci-lint-cobra-cold-vxlint-ghu | all |
| vxlint vs golangci-lint | hugo | daily-ci-lint-hugo-cold-vxlint-ghu | all |
| vxtest vs go test | etcd-medium | vxtest-rerun-vxtest-ghu | all |
| vxtest vs gotestsum | etcd-small | vxtest-small-selection-vxtest-vs-gotestsum-ghu | all |
| vxtest vs go test | etcd-pr22609 | oss-month-etcd-test-cold-ghu-vxtest | all |
| vxtest vs go test | prometheus-pr20206 | oss-month-prometheus-test-restored-ghu-vxtest | all |
| vxtest vs go test | hugo-pr15494 | oss-month-hugo-test-restored-ghu-vxtest | all |
| vxc_parser vs go/parser | kubernetes | parse-equal-kubernetes-vxc | all |
| vxfmt vs gofmt | cobra | fmt-editor-1file-vxfmt-cli | all |
| vxfmt vs gofmt | cobra | fmt-editor-1file-vxfmt-lsp | all |
| vxtest vs go test | etcd-medium | vxtest-pr-distribution-etcd-200-vxtest | all |
| vxlint vs staticcheck | all | all | all |
| vxlint typed tier vs staticcheck | all | all | all |
| vxlint typed tier vs go vet | all | all | all |
| vxlint typed tier vs golangci-lint | all | all | all |
| vxc_parser vs go/parser | all | all | all |
| vxtest vs go test | all | all | all |
| vxtest vs gotestsum | all | all | all |
| vxtest vs gta | all | all | all |

Bounded (the design decisions I4 and I5 of the path-to-100x spec: listed with the arithmetic, not judged):

<!-- generated: verdicts.mjs -->
| Pair | Corpus | Scenario | Why |
|---|---|---|---|

Information only (not judged by the floor):

<!-- generated: verdicts.mjs -->
| Pair | Corpus | Scenario | Why |
|---|---|---|---|

Stale (recorded on an older binary or peer version; re-measuring):

<!-- generated: verdicts.mjs -->
| Pair | Corpus | Scenario | Why |
|---|---|---|---|
| vxlint vs golangci-lint | cobra | typed-sa-cobra-warm-vxlint | vxlint dfe638f0ea: cmd/vxc changed since 0d16f069 |
| vxlint vs golangci-lint | cobra | typed-govet-cobra-warm-vxlint | vxlint 2f7afa18f5: cmd/vxc changed since 0d16f069 |
| vxlint vs golangci-lint | etcd | warm | gvlint 5bd27e2015: commit 4240f68 unknown or without cmd/vxc |
| vxlint vs golangci-lint | prometheus | warm | gvlint de3e204bcb: commit 4240f68 unknown or without cmd/vxc |
| vxlint vs golangci-lint | cobra | cold | gvlint e90f8ddf2f: commit 4240f68 unknown or without cmd/vxc |
| vxlint vs golangci-lint | etcd | cold | gvlint 2aabc40c3a: commit 4240f68 unknown or without cmd/vxc |
| vxlint vs golangci-lint | prometheus | cold | gvlint c1f91236e6: commit 4240f68 unknown or without cmd/vxc |
| vxlint vs revive | cobra | warm | vxlint e8453092ff: commit 692b88f unknown or without cmd/vxc |
| vxlint vs revive | etcd | warm | vxlint 946b41f889: commit 692b88f unknown or without cmd/vxc |
| vxlint vs revive | prometheus | warm | vxlint a5c67810aa: commit 692b88f unknown or without cmd/vxc |
| vxlint vs revive | hugo | warm | vxlint af154e27e9: commit 692b88f unknown or without cmd/vxc |
| vxfmt vs gofmt | cobra | warm | vxfmt d585005c3f: no commit recorded |
| vxfmt vs gofmt | etcd | warm | vxfmt 33ad5af1cc: no commit recorded |
| vxfmt vs gofmt | hugo | warm | vxfmt 3cdb3b52ca: no commit recorded |
| vxfmt vs gofmt | kubernetes | warm | vxfmt 7d7a463e93: no commit recorded |
| vxfmt vs gofmt | prometheus | warm | vxfmt 26f2e0a018: no commit recorded |
| vxfmt vs gofmt | cobra | cold | vxfmt 9c054edde8: no commit recorded |
| vxfmt vs gofmt | etcd | cold | vxfmt e8aa4728b1: no commit recorded |
| vxfmt vs gofmt | hugo | cold | vxfmt ce44555d71: no commit recorded |
| vxfmt vs gofmt | kubernetes | cold | vxfmt 537009b35a: no commit recorded |
| vxfmt vs gofmt | prometheus | cold | vxfmt 2f805af90a: no commit recorded |
| vxfmt vs gofmt | cobra | rerun | vxfmt dacf2b1547: no commit recorded |
| vxfmt vs gofmt | etcd | rerun | vxfmt 11d6449014: no commit recorded |
| vxfmt vs gofmt | hugo | rerun | vxfmt 1015e02975: no commit recorded |
| vxfmt vs gofmt | kubernetes | rerun | vxfmt 55014fc45c: no commit recorded |
| vxfmt vs gofmt | prometheus | rerun | vxfmt 6bc66e2f47: no commit recorded |
| vxfmt vs gofumpt | cobra | warm | vxfmt 4c08921ba9: no commit recorded |
| vxfmt vs gofumpt | etcd | warm | vxfmt 2b1c1abdb3: no commit recorded |
| vxfmt vs gofumpt | hugo | warm | vxfmt d1102b7aca: no commit recorded |
| vxfmt vs gofumpt | kubernetes | warm | vxfmt dfbd8a9722: no commit recorded |
| vxfmt vs gofumpt | prometheus | warm | vxfmt 84e46a9452: no commit recorded |
| vxfmt vs gofumpt | cobra | rerun | vxfmt 82da921a8a: no commit recorded |
| vxfmt vs gofumpt | etcd | rerun | vxfmt cdab163a05: no commit recorded |
| vxfmt vs gofumpt | hugo | rerun | vxfmt d4890c65c4: no commit recorded |
| vxfmt vs gofumpt | kubernetes | rerun | vxfmt 5ba5b1e7cc: no commit recorded |
| vxfmt vs gofumpt | prometheus | rerun | vxfmt b84e74d6f7: no commit recorded |
| vxfmt vs goimports | cobra | warm | vxfmt d40efa2ad4: no commit recorded |
| vxfmt vs goimports | etcd | warm | vxfmt eb8ee8c1db: no commit recorded |
| vxfmt vs goimports | hugo | warm | vxfmt ed48aa99aa: no commit recorded |
| vxfmt vs goimports | kubernetes | warm | vxfmt 855503ee90: no commit recorded |
| vxfmt vs goimports | prometheus | warm | vxfmt 085770b031: no commit recorded |
| vxfmt vs goimports | cobra | cold | vxfmt a7692e87f1: no commit recorded |
| vxfmt vs goimports | etcd | cold | vxfmt 0a819a33c8: no commit recorded |
| vxfmt vs goimports | hugo | cold | vxfmt e5a1a390ea: no commit recorded |
| vxfmt vs goimports | kubernetes | cold | vxfmt 4987f27c17: no commit recorded |
| vxfmt vs goimports | prometheus | cold | vxfmt e54f793ae2: no commit recorded |
| vxfmt vs goimports | cobra | rerun | vxfmt 1b80b1b9ef: no commit recorded |
| vxfmt vs goimports | etcd | rerun | vxfmt 2f99f8d5d6: no commit recorded |
| vxfmt vs goimports | hugo | rerun | vxfmt 74eb079f4b: no commit recorded |
| vxfmt vs goimports | kubernetes | rerun | vxfmt 1c58856c1d: no commit recorded |
| vxfmt vs goimports | prometheus | rerun | vxfmt 8851e8e69e: no commit recorded |
| vxfmt vs gci | cobra | warm | vxfmt 9e74044ff3: no commit recorded |
| vxfmt vs gci | etcd | warm | vxfmt 8fa27d6787: no commit recorded |
| vxfmt vs gci | hugo | warm | vxfmt 5fb0858728: no commit recorded |
| vxfmt vs gci | kubernetes | warm | vxfmt 036e2e04c0: no commit recorded |
| vxfmt vs gci | prometheus | warm | vxfmt ba8be8e31d: no commit recorded |
| vxfmt vs gci | cobra | rerun | vxfmt 75421d0c6a: no commit recorded |
| vxfmt vs gci | etcd | rerun | vxfmt ffea1fac78: no commit recorded |
| vxfmt vs gci | hugo | rerun | vxfmt f37635d8ec: no commit recorded |
| vxfmt vs gci | kubernetes | rerun | vxfmt 9c3a1e0a92: no commit recorded |
| vxfmt vs gci | prometheus | rerun | vxfmt d27e5af828: no commit recorded |
| vxfmt vs golangci-lint fmt | cobra | warm | vxfmt afb54b53ea: no commit recorded |
| vxfmt vs golangci-lint fmt | etcd | warm | vxfmt 14c59db091: no commit recorded |
| vxfmt vs golangci-lint fmt | hugo | warm | vxfmt 0361d9bbaa: no commit recorded |
| vxfmt vs golangci-lint fmt | kubernetes | warm | vxfmt 1592d0d080: no commit recorded |
| vxfmt vs golangci-lint fmt | prometheus | warm | vxfmt ba5f3c4095: no commit recorded |
| vxfmt vs golangci-lint fmt | cobra | cold | vxfmt dbde1bd04a: no commit recorded |
| vxfmt vs golangci-lint fmt | etcd | cold | vxfmt 2108d4f31f: no commit recorded |
| vxfmt vs golangci-lint fmt | hugo | cold | vxfmt dc0bf80c8f: no commit recorded |
| vxfmt vs golangci-lint fmt | kubernetes | cold | vxfmt 222178cf51: no commit recorded |
| vxfmt vs golangci-lint fmt | prometheus | cold | vxfmt c71e59257f: no commit recorded |
| vxfmt vs golangci-lint fmt | cobra | rerun | vxfmt bfc8e8c58d: no commit recorded |
| vxfmt vs golangci-lint fmt | etcd | rerun | vxfmt 152d1e7457: no commit recorded |
| vxfmt vs golangci-lint fmt | hugo | rerun | vxfmt e4daca5081: no commit recorded |
| vxfmt vs golangci-lint fmt | kubernetes | rerun | vxfmt b783989f82: no commit recorded |
| vxfmt vs golangci-lint fmt | prometheus | rerun | vxfmt 570cc256ed: no commit recorded |
| kit/load vs go list | cobra | warm | vxbench probe load 1271a92735: commit eac27a1 unknown or without bench |
| kit/load vs go list | etcd | warm | vxbench probe load a80fed47a1: commit eac27a1 unknown or without bench; go list d5b6a8067b: go 1.27.4, pin 1.27.3 |
| kit/load vs go list | prometheus | warm | vxbench probe load bb965f0b69: commit eac27a1 unknown or without bench |
| kit/load vs go list | hugo | warm | vxbench probe load 936e2ebfaf: commit eac27a1 unknown or without bench |
| kit/load vs go list | kubernetes | warm | vxbench probe load c29b895aea: commit eac27a1 unknown or without bench |
| kit/load vs go list | cobra | cold | vxbench probe load 8d6692021a: commit eac27a1 unknown or without bench |
| kit/load vs go list | etcd | cold | vxbench probe load 33fdfd7c63: commit eac27a1 unknown or without bench; go list 2870298ec1: go 1.27.4, pin 1.27.3 |
| kit/load vs go list | prometheus | cold | vxbench probe load cbea83e691: commit eac27a1 unknown or without bench |
| kit/load vs go list | hugo | cold | vxbench probe load a40437de5b: commit eac27a1 unknown or without bench |
| kit/load vs go list | kubernetes | cold | vxbench probe load d98fb1e122: commit eac27a1 unknown or without bench |
| kit/load vs go list (all fields) | cobra | warm | vxbench probe load e5384d4e5a: commit eac27a1 unknown or without bench |
| kit/load vs go list (all fields) | etcd | warm | vxbench probe load 140ff70029: commit eac27a1 unknown or without bench; go list 667c796b57: go 1.27.4, pin 1.27.3 |
| kit/load vs go list (all fields) | prometheus | warm | vxbench probe load b80063972f: commit eac27a1 unknown or without bench |
| kit/load vs go list (all fields) | hugo | warm | vxbench probe load 2143d87f41: commit eac27a1 unknown or without bench |
| kit/load vs go list (all fields) | kubernetes | warm | vxbench probe load de63623495: commit eac27a1 unknown or without bench |

## Measurement backlog

Generated with the verdicts: every measured pair whose CPU time, peak memory or p-value was not recorded, and every verdict still without timing.

<!-- generated: verdicts.mjs -->
| Pair | Corpus | Scenario | Missing |
|---|---|---|---|
| vxlint vs golangci-lint | all | all | timing of the proven equal work |
| vxlint vs revive | all | all | parity proof and timing |
| vxlint vs staticcheck | all | all | parity proof and timing |
| vxlint typed tier vs staticcheck | all | all | parity proof and timing |
| vxlint typed tier vs go vet | all | all | parity proof and timing |
| vxlint typed tier vs golangci-lint | all | all | parity proof and timing |
| vxfmt vs gofmt | all | all | timing of the proven equal work |
| vxfmt vs gofumpt | all | all | timing of the proven equal work |
| vxfmt vs goimports | all | all | timing of the proven equal work |
| vxfmt vs gci | all | all | timing of the proven equal work |
| vxfmt vs golangci-lint fmt | all | all | timing of the proven equal work |
| kit/load vs go list | all | all | timing of the proven equal work |
| kit/load vs go list (all fields) | all | all | timing of the proven equal work |
| vxc_parser vs go/parser | all | all | timing of the proven equal work |
| vxtest vs go test | all | all | parity proof and timing |
| vxtest vs gotestsum | all | all | parity proof and timing |
| vxtest vs gta | all | all | parity proof and timing |
| vxc_parser vs shallow parse | prometheus | warm | cpu_s |
| vxc_parser+goast vs shallow parse | prometheus | warm | cpu_s |
| go/parser vs shallow parse | prometheus | warm | cpu_s |
| vxc_parser vs shallow parse | kubernetes | warm | cpu_s |
| vxc_parser+goast vs shallow parse | kubernetes | warm | cpu_s |
| go/parser vs shallow parse | kubernetes | warm | cpu_s |

## Go: the same rule, the same findings

Rule `doc-comment`, corpora at pinned commits, Go 1.27.3, session `v0.1.0`. Measured with `vlint` v0.3.1 (go-lint a4a87c7), the version in use then; the pin of `kit/peers/peers.toml` is now v0.4.1, so these rows describe v0.3.1 only and are on the re-measure list. Both tools report the same findings, checked by the `parity` test on each corpus.

<!-- table:doc-comment-vlint -->
| Mode | Corpus | Commit | Findings | vlint s | vlint min s | vxlint s | vxlint min s | Ratio | 95% CI | p | vlint CPU s | vxlint CPU s | vlint RSS MB | vxlint RSS MB | Runs | vlint version | Record |
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|
| warm | prometheus | 06170caae | 15,381 | 2.329 | 2.197 | 0.152 | 0.134 | 15.3x |  |  | 6.61 | 0.44 | 871 | 33 | 5 | 0.3.1 | `44addc8b60` / `849dceeca4` legacy, corrected by `2520f56ea2` |
| cold | prometheus | 06170caae | 15,381 | 219.700 |  | 0.145 |  | 1515.2x |  |  | 807.00 |  | 2989 |  |  | 0.3.1 | `05bb0bfcc4` / `6f1dbb9e60` legacy, corrected by `2520f56ea2` |
| warm | cobra | adbc881 | 576 | 0.168 | 0.158 | 0.010 | 0.009 | 16.8x |  |  | 0.30 | 0.02 | 43 | 10 | 5 | 0.3.1 | `e473e2e906` / `76356b7758` legacy, corrected by `2520f56ea2` |

Generated by `vxbench results` from `history.jsonl`. `legacy`: recorded before the reproduction fields (no scenario, raw samples or pins), on the re-measure list.
<!-- /table -->

`vlint` is the linter Versatile runs (go-lint, v0.3.1 when measured); `vlint -doccomment` runs only the doc-comment rule, the same rule vxlint runs here, so the findings match and the ratio compares equal work. The cold ratio compares cold with cold: vxlint cold 0.145 s against vlint cold 219.7 s.

`vlint` loads every package with types even for a rule that only reads syntax; the cold column is the cost of compiling every dependency into an empty build cache, which is what a fresh CI runner pays.

The parser alone, walking the same files with four threads:

<!-- unbacked: parse-only probe and tree-sitter times have no history record; re-measure -->
| Corpus | `vxbench probe parse` (vxlint · parse only, floor) | tree-sitter-go 0.25 (`tools/rust/treesitter-probe`) | |
|---|---|---|---|
| prometheus | 0.114 s, 27 MB | 0.464 s, 66 MB | go/parser 4.1x faster |
| cobra | 0.009 s | 0.025 s | go/parser 2.8x faster |

Other linters on the same corpora, warm build cache, different rule sets (no ratio):

<!-- unbacked: other linters with different rule sets have no history record; re-measure -->
| Corpus | `vlint ./...` (all analyzers) | `golangci-lint run` (repository config) | `go vet ./...` |
|---|---|---|---|
| prometheus | 2.46 s, 892 MB | 2.04 s, 167 MB (72.1 s with an empty build cache) | 0.87 s, 143 MB (29.3 s cold) |
| cobra | 0.169 s | 0.573 s | 0.070 s |

## Same work as golangci-lint

Three rules ported from golangci-lint, `no-init`, `forbid-call` and `deny-import`, against golangci-lint 2.15.0 (Go 1.27.3) with only `gochecknoinits`, `forbidigo` and `depguard` enabled, the settings of the parity test (`internal/paritytest`), `--max-issues-per-linter=0 --max-same-issues=0`. vxlint runs `vxlint -rules no-init,forbid-call,deny-import .`, golangci-lint runs `golangci-lint run -c golangci-equal.yml ./...`. Both exit 1 on findings. Session `golangci-equal-2026-11-22` in `history.jsonl`, vxlint at the commit of that session's code change.

Before any timing, the findings of both tools were sorted as `file:line:col: message` and compared on all five corpora: they are identical on every one (cobra 3, etcd 44, prometheus 82, hugo 161, kubernetes 838; golangci-lint exits 1 with only a nolint warning on stderr for kubernetes). These counts are for the `golangci-equal.yml` of this session, which excluded `forbidigo` from `_test.go` files; without that exclusion both tools report 3,623 on kubernetes (see Market use cases). An earlier 838 against 831 came from a configuration difference and is superseded by both counts.

Warm: `vxbench compare`, 20 interleaved runs after one discarded pair, seed 1, four cores (`taskset -c 0-3`, `nice 19`, `GOMAXPROCS=4`, `MemoryMax=8G`), golangci-lint's build cache (`GOCACHE`) warm and `golangci-lint cache clean` run before every golangci-lint run, so there is a warm build cache and no result cache. Cold: `vxbench run`, 3 runs, `GOCACHE` and the result cache emptied before each golangci-lint run; vxlint at this session's commit had no result cache (it has one now, measured under Lint result cache below). The ratio is golangci-lint over vxlint, with the 95% bootstrap interval of the medians; p is two-sided Mann-Whitney on wall time.

<!-- table:golangci-equal-warm -->
| Corpus | Commit | Findings | golangci-lint s | golangci-lint min s | vxlint s | vxlint min s | Ratio | 95% CI | p | golangci-lint CPU s | vxlint CPU s | golangci-lint RSS MB | vxlint RSS MB | Runs | Record |
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|
| cobra | adbc881 | 3 | 0.434 | 0.375 | 0.031 | 0.022 | 14.1x | [13.1, 16.6] |  | 0.68 | 0.02 | 120 | 14 | 20 | `fcc41d79bd` / `fa01134c5b` legacy, corrected by `2520f56ea2` |
| etcd | f872eb4 | 44 | 0.743 | 0.662 | 0.032 | 0.024 | 23.3x | [21.4, 25.6] |  | 1.49 | 0.02 | 221 | 15 | 20 | `5bd27e2015` / `7e7aab4a39` legacy, corrected by `2520f56ea2` |
| prometheus | 06170caae | 82 | 5.098 | 4.815 | 0.183 | 0.117 | 27.8x | [26.3, 29.7] |  | 9.26 | 0.30 | 1097 | 57 | 20 | `de3e204bcb` / `3c9c952833` legacy, corrected by `2520f56ea2` |

Generated by `vxbench results` from `history.jsonl`. `legacy`: recorded before the reproduction fields (no scenario, raw samples or pins), on the re-measure list.
<!-- /table -->

<!-- table:golangci-equal-cold -->
| Corpus | Commit | Findings | golangci-lint s | golangci-lint min s | vxlint s | vxlint min s | Ratio | 95% CI | p | golangci-lint CPU s | vxlint CPU s | golangci-lint RSS MB | vxlint RSS MB | Runs | Record |
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|
| cobra | adbc881 |  | 10.681 | 10.605 | 0.029 | 0.029 | 362.1x |  |  | 29.56 | 0.03 | 273 | 14 | 3 | `e90f8ddf2f` / `63150028df` legacy, corrected by `2520f56ea2` |
| etcd | f872eb4 |  | 31.382 | 31.029 | 0.028 | 0.025 | 1124.8x |  |  | 98.07 | 0.02 | 269 | 15 | 3 | `2aabc40c3a` / `fd2670adc4` legacy, corrected by `2520f56ea2` |
| prometheus | 06170caae |  | 269.955 | 268.353 | 0.138 | 0.131 | 1961.9x |  |  | 864.16 | 0.31 | 3133 | 53 | 3 | `c1f91236e6` / `9099544485` legacy, corrected by `2520f56ea2` |

Generated by `vxbench results` from `history.jsonl`. `legacy`: recorded before the reproduction fields (no scenario, raw samples or pins), on the re-measure list.
<!-- /table -->

Not measured: hugo (161 findings in both) and kubernetes (838 findings in both) were verified identical but not timed, because the run was stopped to hand the work over. The cold ratios have 3 runs per side, too few for an interval or a Mann-Whitney p below 0.1, so they carry none. The machine was shared with other sessions' benchmarks and a desktop (load average about 14), each holding the measurement lock for its own run, so the vxlint minimum on prometheus (0.117 s) is far from its median (0.184 s); the intervals above are wide enough to show the ratio is stable, the absolute vxlint times are not tight. vxlint reads syntax only and golangci-lint type-checks each package (`forbidigo` with `analyze-types: true`), which is the cost these rows measure.

## vxlint performance round 1

All five rules (`doc-comment`, `adr-ref`, `clock-seam`, `env-root`, `layout`), `vxlint -count -workers 4 .`, four physical cores, `nice 19`, one warm-up and ten runs (five on kubernetes), median (minimum). The machine was shared with a desktop session, so each lever was compared with the previous binary in the same session; findings are byte-identical to the baseline on both corpora after every lever.

<!-- table:perf-rounds -->
| Session | Corpus | Findings | Median s | Min s | CPU s | RSS MB | Runs | Record |
|---|---|---|---|---|---|---|---|---|
| perf-round-1-base | prometheus | 15,594 | 0.2205 | 0.2130 | 0.705 | 33 | 10 | `aa6c13359f` legacy, corrected by `2520f56ea2` |
| perf-round-1-base | kubernetes | 65,471 | 0.9840 | 0.9400 | 3.450 | 102 | 5 | `8b7ee5a160` legacy, corrected by `2520f56ea2` |
| perf-round-1-final | prometheus | 15,594 | 0.1215 | 0.1140 | 0.375 | 66 | 10 | `6e7c5e6bca` legacy, corrected by `2520f56ea2` |
| perf-round-1-final | kubernetes | 65,471 | 0.5810 | 0.5750 | 1.940 | 225 | 5 | `aa5ea91ccb` legacy, corrected by `2520f56ea2` |
| perf-round-2-base | prometheus | 15,594 | 0.1038 |  |  |  |  | `f9801b9e15` legacy, corrected by `2520f56ea2` |
| perf-round-2-base | kubernetes | 65,471 | 0.5756 |  |  |  |  | `744518dcca` legacy, corrected by `2520f56ea2` |
| perf-round-2-final | prometheus | 15,594 | 0.0999 |  |  |  |  | `370ce895e2` legacy, corrected by `2520f56ea2` |
| perf-round-2-final | kubernetes | 65,471 | 0.5506 |  |  |  |  | `11e60fb7fb` legacy, corrected by `2520f56ea2` |

Generated by `vxbench results` from `history.jsonl`. `legacy`: recorded before the reproduction fields (no scenario, raw samples or pins), on the re-measure list.
<!-- /table -->

<!-- unbacked: lever times of round 1 have no history record (raw files of the research harness); re-measure -->
| Lever | Result |
|---|---|
| Read each file once for the build constraints | kept: prometheus 0.2100 to 0.2015 s, kubernetes 0.936 to 0.903 s |
| GC target 400 percent | kept: prometheus 0.202 to 0.171 s, kubernetes 0.92 to 0.85 s. GC off with a 1 GiB limit was slower on kubernetes (0.977 s, 892 MB) because of page faults; 1000 percent was no better |
| Reuse read buffers with a pool | reverted: no gain (prometheus 0.1775 s, kubernetes 0.893 s, against 0.171 s and 0.85 s) |
| Parallel or overlapped directory walk | not built: the walk takes 2.6 ms on prometheus and 25 ms on kubernetes, under the 3 percent threshold even if free |
| Parse without comments | not applicable: `doc-comment` and `adr-ref` need them, and the five rules always run; parse-only time moved from 0.117 s to 0.110 s, inside the noise |
| Skip the `adr-ref` regexp on text without "adr" | kept, found by profiling: the regexp was 45 percent of CPU on kubernetes; prometheus 0.171 to 0.1195 s, kubernetes 0.85 to 0.572 s |

Profile of the final version on kubernetes (CPU, four threads): `go/parser` is 58 percent (the scanner alone 29 percent), the rules' `ast.Walk` 15 percent, `source.Load` 10 percent (nearly all of it `go/build` reading the file header to match build constraints), and `adr-ref` 10 percent. Allocation is 895 MB per run, led by `parseIdent` (15 percent), `os.ReadFile` (10 percent) and `parseCallOrConversion` (7 percent).

## vxlint performance round 2

Same method as round 1, plus an alternating A/B script (25 to 60 runs per binary, medians, four cores, `nice 19`) because the suite medians drifted by 5 percent between sessions on a shared machine. Findings and stderr are byte-identical to the baseline on prometheus and kubernetes after every lever.

<!-- unbacked: the A/B script medians of round 2 have no history record; the suite medians are in the round 1 table above -->
| Corpus | Round 1 binary | After round 2 | CPU |
|---|---|---|---|
| prometheus | 0.0869 s | 0.0847 s (-2.5%; -3.8% in an earlier 40-run pair) | 0.300 s to 0.292 s |
| kubernetes | 0.5599 s and 0.5187 s | 0.5269 s and 0.4915 s (-5.9% and -5.2%) | 1.883 s to 1.776 s |

<!-- unbacked: lever times of round 2 have no history record; re-measure -->
| Lever | Result |
|---|---|
| Build constraints from the file name and the `//go:build` or `// +build` lines, without `go/build`'s import reader | kept: kubernetes 0.5756 to 0.5506 s, prometheus 0.1038 to 0.0999 s. A differential test equals `build.Default.MatchFile` on every .go file of cobra (36), etcd (1107), prometheus (768) and kubernetes (18371), with identical decisions |
| One shared walk per file for the node rules | reverted: kubernetes 0.5385 to 0.5396 s and 0.5354 to 0.5438 s in two 40-run pairs, prometheus 0.1109 to 0.1122 s |
| Byte checks instead of the `directive` and `exampleOutput` regexps in `doc-comment` | reverted: kubernetes 0.5440 to 0.5421 s, prometheus 0.0988 to 0.1003 s; the regexps only run on comments |
| Reuse one read buffer per worker | reverted: kubernetes 0.5340 to 0.5394 s, prometheus 0.1040 to 0.1036 s |
| A new `token.FileSet` per file | reverted: kubernetes 0.5342 to 0.5328 s, prometheus 0.0928 to 0.0960 s |

Profile of the final version on kubernetes (CPU, four threads): `go/parser.ParseFile` is 63 percent (the scanner 29 percent, `token.Lookup` keyword map 4.6 percent, `growslice` in the parser 9 percent), `ast.Walk` from the rules 14 percent, `adr-ref` 9 percent, `mallocgc` 10 percent, file reads (syscalls) 5.5 percent.

A custom scanner and declaration-level parser is the only large lever left. The five rules need the comments, the imports, the top-level declarations with their docs and struct fields, string literals and `pkg.Name` selectors; function bodies can be skipped by brace matching after scanning them for comments and strings. Estimate: 2 to 3 times less CPU than `go/parser` plus the walks, which would put kubernetes near 0.2 s and prometheus near 0.05 s on four cores, with the file reads and the directory walk as the floor. The cost is exact equivalence for `doc-comment` (grouped declarations, directives) and for the shadowing logic of `clock-seam`, which needs a real scope model.

## vxlint performance round 3: the oxlint steal list

Items from oxc's linter (research-harness `studies/go-versatile-lint/notes/oxlint-internals.md` and `vxlint-steal-list.md`). Preliminary: one CPU (`CPUQuota=100%`, cores 14-15, `nice 19`) on a loaded machine, so instructions (`perf stat -e instructions:u`, 5 runs, prometheus, `-no-cache -typed none -workers 1`) are the stable metric; `BenchmarkStorePass` (10 runs, benchstat) is the in-process check. Findings: 150 outputs (cobra, etcd, hugo, prometheus, kubernetes; 10 rule selections; text, json, text `-full-parse`) byte-identical to main, stderr and exit codes included.

<!-- unbacked: round 3 lever times typed by hand, no history record; re-measure with mise run bench -->
| Tactic | Result |
|---|---|
| `-timings`: calls and time per rule and per phase (load, parse, check-bodies, parse-bodies), off by default | kept: instructions 2.039G to 2.032G with the flag off (within noise), `BenchmarkStorePass` 14.55 to 14.61 ms (p=0.53, no change) |
| `Tree.Generated` reads comment bytes, no string copy per comment (it runs once per rule per file) | kept: instructions 2.032G to 2.009G (-1.1 percent), cycles 853M to 840M, allocations per `BenchmarkStorePass` -1.4 percent |
| Compile the init-time regexps of doc-comment, forbid-call, kit/nolint and kit/config on first use; decode a cached file's findings from one string | kept: warm cobra (result cache on, cores 4-7, 30 runs) 16.81M to 16.26M instructions (-3.3 percent), `-h` 12.49M to 12.25M, interleaved wall median 9.67 to 9.50 ms (40 pairs); cold prometheus 2.011G to 2.007G; warm stdout, stderr and exit identical |
| Start the typed tier before the syntax pass (oxlint a separate change) | tracked separately |
| Lint while the directory walk runs | not built: `golang.Files` takes 26-31 ms on kubernetes against 1.06-1.12 s for the one-worker syntax pass (2.6 percent); oxlint also lists every file before linting (`walk.rs:116-123`) |
| Formatter IR diet (oxc a separate change, a separate change) | not applicable here: vxfmt printed through go/printer when this round started |

Fixed cost on a small module. A warm vxlint run on cobra is 16.8M instructions, and `vxlint -h` alone is 12.5M: package initialization of the typed tier's dependencies (staticcheck's `lint.InitializeAnalyzer` renders every analyzer's documentation at init, 21 percent of the warm run; x/tools printf, go/parser use by staticcheck's pattern package, gob, toml), linked through `lint/app` and through `lint/migrate`. A throwaway build without the typed tier and `migrate` (not shipped) gives `-h` 2.80M instructions and 484 page faults, warm cobra 7.07M instructions and an interleaved wall median of 6.11 ms (minimum 5.03 ms) against 9.67 ms, with identical output. The syntax path runs no `go env` subprocess.

What `-timings` shows on kubernetes (one worker): load 94 ms, parse-bodies 92 ms (824 files), doc-comment 61 ms, clock-seam 54 ms over 471,624 node visits, check-bodies 38 ms, adr-ref 30 ms; the other rules under 15 ms each.

## vxlint typed tier: engine levers (preliminary)

PRELIMINARY. 2026-11-22, Go 1.27.3, staticcheck SA analyzers (`-typed staticcheck`) unless noted, one CPU (`CPUQuota=100%`, cores 14-15) under the shared heavy lock, load average above 50. An in-process driver calls `typed.Run` directly: no CLI, no syntax tier and no output. CPU-s comes from rusage, and edit-run CPU from pprof samples (10 ms resolution). One run per cell except where n is given, so treat these as directions, not ratios; no peer row comes from them. Findings were equal in every cell (238 on prometheus, 2 on cobra).

<!-- unbacked: typed-tier lever numbers from an in-process driver and measure.py, no history record; re-measure with mise run bench -->
| Lever (PR) | Scenario | Before | After |
|---|---|---|---|
| Listing keyed on file headers | prometheus, body edit, warm in-memory store: listing / whole run | 166-198 ms / 323-367 ms | 19-24 ms / 196-212 ms |
| Listing keyed on file headers | prometheus, no-edit rerun, fresh process | 109-117 ms | 94-109 ms |
| One decode per dependency per run | prometheus, no cache, SA / 5 go vet analyzers | 64.8 / 34.6 CPU-s, 1919 / 1224 MB | 60.3 / 29.1 CPU-s, 1637 / 1196 MB |
| One decode per dependency per run | cobra, no cache, SA / 5 go vet analyzers | 3.11 / 1.66 CPU-s | 2.73 / 1.44 CPU-s |
| Binary entry codec, one gob stream of facts per package | prometheus, body edit in `model/labels`, rusage CPU per run, 8 runs, 2 CPUs | median 0.432 s (0.416-0.473) | median 0.333 s (0.278-0.377) |
| The daemon's universe keeps decoded types and facts (a separate change and this lever) | same edit loop, the universe kept across runs as the daemon does | 0.333 s without it | median about 0.36 s (0.253-0.556): no CPU gain shown at this noise. Export and fact decoding are gone from its profile. The suspect is GC work over the retained heap, not measured |

Against the peers on cobra, with this PR's binary (stack through a separate change plus the codec), 2 CPUs (`CPUQuota=200%`), load average about 30, median CPU-s (n=5, cold n=2). The scenarios are those of `tiert/m/measure.py`: cold empties GOCACHE and every tool cache; warm keeps GOCACHE and empties the result caches (vxlint `-no-cache`); rerun keeps every cache; body edit is one statement added to `command.go` before each run.

<!-- unbacked: typed-tier peer rows from measure.py on cobra, no history record; re-measure with mise run bench -->
| Analyzers | Scenario | vxlint | go vet or staticcheck | golangci-lint |
|---|---|---|---|---|
| 5 go vet analyzers | cold | 3.24 | 28.54 | 36.35 |
| 5 go vet analyzers | warm | 2.99 | 0.20 (go vet caches its verdict in GOCACHE) | 2.87 |
| 5 go vet analyzers | rerun | 0.03 | 0.20 | 0.58 |
| 5 go vet analyzers | body edit | 0.26 with `-daemon`, 0.34 without | | 3.42 |
| staticcheck SA | cold | 5.52 | 40.50 | 36.14 |
| staticcheck SA | warm | 5.37 | 6.99 | 5.31 |
| staticcheck SA | rerun | 0.04 | 0.19 | 0.60 |
| staticcheck SA | body edit | 0.60 with `-daemon`, 0.74 without | | 3.88 |

Warm is the scenario vxlint does not win: with its own cache off, it type-checks and computes facts for every dependency from source. The peers do the same for facts, while GOCACHE serves go vet's verdicts. Closing that gap means keeping dependency entries (standard library and module cache, which never change) when result caches are emptied. That is a scenario decision, not an engine change.

Where the CPU goes:

- **No cache, prometheus SA:** staticcheck's IR build (`buildir`) 25%, go/types 26%, export data decode 9.5% before a separate change, garbage collection about 14%, go/parser 5.5%, export data write 3%. Every dependency runs in facts mode for SA and for the go vet set (printf facts), so signature-only parsing (steal item 3) seldom applies there.
- **Body edit:** only the edited package and its test variant are checked. What is left after the codec is their type check and analyzers.

## Package loading: kit/load against go list

`kit/load` is vxc's own package loader (see [ARCHITECTURE.md](../../ARCHITECTURE.md#package-loading)). Before any timing, `mise run parity-load` compared it with `go list -e -deps -test -json ./...` on the five corpora for the default build, `GOOS=windows` and `-tags=withdeploy,providerless,integration`, with and without its cache: the package set (cobra 155, etcd 686, prometheus 1,876, hugo 3,462, kubernetes 5,665 in the default build, test variants included) and, per package, the name, directory, `GoFiles`, `CgoFiles`, `TestGoFiles`, `XTestGoFiles`, `EmbedFiles`, `Imports`, module, `ForTest`, `DepOnly`, `Standard` and error presence are identical: 0 differences in 15 comparisons.

`vxbench compare`, 20 interleaved runs after the warm-up, seed 1, four cores (`taskset -c 0-3`, `nice 19`, `GOMAXPROCS=4`, `MemoryMax=8G`), under the measurement lock, Go 1.27.3 (etcd's `go.work` selects the go1.27.4 toolchain for both sides). kit/load runs as `vxbench probe load -workers 4 [-cache dir] .`, which includes one `go env -json` (about 6 ms) and the process start. The ratio is go list over kit/load, with the 95% bootstrap interval of the medians; p < 0.001 on wall time for every row except cobra cold (p = 0.049) and cobra full JSON (no significant difference). Session `kit-load-2026-11-22` in `history.jsonl`. Wall time is median (minimum). A desktop session and other workloads ran on the remaining cores, which is visible in the gap between median and minimum. Both caches, go list's `GOCACHE` and the kit/load cache, lived on tmpfs. go list encodes and writes its JSON output; `vxbench probe load` prints one line.

Warm: go list with a warm `GOCACHE` (its module index), asked for the same fields (`-json=ImportPath,Name,Dir,GoFiles,CgoFiles,TestGoFiles,XTestGoFiles,EmbedFiles,Imports,Module,ForTest,DepOnly,Standard,Error`); kit/load with a warm cache.

<!-- table:kit-load-loader -->
| Corpus | go list s | kit/load s | Ratio | Commit | Findings | go list min s | kit/load min s | 95% CI | p | go list CPU s | kit/load CPU s | go list RSS MB | kit/load RSS MB | Runs | Record |
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|
| cobra | 0.134 | 0.054 | 2.5x | adbc881 |  | 0.120 | 0.041 | [2.3, 2.9] |  | 0.12 | 0.04 | 27 | 15 | 20 | `1271a92735` / `44ccfa65ea` legacy |
| etcd | 0.106 | 0.064 | 1.7x | f872eb4 |  | 0.093 | 0.056 | [1.6, 1.8] |  | 0.20 | 0.10 | 41 | 15 | 20 | `a80fed47a1` / `d5b6a8067b` legacy |
| prometheus | 1.028 | 0.267 | 3.9x | 06170caae |  | 0.420 | 0.110 | [2.4, 5.7] |  | 1.31 | 0.31 | 109 | 22 | 20 | `bb965f0b69` / `823e328bf6` legacy |
| hugo | 0.659 | 0.185 | 3.6x | 68434dd |  | 0.432 | 0.099 | [2.5, 4.6] |  | 0.86 | 0.24 | 68 | 21 | 20 | `936e2ebfaf` / `dc00124664` legacy |
| kubernetes | 2.958 | 0.463 | 6.4x | 43cbb94ee84 |  | 1.946 | 0.326 | [4.3, 7.0] |  | 6.23 | 1.33 | 276 | 50 | 20 | `c29b895aea` / `b29a2c32af` legacy |

Generated by `vxbench results` from `history.jsonl`. `legacy`: recorded before the reproduction fields (no scenario, raw samples or pins), on the re-measure list.
<!-- /table -->

Cold: go list's `GOCACHE` and kit/load's cache deleted before every run. The module cache and the page cache stay warm for both, so cold here means "no index", not "nothing read from disk".

<!-- table:kit-load-cold -->
| Corpus | go list s | kit/load s | Ratio | Commit | Findings | go list min s | kit/load min s | 95% CI | p | go list CPU s | kit/load CPU s | go list RSS MB | kit/load RSS MB | Runs | Record |
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|
| cobra | 0.363 | 0.310 | 1.2x | adbc881 |  | 0.162 | 0.171 | [1.0, 1.3] |  | 0.34 | 0.28 | 27 | 23 | 20 | `8d6692021a` / `a05a779eb9` legacy |
| etcd | 0.290 | 0.212 | 1.4x | f872eb4 |  | 0.245 | 0.179 | [1.3, 1.6] |  | 0.79 | 0.41 | 46 | 23 | 20 | `33fdfd7c63` / `2870298ec1` legacy |
| prometheus | 2.181 | 0.539 | 4.0x | 06170caae |  | 1.755 | 0.367 | [3.1, 4.6] |  | 3.73 | 1.29 | 135 | 26 | 20 | `cbea83e691` / `a5bba1cd60` legacy |
| hugo | 1.498 | 0.686 | 2.2x | 68434dd |  | 0.737 | 0.276 | [1.6, 3.0] |  | 1.71 | 0.75 | 72 | 23 | 20 | `a40437de5b` / `cbe02aad64` legacy |
| kubernetes | 3.484 | 0.675 | 5.2x | 43cbb94ee84 |  | 2.318 | 0.406 | [2.2, 10.0] |  | 6.12 | 1.46 | 269 | 49 | 20 | `d98fb1e122` / `d72cb3f5ca` legacy |

Generated by `vxbench results` from `history.jsonl`. `legacy`: recorded before the reproduction fields (no scenario, raw samples or pins), on the re-measure list.
<!-- /table -->

Without the kit/load cache, against `go list -json` with every field and a warm `GOCACHE` (what a tool that decodes the whole `go list` output pays):

<!-- table:kit-load-full -->
| Corpus | go list s | kit/load s | Ratio | Commit | Findings | go list min s | kit/load min s | 95% CI | p | go list CPU s | kit/load CPU s | go list RSS MB | kit/load RSS MB | Runs | Record |
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|
| cobra | 0.222 | 0.137 | 1.6x | adbc881 |  | 0.088 | 0.052 | [0.9, 3.1] |  | 0.21 | 0.15 | 32 | 14 | 20 | `e5384d4e5a` / `0725ed1b79` legacy |
| etcd | 0.252 | 0.150 | 1.7x | f872eb4 |  | 0.211 | 0.117 | [1.3, 2.2] |  | 0.50 | 0.34 | 62 | 17 | 20 | `140ff70029` / `667c796b57` legacy |
| prometheus | 1.267 | 0.454 | 2.8x | 06170caae |  | 0.970 | 0.341 | [2.2, 3.3] |  | 2.44 | 1.18 | 150 | 25 | 20 | `b80063972f` / `5e9df890cd` legacy |
| hugo | 1.453 | 0.163 | 8.9x | 68434dd |  | 1.183 | 0.118 | [7.3, 9.7] |  | 2.39 | 0.41 | 149 | 20 | 20 | `2143d87f41` / `ee9b9a07e2` legacy |
| kubernetes | 5.018 | 0.407 | 12.3x | 43cbb94ee84 |  | 4.293 | 0.335 | [9.3, 14.7] |  | 10.12 | 1.23 | 493 | 49 | 20 | `de63623495` / `c8255341d0` legacy |

Generated by `vxbench results` from `history.jsonl`. `legacy`: recorded before the reproduction fields (no scenario, raw samples or pins), on the re-measure list.
<!-- /table -->

kit/load reads each directory with `go/build` and spends most of an uncached run in file headers (open, read, `go/parser` on the import block). Comparing its own medians across the warm and the full-JSON tables (same session, different pairs): with the cache cobra 0.054 s against 0.137 s without, etcd 0.064 against 0.150, prometheus 0.267 against 0.454; hugo (0.185 against 0.163) and kubernetes (0.463 against 0.407) show no gain within this session's noise. kubernetes vendors its dependencies and `vendor/` is never cached, so only its GOROOT packages hit the cache. In process (`BenchmarkLoad` under the `parity` tag, `-count 10`, cores 4-7 and 12-15, `nice 19`, `GOMAXPROCS=4`, benchstat), the cache cuts allocated bytes per load by 90% on cobra, 75% on etcd, 85% on prometheus, 65% on hugo and 9% on kubernetes (p < 0.001 each). The times of that run spread from 4% to 808% around the median because other workloads held those cores, so they support no claim; the direct cached/uncached wall-time A/B is still to be run on idle cores.

## vxfmt against its peers

vxfmt and each peer format the same files with the same settings and report the same set of unformatted files (`equal.sh`: the lists are identical on cobra, etcd, prometheus and hugo; on kubernetes the golangci-lint profile reports 4,645 files for vxfmt against 4,641 for golangci-lint fmt, the 4 extra files import `crypto/mldsa`, which the vxfmt 0.1.0 binary of the first rows put outside the standard section as standalone gci does; checked on the 4 files, vxfmt 0.1.1-dev and golangci-lint fmt both report none, so the other 24 pairs and this one are equal work). Each side gets the explicit file list of golangci-lint's own selection, in list mode (`-l`, `golangci-lint fmt --diff`), four threads (`GOMAXPROCS=4`). Profiles: `gofmt` (no `-s`), `gofumpt`, `goimports`, `gci` (default sections), and `all`, the four in golangci-lint's order against `golangci-lint fmt`. Session `vxfmt-v1-2026-11-22`; `vxbench compare`, interleaved, 3 to 10 runs by cost (3 or 5 on kubernetes and on the slow profiles), cores 4-7 and 12-15, 8 GB. Peers: gofmt Go 1.27.3, gofumpt v0.12.0, goimports x/tools v0.53.0, gci v0.14.0, golangci-lint 2.15.0.

- Warm: peer with its build and linter caches warm; vxfmt with `-no-cache`, so every file is formatted.
- Cold: the peer's caches and vxfmt's cache directory removed before every run (measured for gofmt, goimports and the all profile).
- No-change rerun: vxfmt with its cache of files known to be formatted, filled by a first run; the peer has no such cache and does all the work again. A file that is not formatted is never in the cache, so on a corpus with many of them (gofumpt and gci on kubernetes, the all profile on etcd and kubernetes) the rerun still formats those files every time.

The machine was shared with other sessions' builds and test runs (load average 22 to 57 on 16 threads) while this ran, which slows both sides; the p-value is the Mann-Whitney test of `vxbench compare` on the wall times, and three runs cannot go below p = 0.1. vxfmt was 0.1.0 (8bb9c4f) for the first rows and 0.1.1-dev (gci takes the toolchain's standard packages) from the 07:55 swap on; `history.jsonl` records the version per row. Where vxfmt is slower than the peer (gofumpt on kubernetes warm, 0.8x) the table shows it.

### Warm

<!-- table:vxfmt-warm -->
| Corpus | Profile | Peer | Peer s | vxfmt s | Peer over vxfmt | 95% CI | p | Peer CPU s | vxfmt CPU s | Peer RSS MB | vxfmt RSS MB | Runs | vxfmt version | Record |
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|
| cobra | all | golangci-lint | 1.736 | 0.362 | 4.8 | [2.4, 5.5] | 0.008 | 0.94 | 0.36 | 72 | 46 | 5 | 0.1.0 (8bb9c4f) | `afb54b53ea` / `cbb8358189` legacy |
| cobra | gci | gci | 0.062 | 0.044 | 1.4 | [1.3, 1.6] | < 0.001 | 0.11 | 0.06 | 21 | 24 | 10 | 0.1.0 (8bb9c4f) | `9e74044ff3` / `acc69dec6c` legacy |
| cobra | gofmt | gofmt | 0.069 | 0.055 | 1.2 | [1.0, 1.4] | 0.009 | 0.09 | 0.07 | 12 | 21 | 10 | 0.1.0 (8bb9c4f) | `d585005c3f` / `0060aad834` legacy |
| cobra | gofumpt | gofumpt | 0.185 | 0.158 | 1.2 | [0.8, 1.3] | 0.631 | 0.13 | 0.17 | 14 | 27 | 10 | 0.1.0 (8bb9c4f) | `4c08921ba9` / `a1c73f84b7` legacy |
| cobra | goimports | goimports | 0.285 | 0.100 | 2.9 | [2.4, 3.9] | 0.008 | 0.22 | 0.11 | 16 | 26 | 5 | 0.1.0 (8bb9c4f) | `d40efa2ad4` / `aa1875158f` legacy |
| etcd | all | golangci-lint | 21.063 | 2.678 | 7.9 | [6.8, 15.2] | 0.008 | 18.99 | 5.21 | 118 | 67 | 5 | 0.1.0 (8bb9c4f) | `14c59db091` / `0cad5568b4` legacy |
| etcd | gci | gci | 0.275 | 0.240 | 1.1 | [1.1, 1.2] | < 0.001 | 0.98 | 0.83 | 64 | 56 | 10 | 0.1.0 (8bb9c4f) | `8fa27d6787` / `b8585e61d4` legacy |
| etcd | gofmt | gofmt | 0.906 | 0.595 | 1.5 | [0.9, 2.7] | 0.063 | 1.20 | 0.92 | 55 | 53 | 10 | 0.1.0 (8bb9c4f) | `33ad5af1cc` / `1ff1c92a74` legacy |
| etcd | gofumpt | gofumpt | 0.505 | 0.417 | 1.2 | [0.6, 2.1] | 0.143 | 1.53 | 1.32 | 64 | 53 | 10 | 0.1.0 (8bb9c4f) | `2b1c1abdb3` / `4391c3da0e` legacy |
| etcd | goimports | goimports | 8.181 | 0.764 | 10.7 | [2.7, 19.4] | 0.008 | 7.92 | 1.57 | 69 | 66 | 5 | 0.1.0 (8bb9c4f) | `eb8ee8c1db` / `75758bdc2e` legacy |
| prometheus | all | golangci-lint | 14.332 | 2.377 | 6.0 | [3.4, 12.1] | 0.008 | 15.65 | 8.80 | 85 | 100 | 5 | 0.1.0 (8bb9c4f) | `ba5f3c4095` / `bd9cd927f3` legacy |
| prometheus | gci | gci | 1.193 | 0.970 | 1.2 | [1.0, 1.6] | 0.019 | 3.20 | 2.76 | 104 | 70 | 10 | 0.1.0 (8bb9c4f) | `ba8be8e31d` / `75a5d4c51d` legacy |
| prometheus | gofmt | gofmt | 0.560 | 0.406 | 1.4 | [1.2, 1.5] | < 0.001 | 1.99 | 1.46 | 67 | 61 | 10 | 0.1.0 (8bb9c4f) | `26f2e0a018` / `3be6102747` legacy |
| prometheus | gofumpt | gofumpt | 1.266 | 1.028 | 1.2 | [0.8, 2.1] | 0.165 | 3.17 | 2.61 | 86 | 67 | 10 | 0.1.0 (8bb9c4f) | `84e46a9452` / `e014cc23f1` legacy |
| prometheus | goimports | goimports | 6.577 | 0.797 | 8.3 | [4.4, 9.0] | 0.008 | 5.59 | 2.38 | 24 | 76 | 5 | 0.1.0 (8bb9c4f) | `085770b031` / `5dfa9e536a` legacy |
| hugo | all | golangci-lint | 13.175 | 0.835 | 15.8 | [6.2, 32.5] | 0.008 | 14.40 | 2.86 | 123 | 63 | 5 | 0.1.0 (8bb9c4f) | `0361d9bbaa` / `ec842b8234` legacy |
| hugo | gci | gci | 1.145 | 0.686 | 1.7 | [1.4, 2.4] | < 0.001 | 1.45 | 1.02 | 50 | 44 | 10 | 0.1.0 (8bb9c4f) | `5fb0858728` / `b25c1b24a7` legacy |
| hugo | gofmt | gofmt | 0.252 | 0.195 | 1.3 | [1.2, 1.5] | < 0.001 | 0.86 | 0.65 | 42 | 34 | 10 | 0.1.0 (8bb9c4f) | `3cdb3b52ca` / `c077cbe287` legacy |
| hugo | gofumpt | gofumpt | 0.558 | 0.388 | 1.4 | [0.9, 1.9] | 0.123 | 1.33 | 1.12 | 77 | 37 | 10 | 0.1.0 (8bb9c4f) | `d1102b7aca` / `89ec53010a` legacy |
| hugo | goimports | goimports | 3.226 | 0.579 | 5.6 | [3.9, 9.5] | 0.008 | 2.50 | 1.08 | 21 | 67 | 5 | 0.1.0 (8bb9c4f) | `ed48aa99aa` / `cfb8955bc9` legacy |
| kubernetes | all | golangci-lint | 207.007 | 28.322 | 7.3 | [6.7, 7.5] | 0.100 | 233.31 | 103.18 | 165 | 447 | 3 | 0.1.1-dev (toolchain standard packages for gci) | `1592d0d080` / `b5888f52c0` legacy |
| kubernetes | gci | gci | 14.314 | 13.464 | 1.1 | [0.7, 1.6] | 0.421 | 33.13 | 26.10 | 810 | 257 | 5 | 0.1.1-dev (toolchain standard packages for gci) | `036e2e04c0` / `32f79fd3c4` legacy |
| kubernetes | gofmt | gofmt | 7.336 | 4.877 | 1.5 | [1.2, 1.9] | 0.008 | 22.87 | 18.29 | 90 | 242 | 5 | 0.1.0 (8bb9c4f) | `7d7a463e93` / `2755f7d4ff` legacy |
| kubernetes | gofumpt | gofumpt | 10.467 | 13.410 | 0.8 | [0.5, 1.2] | 0.095 | 29.51 | 41.57 | 125 | 248 | 5 | 0.1.1-dev (toolchain standard packages for gci) | `dfbd8a9722` / `f9f3dde989` legacy, corrected by `6745b4eb52` |
| kubernetes | goimports | goimports | 63.024 | 9.184 | 6.9 | [3.9, 8.3] | 0.100 | 56.88 | 27.82 | 92 | 381 | 3 | 0.1.1-dev (toolchain standard packages for gci) | `855503ee90` / `3e1a20725e` legacy |

Generated by `vxbench results` from `history.jsonl`. `legacy`: recorded before the reproduction fields (no scenario, raw samples or pins), on the re-measure list.
<!-- /table -->

### Cold

<!-- table:vxfmt-cold -->
| Corpus | Profile | Peer | Peer s | vxfmt s | Peer over vxfmt | 95% CI | p | Peer CPU s | vxfmt CPU s | Peer RSS MB | vxfmt RSS MB | Runs | vxfmt version | Record |
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|
| cobra | all | golangci-lint | 1.781 | 0.372 | 4.8 | [3.7, 5.5] | 0.100 | 0.94 | 0.38 | 72 | 48 | 3 | 0.1.0 (8bb9c4f) | `dbde1bd04a` / `6cbfd607e8` legacy |
| cobra | gofmt | gofmt | 0.071 | 0.057 | 1.3 | [1.0, 1.3] | 0.056 | 0.09 | 0.07 | 13 | 22 | 5 | 0.1.0 (8bb9c4f) | `9c054edde8` / `8338cb69a2` legacy |
| cobra | goimports | goimports | 0.177 | 0.059 | 3.0 | [0.9, 3.9] | 0.400 | 0.17 | 0.10 | 14 | 26 | 3 | 0.1.0 (8bb9c4f) | `a7692e87f1` / `a5c17d6e03` legacy |
| etcd | all | golangci-lint | 14.889 | 1.469 | 10.1 | [6.9, 13.7] | 0.100 | 17.19 | 4.82 | 117 | 58 | 3 | 0.1.0 (8bb9c4f) | `2108d4f31f` / `f287c6c16d` legacy |
| etcd | gofmt | gofmt | 0.908 | 0.515 | 1.8 | [1.2, 2.4] | 0.032 | 1.24 | 0.95 | 50 | 54 | 5 | 0.1.0 (8bb9c4f) | `e8aa4728b1` / `8f1a98cba9` legacy |
| etcd | goimports | goimports | 2.657 | 0.427 | 6.2 | [5.4, 7.7] | 0.100 | 6.16 | 1.46 | 63 | 57 | 3 | 0.1.0 (8bb9c4f) | `0a819a33c8` / `5c6a824a65` legacy |
| prometheus | all | golangci-lint | 20.284 | 3.844 | 5.3 | [1.2, 15.1] | 0.100 | 16.19 | 10.33 | 87 | 98 | 3 | 0.1.0 (8bb9c4f) | `c71e59257f` / `6f36dd5fad` legacy |
| prometheus | gofmt | gofmt | 0.764 | 0.736 | 1.0 | [0.8, 1.7] | 0.421 | 2.31 | 1.92 | 78 | 64 | 5 | 0.1.0 (8bb9c4f) | `2f805af90a` / `d57bb77b6f` legacy |
| prometheus | goimports | goimports | 7.551 | 1.310 | 5.8 | [4.4, 6.9] | 0.100 | 6.38 | 2.61 | 25 | 89 | 3 | 0.1.0 (8bb9c4f) | `e54f793ae2` / `4bba52e1a6` legacy |
| hugo | all | golangci-lint | 12.857 | 0.972 | 13.2 | [9.2, 16.6] | 0.100 | 14.46 | 3.04 | 132 | 66 | 3 | 0.1.0 (8bb9c4f) | `dc0bf80c8f` / `ec6f372cdf` legacy |
| hugo | gofmt | gofmt | 0.677 | 0.484 | 1.4 | [1.0, 1.9] | 0.032 | 1.08 | 0.82 | 45 | 37 | 5 | 0.1.0 (8bb9c4f) | `ce44555d71` / `4ae4379665` legacy |
| hugo | goimports | goimports | 1.363 | 0.272 | 5.0 | [4.2, 5.3] | 0.100 | 1.55 | 0.92 | 20 | 68 | 3 | 0.1.0 (8bb9c4f) | `e5a1a390ea` / `28ab22ca39` legacy |
| kubernetes | all | golangci-lint | 204.638 | 28.261 | 7.2 | [5.6, 7.8] | 0.100 | 229.30 | 103.54 | 163 | 490 | 3 | 0.1.1-dev (toolchain standard packages for gci) | `222178cf51` / `1a06f5a697` legacy |
| kubernetes | gofmt | gofmt | 10.648 | 6.359 | 1.7 | [0.9, 3.9] | 0.400 | 24.83 | 19.95 | 96 | 237 | 3 | 0.1.1-dev (toolchain standard packages for gci) | `537009b35a` / `1a927e2ac6` legacy |
| kubernetes | goimports | goimports | 85.373 | 18.445 | 4.6 | [4.2, 7.4] | 0.100 | 69.82 | 34.50 | 85 | 477 | 3 | 0.1.1-dev (toolchain standard packages for gci) | `4987f27c17` / `011e131614` legacy |

Generated by `vxbench results` from `history.jsonl`. `legacy`: recorded before the reproduction fields (no scenario, raw samples or pins), on the re-measure list.
<!-- /table -->

### No-change rerun (vxfmt cache against the peer, which has none)

<!-- table:vxfmt-rerun -->
| Corpus | Profile | Peer | Peer s | vxfmt s | Peer over vxfmt | 95% CI | p | Peer CPU s | vxfmt CPU s | Peer RSS MB | vxfmt RSS MB | Runs | vxfmt version | Record |
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|
| cobra | all | golangci-lint | 1.695 | 0.360 | 4.7 | [1.9, 12.3] | 0.008 | 0.94 | 0.30 | 71 | 41 | 5 | 0.1.0 (8bb9c4f) | `bfc8e8c58d` / `c9cb6593a0` legacy |
| cobra | gci | gci | 0.056 | 0.023 | 2.5 | [2.0, 2.9] | < 0.001 | 0.11 | 0.01 | 19 | 11 | 10 | 0.1.0 (8bb9c4f) | `75421d0c6a` / `3229dd2429` legacy |
| cobra | gofmt | gofmt | 0.069 | 0.029 | 2.4 | [2.0, 3.2] | < 0.001 | 0.09 | 0.01 | 11 | 11 | 10 | 0.1.0 (8bb9c4f) | `dacf2b1547` / `374da65a4c` legacy |
| cobra | gofumpt | gofumpt | 0.152 | 0.159 | 1.0 | [0.8, 1.3] | 0.971 | 0.13 | 0.14 | 13 | 26 | 10 | 0.1.0 (8bb9c4f) | `82da921a8a` / `48cf0842d8` legacy |
| cobra | goimports | goimports | 0.259 | 0.040 | 6.5 | [4.4, 7.9] | 0.008 | 0.21 | 0.02 | 15 | 11 | 5 | 0.1.0 (8bb9c4f) | `1b80b1b9ef` / `435f85d871` legacy |
| etcd | all | golangci-lint | 23.130 | 2.113 | 10.9 | [5.5, 17.4] | 0.008 | 18.81 | 4.75 | 118 | 67 | 5 | 0.1.0 (8bb9c4f) | `152d1e7457` / `c7744a312b` legacy |
| etcd | gci | gci | 0.373 | 0.259 | 1.4 | [1.2, 1.6] | 0.001 | 1.29 | 0.83 | 55 | 42 | 10 | 0.1.0 (8bb9c4f) | `ffea1fac78` / `a429d66a56` legacy |
| etcd | gofmt | gofmt | 1.093 | 0.075 | 14.7 | [10.6, 18.0] | < 0.001 | 1.22 | 0.03 | 58 | 14 | 10 | 0.1.0 (8bb9c4f) | `11d6449014` / `006c6715e6` legacy |
| etcd | gofumpt | gofumpt | 1.295 | 0.333 | 3.9 | [1.9, 9.4] | < 0.001 | 1.64 | 0.36 | 70 | 50 | 10 | 0.1.0 (8bb9c4f) | `cdab163a05` / `e1c7f390a6` legacy |
| etcd | goimports | goimports | 2.854 | 0.069 | 41.2 | [29.7, 45.0] | 0.008 | 6.39 | 0.08 | 64 | 26 | 5 | 0.1.0 (8bb9c4f) | `2f99f8d5d6` / `4a6ae69bf1` legacy |
| prometheus | all | golangci-lint | 24.160 | 2.632 | 9.2 | [2.9, 12.6] | 0.008 | 20.23 | 9.25 | 86 | 100 | 5 | 0.1.0 (8bb9c4f) | `570cc256ed` / `d9d53ea969` legacy |
| prometheus | gci | gci | 1.604 | 1.192 | 1.3 | [1.0, 2.0] | 0.052 | 3.32 | 2.48 | 114 | 85 | 10 | 0.1.0 (8bb9c4f) | `d27e5af828` / `c560538a50` legacy |
| prometheus | gofmt | gofmt | 0.756 | 0.037 | 20.5 | [15.1, 23.1] | < 0.001 | 2.27 | 0.02 | 73 | 13 | 10 | 0.1.0 (8bb9c4f) | `6bc66e2f47` / `05125461ba` legacy |
| prometheus | gofumpt | gofumpt | 1.804 | 0.201 | 9.0 | [6.4, 10.6] | < 0.001 | 3.26 | 0.24 | 79 | 32 | 10 | 0.1.0 (8bb9c4f) | `b84e74d6f7` / `6a49522fa7` legacy |
| prometheus | goimports | goimports | 7.276 | 0.136 | 53.5 | [23.0, 68.0] | 0.008 | 6.26 | 0.07 | 26 | 21 | 5 | 0.1.0 (8bb9c4f) | `8851e8e69e` / `83a315cbab` legacy |
| hugo | all | golangci-lint | 13.531 | 0.809 | 16.7 | [11.4, 25.5] | 0.008 | 15.26 | 2.18 | 127 | 63 | 5 | 0.1.0 (8bb9c4f) | `e4daca5081` / `a2a25261ea` legacy |
| hugo | gci | gci | 0.377 | 0.152 | 2.5 | [2.1, 3.1] | < 0.001 | 1.24 | 0.44 | 49 | 38 | 10 | 0.1.0 (8bb9c4f) | `f37635d8ec` / `398e1fe35b` legacy |
| hugo | gofmt | gofmt | 0.520 | 0.042 | 12.3 | [4.7, 19.5] | < 0.001 | 1.03 | 0.03 | 38 | 14 | 10 | 0.1.0 (8bb9c4f) | `1015e02975` / `26716cf065` legacy |
| hugo | gofumpt | gofumpt | 0.897 | 0.182 | 4.9 | [2.3, 8.3] | < 0.001 | 1.47 | 0.26 | 63 | 32 | 10 | 0.1.0 (8bb9c4f) | `d4890c65c4` / `807727fc91` legacy |
| hugo | goimports | goimports | 1.635 | 0.047 | 34.8 | [16.9, 64.3] | 0.008 | 1.71 | 0.05 | 21 | 21 | 5 | 0.1.0 (8bb9c4f) | `74eb079f4b` / `ec03e5b8be` legacy |
| kubernetes | all | golangci-lint | 246.260 | 28.506 | 8.6 | [7.0, 10.5] | 0.100 | 233.87 | 90.60 | 163 | 410 | 3 | 0.1.1-dev (toolchain standard packages for gci) | `b783989f82` / `1924469e7f` legacy |
| kubernetes | gci | gci | 15.094 | 7.003 | 2.2 | [1.5, 2.8] | 0.008 | 32.13 | 14.54 | 740 | 238 | 5 | 0.1.1-dev (toolchain standard packages for gci) | `9c3a1e0a92` / `2f927008a2` legacy |
| kubernetes | gofmt | gofmt | 6.736 | 0.127 | 53.0 | [1.3, 108.2] | 0.016 | 21.93 | 0.15 | 95 | 30 | 5 | 0.1.0 (8bb9c4f) | `55014fc45c` / `f43dce7fa7` legacy |
| kubernetes | gofumpt | gofumpt | 12.771 | 10.395 | 1.2 | [0.8, 1.9] | 0.548 | 30.77 | 31.81 | 124 | 252 | 5 | 0.1.1-dev (toolchain standard packages for gci) | `5ba5b1e7cc` / `055d32a8f9` legacy |
| kubernetes | goimports | goimports | 73.903 | 4.430 | 16.7 | [15.4, 36.0] | 0.100 | 63.70 | 6.01 | 90 | 405 | 3 | 0.1.1-dev (toolchain standard packages for gci) | `1c58856c1d` / `e8196e398a` legacy |

Generated by `vxbench results` from `history.jsonl`. `legacy`: recorded before the reproduction fields (no scenario, raw samples or pins), on the re-measure list.
<!-- /table -->

The ratios, CPU time and peak memory of the same pairs, as ranges over the five corpora, are in the Verdicts table. The peak-memory figures in this table come from binaries before the memory cap of a separate change; the paired re-measure below supersedes them (kubernetes: vxfmt 72 to 145 MB against 89 to 148 MB for the peers).

## vxfmt paired re-measure (kubernetes, main 9f847f0)

The earlier paired rows (237-490 MB RSS on kubernetes) came from a 0.1.x binary before the memory cap of a separate change. Re-measured with vxfmt built from main at 9f847f0, the same explicit list of 13,923 files for both tools (every `.go` outside `vendor/`, `testdata/`, hidden and `_` directories), `-no-cache -l`, `exclusions.generated: disable`, both tools on the same four CPUs (`measure` wrapper), cold page cache not forced; one to three runs, ranges. The listed files are identical to the peer's in every row.

<!-- unbacked: paired runs on an explicit file list outside vxbench scenario, no history.jsonl record -->
| Profile | Peer | Peer RSS MB | vxfmt RSS MB | Peer CPU s | vxfmt CPU s | Peer wall s | vxfmt wall s | Listed |
|---|---|---|---|---|---|---|---|---|
| gofmt -s | gofmt 1.27.3 | 93-105 | 72 | 23.3-24.4 | 19.5-19.9 | 10.2-11.5 | 8.6-9.1 | 4, equal |
| gofumpt | gofumpt v0.12.0 | 124-148 | 74-76 | 27.4-27.9 | 38.0-38.3 | 10.0-11.2 | 13.2-14.4 | 3,118, equal |
| goimports | goimports (x/tools v0.53.0) | 89-95 | 144-145 | 42.6-42.8 | 27.1-27.8 | 34.1-34.4 | 9.7-11.2 | 263, equal |

- RSS: vxfmt is below the peer for gofmt and gofumpt; goimports stays above (144 against 89-95 MB, live heap about 98 MB, the import index).
- gofumpt CPU loses (0.73x): vxfmt prints gofumpt's fixed point, so each of the 3,118 changed files is parsed, rewritten and printed twice (the second pass confirms stability). A cheaper confirmation that runs the second pass only after a declaration join was tried and rejected: on kubernetes 6 files change on a second pass without any join, so it broke `fmt-parity` against the fixed-point reference. Closing the gap needs either a pilot decision (print gofumpt's first pass, as the peer does) or the gofumpt rules in vxc_printer (ADR layer 2).

## vxfmt token check (kubernetes)

Layer 1 of the printer design: `-token-check` proves an already formatted file with vxc_parser and `vxc_printer` (a port of go/printer to the node store) before the go/parser and go/printer pipeline runs. Gofmt profile only. Preliminary numbers: kubernetes 43cbb94ee84, `vxfmt -no-config -no-cache -l -workers 1 .` (gofmt `-s`; 13,927 files walked, 3,912 generated ones skipped by `exclusions.generated: lax`, 4 listed), `perf stat -e instructions:u,task-clock`, one CPU (`CPUQuota=100%`, cores 14-15, `nice 19`) on a shared machine, three runs each. Run label `vxfmt-printer-2026-11-22`: not yet in `history.jsonl`, so the tables below are on the Re-measure list until `mise run bench` records them.

<!-- unbacked: perf stat runs typed by hand, no history record; re-measure with mise run bench -->
| | Instructions | CPU s | Listed files |
|---|---|---|---|
| Before (go/parser and go/printer for every file) | 89.9-90.2 G | 8.30-8.59 | 4 |
| After (`-token-check`) | 49.9-50.0 G | 4.80-4.85 | 4, the same list |

Correctness, all byte for byte:

<!-- unbacked: perf stat runs typed by hand, no history record; re-measure with mise run bench -->
| Check | Result |
|---|---|
| `vxc_printer` against go/printer (`gofmt.Config`), every file that go/parser accepts, formatted or not | cobra 36/36, etcd 1,107/1,107, prometheus 768/768, hugo 913/913, kubernetes 18,371/18,371, `GOROOT/src` 8,042/8,042 |
| Files the check calls formatted that gofmt `-s` (or plain gofmt) would change | 0 on the five corpora and `GOROOT/src` |
| Share of gofmt-clean files the check proves | cobra, etcd, prometheus, hugo 100%; kubernetes 18,197 of 18,219; `GOROOT/src` 7,791 of 7,792 |
| `FuzzGofmtClean` (a "formatted" verdict must equal gofmt's output, with and without `-s`) | 1,208,910 executions in 8 minutes, no failure |

The cut is smaller than the ADR's budget (400 instructions per token for a proved file): the check runs a full printer port, `text/tabwriter` and a subtree print per measured size, so it is layer 2's printer used as a proof. The remaining cost and the next steps are in the ADR's order of work.

## vxfmt cost breakdown (kubernetes)

Where a vxfmt run spends its time, per profile, and what the dev loop costs. kubernetes 43cbb94ee84: 13,927 files, 151.6 MB, 4.22 M lines, 23.27 M tokens (go/scanner, comments included). Cold means `-no-cache -l`, the explicit file list of the golangci-lint selection, `GOMAXPROCS=4`, cores 12-15, `CPUQuota=200%`, `nice 19`, binary built from main at a59a5d7 plus a CPU profile switch that is not in the repository; instructions from `perf stat`, CPU seconds and peak RSS from getrusage. The machine was shared (load average 35 on 16 threads), so wall times are not comparable between rows and are given only as ranges; instructions and CPU seconds are. One run per cell. Session `vxfmt-breakdown-2026-11-22`, imported from the raw `perf stat` and dev-loop files of that run. The gofmt profile line (123.0 G, 15.0 CPU s, 73 MB in the first version of this section) has no raw line and is on the re-measure list.

### Instructions per profile

<!-- table:vxfmt-instructions -->
| Profile | Instructions | CPU s | Wall s | Peak RSS MB | Runs | Record |
|---|---|---|---|---|---|---|
| gofumpt | 379,200,000,000 | 40.6 | 57.1 | 72 | 1 | `249c08f9e8` legacy |
| gci | 159,600,000,000 | 17.6 | 23.1 | 73 | 1 | `006efd7ebf` legacy |
| golines | 873,400,000,000 | 98.5 | 169.3 | 77 | 1 | `3d4d6861dd` legacy |
| goimports | 167,500,000,000 | 20.4 | 42.5 | 149 | 1 | `f2a22fff24` legacy |
| all | 771,100,000,000 | 85.2 | 109.0 | 142 | 1 | `bd2af9afa1` legacy |

Generated by `vxbench results` from `history.jsonl`. `legacy`: recorded before the reproduction fields (no scenario, raw samples or pins), on the re-measure list.
<!-- /table -->

The gofumpt profile was 165.5 G in a separate change and is 379.2 G on main at a59a5d7 minus the fix below: commit 19ed5a6 (gofumpt runs to a fixed point, correct for gofumpt issue 365) took the printed fast path away from gofumpt-only, so each of the 3,118 unformatted files was parsed, rewritten and printed again in the chain. Built from the parent of 19ed5a6 the same run is 162.4 G, 15.3 CPU s.

### Phase breakdown

CPU seconds in the pprof profile of each run, cumulative (a stage includes what it calls, so rows overlap: golines and gci run their own parse and print inside their rows). Percent of the profile total.

<!-- unbacked: pprof profiles were not kept; re-measure with a profile switch -->
| Stage | gofmt | gofumpt | gci | goimports | golines | all |
|---|---|---|---|---|---|---|
| Profile total | 14.5 s | 40.2 s | 17.4 s | 19.7 s | 97.4 s | 84.6 s |
| Read | 0.7 (5%) | 0.3 (1%) | 0.3 (2%) | 0.7 (4%) | 0.8 (1%) | 0.9 (1%) |
| go/parser | 2.3 (16%) | 6.3 (16%) | 5.1 (29%) | 5.9 (30%) | 19.4 (20%) | 19.4 (23%) |
| vxc_parser to go/ast conversion | 0 (not used) | 0 | 0 | 0 | 0 | 0 |
| go/printer | 10.3 (71%) | 23.4 (58%) | 10.0 (57%) | 9.3 (47%) | 50.9 (52%) | 49.8 (59%) |
| gofmt -s simplify | below 0.2 | | | | below 0.2 | 0.5 (1%) |
| gofumpt rewrite | | 8.5 (21%) | | | | 6.9 (8%) |
| gci | | | 7.1 (41%) | | | 6.8 (8%) |
| goimports (Clean, Process, index and resolve) | | | | 6.2 (31%) | | 8.2 (10%) |
| golines (Process) | | | | | 79.0 (81%) | |
| GC (background mark, assist, sweep) | 0.6 (4%) | 2.1 (5%) | 0.9 (5%) | 0.7 (4%) | 9.0 (9%) | 3.4 (4%) |
| Diff and cache | not run (`-l`, `-no-cache`) | | | | | |

Reading the table: `go/printer` is the largest stage in every profile (47-71%), `go/parser` second (16-30%), and the rewrites are small (gofumpt 21%, gci and goimports a share of their own profile). Inside `go/printer`, `nodeSize` is 31% of the gofumpt profile (it prints subtrees to measure them). The gofmt profile prints every file to learn that it equals its source: 13,923 of 13,927 are already formatted. vxfmt does not use vxc_parser yet, so the conversion stage is zero.

### Parsers on the same files

All 13,927 files, one pass each, instructions from `perf stat` of a test binary, with the file read included (1.04 G):

<!-- unbacked: parser instruction counts of a test binary have no history record; re-measure -->
| Stage | Instructions | Per token (read removed) |
|---|---|---|
| Read | 1.04 G | |
| go/scanner, comments kept | 11.86 G | 465 |
| go/parser (comments, no object resolution) | 31.31 G | 1,300 |
| vxc_parser, every body parsed | 12.95 G | 510 |
| vxc_parser and the go/ast converter | 21.92 G | 900 |

### Fixed point of gofumpt

<!-- unbacked: the fixed-point counts come from a separate change and the gofumpt row of the instructions table, without a record; re-measure -->
| Step | gofumpt profile instructions | CPU s |
|---|---|---|
| Before 19ed5a6 (one pass, not idempotent) | 162.4 G | 15.3 |
| main (fixed point, parse twice more) | 374.8 G | 35.2 |
| a separate change: the fast path's pass is the first pass of the fixed point | 269.5 G | 25.4 |

Byte-identical to main by the hash of `-d` on cobra, etcd, prometheus, hugo, kubernetes and GOROOT/src; `FuzzPipeline` 90 s, 190,738 executions. Parity against the fixed point: since a separate change `mise run fmt-parity` runs the standalone gofumpt v0.12.0 until it lists nothing (at most three passes); profile `gofumpt`, inputs as they are, 0 differing files on cobra (36 files, 9 changed by the reference), etcd (1,096, 22), prometheus (768, 1), hugo (913, 43), kubernetes (13,936, 2,729) and the breaking suite (13, 10). The 270 G is the floor of the fixed point (two passes per unformatted file); lower needs the printer of the ADR.

### Dev loop (cache on, kubernetes)

The cache is filled by one run, then: no-change rerun (nothing touched), and a one-file edit (`pkg/kubelet/kubelet.go`, a blank line and a comment appended, formatted code). CPU and wall seconds are the range over the runs, each run stored in its record; wall time is from a loaded machine. "Before" is main at 19ed5a6 and later; "after" adds a separate change (the cache also records files the configuration changes, used by listing runs `-l` and `-check`, which answer from it without reading the file).

<!-- table:vxfmt-devloop -->
| Profile | Scenario | CPU s, each run | Wall s, each run | Runs | What ran | Record |
|---|---|---|---|---|---|---|
| gofmt | rerun | 0.116-0.117 | 0.30-0.36 | 3 | dev loop, gofmt profile, no-change rerun, before (binary vxfmt-prof, main at 19ed5a6 and later), edit appends a comment; counters of the last run: files=13927 cached=13923 fast=0 reformatted=4 changed=4 failed=0; cores 12-15, GOMAXPROCS=4, cache on | `e9fa21580e` legacy |
| gofmt | inner | 0.121-0.153 | 0.31-0.45 | 3 | dev loop, gofmt profile, one-file edit, before (binary vxfmt-prof, main at 19ed5a6 and later), edit appends a comment; counters of the last run: files=13927 cached=13922 fast=0 reformatted=5 changed=5 failed=0; cores 12-15, GOMAXPROCS=4, cache on | `700cc8be55` legacy |
| gofumpt | rerun | 31.984-33.733 | 46.96-62.46 | 3 | dev loop, gofumpt profile, no-change rerun, before (binary vxfmt-prof, main at 19ed5a6 and later), edit appends a comment; counters of the last run: files=13927 cached=10809 fast=0 reformatted=3118 changed=3118 failed=0; cores 12-15, GOMAXPROCS=4, cache on | `98439391fd` legacy |
| gofumpt | inner | 33.139-33.930 | 62.99-70.91 | 3 | dev loop, gofumpt profile, one-file edit, before (binary vxfmt-prof, main at 19ed5a6 and later), edit appends a comment; counters of the last run: files=13927 cached=10809 fast=0 reformatted=3118 changed=3118 failed=0; cores 12-15, GOMAXPROCS=4, cache on | `077a7dc6c6` legacy |
| goimports | rerun | 4.195-4.280 | 6.87-10.47 | 3 | dev loop, goimports profile, no-change rerun, before (binary vxfmt-prof, main at 19ed5a6 and later), edit appends a comment; counters of the last run: files=13927 cached=13664 fast=0 reformatted=263 changed=263 failed=0; cores 12-15, GOMAXPROCS=4, cache on | `18d813cd0f` legacy |
| goimports | inner | 4.486-4.971 | 6.95-11.32 | 3 | dev loop, goimports profile, one-file edit, before (binary vxfmt-prof, main at 19ed5a6 and later), edit appends a comment; counters of the last run: files=13927 cached=13661 fast=1 reformatted=265 changed=264 failed=0; cores 12-15, GOMAXPROCS=4, cache on | `03a93ddc09` legacy |
| gci | rerun | 10.370-10.437 | 22.19-23.47 | 3 | dev loop, gci profile, no-change rerun, before (binary vxfmt-prof, main at 19ed5a6 and later), edit appends a comment; counters of the last run: files=13927 cached=11153 fast=0 reformatted=2774 changed=2774 failed=0; cores 12-15, GOMAXPROCS=4, cache on | `ea641bb75c` legacy |
| gci | inner | 9.643-10.345 | 17.02-22.09 | 3 | dev loop, gci profile, one-file edit, before (binary vxfmt-prof, main at 19ed5a6 and later), edit appends a comment; counters of the last run: files=13927 cached=11153 fast=0 reformatted=2774 changed=2774 failed=0; cores 12-15, GOMAXPROCS=4, cache on | `9474b13966` legacy |
| golines | rerun | 93.549-94.275 | 158.86-176.78 | 3 | dev loop, golines profile, no-change rerun, before (binary vxfmt-prof, main at 19ed5a6 and later), edit appends a comment; counters of the last run: files=13927 cached=4875 fast=0 reformatted=9052 changed=9052 failed=0; cores 12-15, GOMAXPROCS=4, cache on | `148dce8d5c` legacy |
| golines | inner | 86.636-93.874 | 109.06-164.41 | 3 | dev loop, golines profile, one-file edit, before (binary vxfmt-prof, main at 19ed5a6 and later), edit appends a comment; counters of the last run: files=13927 cached=4875 fast=0 reformatted=9052 changed=9052 failed=0; cores 12-15, GOMAXPROCS=4, cache on | `ee7994d295` legacy |
| all | rerun | 72.951-75.351 | 60.15-86.49 | 3 | dev loop, all profile, no-change rerun, before (binary vxfmt-prof, main at 19ed5a6 and later), edit appends a comment; counters of the last run: files=13927 cached=9286 fast=0 reformatted=4641 changed=4641 failed=0; cores 12-15, GOMAXPROCS=4, cache on | `e69448243a` legacy |
| all | inner | 74.380-75.074 | 76.87-86.70 | 3 | dev loop, all profile, one-file edit, before (binary vxfmt-prof, main at 19ed5a6 and later), edit appends a comment; counters of the last run: files=13927 cached=9285 fast=0 reformatted=4642 changed=4641 failed=0; cores 12-15, GOMAXPROCS=4, cache on | `ca78136e99` legacy |
| gofmt | inner | 0.130-0.140 | 0.14-0.25 | 3 | dev loop, gofmt profile, clean one-file edit, before (binary vxfmt-prof), edit appends a blank line and a comment (formatted code); counters of the last run: files=13927 cached=13922 fast=1 reformatted=4 changed=4 failed=0; cores 12-15, GOMAXPROCS=4, cache on | `d92bdcd8bc` legacy |
| goimports | inner | 4.269-4.696 | 4.01-5.32 | 3 | dev loop, goimports profile, clean one-file edit, before (binary vxfmt-prof), edit appends a blank line and a comment (formatted code); counters of the last run: files=13927 cached=13661 fast=2 reformatted=264 changed=263 failed=0; cores 12-15, GOMAXPROCS=4, cache on | `17652370b5` legacy |
| gofmt | rerun | 0.102-0.109 | 0.16-0.23 | 3 | dev loop, gofmt profile, no-change rerun, after (binary vxfmt-neg: the cache records files the configuration changes), edit appends a blank line and a comment; counters of the last run: files=13927 cached=13927 fast=0 reformatted=0 changed=4 failed=0; cores 12-15, GOMAXPROCS=4, cache on | `10dd951298` legacy |
| gofmt | inner | 0.134-0.136 | 0.24-0.29 | 2 | dev loop, gofmt profile, clean one-file edit, after (binary vxfmt-neg: the cache records files the configuration changes), edit appends a blank line and a comment; counters of the last run: files=13927 cached=13926 fast=1 reformatted=0 changed=4 failed=0; cores 12-15, GOMAXPROCS=4, cache on | `891169b6de` legacy |
| gofumpt | rerun | 0.149-0.158 | 0.26-0.35 | 3 | dev loop, gofumpt profile, no-change rerun, after (binary vxfmt-neg: the cache records files the configuration changes), edit appends a blank line and a comment; counters of the last run: files=13927 cached=13927 fast=0 reformatted=0 changed=3118 failed=0; cores 12-15, GOMAXPROCS=4, cache on | `52cf7eb459` legacy |
| gofumpt | inner | 0.525-0.536 | 1.08-1.12 | 2 | dev loop, gofumpt profile, clean one-file edit, after (binary vxfmt-neg: the cache records files the configuration changes), edit appends a blank line and a comment; counters of the last run: files=13927 cached=13908 fast=0 reformatted=19 changed=3118 failed=0; cores 12-15, GOMAXPROCS=4, cache on | `d3976dc1f7` legacy |
| goimports | rerun | 0.126-0.134 | 0.23-0.34 | 3 | dev loop, goimports profile, no-change rerun, after (binary vxfmt-neg: the cache records files the configuration changes), edit appends a blank line and a comment; counters of the last run: files=13927 cached=13927 fast=0 reformatted=0 changed=263 failed=0; cores 12-15, GOMAXPROCS=4, cache on | `fe7c7cc2f8` legacy |
| goimports | inner | 0.493-0.530 | 0.80-1.43 | 2 | dev loop, goimports profile, clean one-file edit, after (binary vxfmt-neg: the cache records files the configuration changes), edit appends a blank line and a comment; counters of the last run: files=13927 cached=13921 fast=2 reformatted=4 changed=263 failed=0; cores 12-15, GOMAXPROCS=4, cache on | `f01472233c` legacy |
| gci | rerun | 0.148-0.182 | 0.22-0.36 | 3 | dev loop, gci profile, no-change rerun, after (binary vxfmt-neg: the cache records files the configuration changes), edit appends a blank line and a comment; counters of the last run: files=13927 cached=13927 fast=0 reformatted=0 changed=2774 failed=0; cores 12-15, GOMAXPROCS=4, cache on | `4347e25c60` legacy |
| gci | inner | 0.304-0.309 | 0.46-0.62 | 2 | dev loop, gci profile, clean one-file edit, after (binary vxfmt-neg: the cache records files the configuration changes), edit appends a blank line and a comment; counters of the last run: files=13927 cached=13912 fast=0 reformatted=15 changed=2774 failed=0; cores 12-15, GOMAXPROCS=4, cache on | `162c9a413c` legacy |
| all | rerun | 0.173-0.182 | 0.38-0.58 | 3 | dev loop, all profile, no-change rerun, after (binary vxfmt-neg: the cache records files the configuration changes), edit appends a blank line and a comment; counters of the last run: files=13927 cached=13927 fast=0 reformatted=0 changed=4641 failed=0; cores 12-15, GOMAXPROCS=4, cache on | `d310feac9d` legacy |
| all | inner | 1.792-1.868 | 3.06-3.78 | 2 | dev loop, all profile, clean one-file edit, after (binary vxfmt-neg: the cache records files the configuration changes), edit appends a blank line and a comment; counters of the last run: files=13927 cached=13899 fast=0 reformatted=28 changed=4641 failed=0; cores 12-15, GOMAXPROCS=4, cache on | `bb54d5b2df` legacy |
| golines | rerun | 0.188-0.201 | 0.39-0.49 | 3 | dev loop, golines profile, no-change rerun, after (binary vxfmt-neg: the cache records files the configuration changes), edit appends a blank line and a comment; counters of the last run: files=13927 cached=13927 fast=0 reformatted=0 changed=9052 failed=0; cores 12-15, GOMAXPROCS=4, cache on | `3c6a2fb9a6` legacy |
| golines | inner | 1.564-1.592 | 3.43-3.88 | 2 | dev loop, golines profile, clean one-file edit, after (binary vxfmt-neg: the cache records files the configuration changes), edit appends a blank line and a comment; counters of the last run: files=13927 cached=13888 fast=0 reformatted=39 changed=9052 failed=0; cores 12-15, GOMAXPROCS=4, cache on | `7931f97d9f` legacy |

Generated by `vxbench results` from `history.jsonl`. `legacy`: recorded before the reproduction fields (no scenario, raw samples or pins), on the re-measure list.
<!-- /table -->

Before a separate change a file the profile changes was never cached, so on kubernetes every rerun of gofumpt, gci, goimports, golines and `all` formatted the same thousands of files again; the gofmt profile (4 files) was already at the floor. The floor is 100-200 ms CPU: stat of 13,927 files, the cache load and the module scan. The one-file edit costs more than the floor for goimports, gci, golines and `all` because their result reads the sibling files, so every file of the edited directory is formatted again (15 to 39 files in `pkg/kubelet`). Same measurement before, one-file edit with formatted code: gofmt 130-140 ms CPU, goimports 4.3-4.7 s.

### What this says

- The cost is the printer: 47-71% of every profile, then the parser (16-30%). The rewrites are secondary.
- The dev loop was dominated by files that stay unformatted, not by the formatters; a negative cache removed 99% of it.
- Printing every file to prove it equals its source is the structural waste of the gofmt profile (99.97% of kubernetes is already formatted).

## Market use cases and savings

The equal-work pair of the benchmarks (vxlint `no-init`, `forbid-call`, `deny-import` against golangci-lint 2.15.0 with only `gochecknoinits`, `forbidigo`, `depguard`) timed where a company pays for linting, by the scripts of `bench/usecases/` and the procedure of [methodology.md](methodology.md#market-use-cases). Lint stage only: checkout, module download, build and tests are outside every number. Session `usecases-2026-11-22`; the machine was shared with other sessions' builds and fuzzers (load average 39 to 58 on 16 threads), which slows both sides. This pass measured the lint pair only; vxfmt and vxtest are measured in their own sections.

### Measured

<!-- table:usecases-measured -->
| Use case | Corpus | Commit | Findings | golangci-lint s | golangci-lint min s | vxlint s | vxlint min s | Ratio | 95% CI | p | golangci-lint CPU s | vxlint CPU s | golangci-lint RSS MB | vxlint RSS MB | Runs | Record |
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|
| uc1 inner loop, 1-file edit (files of PR merge 1 | kubernetes | 43cbb94ee84 | 1 | 0.955 | 0.751 | 0.031 | 0.024 | 30.6x | [28.1, 32.8] | < 0.001 | 1.75 | 0.02 | 111 | 14 | 20 | `8287baf352` / `349f50384a` legacy |
| uc1 inner loop, 10-file edit (files of PR merge  | kubernetes | 43cbb94ee84 | 56 | 9.528 | 8.723 | 0.105 | 0.077 | 90.5x | [74.9, 99.8] | < 0.001 | 25.40 | 0.14 | 2075 | 25 | 20 | `e302d57368` / `e918518b14` legacy |

Generated by `vxbench results` from `history.jsonl`. `legacy`: recorded before the reproduction fields (no scenario, raw samples or pins), on the re-measure list.
<!-- /table -->

Inner loop: 20 interleaved runs per side after one discarded pair, every run preceded by a new edit of the PR's files, so golangci-lint's result cache misses for the edited package as it does on a developer machine; median (minimum).

PR CI (prometheus 8 commits, 1,935x fresh and 509x restored in the first version of this section; their per-commit runs are in `data.json` `usecases` but not in `history.jsonl`, so they are on the re-measure list): one run per tool per commit, the two tools alternating on the same checkout; median over the 8 commits of each side, and the ratio is the median of the per-commit ratios with a seeded bootstrap interval over commits and an exact two-sided sign test (8 of 8 commits faster gives p = 0.008). Every commit had identical findings in both tools. In the restored rows golangci-lint ranged from 47 s to 225 s: the cache of the pinned head did not help commit `930ee31a6ea0`.

Kubernetes, whole module: both tools report 3,623 findings with 0 differences after the `_test.go` forbidigo exclusion was dropped from `golangci-equal.yml`, the cause of the 7 extra findings of the earlier 838 against 831. The full-run rows of session `usecases-2026-11-22-k8s` are not equal work and are left out of every table: vxlint ran without `-no-cache`, as the uc3 script has it, so its result cache stayed on, while golangci-lint's caches were reset before every run. A correction record marks them invalid; the nightly cost derived from them is withdrawn too. They are on the Re-measure list as two scenarios: vxlint `-no-cache` against golangci-lint with its result cache cleaned, and both tools cached.

The same edits through the formatter and test incumbents, every run after a fresh edit, median; this pass ran the incumbents only, so there is no vxc side and no ratio:

<!-- unbacked: the gofmt, goimports and go test incumbent timings of the same edits have no history record; re-measure -->
| Edit | `gofmt -l` (20 runs) | `goimports -l`, x/tools v0.53.0 (20 runs) | `go test` of the edited packages (3 runs) |
|---|---|---|---|
| 1 file | 0.025 s, 8 MB | 0.041 s, 12 MB | 1.01 s, 0.65 s CPU, 92 MB |
| 10 files | 0.051 s, 10 MB | 0.091 s, 13 MB | 16.0 s, 29.1 s CPU, 2,949 MB; exit 1 on every run, as `test/e2e_node` needs its own harness |

### Derived from the measured rows

<!-- unbacked: derived by bench/usecases/summarize.mjs into data.json usecases, partly from PR-CI rows that have no history record -->
| Use case | golangci-lint | vxlint |
|---|---|---|
| 5. Merge queue, prometheus, PRs per hour one runner validates, lint stage, caches restored | 59 | about 32,600 |
| 5. Merge queue, prometheus, fresh runner per PR | 16 | about 31,700 |

### Projections

Every figure here is a projection from a measured row, with the formulas and prices of [the economics model](methodology.md#the-economics-model) (GitHub `linux_4_core` 0.012 USD a minute, Azure `Standard_D4s_v5` 0.048 USD a vCPU-hour, 3.76 W a busy vCPU, read on 2026-11-22).

<!-- unbacked: projections of bench/usecases/summarize.mjs from the measured rows and the PR-CI rows without a history record -->
| Per 1,000 PRs a month, prometheus, caches restored from `main` (the conservative case) | golangci-lint | vxlint | Saved |
|---|---|---|---|
| Runner minutes | 1,010 | 1.8 | 1,008 |
| GitHub cost, lint as a step | 12.12 USD | 0.02 USD | 12.10 USD |
| GitHub cost, lint as its own job (rounded up per job) | 24.00 USD | 12.00 USD | 12.00 USD |
| Cloud CPU cost | 3.00 USD | 0.003 USD | 3.00 USD |
| Energy | 0.235 kWh | 0.0002 kWh | 0.235 kWh |

<!-- unbacked: projections of bench/usecases/summarize.mjs; arithmetic on the measured 1-file medians -->
| Per 100 engineers a month (10 PRs and 20 linted edits a day each, 21 workdays) | golangci-lint | vxlint | Saved |
|---|---|---|---|
| Developer wait on the 1-file inner-loop lint, 42,000 edits | 11.1 hours | 0.36 hours | 10.8 hours |
| CI runner minutes, 1,000 PRs (prometheus, restored caches) | 1,010 | 1.8 | 1,008 |

On a fresh runner with no cache the same 1,000 PRs cost 3,727 runner minutes, 44.72 USD as a step (48.00 USD as its own job) and 10.56 USD of cloud CPU for golangci-lint, against 1.9 minutes, 0.02 USD (12.00 USD as its own job, the one-minute floor) and 0.003 USD for vxlint. These are cents to tens of dollars per 1,000 PRs for three rules; the money scales with PR volume and with the rule set, which this equal-work pair does not measure.

The developer-wait row is arithmetic on the measured 1-file medians: 42,000 x 0.955 s = 11.1 hours against 42,000 x 0.031 s = 0.36 hours. It is time a developer waits for the hook, not money; no wage is assumed.

## vxtest: selection on etcd and prometheus

vxtest at the commit of this section, on full-history clones of etcd (`f872eb465`) and prometheus (`06170caae`), every workspace module (`go.work` use directories), Go 1.27.3, `GOPROXY=off`.

### Safety

What these rows show is 0 missed failures observed on the faults and commits below, not that none can be missed: whether a test's outcome depends on a change is undecidable in general (Rice's theorem), so vxtest over-approximates and lists its known unsafe cases with their fallback in [test/DIVERGENCES.md](../../test/DIVERGENCES.md#safety-claim). The selection shares below were measured before a non-Go change also selected the tested packages with no recorded run; with a recorded run (`vxtest` with its result cache, the default) they grow only by the packages whose recorded run read the changed file; without one a non-Go change selects every tested package. Not re-measured yet.

`mise run replay` (selection only; the oracle is a full `go test -short -count=1 -json` run recorded at each commit, or a full `go test -run ^$` run after one injected fault):

<!-- unbacked: fault and commit counts of mise run replay, not timings; re-run with that command -->
| Check | etcd | prometheus | Missed |
|---|---|---|---|
| `init` panic injected into one library file, every failing package selected | 6 faults, 2 to 59 failing packages | 4 faults, 1 to 10 failing packages | 0 |
| A change to `server/main.go` selects `tests/v3/e2e`, whose tests run the built `bin/etcd` | selected (22 of 185 packages) | n/a | 0 |
| Recorded commits: packages failing in the full run | 4 commits | 9 commits | 0 under the default policy |

Each recorded full run had exactly one failing package, the same on every commit of its repository (`server/v3/embed`, `cmd/prometheus`): a failure of the environment, not of the change. It is reported apart, as a baseline failure, and it is the only package a docs-only commit misses when `--ignore` drops the docs. The commit replay therefore shows little; the injected faults are the proof.

### How much it selects

Over the last 200 first-parent commits (selected packages over all packages of the workspace, test-less packages included):

<!-- unbacked: selection shares of mise run replay over 200 commits; re-run with that command -->
| Corpus | Policy | Mean | Median | p90 | Commits that run every package |
|---|---|---|---|---|---|
| etcd | default | 0.216 | 0.005 | 1.000 | 22 |
| etcd | `--outside all` | 0.699 | 1.000 | 1.000 | 129 |
| prometheus | default | 0.135 | 0.098 | 0.279 | 5 |
| prometheus | `--outside all` | 0.466 | 0.198 | 1.000 | 79 |

Under `--outside all`, a file outside every package forced a full run on 89 etcd commits (`CHANGELOG/` 59, `.github/` 44, `scripts/` 35, `Documentation/` 8) and 65 prometheus commits (`docs/` 52, `.github/` 21, `.agents/` 9), and a `go.mod`, `go.sum` or `go.work` change on 40 and 14. The default now selects a package for an outside file only when one of its tests opens that file by a literal path, and a `go.mod` diff that only moves `require` versions selects the packages of those modules and their dependents; the full runs left are module changes that are not pure bumps (a `go` or `toolchain` line, `replace`, `go.work`) and Go files with no package. The injected faults above stay 0 missed under the default; the recorded commits' only misses are the baseline failures, on a docs-only commit (etcd `c13fd851a6a3`) and a jsonnet-only one (prometheus `1ef2a2952c2f`).

Package counts over-promise. Weighted by each package's run time in the recorded full run, the selection is a larger share:

<!-- unbacked: per-commit shares from the recorded full runs; re-run with mise run replay -->
| Commit | Packages selected | Share of the run time selected |
|---|---|---|
| etcd 7294df1ec72f | 33 of 100 | 18.1 of 96.8 s (0.19) |
| etcd 8d2f46d8895e | 53 of 100 | 70.0 of 96.3 s (0.73) |
| prometheus 9aee60fd0d7f | 9 of 92 | 327.7 of 449.9 s (0.73) |
| prometheus b50814fd7d2d | 15 of 92 | 342.3 of 441.4 s (0.78) |
| prometheus df0d3cc5bde0 | 16 of 92 | 394.3 of 435.5 s (0.91) |
| prometheus 963274c60e35 | 27 of 92 | 395.2 of 430.6 s (0.92) |
| prometheus e298fe608727, a601c670cc21 | 34 of 92 | 398.9 of 431.1 s, 430.5 of 462.8 s (0.93) |

On prometheus the run time sits in a few packages (`tsdb`, `promql`, `scrape`, `cmd/prometheus`) that most changes reach, so selection saves little there; the lever on prometheus is inside those packages (per-test selection, sharding), not package selection. These times are the packages' own `Elapsed`; compile and link of the selected packages come on top.

### Test granularity (`--granularity test`)

`mise run replay` with the `replay` tag, `TestReplayInjectedFunctionFaults`: one body-level fault injected into one function of etcd (`f872eb465`), a full `go test -short -count=1 -json` run as the oracle, then the selection of `--granularity test` compared with it. A fault is missed when a test that fails in the oracle is not in the selection.

<!-- unbacked: typed by hand, no history record; re-measure with mise run bench -->
| Fault | Package mode: packages, failing (tests, packages) | Test mode: tests run | Missed |
|---|---|---|---|
| `lessor.Grant` | 53, 3 tests in 3 packages | 826 | 0 |
| `storeTxnCommon.rangeKeys` | 51, 2 tests in 4 packages | 1093 | 0 |
| `WAL.Reopen` | 63, none | 792 | 0 |
| `OpResponse.Put` | 79, none | 1229 | 0 |
| `writeFields` | 53, 1 test in 1 package | 1102 | 0 |
| `RaftCluster.Member` | 61, 5 tests in 5 packages | 1189 | 0 |
| `wrapTLS` | 82, 3 tests in 3 packages | 376 | 0 |
| `batchTx.Lock` | 60, 6 tests in 6 packages | 1162 | 0 |
| `fifo.Schedule` | 52, 3 tests in 7 packages | 899 | 0 |
| `fifo.Pending` | 52, none | 311 | 0 |

10 faults, 0 missed. On etcd commit `f60b69af` test granularity narrowed the selection from 34 to 9 packages. The default stays `package`. CPU seconds saved were not measured in this pass: the replay checks selection, not timing.

## vxtest vs go test and gotestsum (etcd, typical PR)

Full suite against the affected subset, n=3 per side. Session `vxtest-v1-2026-11-22` in `history.jsonl`. etcd at three real first-parent commits, labelled by what drives the cost (the packages the change reaches), not by diff size, every `go.work` module, `-short -count=1`; vxtest selects against the parent commit with `--no-cache` (selection only, the result cache off). `vxbench compare`, interleaved runs, cores 0-3, `GOMAXPROCS=4`, `MemoryMax=8G`, under the measurement lock, warm build cache shared by both sides, Go 1.27.3. Median (CPU seconds are user plus system of the whole process tree). With 3 runs per side the smallest possible Mann-Whitney p is 0.1, so no row is significant at 0.05; more runs follow.

<!-- table:vxtest-v1 -->
| Commit (change) | Tool | CPU s | Wall s | Peak RSS MB | CPU vs vxtest | Runs | Record |
|---|---|---|---|---|---|---|---|
| `5b75ac62cf04` (test-only change: 2 test files (+53 -20), 2 of 184 packages selected) | go test | 71.0 | 76.7 | 445 | 21.7x | 3 | `fcc20648cd` legacy |
| `5b75ac62cf04` (test-only change: 2 test files (+53 -20), 2 of 184 packages selected) | vxtest | 3.3 | 2.8 | 443 | 1.0x | 3 | `a748437cdc` legacy |
| `f60b69afdf11` (leaf CLI change pulled in by the e2e framework: 34 of 185 packages selected) | go test | 71.4 | 53.7 | 442 | 2.6x | 3 | `6091096dea` legacy |
| `f60b69afdf11` (leaf CLI change pulled in by the e2e framework: 34 of 185 packages selected) | vxtest | 27.6 | 10.8 | 443 | 1.0x | 3 | `3fcbb3f253` legacy |
| `f60b69afdf11` (leaf CLI change pulled in by the e2e framework: 34 of 185 packages selected) | gotestsum | 70.2 | 39.3 | 442 | 2.5x | 3 | `dff010c4ed` legacy |
| `f60b69afdf11` (leaf CLI change pulled in by the e2e framework: 34 of 185 packages selected) | vxtest | 28.5 | 9.4 | 442 | 1.0x | 3 | `a75807af40` legacy |
| `7294df1ec72f` (server storage change: 45 of 183 packages selected) | go test | 67.6 | 48.5 | 442 | 1.9x | 3 | `e7f1049824` legacy |
| `7294df1ec72f` (server storage change: 45 of 183 packages selected) | vxtest | 36.1 | 14.6 | 443 | 1.0x | 3 | `0de3c6715c` legacy |

Generated by `vxbench results` from `history.jsonl`. `legacy`: recorded before the reproduction fields (no scenario, raw samples or pins), on the re-measure list.
<!-- /table -->

The comparison is the full suite against the affected subset with a proven-equal outcome. For each commit, the full suite ran at the commit and at its parent and vxtest ran at the commit, all with `-short -count=1 -json` (cores 12-15, outside the lock, timings not used):

<!-- unbacked: test-by-test equality counts of the full runs, not timings; re-run with the equality procedure of methodology.md -->
| Commit | Packages vxtest ran | Packages it skipped | Tests compared in the run packages | Mismatches against the full run (tests / packages) | Tests compared in the skipped packages, parent against commit | Mismatches (tests / packages) | Skipped packages failing at parent and commit | Exit go test / vxtest |
|---|---|---|---|---|---|---|---|---|
| `5b75ac62cf04` (test-only change: 2 test files (+53 -20), 2 of 184 packages selected) | 2 | 182 | 280 | 0 / 0 | 2,789 | 0 / 0 | 1 | 1 / 0 |
| `f60b69afdf11` (leaf CLI change pulled in by the e2e framework: 1 line deleted in `etcdctl/ctlv3/command`, 34 of 185 packages selected (`tests/framework` imports it)) | 34 | 151 | 1,077 | 0 / 0 | 2,001 | 0 / 0 | 1 | 1 / 0 |
| `7294df1ec72f` (server storage change: `server/storage/quota.go` and its test (+86 -4), 45 of 183 packages selected) | 45 | 138 | 1,394 | 0 / 0 | 1,675 | 0 / 0 | 0 | 1 / 1 |

Every test vxtest ran had the full run's result, and every skipped package had the same results before and after the change, so nothing skipped could have changed. The exit codes differ on the small and medium commits for one reason: `server/v3/embed` fails on this machine at the parent and at the commit (a baseline failure of the environment, not of the change); vxtest skips it there and exits 0, and runs it on the large commit, where it fails in both. Not yet measured: prometheus, the no-change rerun with the result cache, a fresh CI runner, `--vet off`.

### Where the CPU goes (etcd, preliminary)

The same three commits traced with `--trace` (one run each, cores 12-15 outside the lock, a warm build cache primed by `go test -run ^$`, `-short -count=1`). go test is `vxtest --all --no-cache`, which runs `go test` with `-debug-actiongraph`; for it, test execution and the go command's own work are one number. CPU seconds:

<!-- unbacked: one traced run per cell outside the lock, no history record; re-measure -->
| Commit | Tool | Total | Link (binaries) | Compile | Vet | Test execution (+ go) | Selection |
|---|---|---|---|---|---|---|---|
| test-only change | go test | 75.1 | 59.9 (99) | 0.0 | 0.0 | 14.7 | 0.5 |
| | vxtest | 3.7 | 1.9 (2) | 0.0 | 0.0 | 1.0 | 0.8 |
| leaf CLI change | go test | 73.3 | 57.9 (100) | 0.0 | 0.0 | 14.9 | 0.5 |
| | vxtest | 28.7 | 25.4 (25) | 0.0 | 0.0 | 2.5 | 0.8 |
| server storage change | go test | 87.2 | 62.5 (100) | 0.0 | 0.0 | 24.0 | 0.7 |
| | vxtest | 40.6 | 33.1 (33) | 0.0 | 1.1 | 5.4 | 0.9 |

With a warm build cache, linking test binaries is 70 to 80% of the CPU of both tools: go never caches a linked test binary, and `-count=1` relinks every one. vxtest's gain is fewer links, one per selected package with tests; on the leaf CLI change the 25 binaries it links run mostly skipped tests under `-short`, so link time dominates the selection too. The result cache removes the link on a hit (source keys, no build).

### Links without debug information (etcd, preliminary)

`go test` links every binary it runs with `-s -w` (`cmd/go/internal/test/test.go`, `OmitDebug` unless `-c` or a profile flag); vxtest builds with `go test -c`, which keeps DWARF and the symbol table, so each of its links cost more than go test's (about 1.0 against 0.6 CPU s per binary in the table above). vxtest now passes `-ldflags=-s -w` (appended to an `-ldflags` in `GOFLAGS`). `go test -c` of five etcd server test binaries (`etcdserver`, `storage/mvcc`, `storage/backend`, `embed`, `etcdserver/api/v3rpc`) at `f872eb4`, warm build cache, heavy lock, one CPU on a loaded machine, two alternating runs each, `perf stat` counting the go command and its children:

<!-- unbacked: preliminary runs typed by hand, no history record; re-measure with mise run bench -->
| Link | Instructions | CPU s | Binaries |
|---|---|---|---|
| with DWARF (before) | 33.1e9, 33.2e9 | 4.99, 5.08 | 142.5 MB |
| `-s -w` (after) | 19.5e9, 19.1e9 | 3.41, 3.06 | 97.7 MB |

42% fewer instructions and about 36% less CPU per link, 31% less disk for the binaries kept in the cache folder. Output is unchanged: `TestStrippedBinariesPrintWhatGoTestPrints` compares vxtest's `-json` events with go test's (a `runtime.Caller` line, a failing subtest, a nil-map panic trace), with and without `-race`.

### Rerun with other test flags (etcd, preliminary)

Kept linked binaries are keyed by their link inputs (toolchain, platform, build flags and sources), no longer by the test flags, and every package that runs keeps its binary. etcd `client/pkg` at `f872eb4` (8 packages with tests), `vxtest --all --cache C -- -short`, then the same with `-- -short -run Test`, heavy lock, one CPU on a loaded machine, one run each, `perf stat` over vxtest and its children:

<!-- unbacked: preliminary runs typed by hand, no history record; re-measure with mise run bench -->
| vxtest | Instructions | CPU s | Links | Kept binaries |
|---|---|---|---|---|
| before | 19.7e9 | 3.74 | 8 run | 14 MB (uncached packages only) |
| after | 2.1e9 | 0.45 | 0 run, 8 reused | 69 MB (every package, before `-s -w`) |

The same reuse holds after a changed testdata file or environment variable a test read, and under `-count=1`: the tests run again, the link does not. The cost is disk, one binary per tested package.

### No-change rerun (etcd, preliminary)

etcd at `f60b69afdf11`, every `go.work` module, `vxtest --all --cache` then the same command again with nothing changed, `-short`, cores 12-15 outside the lock, `GOMAXPROCS=4`, warm build cache; one warm-up run, then n=3. The before run, one traced run of session `vxtest-rerun-2026-11-22` (after: the linked test binary is kept for each package whose result is not cached):

<!-- table:vxtest-rerun -->
| Corpus | Commit | CPU s | Wall s | Runs | Phases | Record |
|---|---|---|---|---|---|---|
| etcd | f60b69afdf11 | 9.2 | 29.9 | 1 | vxtest --all --cache, no-change rerun before kept test binaries, -short, cores 12-15 outside the lock, GOMAXPROCS=4; phases: compile 0.00 s CPU (642 actions, 642 cached), go 0.86 s CPU (1 actions, 0 cached), link 6.94 s CPU (5 actions, 0 cached), select 0.58 s CPU (1 actions, 0 cached), test 0.40 s CPU (100 actions, 95 cached), vet 0.00 s CPU (632 actions, 632 cached) | `e93f416828` legacy |

Generated by `vxbench results` from `history.jsonl`. `legacy`: recorded before the reproduction fields (no scenario, raw samples or pins), on the re-measure list.
<!-- /table -->

The five packages that rerun are two that fail on this machine at every commit (`pkg/v3/expect`, `server/v3/embed`) and three whose `TestMain` never calls `m.Run` under `-short`, so they write no test log (`tests/v3/common`, `tests/integration/clientv3/concurrency`, `tests/integration/clientv3/examples`). go test does not cache them either (no test log, no inputs to key on), so their results still run; only their link is saved. The kept binaries take 142 MB for these five. go test's own rerun on the same tree took 6.2 to 7.3 CPU s in session `vxtest-prelim-2026-11-22` (its `etcd-rerun` rows below, against a vxtest binary of that time). The after runs of vxtest (1.1, 1.2 and 1.2 CPU s) have no raw record and are on the re-measure list; the locked comparison of both is pending.

<!-- table:vxtest-prelim -->
| Scenario | go test CPU s, each run | vxtest CPU s, each run | go test CPU s | vxtest CPU s | go test wall s | vxtest wall s | Runs | Record |
|---|---|---|---|---|---|---|---|---|
| etcd-rerun |  |  | 8.3 | 119.6 | 25.4 | 330.4 | 3 | `c1753f2854` / `919bfb8a08` legacy |
| etcd-rerun |  | 107.3-114.9 | 8.3 | 108.3 | 25.4 | 264.8 | 3 | `25389e58a9` / `919bfb8a08` legacy |
| etcd-vet | 68.2-69.1 | 70.1-72.7 | 68.9 | 70.7 | 115.4 | 126.0 | 3 | `d77161186a` / `3422e84e81` legacy |
| etcd-fresh | 269.4-301.4 | 62.2-64.0 | 293.4 | 63.3 | 638.1 | 168.8 | 3 | `e12e71a58d` / `1491d4444b` legacy |
| etcd-rerun |  | 8.9-117.4 | 8.3 | 23.7 | 25.4 | 36.7 | 3 | `87c2039709` / `919bfb8a08` legacy |

Generated by `vxbench results` from `history.jsonl`. `legacy`: recorded before the reproduction fields (no scenario, raw samples or pins), on the re-measure list.
<!-- /table -->

### Cost of the safety rules (Rice audit, etcd, preliminary)

vxc main before the audit fixes (`9f847f0`) against the fixes of a separate change, the same etcd commits, in a run whose `history.jsonl` was not committed. Each row names the rule that causes the difference ([safety](../site/content/docs/guide/test-runner/safety.mdx)).

<!-- unbacked: the run vxtest-rice-2026-11-22 left no history record in the repository; re-measure with vxbench compare -->
| Measure | Before | After | Rule |
|---|---|---|---|
| Selected share over the last 200 first-parent commits, no recorded run (empty cache): mean / median / p90 / commits that run everything | 0.216 / 0.005 / 1.000 / 22 | 0.519 / 0.546 / 1.000 / 22 | a non-Go change selects every tested package with no record |
| The same with docs ignored (`*.md`, `Documentation/**`, `.github/**`, `CHANGELOG/**`) | 0.215 / 0.005 / 1.000 / 22 | 0.340 / 0.261 / 1.000 / 22 | same rule, on the other non-Go files |
| `5b75ac62cf04` test-only change, `--no-cache -short -count=1`, CPU s (median of 3) | 3.18, 2 packages | 3.17, 2 packages | none |
| `f60b69afdf11` leaf CLI change | 26.6, 34 packages (wall 8.2 s) | 25.3, 38 packages (wall 12.0 s) | exec helpers inside a `main`'s closure (+4 packages) |
| `7294df1ec72f` server storage change | 31.7, 45 packages (wall 12.4 s) | 32.4, 52 packages (wall 14.7 s) | the same (+7 packages) |
| `f60b69afdf11` no-change rerun with the result cache, CPU s | 0.97, 95 of 100 cached | 3.53, 73 cached | binaries whose packages import `os/exec` never answer from the cache (22 packages rerun) |

3 runs per side, `vxbench compare`, interleaved, 4 threads under the measurement wrapper, warm build cache; with 3 runs the smallest Mann-Whitney p is 0.1. Prometheus is missing: its replay clone is partial (`blob:none`) and the replay could not fetch the blobs. With a recorded run (the default cache, or a remote cache shared with `main`) the first two rows fall back to the recorded readers. The `go.mod` in the result key costs one miss per package on a commit that changes a `go.mod`, not measured.

Test granularity after the audit's test-level fixes, vxc main `f5d5694`, `-granularity package` against `-granularity test` on the same commits and flags:

<!-- unbacked: the run vxtest-granularity-2026-11-22 left no history record in the repository; re-measure with vxbench compare -->
| Commit | Package level, CPU s / wall s | Test level, CPU s / wall s | What test level did |
|---|---|---|---|
| `5b75ac62cf04` test-only | 3.1 / 1.8 | 7.7 / 6.0 | 3 declarations changed; 1 package whole, 1 compile only, 0 tests narrowed |
| `f60b69afdf11` leaf CLI | 29.1 / 13.4 | 34.1 / 16.3 | 871 tests in 26 packages, 16 whole, 11 compile only |
| `7294df1ec72f` server storage | 32.9 / 15.0 | 37.8 / 18.7 | 994 tests in 35 packages, 16 whole, 17 compile only |

On these commits test level costs 15 to 148% more CPU than package level: the repository-wide type check of the analysis, and compile-only packages now linked and vetted (`go test -run '^()$'`) instead of `go build`, outweigh the tests it skips under `-short`. The default stays `package`.

Narrower rules that keep the same safety, not built yet: spawners and exec consumers by call graph (a test that reaches `exec.Cmd.Start`, `Run`, `Output` or `os.StartProcess`) instead of by import; the test log of a spawned Go binary merged into its parent's record; records primed by a full run on `main`.

### Injected faults on tsuru (missed-failure check)

`init` panics injected into six library files of tsuru (`28b7842cf`), each compared with a full `go test -count=1 -run ^$ ./...`: vxtest left out `volume` (two faults) and `provision/kubernetes` (one) although they failed. Neither imports the faulted package, and both fail on the clean tree with no fault (two runs, each after a 30 s timeout: `TestMain` needs MongoDB at `127.0.0.1:27017`). They are failures of the environment, not misses: no fault reaches them, so none is observable through them.

## TypeScript linters, for reference

The same procedure applied to the TypeScript tools, on a private React application of 2,562 files and 240,137 lines. A ratio is given only where both tools reported the same findings.

<!-- unbacked: a private application, raw files not publishable; numbers kept for reference only -->
| Equal work | Slower tool | Faster tool | Speedup |
|---|---|---|---|
| 11 built-in rules, 1,557 findings in both (same file and line) | ESLint 9.39.5: 15.28 s (13.83), 639 MB | oxlint 1.94.0: 0.126 s (0.114), 97 MB | 121x |
| 26 custom JavaScript rules, the same code in both hosts, 36 findings in both | ESLint: 14.06 s (12.82), 531 MB | oxlint `jsPlugins`: 1.44 s (1.37), 193 MB | 9.8x |
| Type check, the same errors | TypeScript 6.0.3 `tsc`: 44.17 s, 2,066 MB | TypeScript 7.0.2 `tsc`: 7.17 s, 1,976 MB | 6.2x |

Other rows, different rule sets, not comparable to each other:

<!-- unbacked: a private application, raw files not publishable; numbers kept for reference only -->
| Command | Wall | Peak RSS |
|---|---|---|
| ESLint, the application's full configuration | 55.97 s | 886 MB |
| the same with `--concurrency=4` | 37.70 s | 2,916 MB |
| the same with `--cache`, cold then warm | 63.86 s, then 0.786 s | 224 MB warm |
| oxlint, default rules | 0.159 s | 98 MB |
| oxlint `--type-aware` | 3.13 s | 1,213 MB (largest process only) |
| Biome 2.6.8, default rules | 1.18 s | 327 MB |
| `tsgo` 7.0.0-dev.20260707.2 | 8.15 s | 1,885 MB |

Notes:

- `react-hooks/exhaustive-deps` reported 106 findings in ESLint and 114 in oxlint, so it is not in the equal-rule set.
- Columns differ on 43 of the 1,557 built-in findings, all on lines with non-ASCII characters: the two tools count columns in different units.
- The full-configuration ESLint row varied between sessions: a second clean session measured 65.3 s (59.8 s minimum). One run of the first session overlapped other work and is excluded.

## Lint result cache

vxlint's result cache against `-no-cache` on the five corpora: the overhead of a cold cache, a no-change rerun and a one-file edit. Sessions `lint-cache-2026-11-22` and `lint-cache-main-2026-11-22`, imported from the raw files of that run; `vxbench compare`, A is `-no-cache`, B the cache. The `env` tool name is the wrapper the B command ran through.

<!-- table:lint-cache -->
| Session | What | Corpus | Commit | Findings | no cache s | no cache min s | cache s | cache min s | Ratio | 95% CI | p | no cache CPU s | cache CPU s | no cache RSS MB | cache RSS MB | Runs | Record |
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|
| lint-cache-2026-11-22 | cold result cache overhead: B starts fro | prometheus | 06170caae |  | 0.149 | 0.133 | 0.471 | 0.187 | 0.3x | [0.2, 0.6] | < 0.001 | 0.30 | 0.44 | 77 | 126 | 20 | `c6187a650e` / `52574f632b` legacy |
| lint-cache-2026-11-22 | no-change rerun: A -no-cache, B warm res | hugo | 68434dd |  | 0.106 | 0.080 | 0.084 | 0.045 | 1.3x | [1.1, 1.6] | 0.004 | 0.16 | 0.03 | 41 | 28 | 20 | `abada85012` / `8c883119b0` legacy |
| lint-cache-main-2026-11-22 | no-change rerun: A -no-cache, B warm res | cobra | adbc881 |  | 1.428 | 0.079 | 1.516 | 0.059 | 0.9x | [0.6, 1.6] | 0.820 | 0.03 | 0.01 | 25 | 18 | 20 | `66ad25421b` / `7c4b065b80` legacy |
| lint-cache-main-2026-11-22 | one-file-edit rerun: command.go gets a n | cobra | adbc881 |  | 0.100 | 0.031 | 0.102 | 0.037 | 1.0x | [0.6, 2.1] | 0.947 | 0.03 | 0.02 | 25 | 18 | 20 | `9563512339` / `fc003c41a2` legacy |
| lint-cache-2026-11-22 | one-file-edit rerun: hugolib/site.go get | hugo | 68434dd |  | 0.091 | 0.075 | 0.066 | 0.043 | 1.4x | [1.1, 1.6] | < 0.001 | 0.16 | 0.04 | 41 | 31 | 20 | `8e4f0a806e` / `9c4574bf8e` legacy |
| lint-cache-2026-11-22 | cold result cache overhead: B starts fro | hugo | 68434dd |  | 0.079 | 0.070 | 0.127 | 0.116 | 0.6x | [0.6, 0.7] | < 0.001 | 0.16 | 0.27 | 41 | 91 | 20 | `7e54ebe5ff` / `7d571c47fc` legacy |
| lint-cache-main-2026-11-22 | cold result cache overhead: B starts fro | cobra | adbc881 |  | 0.048 | 0.031 | 0.062 | 0.043 | 0.8x | [0.6, 0.9] | 0.011 | 0.02 | 0.05 | 25 | 48 | 20 | `1f3e66b2b5` / `17713d665d` legacy |
| lint-cache-main-2026-11-22 | no-change rerun: A -no-cache, B warm res | etcd | f872eb4 |  | 0.041 | 0.029 | 0.043 | 0.028 | 1.0x | [0.8, 1.3] | 0.968 | 0.02 | 0.01 | 18 | 17 | 20 | `e73a3ba29c` / `5956c6267e` legacy |
| lint-cache-2026-11-22 | no-change rerun: A -no-cache, B warm res | kubernetes | 43cbb94ee84 |  | 0.492 | 0.477 | 0.187 | 0.179 | 2.6x | [2.6, 2.7] | < 0.001 | 1.41 | 0.20 | 270 | 132 | 20 | `0981e59dc2` / `d276a7f9ad` legacy |
| lint-cache-2026-11-22 | one-file-edit rerun: pkg/kubelet/kubelet | kubernetes | 43cbb94ee84 |  | 0.483 | 0.457 | 0.205 | 0.196 | 2.3x | [2.3, 2.4] | < 0.001 | 1.39 | 0.22 | 269 | 148 | 20 | `ae49b8bd3d` / `dca2c1b261` legacy |
| lint-cache-main-2026-11-22 | one-file-edit rerun: tools/etcd-dump-log | etcd | f872eb4 |  | 0.023 | 0.013 | 0.021 | 0.013 | 1.1x | [0.9, 1.2] | 0.512 | 0.01 | 0.01 | 18 | 16 | 20 | `d57ebbc60e` / `5e02b7f816` legacy |
| lint-cache-main-2026-11-22 | cold result cache overhead: B starts fro | etcd | f872eb4 |  | 0.098 | 0.046 | 0.152 | 0.065 | 0.6x | [0.4, 1.2] | 0.134 | 0.02 | 0.04 | 18 | 40 | 20 | `34f9168073` / `91cfa56d00` legacy |
| lint-cache-2026-11-22 | cold result cache overhead: B starts fro | kubernetes | 43cbb94ee84 |  | 0.520 | 0.501 | 0.780 | 0.698 | 0.7x | [0.6, 0.7] | < 0.001 | 1.42 | 2.01 | 273 | 324 | 20 | `d3daf4deed` / `e8d79e5bdb` legacy |
| lint-cache-2026-11-22 | no-change rerun: A -no-cache, B warm res | cobra | adbc881 |  | 0.093 | 0.066 | 0.052 | 0.041 | 1.8x | [1.6, 2.1] |  | 0.05 | 0.02 | 13 | 11 | 20 | `9c2b8c6695` / `65578adb90` legacy |
| lint-cache-2026-11-22 | one-file-edit rerun: command.go gets a n | cobra | adbc881 |  | 0.051 | 0.035 | 0.040 | 0.031 | 1.3x | [1.1, 1.4] |  | 0.05 | 0.02 | 15 | 13 | 20 | `7dd4e2c953` / `f04215bab1` legacy |

Generated by `vxbench results` from `history.jsonl`. `legacy`: recorded before the reproduction fields (no scenario, raw samples or pins), on the re-measure list.
<!-- /table -->

## Same-work cases

The five cases of [methodology.md](methodology.md), session `cases-2026-11-22`, imported from the raw files of that run with each run's samples; case 1 is the golangci-equal rule set, case 2 revive `exported`, the others as the case note says.

<!-- table:cases -->
| Case | Mode | Peer | Corpus | Commit | Findings | peer s | peer min s | vxlint s | vxlint min s | Ratio | 95% CI | p | peer CPU s | vxlint CPU s | peer RSS MB | vxlint RSS MB | Runs | Record |
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|
| case 1 | warm | golangci-lint | cobra | adbc881 | 3 | 0.378 | 0.350 | 0.035 | 0.023 | 10.9x | [9.8, 12.3] | < 0.001 | 0.66 | 0.03 | 116 | 12 | 20 | `359dbf6111` / `c01903498a` legacy |
| case 2 | warm | revive | cobra | adbc881 | 3 | 0.053 | 0.046 | 0.036 | 0.029 | 1.5x | [1.4, 1.7] | < 0.001 | 0.05 | 0.03 | 19 | 12 | 20 | `e8453092ff` / `84126d051c` legacy |
| case 2 | warm | golangci-lint | cobra | adbc881 | 3 | 0.241 | 0.200 | 0.034 | 0.026 | 7.1x | [5.2, 8.0] | < 0.001 | 0.32 | 0.03 | 81 | 12 | 20 | `a378fdc392` / `ed75479f21` legacy |
| case 1 | warm | golangci-lint | etcd | f872eb4 | 44 | 0.603 | 0.558 | 0.060 | 0.033 | 10.1x | [7.3, 13.0] | < 0.001 | 1.41 | 0.02 | 219 | 12 | 20 | `d27262c1e5` / `69dbc3b49a` legacy |
| case 1 | warm | forbidigo | etcd | f872eb4 | 98 | 1.854 | 1.732 | 0.056 | 0.028 | 33.3x | [28.4, 42.3] | < 0.001 | 5.72 | 0.02 | 1009 | 12 | 20 | `0e80d66fe2` / `e975b00293` legacy |
| case 2 | warm | revive | etcd | f872eb4 | 1 | 0.197 | 0.187 | 0.031 | 0.026 | 6.4x | [6.1, 6.8] | < 0.001 | 0.20 | 0.02 | 18 | 12 | 20 | `946b41f889` / `992b4999c9` legacy |
| case 2 | warm | golangci-lint | etcd | f872eb4 | 1 | 0.331 | 0.310 | 0.041 | 0.031 | 8.2x | [6.6, 9.3] | < 0.001 | 0.62 | 0.02 | 75 | 13 | 20 | `aed05aa3c0` / `62fac1ea1d` legacy |
| case 1 | warm | golangci-lint | prometheus | 06170caae | 82 | 3.062 | 2.921 | 0.122 | 0.094 | 25.1x | [19.9, 29.2] | < 0.001 | 9.03 | 0.22 | 1110 | 44 | 20 | `6cdf2eb164` / `692b2c3442` legacy |
| case 1 | warm | forbidigo | prometheus | 06170caae | 117 | 8.047 | 7.490 | 0.123 | 0.104 | 65.3x | [61.8, 71.3] | < 0.001 | 26.19 | 0.23 | 4705 | 42 | 20 | `4f978d3d80` / `a9f2f9021c` legacy |
| case 2 | warm | revive | prometheus | 06170caae | 626 | 0.306 | 0.277 | 0.145 | 0.122 | 2.1x | [1.9, 2.2] | < 0.001 | 0.69 | 0.25 | 138 | 54 | 20 | `a5c67810aa` / `a6fa8a2bdd` legacy |
| case 2 | warm | golangci-lint | prometheus | 06170caae | 626 | 1.212 | 1.137 | 0.125 | 0.108 | 9.7x | [8.3, 10.4] | < 0.001 | 3.12 | 0.23 | 195 | 55 | 20 | `0b8bd2bf17` / `b758dbf57b` legacy |
| case 1 | warm | golangci-lint | hugo | 68434dd | 161 | 2.865 | 2.796 | 0.063 | 0.055 | 45.5x | [43.8, 47.4] | < 0.001 | 8.26 | 0.13 | 1961 | 23 | 20 | `b9d70556a6` / `97a74e7bd5` legacy |
| case 1 | warm | forbidigo | hugo | 68434dd | 86 | 2.984 | 2.912 | 0.061 | 0.054 | 49.0x | [45.2, 50.3] | < 0.001 | 8.59 | 0.13 | 1664 | 23 | 20 | `2c3a7d23c1` / `0443995508` legacy |
| case 2 | warm | revive | hugo | 68434dd | 1,086 | 0.221 | 0.209 | 0.068 | 0.058 | 3.3x | [3.1, 3.4] | < 0.001 | 0.43 | 0.12 | 82 | 28 | 20 | `af154e27e9` / `33dfa18f52` legacy |
| case 2 | warm | golangci-lint | hugo | 68434dd | 1,086 | 0.792 | 0.764 | 0.072 | 0.064 | 11.0x | [10.7, 11.6] | < 0.001 | 1.89 | 0.12 | 143 | 28 | 20 | `3d0304985d` / `eb4c130862` legacy |
| case 1 | warm | golangci-lint | kubernetes | 43cbb94ee84 | 838 | 11.250 | 10.172 | 0.336 | 0.300 | 33.5x | [32.7, 34.7] | < 0.001 | 35.71 | 1.06 | 3883 | 141 | 20 | `288b0e275e` / `c88d0885b0` legacy |
| case 1 | warm | forbidigo | kubernetes | 43cbb94ee84 | 899 | 10.373 | 10.118 | 0.362 | 0.331 | 28.6x | [26.7, 30.2] | < 0.001 | 27.06 | 1.10 | 4815 | 145 | 20 | `a699c5cf03` / `3fbcf63383` legacy |

Generated by `vxbench results` from `history.jsonl`. `legacy`: recorded before the reproduction fields (no scenario, raw samples or pins), on the re-measure list.
<!-- /table -->

## Re-measure list

<!-- table:remeasure -->
| Section | What has no record |
|---|---|
| Go: the same rule, the same findings | parse-only probe and tree-sitter times have no history record; re-measure |
| Go: the same rule, the same findings | other linters with different rule sets have no history record; re-measure |
| vxlint performance round 1 | lever times of round 1 have no history record (raw files of the research harness); re-measure |
| vxlint performance round 2 | the A/B script medians of round 2 have no history record; the suite medians are in the round 1 table above |
| vxlint performance round 2 | lever times of round 2 have no history record; re-measure |
| vxlint performance round 3: the oxlint steal list | round 3 lever times typed by hand, no history record; re-measure with mise run bench |
| vxlint typed tier: engine levers (preliminary) | typed-tier lever numbers from an in-process driver and measure.py, no history record; re-measure with mise run bench |
| vxlint typed tier: engine levers (preliminary) | typed-tier peer rows from measure.py on cobra, no history record; re-measure with mise run bench |
| vxfmt paired re-measure (kubernetes, main 9f847f0) | paired runs on an explicit file list outside vxbench scenario, no history.jsonl record |
| vxfmt token check (kubernetes) | perf stat runs typed by hand, no history record; re-measure with mise run bench |
| vxfmt token check (kubernetes) | perf stat runs typed by hand, no history record; re-measure with mise run bench |
| Phase breakdown | pprof profiles were not kept; re-measure with a profile switch |
| Parsers on the same files | parser instruction counts of a test binary have no history record; re-measure |
| Fixed point of gofumpt | the fixed-point counts come from a separate change and the gofumpt row of the instructions table, without a record; re-measure |
| Measured | the gofmt, goimports and go test incumbent timings of the same edits have no history record; re-measure |
| Derived from the measured rows | derived by bench/usecases/summarize.mjs into data.json usecases, partly from PR-CI rows that have no history record |
| Projections | projections of bench/usecases/summarize.mjs from the measured rows and the PR-CI rows without a history record |
| Projections | projections of bench/usecases/summarize.mjs; arithmetic on the measured 1-file medians |
| Safety | fault and commit counts of mise run replay, not timings; re-run with that command |
| How much it selects | selection shares of mise run replay over 200 commits; re-run with that command |
| How much it selects | per-commit shares from the recorded full runs; re-run with mise run replay |
| Test granularity (`--granularity test`) | typed by hand, no history record; re-measure with mise run bench |
| vxtest vs go test and gotestsum (etcd, typical PR) | test-by-test equality counts of the full runs, not timings; re-run with the equality procedure of methodology.md |
| Where the CPU goes (etcd, preliminary) | one traced run per cell outside the lock, no history record; re-measure |
| Links without debug information (etcd, preliminary) | preliminary runs typed by hand, no history record; re-measure with mise run bench |
| Rerun with other test flags (etcd, preliminary) | preliminary runs typed by hand, no history record; re-measure with mise run bench |
| Cost of the safety rules (Rice audit, etcd, preliminary) | the run vxtest-rice-2026-11-22 left no history record in the repository; re-measure with vxbench compare |
| Cost of the safety rules (Rice audit, etcd, preliminary) | the run vxtest-granularity-2026-11-22 left no history record in the repository; re-measure with vxbench compare |
| TypeScript linters, for reference | a private application, raw files not publishable; numbers kept for reference only |
| TypeScript linters, for reference | a private application, raw files not publishable; numbers kept for reference only |
| Scanner SIMD kernels (2026-11-22) | go test -bench and perf stat of a pull request, no history.jsonl record |

| Session | Legacy records (no scenario, raw samples or pins) |
|---|---|
| `v0.1.0` | 7 |
| `perf-round-1-base` | 2 |
| `perf-round-1-final` | 2 |
| `perf-round-2-base` | 2 |
| `perf-round-2-final` | 2 |
| `verify-2026-11-22` | 15 |
| `stats-demo` | 1 |
| `shallow-pass-2026-11-22` | 4 |
| `golangci-equal-2026-11-22` | 12 |
| `kit-load-2026-11-22` | 30 |
| `vxc-parser-phase1-2026-11-22` | 8 |
| `vxc-parser-wire-2026-11-22` | 10 |
| `vxfmt-v1-2026-11-22` | 131 |
| `preliminary-2026-11-22` | 44 |
| `vxtest-v1-2026-11-22` | 10 |
| `usecases-2026-11-22` | 4 |
| `usecases-2026-11-22-k8s` | 6 |
| `cases-2026-11-22` | 34 |
| `lint-cache-2026-11-22` | 18 |
| `lint-cache-main-2026-11-22` | 12 |
| `vxtest-prelim-2026-11-22` | 10 |
| `gvtest-p2-etcd` | 3 |
| `gvfmt-cobra` | 18 |
| `gvfmt-etcd` | 18 |
| `gvfmt-prometheus` | 18 |
| `gvfmt-hugo` | 18 |
| `gvfmt-kubernetes` | 13 |
| `gvfmt-kubernetes-slow` | 5 |
| `gvfmt-noop` | 1 |
| `vxfmt-breakdown-2026-11-22` | 45 |
| `vxtest-rerun-2026-11-22` | 1 |
| `pre-rename-names` | 1 |

| Invalid record | Session | Tool | Corpus | Mode | Why |
|---|---|---|---|---|---|
| `dd6e6d6d4f` | `usecases-2026-11-22-k8s` | golangci-lint | kubernetes | warm | not equal work: bench/usecases/uc3-full-run.sh ran vxlint without -no-cache (VX_NOCACHE unset), so its result cache stayed on and was never cleared, while golangci-lint's caches were reset before every run; the ratio is not publishable. Re-measure as two scenarios: vxlint -no-cache against golangci-lint with its result cache cleaned, and both tools cached |
| `f313cdec43` | `usecases-2026-11-22-k8s` | vxlint | kubernetes | warm | not equal work: bench/usecases/uc3-full-run.sh ran vxlint without -no-cache (VX_NOCACHE unset), so its result cache stayed on and was never cleared, while golangci-lint's caches were reset before every run; the ratio is not publishable. Re-measure as two scenarios: vxlint -no-cache against golangci-lint with its result cache cleaned, and both tools cached |
| `11d1e4b58b` | `usecases-2026-11-22-k8s` | golangci-lint | kubernetes | cold | not equal work: bench/usecases/uc3-full-run.sh ran vxlint without -no-cache (VX_NOCACHE unset), so its result cache stayed on and was never cleared, while golangci-lint's caches were reset before every run; the ratio is not publishable. Re-measure as two scenarios: vxlint -no-cache against golangci-lint with its result cache cleaned, and both tools cached |
| `475dec2a4a` | `usecases-2026-11-22-k8s` | vxlint | kubernetes | cold | not equal work: bench/usecases/uc3-full-run.sh ran vxlint without -no-cache (VX_NOCACHE unset), so its result cache stayed on and was never cleared, while golangci-lint's caches were reset before every run; the ratio is not publishable. Re-measure as two scenarios: vxlint -no-cache against golangci-lint with its result cache cleaned, and both tools cached |

Generated by `vxbench results`: every table marked unbacked in this file, every legacy record and every record a correction marks invalid (left out of every table). Each is measured again with `mise run bench -- <scenario-id>` before it is cited as a result.
<!-- /table -->

## Scanner SIMD kernels (2026-11-22)

Two SSE2 kernels in Plan 9 assembly for amd64, with pure-Go fallbacks elsewhere: newline masks for the line table (`scan.Lines`), and the next stop byte for strings, line comments and raw strings. Prometheus, `perf stat` instruction deltas over three repeats, benchstat n=10, cores 4-7:

<!-- unbacked: go test -bench and perf stat of a pull request, no history.jsonl record -->
| Path | Instructions before → after | Time |
|---|---|---|
| Scanner (`BenchmarkScanCustom`) | 387.3M → 373.1M (-3.7%) | 50.83 ms → 49.72 ms, not significant (p=0.165) |
| Parse (`BenchmarkRecognize/recognize=false`) | 622.4M → 590.9M (-5.1%) | 87.06 ms → 82.15 ms (-5.65%, p=0.000) |
| `scan.Lines` | 31.9M → 12.8M | 2.61 GiB/s → 4.28 GiB/s |

SWAR as the amd64 kernel (+1.0%) and `simd/archsimd` behind `GOEXPERIMENT=simd` (-5.3%, but never built for `go install` users) were measured and dropped; the tactics table holds each one.
