The documents of vxc:

| Document | Read it to |
|---|---|
| [ARCHITECTURE.md](../ARCHITECTURE.md) | Understand the tiers, the engine and the code layout |
| [benchmarks/methodology.md](benchmarks/methodology.md) | Reproduce a number, or measure a change the accepted way |
| [benchmarks/results.md](benchmarks/results.md) | See every measured result with its corpus, versions and caveats |
| [Benchmarks page](https://vxc.versatile.sh/docs/guide/linter/benchmarks) (the standalone `benchmarks/index.html` is built, not committed: `mise run report`) | Sort and filter every result in a browser, with the chart and the parity table |
| [benchmarks/README.md](benchmarks/README.md) | Rebuild the report page and extend its data |
| [configuration.md](configuration.md) | Configure vxlint: `.vxlint.yml`, `//nolint`, output formats and exit codes |
| [debug.md](debug.md) | Profile and explain a run: `VXC_DEBUG`, the bundle files and schemas, the catalog of span, counter and event names, `vxc debug diff` and `replay` |
| [merge-check.schema.json](merge-check.schema.json) | Read the report `tools/merge-check.sh` writes: the checks run on the result of merging a pull request into its base |
| [linters-coverage.md](linters-coverage.md) | See every golangci-lint linter and formatter, how often real configs enable it and what vxlint runs for it |
| [vxfmt.md](vxfmt.md) | Use and configure vxfmt: modes, `.vxfmt.yml`, `vxfmt migrate`, what each formatter reads, compatibility and proof |
| [rules/authoring.md](rules/authoring.md) | Write and test a rule |
| [CONTRIBUTING.md](../CONTRIBUTING.md) | Set up the toolchain and pass the check |
| [site/README.md](site/README.md) | Run, build and extend the documentation site at https://vxc.versatile.sh |
