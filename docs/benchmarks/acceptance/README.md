# Acceptance benchmark runs on the site

`accept/results/` is the source of every acceptance run: `summary.json`, `runs.json`, `report.md` and, for the vxtest bench, `results.json`, each described by a schema in `accept/schema/`. This directory holds only the three files the benchmark page and the site read for one run, `bench-report.md`, `bench-summary.json` (`vxaccept-bench/summary/2`) and `parity.json`. They are the output of the same acceptance workflow and are not edited by hand; a number here is quoted from the run named in `bench-report.md`.

| Run here | Source of the same run | Parity and findings |
|---|---|---|
| `2026-12-08` | `accept/results/2026-12-08-gha` | `accept/results/2026-12-08-gha/report.md` |
| `2026-12-15` | `accept/results/2026-12-15-gha` (parity); benchmark run 49440173350, first wave only | `accept/results/2026-12-15-gha/report.md` |

A new run is committed to `accept/results/<date>/` first. Copy its three site files here only when the site cites it, and add its row to the table above.

The `2026-12-15` speed files hold the first of the three planned waves of benchmark run 49440173350, aggregated with `bench-aggregate.py` at a minimum of one valid run per side (the workflow requires three), so they carry no noise band and `meta.runsRequested` is 1. They are replaced when the full run is aggregated.
