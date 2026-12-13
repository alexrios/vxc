# Debug bundle

`VXC_DEBUG` makes `vxlint`, `vxfmt`, `vxtest` and `vxc` write a bundle of profiles, a report, the run's decisions and a manifest when they exit. While it is unset every recording call costs one atomic load and allocates nothing (`mise run debug:off` enforces it).

A timed benchmark run never has it on: the bundle comes from one extra untimed pass, and a history row links it in `debug{bundle, report_sha256}`.

## Variables

| Variable | Holds | Default |
|---|---|---|
| `VXC_DEBUG` | Comma list of modes: `cpu`, `heap`, `allocs`, `trace`, `counters`, `live`, `watchdog`, `mutex`, `block`. An unknown mode warns and is ignored | off |
| `VXC_DEBUG_DIR` | Directory of the bundle | `./vxc-debug` |
| `VXC_DEBUG_ADDR` | Listen address of the `live` mode (pprof over HTTP; needs a build with `-tags vxcdebug`, any other build reports the mode as unavailable) | `127.0.0.1:6060` |
| `VXC_DEBUG_STALL` | Go duration of no movement in any counter or span after which the `watchdog` mode prints the open spans and the goroutines | `30s` |
| `VXC_DEBUG_PARENT` | Set by a tool that starts another tool: the child writes to `<parent>/children/<argv0>-<pid>/`. Do not set it by hand | unset |

## Files

| File | Written by | Schema |
|---|---|---|
| `manifest.json` | always | argv, cwd, allowlisted `GO*`, `CGO_*` and `VXC_*` environment (names holding TOKEN, SECRET, PASSWORD, CREDENTIAL, AUTH, KEY or COOKIE are dropped, URL userinfo becomes `://REDACTED@`), build info, tree and executable hashes (xxh3), CPU model, cgroup memory ceiling, resolved configuration |
| `report.json` | always | [`kit/debug/schema/report.schema.json`](../kit/debug/schema/report.schema.json), `vxc.debug.report/1` |
| `events.jsonl` | when a decision was recorded | [`kit/debug/schema/event.schema.json`](../kit/debug/schema/event.schema.json), `vxc.debug.event/1`, one line each |
| `cpu.pprof`, `heap.pprof`, `allocs.pprof`, `mutex.pprof`, `block.pprof`, `trace.out` | the mode of the same name | pprof and `runtime/trace` formats |

`report.json` carries wall and CPU seconds (self and waited children), peak RSS in bytes (self and largest child), allocation bytes and objects, GC cycles, the runtime settings, and the non-zero counters and spans. Names of spans (`<tool>.<phase>[.<sub>]`), counters and event kinds are listed in [`kit/debug/catalog.json`](../kit/debug/catalog.json); `mise run debug:catalog` fails when the code uses a name the catalog lacks, or the catalog holds one the code dropped. After adding a name, run `VXC_DEBUG_CATALOG=write go test -run TestCatalog ./debug/` inside `kit`. A name built at run time is listed under `dynamic` with its pattern.

## Compare and replay

```sh
vxc debug diff <before-bundle> <after-bundle>
vxc debug replay [-o dir] <bundle>
```

`diff` prints the before and after of every cost with the change in percent (totals, counters, spans, and each child process), then every manifest difference that makes the two runs different (input tree, executable, configuration). `replay` runs the recorded command again in its recorded directory and environment, writes a new bundle to `-o` (default `<bundle>-replay`), then prints the diff against the original on standard error. It warns when the Go input tree or the `vxc` executable differ from the recorded run, and refuses an argument the manifest redacted.

## Phase spans and `-trace`

One shape describes a phase everywhere: a span `{name, count, total_s, max_s}` whose name is `<tool>.<phase>[.<sub>]` (dotted, lower case), the `spans` rows of `report.json`. The same names open a `runtime/trace` region, so a `trace.out` and a report agree.

`vxlint`, `vxfmt`, `vxc lint` and `vxc fmt` take `-trace FILE`, which records spans and counters for the run and writes them to `FILE` as a `report.json` document (`vxc.debug.report/1`), without a bundle and without `VXC_DEBUG`. With `VXC_DEBUG` set too, the trace is the same snapshot the bundle holds.

`vxtest -trace` keeps its own versioned document (`vxtest.trace/v1`, [`vxtest.trace.v1.schema.json`](vxtest.trace.v1.schema.json)), which cannot change shape. Its phases are the `test.` spans of the same vocabulary:

| `vxtest.trace/v1` phase | Span name |
|---|---|
| `selection` | `test.select` |
| `compile` | `test.compile` |
| `link` | `test.link` |
| `vet` | `test.vet` |
| `tests` | `test.run` |

A new tool or phase takes its span name from this vocabulary and lists it in `kit/debug/catalog.json`; the `VXC_TELEMETRY` proposal is the same names exported as OTLP, not a second vocabulary.
