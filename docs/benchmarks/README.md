# The benchmark report page

`index.html` is generated. Do not edit it: change the sources in `src/` and rebuild.

## Files

| File | Role |
|---|---|
| `src/report.html` | Template: styles, the page markup and the script. It holds no data and no copy |
| `src/data.json` | Every number, and the English text of the data (notes, labels, log, roadmap) |
| `src/i18n.json` | The locales and the dictionary of every other string, in `pt-BR` and `en` |
| `history.jsonl` | The append-only record of every published number, inlined for the Speed, Hardware and Evolution sections; see below |
| `src/build-report.mjs` | Inlines the fonts, `data.json`, `history.jsonl`, `i18n.json` and the test counts into the template and writes `index.html` |
| `index.html` | The result: one self-contained file, opened from disk, no network |

## Page structure

One tab per tool, then the cross-cutting tabs:

| Tab | Holds |
|---|---|
| Overview | The pitch, a card per tool (status, completeness, then speed and memory against each peer from the latest session of `history.jsonl`), a card per engine component (`components`), the equal-work headline table and what ships |
| `vxlint`, `vxfmt`, `vxtest`, `vxbench` | The same six sections for each tool, in this order: Overview, Completeness vs peers, Speed vs peers, Hardware, Evolution, Market. A section without data shows what is missing and where it would come from |
| Under the hood | Tiers, pipeline, schedules, phases, recheck, design decisions, optimization tactics |
| Development log, Roadmap, Method | As before |

What each tool section reads:

| Section | Source |
|---|---|
| Overview | `suite.role` and `suite.state` of `i18n.json`; the `ships` whose name starts with `vxbench` go to vxbench, the others to vxlint; the `roadmap` entry whose title is the tool id |
| Completeness | `market.<tool>.completeness`; vxlint adds `matrix` and the `parity` table |
| Speed | For vxfmt, the peer baseline of `fmtPeers` (warm median, 95% interval, minimum, cold median, ratio to gofmt, the goimports profile, findings, ranked ideas marked as estimates, caveats). For every tool, every `history.jsonl` row of the tool with a `baseline_tool` that is another tool and a `ratio`, paired with the baseline's row of the same session, corpus, mode and rules. A p-value is shown when the row has `p_value`; rows from session `cases-2026-11-22` on have it. vxlint also gets the Results grid of `corpora` |
| Hardware | For vxfmt, CPU time, cores busy and peak memory of each `fmtPeers` row against gofmt. For every tool, the same pairs: CPU time, peak memory, cores busy (`cpu_s / median_s`) and the peer-over-tool ratios of `cpu_s` and `rss_mb`. Nothing is derived from the corpus size |
| Evolution | The Evolution chart of `history.jsonl` (ratio, median time, CPU time or peak memory) for vxlint, the `log` entries whose `session` names a session of the tool, the `tactics` with status `Kept`, and the test counts |
| Market | `market.<tool>`; vxlint also keeps `tsReference`, `landscape` and `patterns` |

The test counts are computed by `build-report.mjs` from `git ls-files`: `func Test`, `func Fuzz` and `func Benchmark` in the `_test.go` files of each module (`lint` for vxlint, `bench` for vxbench, `kit` shared), the files under `testdata`, the tests behind `//go:build parity`, the bite checks (rules in `lint/rules` times the mutation operators of `lint/internal/bite`) and the tests in `lint/internal/breaking`. `index.html` is generated and untracked (gitignored), so adding or removing a test never touches a tracked file; build it with `mise run report`.

## The tactics table

`data.json` holds `tactics`, a list shown in the Under the hood tab under Optimization tactics, and, for the entries with status `Kept`, in the Evolution section of vxlint. Every optimization tried, kept, reverted or still a candidate, gets one entry:

| Field | Content |
|---|---|
| `name`, `hypothesis` | What was tried and why it should help |
| `before`, `after` | The numbers, with the unit and the spread |
| `method` | How they were measured |
| `status`, `why` | `Kept`, `Reverted`, `Measured` or `Candidate`, and the reason |
| `session` | Optional: the `history.jsonl` session that measured the result |

`i18n.json` carries the pt-BR text of each entry at the same index under `messages.pt-BR.data.tactics`, and the column headings under `hood.tcol`. Add a `log` entry of the day for the same work.

## The market object

`data.json` holds `market`, one block per tool (`vxlint`, `vxfmt`, `vxtest`), drawn from the study notes named in its `notes` field. Each field is optional: a tool without a block, or a block without a field, shows an empty state in its section. Each block has:

| Field | Content |
|---|---|
| `title`, `notes`, `accessed` | Heading, the study notes it comes from, the access date of the sources |
| `landscape` | One row per peer: `tool`, `approach`, `numbers` (with their method), `license`, `activity`, `source` URL |
| `bigCompanies` | `who`, what they `uses`, `source` |
| `borrow` | `what` we can take, `from` where, under which `license` |
| `peers` | `direct` peers to run on the same corpus (`tool`, `why`) and `reference` ratios that are only cited |
| `protocol` | The benchmark protocol, one step per entry |
| `completeness` | The feature checklist: `feature`, the `peers` that have it, the vxc `status`. Completeness equal to or above the peers comes before any performance claim |

The Completeness section of each tool draws `completeness`; the mark beside a status follows its English text (`Done` filled, `Partial`, `Probe only` and `Measured offline only` half, the rest empty) and the text itself is always shown. The Market section draws `title`, `landscape`, `bigCompanies`, `borrow`, `peers`, `protocol`, then `notes` and `accessed` as the sources. The tool cards of the Overview count the `Done` and partial features.

`i18n.json` carries the pt-BR text at the same keys and indexes under `messages.pt-BR.data.market`; tool names, licences, activity and URLs are not translated.

## Rebuild

```sh
mise run report
```

This installs the fonts from `docs/assets/src` and runs `node docs/benchmarks/src/build-report.mjs`. The page is not committed: `index.html` is gitignored because its test counts change with every pull request that adds a test. `mise run check` builds it and fails (`tools/report-untracked.sh`) when it is tracked again or a tracked file embeds the counts.

## Fonts

Inlined as latin woff2 subsets from `@fontsource`, matching live.versatile.sh. The header wordmark is a lime pill with `go` in JetBrains Mono medium, then `versatile` in JetBrains Mono bold.

| Font | Use | Weights | Licence |
|---|---|---|---|
| Space Grotesk | Display headings | 500, 700 | OFL-1.1 |
| Noto Sans | Body text | 400, 600 | OFL-1.1 |
| JetBrains Mono | Data, numbers, code, wordmark | 400, 500, 700 | OFL-1.1 |

## data.json

Top level keys:

| Key | Type | Used by |
|---|---|---|
| `name`, `short`, `version`, `pitch` | strings | Header |
| `machine`, `versions` | strings | Method tab |
| `measured` | `[first, last]`, two ISO dates | Method tab, formatted as a range per locale |
| `tiers` | object, id to label | Tier chips of the Results grid |
| `kinds` | object, `syntax` and `typed` to label | Analysis chips and the presets |
| `corpora` | array, see below | Overview, the Results grid of vxlint, Method |
| `parity` | array of `{corpus, rule, vxlint, vlint}` | Parity table and the vxlint card |
| `ships`, `notShipped` | list of `{name, text}`, string | Overview |
| `schedules`, `phases`, `recheck` | `{corpus, items: [{label, note, v, ours}]}`; schedules use `lo` and optional `hi` instead of `v`, plus `speedup` | Charts in the Under the hood tab |
| `landscape`, `tsReference`, `patterns` | arrays; a `tsReference` entry is `{work, slow: {tool, s}, fast: {tool, s}, x}` with numbers, never formatted strings | Market section of vxlint |
| `matrix` | `{cols, rows}`; a row is the feature, then one cell per column | Completeness section of vxlint |
| `log` | array of `{date, title, text, session}`, `date` an ISO day, grouped by date in order; the optional `session` names the `history.jsonl` session the entry reports | Development log tab, Evolution section |
| `fmtPeers` | `{source, measured, machine, versions, modes, corpora, profile, findings, ideas, caveats}`: the measured peer baseline of vxfmt (research-harness `gvfmt-scout`). A corpus is `{id, files, pin, rows}`; a row is `{id, tool, runs, warm_s, min_s, ci95, cpu_s, rss_mb, files_reported, load1, cold_s, cold_runs}`, the last two only where a cold run exists. `profile` is `{tool, corpus, wall_s, items: [{label, note, v, share}]}` with cumulative seconds; `ideas` are `{idea, why, gain}` and every gain is an estimate | Speed and Hardware sections of vxfmt, the vxfmt card |
| `components` | array of `{id, name, status, text}`, `status` one of `inuse`, `probed`, `planned` | Component cards of the Overview tab |
| `market` | object, see The market object | Completeness and Market sections |
| `decisions` | array of `{title, text}`; the text names the pattern, why and where in the code | Design decisions, in the Under the hood tab |
| `roadmap` | array of `{title, status, text}` | Roadmap tab |
| `method.notes` | array of strings | Method tab |
| `verdicts`, `verdictBacklog` | generated by `src/verdicts.mjs`, never edited by hand; see The verdicts | Verdicts table of the Overview tab, results.md, the site |
| `usecases` | object, see The usecases object | The market use cases and the economics: not drawn by `report.html` yet |
| `cases` | array, see The cases block | The same-work Cases chart of the public site |

Text fields accept backticks for inline code and `**bold**`. Nothing else is interpreted; everything is escaped. Write numbers that the page can compute as numbers, so each locale formats them; a number inside a sentence is written in the sentence of each locale.

A corpus is `{id, name, pin, size, rows}`. A row is:

| Field | Meaning |
|---|---|
| `tool`, `note` | Name and the one-line qualifier under it |
| `tier` | A key of `tiers`; the ratio column is meaningful only for `equal` |
| `kind` | `syntax` or `typed`, optional; feeds the Syntax only and Typed linters presets |
| `warm_s`, `cold_s`, `cpu_s`, `rss_mb` | Seconds and megabytes; leave out what was not measured |
| `findings`, `speedup` | Optional |
| `ours` | `true` highlights the row and colours its bars |
| `status` | `killed` greys the row |

## The verdicts

`src/verdicts.mjs` turns `src/verdict-spec.json` (the tool and peer pairs: the work, the `history.jsonl` session and tools that time it, the parity proof, what vxc has more and less, the targets and their reasons) into the last two keys of `data.json`, the Verdicts and Measurement backlog sections of `results.md` and the Verdict targets section of `methodology.md`. `node docs/benchmarks/src/verdicts.mjs` writes them; `--check`, in `mise run check`, fails when any is stale. Every number comes from `history.jsonl` or `parity`; the script fails when a stored `ratio` differs by more than 1% from the medians it pairs, and when a feature listed under `more` is not `Done` in `market.<tool>.completeness` (or one under `less` is).

A verdict is:

| Field | Holds |
|---|---|
| `tool`, `peer`, `peerVersion`, `work` | The pair, the peer's version from its history rows (or the spec when untimed) and the equal work |
| `status` | `measured` (proof and timing), `partial` (one of them) or `pending` (neither) |
| `sameResult` | `{proof, corpora, counts, conformanceScenarios}`: the command that proves the same result, the corpora it passed on, `[{corpus, ours, peer}]` finding counts where `parity` has them, and the `.txtar` count under `bench/conformance/scenarios/<tool>` when that exists; `null` otherwise |
| `more`, `less` | Features vxc has that the peer lacks, and the reverse |
| `speed` | `{warm, cold, rerun, ci95, p}`: each a `{lo, hi, corpora}` range of peer-over-vxc wall-time ratios; `ci95` the widest bootstrap interval of the warm ratios; `p` the largest `p_value`, `null` until rows record it |
| `cpu`, `ram` | `{lo, hi, corpora}` ratios of `cpu_s` and `rss_mb`, from the warm row of each corpus (the cold one when there is no warm) |
| `cost` | `null` until the use-case economics are merged |
| `targets` | `[{metric, min, scope, blocker, measured, corpora, met, gap, why}]`: `met` when the lowest ratio over the corpora of `scope` reaches `min`; `gap` is `min` over that ratio |
| `roadmap` | A target that is not a v1 target, as text |
| `perCorpus` | `[{corpus, size, findings, warm, cold, cpu, ram}]` with both sides' seconds or megabytes; `cpu.coarse` when vxc's CPU time is under 0.05 s |

`verdictBacklog` is `[{pair, corpus, mode, missing}]`: every verdict pair without CPU time, peak memory or p-value, every untimed verdict, and every other `history.jsonl` pair without `cpu_s`.

## The usecases object

`bench/usecases/summarize.mjs <data.json>` writes `usecases` from the raw files of the scenario scripts in `bench/usecases/` (method: [methodology.md](methodology.md#market-use-cases)). Measured and projected numbers never share an object:

| Field | Content |
|---|---|
| `session`, `scope` | The `history.jsonl` session and the one-sentence scope of every number |
| `rows` | Measured rows: `id`, `useCase` (`inner-loop`, `pr-ci`, `full-run`), `corpus`, `scope`, `mode` (`warm`, `cold`, `restored`), `tool` (the vxc tool), `incumbent`, `tier`, `status` (`measured` or `not shipped`), `runs`, then `incumbentWallS`, `incumbentWallMinS`, `incumbentCpuS`, `incumbentRssMB`, `vxcWallS`, `vxcWallMinS`, `vxcCpuS`, `vxcRssMB`, `wallRatio` (incumbent over vxc), `wallRatioCI95`, `pValue` with `pBelow` (true when p is below the printed bound), `cpuRatio`, `findings`, `parityDifferences`. A `pr-ci` row also has `dropped` and `prs`, one entry per replayed PR with its own times, findings and `parity`. A `not shipped` row has null vxc fields |
| `pending` | The vxc tools without a measured side yet, the use cases they will fill and their incumbents |
| `prices`, `vcpuSecondUsd` | Each price with its SKU, URL and access date, and the derived USD per vCPU-second |
| `assumptions`, `formulas` | Every number the projections assume, and the formula of each projection as text |
| `projections` | `kind: "projection"`, per 1,000 PRs, one per PR-CI row: `runnerMinutes`, `githubUsdStepMinutes`, `githubUsdOwnJobRounded`, `cloudUsdCpu`, `energyKWh`, `prsPerRunnerHour`, each `{incumbent, vxc, saved}` |
| `nightly`, `queue` | `kind: "derived"`: cost of one full run and of a year of nightlies; PRs per hour on one runner |
| `team` | `kind: "projection"` for 100 engineers: linted edits and PRs a month, developer wait hours, CI runner minutes and cost |

Suggested charts: a bar pair per measured row on a log axis (incumbent and vxc wall time, the ratio and its interval as the label); a dot per replayed PR (`prs`) for the PR-CI rows; stacked or paired bars for `projections` and `team`, labelled as projections. `i18n.json` carries the pt-BR text of `scope`, each row's `scope`, the projection `label`s and the `formulas` under `messages.pt-BR.data.usecases`.

## The cases block

`data.json` holds `cases`, the same-work cases of [methodology.md](methodology.md), ordered so the case with the largest speedup comes first. Each case is:

| Field | Content |
|---|---|
| `id`, `name`, `description` | `case-1`, a short name such as "Case 1 · init functions, forbidden calls, denied imports", and one sentence on what the job is |
| `rules` | `{vxlint, peer}`: the vxlint rules and the peer checks that do the same job |
| `corpora`, `scenarios` | The corpus ids and the scenarios measured, `warm` and `cold-ci` |
| `peers` | `{tool, version, config}` for every peer that passed parity |
| `dropped` | `{tool, reason}` for every tool considered and left out, with the reason |
| `parity` | Per corpus, the finding counts compared and whether they were identical; case 2 also has `subset` and the counts each subset clause removed |
| `rows` | One per peer, scenario and corpus: the peer's and vxlint's median, minimum, `ci95`, CPU time, peak memory and cores busy, the runs per side, `ratio` (peer over vxlint) with `ratio_ci95`, `p` (Mann-Whitney, wall time) and `p_holm` (Holm-adjusted within the peers of one case, scenario and corpus). Case 5 rows carry the `case` they come from |
| `maxRatio` | The largest `ratio` of the rows, the sort key |
| `pending` | On a row: `true` when it is not measured yet; its numbers are absent. Rows measured in an earlier session name it in `session`, and a cold row measured without a fresh clone says so in `coldDefinition` |

The rows come from the `cases-2026-11-22` session of `history.jsonl`, except the case 1 golangci-lint rows of cobra, etcd and prometheus, which come from session `golangci-equal-2026-11-22`. `i18n.json` carries the pt-BR `name`, `description`, `subset`, peer `config` and `dropped` reasons at the same index under `messages.pt-BR.data.cases`.

## history.jsonl

`docs/benchmarks/history.jsonl` is the versioned record of every published benchmark number: one JSON object per line, one line per measured tool on one corpus in one mode. It is append-only: never edit or reorder a line, add a new one. A wrong line is corrected by a later line that says so in its `note`. Each line's id is the first 10 hex digits of the SHA-256 of the line, shown next to every generated number; `vxbench results -check` fails when a line of `origin/main` was edited. The reproduction contract, the format-2 fields (`v`, `scenario`, `command`, `binary_sha256`, `peer_sha256`, `corpus_tree`, `cache`, `lock`, `env`, `samples`, `instructions`, `work`, `provenance`) and the tolerances are in [methodology.md](methodology.md#records-what-a-published-number-is). `history.jsonl` is merged with `merge=union` (`.gitattributes`), so concurrent appends do not conflict.

New records come from `mise run bench -- <scenario-id>` (`vxbench scenario run`), which writes format 2. The tables of `results.md` are declared in `tables.json`: `where` (field values a record must have; a key ending in `~` matches a prefix, a list any of its values), `pairs` (one row per record with a `baseline_tool`, joined to that baseline), `labels` (display text for field values), `order_by` and `order` (rows sorted by that field in that value order) and `columns`, each `[heading, field, format]`: a field is a JSON path of the record (`env.cpus`, `samples.cpu_s`), `peer.<path>` for the baseline or `rel:<tool>:<path>` (the value over the one of `<tool>` in the same session, corpus, mode and note); a format is a printf verb, `int`, `p`, `ci:<verb>` or `range:<verb>`. After 2026-11-22 a record that is not format 2 fails the check; `vxbench run` and `vxbench compare` with `-history` stay for local exploration.

`vxbench run -history docs/benchmarks/history.jsonl suite.json` and `vxbench compare -history docs/benchmarks/history.jsonl ...` append the rows by themselves. Both also take `-session <id>` (default: the date and the vxlint commit) and `-note <text>`; `compare` also takes `-corpus <name>` and `-rules a,b`. The vxlint commit is `git rev-parse --short HEAD` and the vxlint version is `git describe --tags --abbrev=0`, both read in the current directory and left empty outside a git checkout. The tool version is the `version` field of the command, then of the suite, then the first line of `<argv0> --version`. In a suite, `corpus`, `corpus_commit`, `version`, and per command `version`, `rules` and `baseline` (the name of another command of the suite) feed the rows. A `run` ratio needs the baseline command in the same suite.

| Field | Type | Meaning |
|---|---|---|
| `date` | ISO day | UTC day of the measurement |
| `session` | string | One measuring session; the Evolution chart orders its x axis by `date`, then by first appearance in the file. Rows of one session are strictly comparable, rows of different sessions are not (the machine drifts by about 5 percent between sessions) |
| `vxlint_commit`, `vxlint_version` | string | The vxc build that was measured; empty when not recorded |
| `tool`, `tool_version` | string | The measured tool, for example `vxlint` or `vlint`, and its version |
| `peers` | string | The pinned versions of the peers the commands run, as `name=version` pairs from `kit/peers/peers.toml`; the run fails when an installed peer differs from its pin; empty before 2026-11-22 |
| `corpus`, `corpus_commit` | string | A corpus id of `data.json` and its pinned commit; empty when not recorded |
| `rules` | list of strings | The rules run; for `vlint`, the rules it was restricted to |
| `mode` | `warm`, `cold`, `rerun`, `inner` or `new-from-rev` | Warm build cache, or an empty one (`vxbench compare -mode cold` marks the rows of a compare whose reset commands empty every cache); `rerun` repeats a run on unchanged files, `inner` times an inner-loop edit, `new-from-rev` a run limited to the lines changed since a revision |
| `runs` | integer or null | Measured runs behind the median |
| `median_s`, `min_s` | seconds or null | Wall time |
| `ci95` | `[lo, hi]` or null | 95 percent bootstrap interval of the median; `vxbench compare` records it for both rows, `vxbench run` leaves it null |
| `cpu_s`, `rss_mb` | number or null | Median user plus system CPU in seconds; median peak resident set in MiB |
| `findings` | integer or null | Findings reported |
| `baseline_tool` | string or null | The incumbent this row is compared with |
| `ratio` | number or null | Speedup: the baseline's median over this row's median, so 19.4 means 19.4 times faster; null without a baseline |
| `ratio_ci95` | `[lo, hi]` or null | 95 percent bootstrap interval of `ratio` |
| `p_value` | number or a bound such as `"< 0.001"`, absent when not recorded | Two-sided Mann-Whitney p of wall time between the row and its baseline; `vxbench compare` writes it on the `-b` row |
| `source` | `vxbench scenario`, `vxbench compare`, `vxbench run`, `vxbench probe parser`, `tm rusage`, `backfill` or `import` | How the row got here; a `vxbench probe parser` row times one in-process parse pass, not a process; an `import` row was recovered from the raw files of a run after the fact and names them in `provenance` |
| `note` | string | Provenance: raw files, what the row compares, what was not recorded |
| `suite` | string, optional | The scoreboard suite the row belongs to, such as `vxfmt` or `preliminary` |
| `p_value_cpu`, `p_value_rss` | number or a bound such as `"< 0.001"`, optional | Mann-Whitney p of CPU time and of peak memory, like `p_value` for wall time |
| `preliminary` | boolean, optional | `true` on rows of the preliminary scoreboard, measured before the full protocol |

In `vxbench compare`, `-a` is the baseline and `-b` the tool, so the `-b` row carries `ratio`, `ratio_ci95` and `p_value`. Null always means not measured or not recorded, never zero.

Rows with `source` `backfill` were written by hand from the raw files of the research-harness study `go-versatile-lint` (`spikes/raw/repo-v0.1.0`, `perf-round-1`, `perf-round-2`, `verify-2026-11-22`) and from `results.md`; the `note` of each row names its files. In the backfill a `perf-round-N-base` and `perf-round-N-final` session pair are the binaries before and after a round, and `vxlint_commit` is the parent or the merge of the round. `ratio` is computed from the two medians of the row's session. The `stats-demo` row carries only the published ratio and its interval.

### Evolution section

The report inlines the file and draws one line per (tool, baseline, mode, rules) series for the chosen corpus: the ratio over the baseline on a log axis with its interval as a band, or, with the toggle, the absolute median time, the CPU time or the peak memory on a log axis. A series whose baseline is the tool itself is labelled as the previous build. A table with the same values sits under the chart. Points of different sessions are not strictly comparable, and series of different rule sets are different lines on purpose.

## Languages

The page ships in Brazilian Portuguese (`pt-BR`) and English (`en`). The first visit follows `navigator.language` (anything starting with `pt` gives `pt-BR`, anything else `en`); the header switch (`PT | EN`) saves the choice in `localStorage` (`gv-lang`) and in the URL; `?lang=pt-BR` or `?lang=en` overrides both. The language is set on `<html lang>` before the first paint, and the tab hash routes do not change.

`src/i18n.json` has this shape:

| Key | Content |
|---|---|
| `default` | The fallback locale, `en` |
| `locales` | List of `{tag, short, name}`: the tag, the two letters on the switch, the name in its own language |
| `messages.<tag>.ui` | Nested dictionary of every string the template and the script show: tab names, controls, captions, chart notes, empty and error states, `aria-label` and `title` text, the text of the diagrams. Use `{name}` for values the script fills in, and `.one` and `.other` keys for plurals |
| `messages.<tag>.data` | An overlay on `data.json`: the same shape, only the translated text fields, with `null` where an array item has nothing to translate. Arrays merge by position. `en` has none, because `data.json` already holds the English |

The template marks static text with `data-i18n="key"` (plain text), `data-h="key"` (backticks and `**bold**` allowed) and `data-i18n-attr="attr:key;attr:key"`. The script reads the rest through `t("key", {param})`. A missing key falls back to `en`, then to the key itself.

Numbers go through `Intl.NumberFormat` and dates through `Intl.DateTimeFormat` with the locale, so `pt-BR` shows `15,3×` and `15.381` and `en` shows `15.3×` and `15,381`. A number written inside a sentence of the dictionary is written in the style of that locale.

The build fails when a locale lacks a `ui` key that `en` has, or has an extra one.

### Add a locale

1. Add `{ "tag": "es", "short": "ES", "name": "Español" }` to `locales`.
2. Copy `messages.en.ui` to `messages.es.ui` and translate every value, keeping the `{name}` parameters.
3. Add `messages.es.data` with the translated text of `data.json` (notes, tier and kind labels, ships, charts, tables, log, roadmap, method notes, corpus sizes).
4. Run `mise run report`, open `index.html?lang=es` and check every tab.

## Add a corpus

Append an object to `corpora` with its rows, add its `size` (and `name`, `pin` when they need it) to the `data` overlay of each locale, then rebuild. The switcher, the tier chips with their counts, the chart and the cold and warm view follow by themselves. The Overview table uses the first two corpora and, in each, the first `equal` row with `ours` and the first without it.

## Add a row

Add it to the corpus `rows`. Give it a `tier` and, for the presets, a `kind`. A row with `warm_s` takes part in the rank and the chart; a row with both `warm_s` and `cold_s` shows two bars in the cold and warm view.

## Presets

The preset buttons of the Results grid are defined in `PRESETS` in `src/report.html` (their label and note are in the dictionary under `presets.<id>`): each sets tier filters, a kind, a required column and a sort key in one step. When a preset leaves the current corpus empty the page switches to the first corpus that has rows.

## Navigation

The tabs are hash routed: `index.html#overview`, `#vxlint`, `#vxfmt`, `#vxtest`, `#vxbench`, `#hood`, `#log`, `#roadmap`, `#method`. A section of a tool is `#<tool>-<section>`, for example `#vxlint-hardware`. The old routes still land on their content: `#results` on `#vxlint-speed`, `#evolution` on `#vxlint-evolution`, `#versus` on `#vxlint-completeness`, `#market` on `#vxlint-market`. Arrow keys, Home and End move between tabs. The mascot's hat grows one size per tab, nine tabs for nine hats.

## Budgets and the first-run workflow

The cold-run budget (`vxtest-cold-budget` workflow) compares vxtest with `go test` on an empty cache and fails above a wall and a CPU limit. The limits `COLD_WALL_LIMIT` (1.10) and `COLD_CPU_LIMIT` (1.15) are floors: each round also runs vxtest against itself (`COLD_AA=1`, tag `vx2`), and the limit of a repository is `max(floor, 1 + band)` with `band = max(0.05, 3 x A/A spread)`, so a noisy runner widens the limit and a quiet one never tightens it. The summary prints the band beside each ratio.

The `measure` workflow (`workflow_dispatch`, or the `measure` label on a pull request) compares two refs on the first run of vxtest, vxlint and vxfmt over pinned corpora, one matrix job per tool (`tools/first-run-bench.sh <old> <new> <runs> <tool>`); the job summary holds the medians of wall, CPU and peak RSS.
