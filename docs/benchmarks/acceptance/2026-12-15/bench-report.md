# GitHub-hosted 4-vCPU runners, both tools in one job per repository, 1 run (the first of 3 planned waves, aggregated with a minimum of 1 valid run), same-job ratios; indicative

- **Release:** `vxaccept-f8b51309` (vxc `f8b513090e29`) | **Go:** `go version go1.27.3 linux/amd64` | **golangci-lint:** `golangci-lint has version 2.15.0 built with go1.27.3 from (unknown, modified: ?, mod sum: "h1:w94zf8HAYI7hm3164kwKsvZRuqXvY+YxeFoTbu1OLg8=") on (unknown)`
- **Benchmark run:** https://github.com/versatile-labs/acceptance/actions/runs/49440173350
- **Parity reference:** https://github.com/versatile-labs/acceptance/actions/runs/49431022517
- **Runner label:** `ubuntu-26.04` | **Total jobs collected:** 116 | **Global modal CPU:** `Intel(R) Xeon(R) 6975P-C` (4 vCPU)

## Runner hardware distribution

| CPU model | vCPUs | Jobs | RAM MiB (min / max) |
| --- | --- | --- | --- |
| Intel(R) Xeon(R) 6975P-C | 4 | 31 | 15700 / 15700 |
| AMD EPYC 9V74 80-Core Processor | 4 | 28 | 15983 / 15983 |
| AMD EPYC 9V45 96-Core Processor | 4 | 23 | 15983 / 15983 |
| AMD EPYC 7763 64-Core Processor | 4 | 16 | 15983 / 15983 |
| INTEL(R) XEON(R) PLATINUM 8573C | 4 | 10 | 15982 / 15982 |
| Intel(R) Xeon(R) 6973P-C | 4 | 6 | 15982 / 15982 |
| Intel(R) Xeon(R) Platinum 8370C CPU @ 2.80GHz | 4 | 2 | 15982 / 15982 |

> **Noise band not measured, verdicts not assessed.** No A/A pair produced a usable band, so no ratio is classified as faster, slower or tie; the ratios below are raw medians.

> **Memory** is the peak of the whole process tree (cgroup v2 `memory.peak`, page cache included), not the largest single process; the largest single-process RSS (`time -v`) is kept in `bench-summary.json`. Repositories marked `*` are ones where `vxlint` delegated to `golangci-lint` for linters it does not port: their wall, CPU and memory include a full `golangci-lint` run next to the typed engine.

## A/A noise check

Same tool run twice (`main` vs `aa`) inside one job on one runner, in alternating order by wave, matched by the toolchain cohort. Each band needs 3 pairs from at least 2 repositories per tool. The largest observed deviation has a 5% floor. Native and fallback have independent bands.

| Repository | Tool | Phase | CPU model | Pairs | Wall ratio (med / min..max) | CPU ratio (med / min..max) | Mem ratio (med / min..max) |
| --- | --- | --- | --- | --- | --- | --- | --- |
| gohugoio/hugo | golangci | cold | AMD EPYC 9V45 96-Core Processor | 1 | 0.923x (0.923..0.923) | 0.924x (0.924..0.924) | 0.962x (0.962..0.962) |
| gohugoio/hugo | golangci | edit | AMD EPYC 9V45 96-Core Processor | 1 | 0.922x (0.922..0.922) | 0.929x (0.929..0.929) | 1.026x (1.026..1.026) |
| gohugoio/hugo | golangci | noop | AMD EPYC 9V45 96-Core Processor | 1 | 0.904x (0.904..0.904) | 0.928x (0.928..0.928) | 0.998x (0.998..0.998) |
| gohugoio/hugo | vxc | cold | Intel(R) Xeon(R) 6975P-C | 1 | 1.048x (1.048..1.048) | 1.016x (1.016..1.016) | 0.970x (0.970..0.970) |
| gohugoio/hugo | vxc | edit | Intel(R) Xeon(R) 6975P-C | 1 | 1.020x (1.020..1.020) | 1.004x (1.004..1.004) | 0.983x (0.983..0.983) |
| gohugoio/hugo | vxc | noop | Intel(R) Xeon(R) 6975P-C | 1 | 1.021x (1.021..1.021) | 1.027x (1.027..1.027) | 1.016x (1.016..1.016) |
| spf13/cobra | golangci | cold | Intel(R) Xeon(R) 6975P-C | 1 | 0.983x (0.983..0.983) | 0.990x (0.990..0.990) | 1.040x (1.040..1.040) |
| spf13/cobra | golangci | edit | Intel(R) Xeon(R) 6975P-C | 1 | 0.985x (0.985..0.985) | 0.995x (0.995..0.995) | 0.942x (0.942..0.942) |
| spf13/cobra | golangci | noop | Intel(R) Xeon(R) 6975P-C | 1 | 1.024x (1.024..1.024) | 1.024x (1.024..1.024) | 0.990x (0.990..0.990) |
| spf13/cobra | vxc | cold | AMD EPYC 9V45 96-Core Processor | 1 | 1.014x (1.014..1.014) | 1.013x (1.013..1.013) | 1.029x (1.029..1.029) |
| spf13/cobra | vxc | edit | AMD EPYC 9V45 96-Core Processor | 1 | 1.034x (1.034..1.034) | 1.000x (1.000..1.000) | 0.989x (0.989..0.989) |
| spf13/cobra | vxc | noop | AMD EPYC 9V45 96-Core Processor | 1 | 1.000x (1.000..1.000) | 1.000x (1.000..1.000) | 0.964x (0.964..0.964) |


## Tool failures

A timeout, OOM or crash of one tool is a result, not a missing data point. Counts include every job (main and A/A slots); a repository with any failure is listed as `tool-failed` and left out of the medians.

| Tool | Repositories failed | Cold | Edited | Unchanged | Timeout | OOM | Crash |
| --- | --- | --- | --- | --- | --- | --- | --- |
| golangci | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| vxc | 0 | 0 | 0 | 0 | 0 | 0 | 0 |

## Overall summary (native lint only)

Comparable repositories: **37 / 100** (not comparable: 63 — tool failed: 0, same-work: 27, machine or toolchain mismatch inside a job: 0, not paired in one job: 0, fewer than 1 valid runs: 0, missing: 36). vxlint delegated to golangci-lint in 0 comparable repositories (marked `*`).

| Phase | Metric | Median ratio (gl/vxc) | Geomean | Min / Max | vxc faster | Tie | vxc slower | Not assessed |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| cold | wall | **7.50x** | 7.01x | 1.32x / 44.33x | 0 | 0 | 0 | 37 |
| cold | cpu | **8.83x** | 8.53x | 1.37x / 48.03x | 0 | 0 | 0 | 37 |
| cold | mem | **3.84x** | 3.94x | 1.24x / 12.79x | 0 | 0 | 0 | 37 |
| edit | wall | **3.07x** | 3.17x | 1.17x / 12.49x | 0 | 0 | 0 | 37 |
| edit | cpu | **3.56x** | 3.82x | 1.57x / 19.89x | 0 | 0 | 0 | 37 |
| edit | mem | **2.55x** | 2.70x | 1.14x / 11.68x | 0 | 0 | 0 | 37 |
| noop | wall | **2.49x** | 2.63x | 1.15x / 7.00x | 0 | 0 | 0 | 37 |
| noop | cpu | **2.97x** | 3.01x | 1.45x / 7.64x | 0 | 0 | 0 | 37 |
| noop | mem | **1.38x** | 1.44x | 0.60x / 3.44x | 0 | 0 | 0 | 37 |

## Fallback only (separate from native)

- cold: no comparable fallback pairs.
- edit: no comparable fallback pairs.
- noop: no comparable fallback pairs.

**Single-CPU check** (`Intel(R) Xeon(R) 6975P-C`): 11 repositories.

## Repositories where vxc is slower (wall time, outside A/A noise)

Not assessed: noise band not measured.

### Cold (0)

None.

### Edit (0)

None.

### Noop (0)

None.

## Per-repository results — cold

| Repository | CPU model | N (gl/vx) | golangci wall min/med/max (s) | vxc wall min/med/max (s) | Wall ratio | CPU ratio | Mem ratio | Status |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| pingcap/tidb | - | 0/0 | - | - | - | - | - | same-work: acceptance reported typecheck diagnostics on golangci (1) |
| traefik/traefik | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| gohugoio/hugo | AMD EPYC 9V45 96-Core Processor | 1/1 | 930.84 / **930.84** / 930.84 | 21.00 / **21.00** / 21.00 | 44.33x (not assessed) | 48.03x (not assessed) | 12.79x (not assessed) | native |
| tailscale/tailscale | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| kubernetes/kubernetes | Intel(R) Xeon(R) 6975P-C | 1/1 | 573.59 / **573.59** / 573.59 | 29.18 / **29.18** / 29.18 | 19.66x (not assessed) | 21.07x (not assessed) | 7.24x (not assessed) | native |
| hashicorp/vault | Intel(R) Xeon(R) 6975P-C | 1/1 | 384.28 / **384.28** / 384.28 | 31.05 / **31.05** / 31.05 | 12.38x (not assessed) | 15.20x (not assessed) | 3.93x (not assessed) | native |
| istio/istio | AMD EPYC 9V45 96-Core Processor | 1/1 | 411.47 / **411.47** / 411.47 | 18.98 / **18.98** / 18.98 | 21.68x (not assessed) | 25.11x (not assessed) | 11.49x (not assessed) | native |
| k3s-io/k3s | AMD EPYC 9V74 80-Core Processor | 1/1 | 337.99 / **337.99** / 337.99 | 48.37 / **48.37** / 48.37 | 6.99x (not assessed) | 9.97x (not assessed) | 11.39x (not assessed) | native |
| cockroachdb/cockroach | - | 0/0 | - | - | - | - | - | same-work: acceptance reported typecheck diagnostics on golangci (1) |
| netdata/netdata | - | 0/0 | - | - | - | - | - | same-work: acceptance reported typecheck diagnostics on golangci (1) |
| moby/moby | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| milvus-io/milvus | - | 0/0 | - | - | - | - | - | same-work: acceptance reported typecheck diagnostics on golangci (1) |
| aquasecurity/trivy | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| go-gitea/gitea | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| yetone/magpie | - | 0/0 | - | - | - | - | - | same-work: acceptance reported typecheck diagnostics on golangci (1) |
| mudler/LocalAI | - | 0/0 | - | - | - | - | - | same-work: parity run failed: golangci, vxc-readthrough |
| seaweedfs/seaweedfs | - | 0/0 | - | - | - | - | - | same-work: acceptance reported typecheck diagnostics on golangci (1) |
| Tencent/WeKnora | - | 0/0 | - | - | - | - | - | same-work: cold normalized diagnostics differ between tools; edit normalized diagnostics differ between tools; noop normalized diag |
| infiniflow/ragflow | - | 0/0 | - | - | - | - | - | same-work: acceptance reported typecheck diagnostics on golangci (1) |
| harness/harness | - | 0/0 | - | - | - | - | - | same-work: acceptance reported typecheck diagnostics on golangci (1) |
| Wei-Shaw/sub2api | INTEL(R) XEON(R) PLATINUM 8573C | 1/1 | 292.35 / **292.35** / 292.35 | 40.84 / **40.84** / 40.84 | 7.16x (not assessed) | 7.10x (not assessed) | 2.64x (not assessed) | native |
| photoprism/photoprism | - | 0/0 | - | - | - | - | - | same-work: acceptance reported typecheck diagnostics on golangci (3) |
| netbirdio/netbird | - | 0/0 | - | - | - | - | - | same-work: acceptance reported typecheck diagnostics on golangci (2) |
| multica-ai/multica | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| router-for-me/CLIProxyAPI | INTEL(R) XEON(R) PLATINUM 8573C | 1/1 | 189.38 / **189.38** / 189.38 | 24.92 / **24.92** / 24.92 | 7.60x (not assessed) | 8.23x (not assessed) | 2.49x (not assessed) | native |
| hashicorp/consul | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| hashicorp/terraform | AMD EPYC 9V45 96-Core Processor | 1/1 | 184.45 / **184.45** / 184.45 | 18.15 / **18.15** / 18.15 | 10.16x (not assessed) | 11.40x (not assessed) | 5.16x (not assessed) | native |
| opentofu/opentofu | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| halfrost/LeetCode-Go | AMD EPYC 9V45 96-Core Processor | 1/1 | 27.82 / **27.82** / 27.82 | 3.57 / **3.57** / 3.57 | 7.79x (not assessed) | 9.13x (not assessed) | 3.72x (not assessed) | native |
| goharbor/harbor | - | 0/0 | - | - | - | - | - | same-work: acceptance reported typecheck diagnostics on golangci (1) |
| podman-container-tools/podman | - | 0/0 | - | - | - | - | - | same-work: acceptance reported typecheck diagnostics on golangci (1) |
| ethereum/go-ethereum | INTEL(R) XEON(R) PLATINUM 8573C | 1/1 | 167.99 / **167.99** / 167.99 | 59.42 / **59.42** / 59.42 | 2.83x (not assessed) | 3.45x (not assessed) | 3.74x (not assessed) | native |
| jesseduffield/lazygit | Intel(R) Xeon(R) 6975P-C | 1/1 | 41.87 / **41.87** / 41.87 | 5.01 / **5.01** / 5.01 | 8.36x (not assessed) | 9.16x (not assessed) | 5.46x (not assessed) | native |
| v2fly/v2ray-core | - | 0/0 | - | - | - | - | - | same-work: cold normalized diagnostics differ between tools; edit normalized diagnostics differ between tools; noop normalized diag |
| SagerNet/sing-box | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| rclone/rclone | AMD EPYC 9V74 80-Core Processor | 1/1 | 139.62 / **139.62** / 139.62 | 18.99 / **18.99** / 18.99 | 7.35x (not assessed) | 8.18x (not assessed) | 6.52x (not assessed) | native |
| ollama/ollama | AMD EPYC 9V45 96-Core Processor | 1/1 | 79.23 / **79.23** / 79.23 | 36.93 / **36.93** / 36.93 | 2.15x (not assessed) | 3.70x (not assessed) | 2.50x (not assessed) | native |
| QuantumNous/new-api | - | 0/0 | - | - | - | - | - | same-work: acceptance reported typecheck diagnostics on golangci (1) |
| MHSanaei/3x-ui | - | 0/0 | - | - | - | - | - | same-work: acceptance reported typecheck diagnostics on golangci (1) |
| cli/cli | Intel(R) Xeon(R) 6975P-C | 1/1 | 53.84 / **53.84** / 53.84 | 4.94 / **4.94** / 4.94 | 10.90x (not assessed) | 11.57x (not assessed) | 5.70x (not assessed) | native |
| projectdiscovery/nuclei | AMD EPYC 9V45 96-Core Processor | 1/1 | 214.71 / **214.71** / 214.71 | 43.43 / **43.43** / 43.43 | 4.94x (not assessed) | 9.90x (not assessed) | 4.89x (not assessed) | native |
| etcd-io/etcd | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| authelia/authelia | AMD EPYC 7763 64-Core Processor | 1/1 | 187.92 / **187.92** / 187.92 | 54.12 / **54.12** / 54.12 | 3.47x (not assessed) | 6.20x (not assessed) | 2.56x (not assessed) | native |
| XTLS/Xray-core | INTEL(R) XEON(R) PLATINUM 8573C | 1/1 | 61.44 / **61.44** / 61.44 | 45.25 / **45.25** / 45.25 | 1.36x (not assessed) | 1.37x (not assessed) | 1.24x (not assessed) | native |
| zeromicro/go-zero | AMD EPYC 9V74 80-Core Processor | 1/1 | 133.46 / **133.46** / 133.46 | 10.31 / **10.31** / 10.31 | 12.94x (not assessed) | 14.36x (not assessed) | 5.92x (not assessed) | native |
| The-Vibe-Company/quivr | Intel(R) Xeon(R) 6975P-C | 1/1 | 59.05 / **59.05** / 59.05 | 6.64 / **6.64** / 6.64 | 8.89x (not assessed) | 9.87x (not assessed) | 3.46x (not assessed) | native |
| grafana/k6 | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| sipeed/picoclaw | - | 0/0 | - | - | - | - | - | same-work: acceptance reported typecheck diagnostics on golangci (1) |
| kubernetes/minikube | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| AlistGo/alist | - | 0/0 | - | - | - | - | - | same-work: acceptance reported typecheck diagnostics on golangci (1) |
| 1Panel-dev/1Panel | - | 0/0 | - | - | - | - | - | same-work: acceptance reported typecheck diagnostics on golangci (1) |
| prometheus/prometheus | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| vxcontrol/pentagi | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| JuliusBrussee/caveman | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| v2ray/v2ray-core | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| alibaba/open-code-review | AMD EPYC 9V74 80-Core Processor | 1/1 | 64.75 / **64.75** / 64.75 | 5.70 / **5.70** / 5.70 | 11.36x (not assessed) | 11.85x (not assessed) | 5.35x (not assessed) | native |
| usememos/memos | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| restic/restic | Intel(R) Xeon(R) 6973P-C | 1/1 | 70.74 / **70.74** / 70.74 | 7.37 / **7.37** / 7.37 | 9.60x (not assessed) | 10.85x (not assessed) | 5.38x (not assessed) | native |
| helm/helm | Intel(R) Xeon(R) 6975P-C | 1/1 | 108.56 / **108.56** / 108.56 | 9.72 / **9.72** / 9.72 | 11.17x (not assessed) | 12.06x (not assessed) | 7.90x (not assessed) | native |
| syncthing/syncthing | - | 0/0 | - | - | - | - | - | same-work: acceptance reported typecheck diagnostics on golangci (1) |
| derailed/k9s | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| gogs/gogs | Intel(R) Xeon(R) 6973P-C | 1/1 | 67.78 / **67.78** / 67.78 | 7.81 / **7.81** / 7.81 | 8.68x (not assessed) | 8.77x (not assessed) | 1.86x (not assessed) | native |
| juanfont/headscale | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| TheAlgorithms/Go | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=0) |
| docker/compose | AMD EPYC 7763 64-Core Processor | 1/1 | 69.78 / **69.78** / 69.78 | 9.41 / **9.41** / 9.41 | 7.42x (not assessed) | 8.41x (not assessed) | 4.61x (not assessed) | native |
| wailsapp/wails | - | 0/0 | - | - | - | - | - | same-work: acceptance reported typecheck diagnostics on golangci (1) |
| caddyserver/caddy | AMD EPYC 9V74 80-Core Processor | 1/1 | 64.38 / **64.38** / 64.38 | 8.09 / **8.09** / 8.09 | 7.96x (not assessed) | 8.49x (not assessed) | 5.26x (not assessed) | native |
| gofiber/fiber | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| fatedier/frp | - | 0/0 | - | - | - | - | - | same-work: acceptance reported typecheck diagnostics on golangci (1) |
| beego/beego | AMD EPYC 9V74 80-Core Processor | 1/1 | 66.20 / **66.20** / 66.20 | 34.06 / **34.06** / 34.06 | 1.94x (not assessed) | 3.98x (not assessed) | 3.84x (not assessed) | native |
| github/github-mcp-server | Intel(R) Xeon(R) 6975P-C | 1/1 | 47.79 / **47.79** / 47.79 | 6.39 / **6.39** / 6.39 | 7.48x (not assessed) | 8.83x (not assessed) | 2.98x (not assessed) | native |
| binwiederhier/ntfy | - | 0/0 | - | - | - | - | - | same-work: acceptance reported typecheck diagnostics on golangci (1) |
| danielmiessler/Fabric | AMD EPYC 9V45 96-Core Processor | 1/1 | 136.56 / **136.56** / 136.56 | 34.33 / **34.33** / 34.33 | 3.98x (not assessed) | 8.87x (not assessed) | 6.41x (not assessed) | native |
| segmentio/kafka-go | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=0) |
| schollz/croc | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| gitleaks/gitleaks | AMD EPYC 7763 64-Core Processor | 1/1 | 32.54 / **32.54** / 32.54 | 4.34 / **4.34** / 4.34 | 7.50x (not assessed) | 8.21x (not assessed) | 2.04x (not assessed) | native |
| go-gorm/gorm | Intel(R) Xeon(R) 6975P-C | 1/1 | 38.44 / **38.44** / 38.44 | 29.20 / **29.20** / 29.20 | 1.32x (not assessed) | 2.02x (not assessed) | 1.49x (not assessed) | native |
| evanw/esbuild | Intel(R) Xeon(R) 6975P-C | 1/1 | 18.52 / **18.52** / 18.52 | 2.81 / **2.81** / 2.81 | 6.59x (not assessed) | 7.32x (not assessed) | 2.18x (not assessed) | native |
| nektos/act | Intel(R) Xeon(R) 6975P-C | 1/1 | 30.32 / **30.32** / 30.32 | 3.50 / **3.50** / 3.50 | 8.66x (not assessed) | 8.83x (not assessed) | 2.73x (not assessed) | native |
| IceWhaleTech/CasaOS | - | 0/0 | - | - | - | - | - | same-work: acceptance reported typecheck diagnostics on golangci (1) |
| wagoodman/dive | Intel(R) Xeon(R) Platinum 8370C CPU @ 2.80GHz | 1/1 | 45.30 / **45.30** / 45.30 | 5.94 / **5.94** / 5.94 | 7.63x (not assessed) | 8.84x (not assessed) | 3.86x (not assessed) | native |
| robertkrimen/otto | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=0) |
| charmbracelet/bubbletea | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| iawia002/lux | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=0) |
| abiosoft/colima | Intel(R) Xeon(R) 6975P-C | 1/1 | 14.01 / **14.01** / 14.01 | 1.89 / **1.89** / 1.89 | 7.41x (not assessed) | 7.95x (not assessed) | 2.52x (not assessed) | native |
| labstack/echo | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| chubin/wttr.in | - | 0/0 | - | - | - | - | - | same-work: acceptance reported typecheck diagnostics on golangci (1) |
| gin-gonic/gin | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| micro-editor/micro | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| junegunn/fzf | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| jesseduffield/lazydocker | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=0) |
| go-playground/validator | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| ehang-io/nps | - | 0/0 | - | - | - | - | - | same-work: acceptance reported typecheck diagnostics on golangci (2) |
| 99designs/aws-vault | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=0) |
| glanceapp/glance | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| spf13/cobra | Intel(R) Xeon(R) 6973P-C | 1/1 | 10.15 / **10.15** / 10.15 | 2.23 / **2.23** / 2.23 | 4.55x (not assessed) | 7.08x (not assessed) | 2.18x (not assessed) | native |
| spf13/viper | AMD EPYC 9V45 96-Core Processor | 1/1 | 13.97 / **13.97** / 13.97 | 1.92 / **1.92** / 1.92 | 7.28x (not assessed) | 7.66x (not assessed) | 3.62x (not assessed) | native |
| avelino/awesome-go | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| XIU2/CloudflareSpeedTest | AMD EPYC 9V74 80-Core Processor | 1/1 | 13.37 / **13.37** / 13.37 | 2.02 / **2.02** / 2.02 | 6.62x (not assessed) | 7.28x (not assessed) | 2.84x (not assessed) | native |
| FiloSottile/mkcert | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |

## Per-repository results — edit

| Repository | CPU model | N (gl/vx) | golangci wall min/med/max (s) | vxc wall min/med/max (s) | Wall ratio | CPU ratio | Mem ratio | Status |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| pingcap/tidb | - | 0/0 | - | - | - | - | - | same-work: acceptance reported typecheck diagnostics on golangci (1) |
| traefik/traefik | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| gohugoio/hugo | AMD EPYC 9V45 96-Core Processor | 1/1 | 2.62 / **2.62** / 2.62 | 1.22 / **1.22** / 1.22 | 2.15x (not assessed) | 2.41x (not assessed) | 2.44x (not assessed) | native |
| tailscale/tailscale | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| kubernetes/kubernetes | Intel(R) Xeon(R) 6975P-C | 1/1 | 27.87 / **27.87** / 27.87 | 7.12 / **7.12** / 7.12 | 3.91x (not assessed) | 4.03x (not assessed) | 11.68x (not assessed) | native |
| hashicorp/vault | Intel(R) Xeon(R) 6975P-C | 1/1 | 27.84 / **27.84** / 27.84 | 6.87 / **6.87** / 6.87 | 4.05x (not assessed) | 4.98x (not assessed) | 3.35x (not assessed) | native |
| istio/istio | AMD EPYC 9V45 96-Core Processor | 1/1 | 4.31 / **4.31** / 4.31 | 1.80 / **1.80** / 1.80 | 2.39x (not assessed) | 3.19x (not assessed) | 3.21x (not assessed) | native |
| k3s-io/k3s | AMD EPYC 9V74 80-Core Processor | 1/1 | 5.24 / **5.24** / 5.24 | 1.91 / **1.91** / 1.91 | 2.74x (not assessed) | 4.12x (not assessed) | 3.56x (not assessed) | native |
| cockroachdb/cockroach | - | 0/0 | - | - | - | - | - | same-work: acceptance reported typecheck diagnostics on golangci (1) |
| netdata/netdata | - | 0/0 | - | - | - | - | - | same-work: acceptance reported typecheck diagnostics on golangci (1) |
| moby/moby | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| milvus-io/milvus | - | 0/0 | - | - | - | - | - | same-work: acceptance reported typecheck diagnostics on golangci (1) |
| aquasecurity/trivy | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| go-gitea/gitea | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| yetone/magpie | - | 0/0 | - | - | - | - | - | same-work: acceptance reported typecheck diagnostics on golangci (1) |
| mudler/LocalAI | - | 0/0 | - | - | - | - | - | same-work: parity run failed: golangci, vxc-readthrough |
| seaweedfs/seaweedfs | - | 0/0 | - | - | - | - | - | same-work: acceptance reported typecheck diagnostics on golangci (1) |
| Tencent/WeKnora | - | 0/0 | - | - | - | - | - | same-work: cold normalized diagnostics differ between tools; edit normalized diagnostics differ between tools; noop normalized diag |
| infiniflow/ragflow | - | 0/0 | - | - | - | - | - | same-work: acceptance reported typecheck diagnostics on golangci (1) |
| harness/harness | - | 0/0 | - | - | - | - | - | same-work: acceptance reported typecheck diagnostics on golangci (1) |
| Wei-Shaw/sub2api | INTEL(R) XEON(R) PLATINUM 8573C | 1/1 | 100.12 / **100.12** / 100.12 | 22.42 / **22.42** / 22.42 | 4.47x (not assessed) | 3.00x (not assessed) | 1.98x (not assessed) | native |
| photoprism/photoprism | - | 0/0 | - | - | - | - | - | same-work: acceptance reported typecheck diagnostics on golangci (3) |
| netbirdio/netbird | - | 0/0 | - | - | - | - | - | same-work: acceptance reported typecheck diagnostics on golangci (2) |
| multica-ai/multica | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| router-for-me/CLIProxyAPI | INTEL(R) XEON(R) PLATINUM 8573C | 1/1 | 33.73 / **33.73** / 33.73 | 15.59 / **15.59** / 15.59 | 2.16x (not assessed) | 2.15x (not assessed) | 1.89x (not assessed) | native |
| hashicorp/consul | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| hashicorp/terraform | AMD EPYC 9V45 96-Core Processor | 1/1 | 4.13 / **4.13** / 4.13 | 1.48 / **1.48** / 1.48 | 2.79x (not assessed) | 4.43x (not assessed) | 4.07x (not assessed) | native |
| opentofu/opentofu | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| halfrost/LeetCode-Go | AMD EPYC 9V45 96-Core Processor | 1/1 | 1.01 / **1.01** / 1.01 | 0.86 / **0.86** / 0.86 | 1.17x (not assessed) | 1.57x (not assessed) | 1.14x (not assessed) | native |
| goharbor/harbor | - | 0/0 | - | - | - | - | - | same-work: acceptance reported typecheck diagnostics on golangci (1) |
| podman-container-tools/podman | - | 0/0 | - | - | - | - | - | same-work: acceptance reported typecheck diagnostics on golangci (1) |
| ethereum/go-ethereum | INTEL(R) XEON(R) PLATINUM 8573C | 1/1 | 5.10 / **5.10** / 5.10 | 1.25 / **1.25** / 1.25 | 4.08x (not assessed) | 6.11x (not assessed) | 3.46x (not assessed) | native |
| jesseduffield/lazygit | Intel(R) Xeon(R) 6975P-C | 1/1 | 7.20 / **7.20** / 7.20 | 2.08 / **2.08** / 2.08 | 3.46x (not assessed) | 3.45x (not assessed) | 2.71x (not assessed) | native |
| v2fly/v2ray-core | - | 0/0 | - | - | - | - | - | same-work: cold normalized diagnostics differ between tools; edit normalized diagnostics differ between tools; noop normalized diag |
| SagerNet/sing-box | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| rclone/rclone | AMD EPYC 9V74 80-Core Processor | 1/1 | 8.23 / **8.23** / 8.23 | 1.69 / **1.69** / 1.69 | 4.87x (not assessed) | 7.05x (not assessed) | 4.63x (not assessed) | native |
| ollama/ollama | AMD EPYC 9V45 96-Core Processor | 1/1 | 9.12 / **9.12** / 9.12 | 0.73 / **0.73** / 0.73 | 12.49x (not assessed) | 19.89x (not assessed) | 9.14x (not assessed) | native |
| QuantumNous/new-api | - | 0/0 | - | - | - | - | - | same-work: acceptance reported typecheck diagnostics on golangci (1) |
| MHSanaei/3x-ui | - | 0/0 | - | - | - | - | - | same-work: acceptance reported typecheck diagnostics on golangci (1) |
| cli/cli | Intel(R) Xeon(R) 6975P-C | 1/1 | 3.39 / **3.39** / 3.39 | 0.55 / **0.55** / 0.55 | 6.16x (not assessed) | 8.97x (not assessed) | 4.53x (not assessed) | native |
| projectdiscovery/nuclei | AMD EPYC 9V45 96-Core Processor | 1/1 | 6.02 / **6.02** / 6.02 | 2.16 / **2.16** / 2.16 | 2.79x (not assessed) | 3.99x (not assessed) | 3.45x (not assessed) | native |
| etcd-io/etcd | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| authelia/authelia | AMD EPYC 7763 64-Core Processor | 1/1 | 14.85 / **14.85** / 14.85 | 5.91 / **5.91** / 5.91 | 2.51x (not assessed) | 2.49x (not assessed) | 1.34x (not assessed) | native |
| XTLS/Xray-core | INTEL(R) XEON(R) PLATINUM 8573C | 1/1 | 4.08 / **4.08** / 4.08 | 2.22 / **2.22** / 2.22 | 1.84x (not assessed) | 1.95x (not assessed) | 1.88x (not assessed) | native |
| zeromicro/go-zero | AMD EPYC 9V74 80-Core Processor | 1/1 | 3.62 / **3.62** / 3.62 | 1.04 / **1.04** / 1.04 | 3.48x (not assessed) | 5.45x (not assessed) | 6.14x (not assessed) | native |
| The-Vibe-Company/quivr | Intel(R) Xeon(R) 6975P-C | 1/1 | 1.28 / **1.28** / 1.28 | 0.55 / **0.55** / 0.55 | 2.33x (not assessed) | 3.33x (not assessed) | 2.63x (not assessed) | native |
| grafana/k6 | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| sipeed/picoclaw | - | 0/0 | - | - | - | - | - | same-work: acceptance reported typecheck diagnostics on golangci (1) |
| kubernetes/minikube | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| AlistGo/alist | - | 0/0 | - | - | - | - | - | same-work: acceptance reported typecheck diagnostics on golangci (1) |
| 1Panel-dev/1Panel | - | 0/0 | - | - | - | - | - | same-work: acceptance reported typecheck diagnostics on golangci (1) |
| prometheus/prometheus | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| vxcontrol/pentagi | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| JuliusBrussee/caveman | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| v2ray/v2ray-core | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| alibaba/open-code-review | AMD EPYC 9V74 80-Core Processor | 1/1 | 2.12 / **2.12** / 2.12 | 1.09 / **1.09** / 1.09 | 1.95x (not assessed) | 2.53x (not assessed) | 2.13x (not assessed) | native |
| usememos/memos | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| restic/restic | Intel(R) Xeon(R) 6973P-C | 1/1 | 3.01 / **3.01** / 3.01 | 0.95 / **0.95** / 0.95 | 3.17x (not assessed) | 3.98x (not assessed) | 2.51x (not assessed) | native |
| helm/helm | Intel(R) Xeon(R) 6975P-C | 1/1 | 8.70 / **8.70** / 8.70 | 1.31 / **1.31** / 1.31 | 6.64x (not assessed) | 8.34x (not assessed) | 6.49x (not assessed) | native |
| syncthing/syncthing | - | 0/0 | - | - | - | - | - | same-work: acceptance reported typecheck diagnostics on golangci (1) |
| derailed/k9s | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| gogs/gogs | Intel(R) Xeon(R) 6973P-C | 1/1 | 4.23 / **4.23** / 4.23 | 2.03 / **2.03** / 2.03 | 2.08x (not assessed) | 2.82x (not assessed) | 1.76x (not assessed) | native |
| juanfont/headscale | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| TheAlgorithms/Go | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=0) |
| docker/compose | AMD EPYC 7763 64-Core Processor | 1/1 | 7.63 / **7.63** / 7.63 | 2.33 / **2.33** / 2.33 | 3.27x (not assessed) | 2.07x (not assessed) | 1.94x (not assessed) | native |
| wailsapp/wails | - | 0/0 | - | - | - | - | - | same-work: acceptance reported typecheck diagnostics on golangci (1) |
| caddyserver/caddy | AMD EPYC 9V74 80-Core Processor | 1/1 | 6.72 / **6.72** / 6.72 | 2.51 / **2.51** / 2.51 | 2.68x (not assessed) | 3.35x (not assessed) | 2.97x (not assessed) | native |
| gofiber/fiber | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| fatedier/frp | - | 0/0 | - | - | - | - | - | same-work: acceptance reported typecheck diagnostics on golangci (1) |
| beego/beego | AMD EPYC 9V74 80-Core Processor | 1/1 | 0.77 / **0.77** / 0.77 | 0.41 / **0.41** / 0.41 | 1.88x (not assessed) | 2.32x (not assessed) | 1.51x (not assessed) | native |
| github/github-mcp-server | Intel(R) Xeon(R) 6975P-C | 1/1 | 1.04 / **1.04** / 1.04 | 0.38 / **0.38** / 0.38 | 2.74x (not assessed) | 3.13x (not assessed) | 1.47x (not assessed) | native |
| binwiederhier/ntfy | - | 0/0 | - | - | - | - | - | same-work: acceptance reported typecheck diagnostics on golangci (1) |
| danielmiessler/Fabric | AMD EPYC 9V45 96-Core Processor | 1/1 | 2.40 / **2.40** / 2.40 | 1.06 / **1.06** / 1.06 | 2.26x (not assessed) | 2.77x (not assessed) | 2.60x (not assessed) | native |
| segmentio/kafka-go | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=0) |
| schollz/croc | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| gitleaks/gitleaks | AMD EPYC 7763 64-Core Processor | 1/1 | 0.94 / **0.94** / 0.94 | 0.24 / **0.24** / 0.24 | 3.92x (not assessed) | 5.96x (not assessed) | 4.33x (not assessed) | native |
| go-gorm/gorm | Intel(R) Xeon(R) 6975P-C | 1/1 | 1.65 / **1.65** / 1.65 | 0.56 / **0.56** / 0.56 | 2.95x (not assessed) | 2.49x (not assessed) | 1.48x (not assessed) | native |
| evanw/esbuild | Intel(R) Xeon(R) 6975P-C | 1/1 | 0.70 / **0.70** / 0.70 | 0.25 / **0.25** / 0.25 | 2.80x (not assessed) | 3.70x (not assessed) | 1.64x (not assessed) | native |
| nektos/act | Intel(R) Xeon(R) 6975P-C | 1/1 | 0.82 / **0.82** / 0.82 | 0.25 / **0.25** / 0.25 | 3.28x (not assessed) | 3.59x (not assessed) | 1.43x (not assessed) | native |
| IceWhaleTech/CasaOS | - | 0/0 | - | - | - | - | - | same-work: acceptance reported typecheck diagnostics on golangci (1) |
| wagoodman/dive | Intel(R) Xeon(R) Platinum 8370C CPU @ 2.80GHz | 1/1 | 1.45 / **1.45** / 1.45 | 0.39 / **0.39** / 0.39 | 3.72x (not assessed) | 5.71x (not assessed) | 3.45x (not assessed) | native |
| robertkrimen/otto | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=0) |
| charmbracelet/bubbletea | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| iawia002/lux | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=0) |
| abiosoft/colima | Intel(R) Xeon(R) 6975P-C | 1/1 | 0.80 / **0.80** / 0.80 | 0.24 / **0.24** / 0.24 | 3.33x (not assessed) | 3.56x (not assessed) | 2.15x (not assessed) | native |
| labstack/echo | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| chubin/wttr.in | - | 0/0 | - | - | - | - | - | same-work: acceptance reported typecheck diagnostics on golangci (1) |
| gin-gonic/gin | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| micro-editor/micro | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| junegunn/fzf | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| jesseduffield/lazydocker | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=0) |
| go-playground/validator | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| ehang-io/nps | - | 0/0 | - | - | - | - | - | same-work: acceptance reported typecheck diagnostics on golangci (2) |
| 99designs/aws-vault | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=0) |
| glanceapp/glance | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| spf13/cobra | Intel(R) Xeon(R) 6973P-C | 1/1 | 1.53 / **1.53** / 1.53 | 0.41 / **0.41** / 0.41 | 3.73x (not assessed) | 4.12x (not assessed) | 1.50x (not assessed) | native |
| spf13/viper | AMD EPYC 9V45 96-Core Processor | 1/1 | 1.79 / **1.79** / 1.79 | 0.26 / **0.26** / 0.26 | 6.88x (not assessed) | 6.93x (not assessed) | 2.55x (not assessed) | native |
| avelino/awesome-go | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| XIU2/CloudflareSpeedTest | AMD EPYC 9V74 80-Core Processor | 1/1 | 0.46 / **0.46** / 0.46 | 0.15 / **0.15** / 0.15 | 3.07x (not assessed) | 3.55x (not assessed) | 2.14x (not assessed) | native |
| FiloSottile/mkcert | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |

## Per-repository results — noop

| Repository | CPU model | N (gl/vx) | golangci wall min/med/max (s) | vxc wall min/med/max (s) | Wall ratio | CPU ratio | Mem ratio | Status |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| pingcap/tidb | - | 0/0 | - | - | - | - | - | same-work: acceptance reported typecheck diagnostics on golangci (1) |
| traefik/traefik | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| gohugoio/hugo | AMD EPYC 9V45 96-Core Processor | 1/1 | 1.23 / **1.23** / 1.23 | 0.64 / **0.64** / 0.64 | 1.92x (not assessed) | 2.23x (not assessed) | 1.04x (not assessed) | native |
| tailscale/tailscale | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| kubernetes/kubernetes | Intel(R) Xeon(R) 6975P-C | 1/1 | 5.03 / **5.03** / 5.03 | 2.99 / **2.99** / 2.99 | 1.68x (not assessed) | 1.92x (not assessed) | 0.82x (not assessed) | native |
| hashicorp/vault | Intel(R) Xeon(R) 6975P-C | 1/1 | 2.64 / **2.64** / 2.64 | 1.08 / **1.08** / 1.08 | 2.44x (not assessed) | 3.07x (not assessed) | 1.19x (not assessed) | native |
| istio/istio | AMD EPYC 9V45 96-Core Processor | 1/1 | 2.10 / **2.10** / 2.10 | 1.15 / **1.15** / 1.15 | 1.83x (not assessed) | 2.28x (not assessed) | 1.11x (not assessed) | native |
| k3s-io/k3s | AMD EPYC 9V74 80-Core Processor | 1/1 | 2.10 / **2.10** / 2.10 | 0.91 / **0.91** / 0.91 | 2.31x (not assessed) | 2.96x (not assessed) | 1.44x (not assessed) | native |
| cockroachdb/cockroach | - | 0/0 | - | - | - | - | - | same-work: acceptance reported typecheck diagnostics on golangci (1) |
| netdata/netdata | - | 0/0 | - | - | - | - | - | same-work: acceptance reported typecheck diagnostics on golangci (1) |
| moby/moby | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| milvus-io/milvus | - | 0/0 | - | - | - | - | - | same-work: acceptance reported typecheck diagnostics on golangci (1) |
| aquasecurity/trivy | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| go-gitea/gitea | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| yetone/magpie | - | 0/0 | - | - | - | - | - | same-work: acceptance reported typecheck diagnostics on golangci (1) |
| mudler/LocalAI | - | 0/0 | - | - | - | - | - | same-work: parity run failed: golangci, vxc-readthrough |
| seaweedfs/seaweedfs | - | 0/0 | - | - | - | - | - | same-work: acceptance reported typecheck diagnostics on golangci (1) |
| Tencent/WeKnora | - | 0/0 | - | - | - | - | - | same-work: cold normalized diagnostics differ between tools; edit normalized diagnostics differ between tools; noop normalized diag |
| infiniflow/ragflow | - | 0/0 | - | - | - | - | - | same-work: acceptance reported typecheck diagnostics on golangci (1) |
| harness/harness | - | 0/0 | - | - | - | - | - | same-work: acceptance reported typecheck diagnostics on golangci (1) |
| Wei-Shaw/sub2api | INTEL(R) XEON(R) PLATINUM 8573C | 1/1 | 2.19 / **2.19** / 2.19 | 0.80 / **0.80** / 0.80 | 2.74x (not assessed) | 3.34x (not assessed) | 1.18x (not assessed) | native |
| photoprism/photoprism | - | 0/0 | - | - | - | - | - | same-work: acceptance reported typecheck diagnostics on golangci (3) |
| netbirdio/netbird | - | 0/0 | - | - | - | - | - | same-work: acceptance reported typecheck diagnostics on golangci (2) |
| multica-ai/multica | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| router-for-me/CLIProxyAPI | INTEL(R) XEON(R) PLATINUM 8573C | 1/1 | 2.41 / **2.41** / 2.41 | 1.33 / **1.33** / 1.33 | 1.81x (not assessed) | 1.95x (not assessed) | 0.65x (not assessed) | native |
| hashicorp/consul | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| hashicorp/terraform | AMD EPYC 9V45 96-Core Processor | 1/1 | 1.55 / **1.55** / 1.55 | 1.11 / **1.11** / 1.11 | 1.40x (not assessed) | 1.91x (not assessed) | 0.60x (not assessed) | native |
| opentofu/opentofu | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| halfrost/LeetCode-Go | AMD EPYC 9V45 96-Core Processor | 1/1 | 0.95 / **0.95** / 0.95 | 0.73 / **0.73** / 0.73 | 1.30x (not assessed) | 1.75x (not assessed) | 1.31x (not assessed) | native |
| goharbor/harbor | - | 0/0 | - | - | - | - | - | same-work: acceptance reported typecheck diagnostics on golangci (1) |
| podman-container-tools/podman | - | 0/0 | - | - | - | - | - | same-work: acceptance reported typecheck diagnostics on golangci (1) |
| ethereum/go-ethereum | INTEL(R) XEON(R) PLATINUM 8573C | 1/1 | 1.34 / **1.34** / 1.34 | 1.17 / **1.17** / 1.17 | 1.15x (not assessed) | 1.45x (not assessed) | 0.67x (not assessed) | native |
| jesseduffield/lazygit | Intel(R) Xeon(R) 6975P-C | 1/1 | 0.45 / **0.45** / 0.45 | 0.23 / **0.23** / 0.23 | 1.96x (not assessed) | 2.14x (not assessed) | 1.61x (not assessed) | native |
| v2fly/v2ray-core | - | 0/0 | - | - | - | - | - | same-work: cold normalized diagnostics differ between tools; edit normalized diagnostics differ between tools; noop normalized diag |
| SagerNet/sing-box | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| rclone/rclone | AMD EPYC 9V74 80-Core Processor | 1/1 | 1.77 / **1.77** / 1.77 | 1.30 / **1.30** / 1.30 | 1.36x (not assessed) | 1.50x (not assessed) | 0.65x (not assessed) | native |
| ollama/ollama | AMD EPYC 9V45 96-Core Processor | 1/1 | 0.68 / **0.68** / 0.68 | 0.48 / **0.48** / 0.48 | 1.42x (not assessed) | 1.55x (not assessed) | 0.87x (not assessed) | native |
| QuantumNous/new-api | - | 0/0 | - | - | - | - | - | same-work: acceptance reported typecheck diagnostics on golangci (1) |
| MHSanaei/3x-ui | - | 0/0 | - | - | - | - | - | same-work: acceptance reported typecheck diagnostics on golangci (1) |
| cli/cli | Intel(R) Xeon(R) 6975P-C | 1/1 | 1.07 / **1.07** / 1.07 | 0.40 / **0.40** / 0.40 | 2.67x (not assessed) | 2.83x (not assessed) | 1.59x (not assessed) | native |
| projectdiscovery/nuclei | AMD EPYC 9V45 96-Core Processor | 1/1 | 1.65 / **1.65** / 1.65 | 0.72 / **0.72** / 0.72 | 2.29x (not assessed) | 2.95x (not assessed) | 1.36x (not assessed) | native |
| etcd-io/etcd | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| authelia/authelia | AMD EPYC 7763 64-Core Processor | 1/1 | 1.57 / **1.57** / 1.57 | 0.73 / **0.73** / 0.73 | 2.15x (not assessed) | 2.03x (not assessed) | 1.13x (not assessed) | native |
| XTLS/Xray-core | INTEL(R) XEON(R) PLATINUM 8573C | 1/1 | 0.93 / **0.93** / 0.93 | 0.50 / **0.50** / 0.50 | 1.86x (not assessed) | 1.88x (not assessed) | 1.23x (not assessed) | native |
| zeromicro/go-zero | AMD EPYC 9V74 80-Core Processor | 1/1 | 1.12 / **1.12** / 1.12 | 0.45 / **0.45** / 0.45 | 2.49x (not assessed) | 3.18x (not assessed) | 1.35x (not assessed) | native |
| The-Vibe-Company/quivr | Intel(R) Xeon(R) 6975P-C | 1/1 | 0.70 / **0.70** / 0.70 | 0.26 / **0.26** / 0.26 | 2.69x (not assessed) | 3.26x (not assessed) | 1.34x (not assessed) | native |
| grafana/k6 | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| sipeed/picoclaw | - | 0/0 | - | - | - | - | - | same-work: acceptance reported typecheck diagnostics on golangci (1) |
| kubernetes/minikube | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| AlistGo/alist | - | 0/0 | - | - | - | - | - | same-work: acceptance reported typecheck diagnostics on golangci (1) |
| 1Panel-dev/1Panel | - | 0/0 | - | - | - | - | - | same-work: acceptance reported typecheck diagnostics on golangci (1) |
| prometheus/prometheus | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| vxcontrol/pentagi | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| JuliusBrussee/caveman | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| v2ray/v2ray-core | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| alibaba/open-code-review | AMD EPYC 9V74 80-Core Processor | 1/1 | 0.76 / **0.76** / 0.76 | 0.25 / **0.25** / 0.25 | 3.04x (not assessed) | 3.24x (not assessed) | 1.41x (not assessed) | native |
| usememos/memos | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| restic/restic | Intel(R) Xeon(R) 6973P-C | 1/1 | 0.70 / **0.70** / 0.70 | 0.29 / **0.29** / 0.29 | 2.41x (not assessed) | 2.79x (not assessed) | 1.38x (not assessed) | native |
| helm/helm | Intel(R) Xeon(R) 6975P-C | 1/1 | 0.95 / **0.95** / 0.95 | 0.31 / **0.31** / 0.31 | 3.06x (not assessed) | 3.25x (not assessed) | 1.31x (not assessed) | native |
| syncthing/syncthing | - | 0/0 | - | - | - | - | - | same-work: acceptance reported typecheck diagnostics on golangci (1) |
| derailed/k9s | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| gogs/gogs | Intel(R) Xeon(R) 6973P-C | 1/1 | 0.75 / **0.75** / 0.75 | 0.21 / **0.21** / 0.21 | 3.57x (not assessed) | 4.57x (not assessed) | 1.38x (not assessed) | native |
| juanfont/headscale | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| TheAlgorithms/Go | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=0) |
| docker/compose | AMD EPYC 7763 64-Core Processor | 1/1 | 1.23 / **1.23** / 1.23 | 0.38 / **0.38** / 0.38 | 3.24x (not assessed) | 2.59x (not assessed) | 1.62x (not assessed) | native |
| wailsapp/wails | - | 0/0 | - | - | - | - | - | same-work: acceptance reported typecheck diagnostics on golangci (1) |
| caddyserver/caddy | AMD EPYC 9V74 80-Core Processor | 1/1 | 0.69 / **0.69** / 0.69 | 0.26 / **0.26** / 0.26 | 2.65x (not assessed) | 3.48x (not assessed) | 1.45x (not assessed) | native |
| gofiber/fiber | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| fatedier/frp | - | 0/0 | - | - | - | - | - | same-work: acceptance reported typecheck diagnostics on golangci (1) |
| beego/beego | AMD EPYC 9V74 80-Core Processor | 1/1 | 0.54 / **0.54** / 0.54 | 0.27 / **0.27** / 0.27 | 2.00x (not assessed) | 2.48x (not assessed) | 1.64x (not assessed) | native |
| github/github-mcp-server | Intel(R) Xeon(R) 6975P-C | 1/1 | 0.70 / **0.70** / 0.70 | 0.18 / **0.18** / 0.18 | 3.89x (not assessed) | 4.16x (not assessed) | 1.91x (not assessed) | native |
| binwiederhier/ntfy | - | 0/0 | - | - | - | - | - | same-work: acceptance reported typecheck diagnostics on golangci (1) |
| danielmiessler/Fabric | AMD EPYC 9V45 96-Core Processor | 1/1 | 0.70 / **0.70** / 0.70 | 0.31 / **0.31** / 0.31 | 2.26x (not assessed) | 2.97x (not assessed) | 1.40x (not assessed) | native |
| segmentio/kafka-go | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=0) |
| schollz/croc | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| gitleaks/gitleaks | AMD EPYC 7763 64-Core Processor | 1/1 | 0.45 / **0.45** / 0.45 | 0.15 / **0.15** / 0.15 | 3.00x (not assessed) | 3.88x (not assessed) | 2.42x (not assessed) | native |
| go-gorm/gorm | Intel(R) Xeon(R) 6975P-C | 1/1 | 0.50 / **0.50** / 0.50 | 0.11 / **0.11** / 0.11 | 4.55x (not assessed) | 3.79x (not assessed) | 3.12x (not assessed) | native |
| evanw/esbuild | Intel(R) Xeon(R) 6975P-C | 1/1 | 0.39 / **0.39** / 0.39 | 0.11 / **0.11** / 0.11 | 3.55x (not assessed) | 5.00x (not assessed) | 2.03x (not assessed) | native |
| nektos/act | Intel(R) Xeon(R) 6975P-C | 1/1 | 0.61 / **0.61** / 0.61 | 0.12 / **0.12** / 0.12 | 5.08x (not assessed) | 4.81x (not assessed) | 2.03x (not assessed) | native |
| IceWhaleTech/CasaOS | - | 0/0 | - | - | - | - | - | same-work: acceptance reported typecheck diagnostics on golangci (1) |
| wagoodman/dive | Intel(R) Xeon(R) Platinum 8370C CPU @ 2.80GHz | 1/1 | 0.60 / **0.60** / 0.60 | 0.19 / **0.19** / 0.19 | 3.16x (not assessed) | 3.77x (not assessed) | 1.77x (not assessed) | native |
| robertkrimen/otto | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=0) |
| charmbracelet/bubbletea | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| iawia002/lux | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=0) |
| abiosoft/colima | Intel(R) Xeon(R) 6975P-C | 1/1 | 0.46 / **0.46** / 0.46 | 0.07 / **0.07** / 0.07 | 6.57x (not assessed) | 7.64x (not assessed) | 3.25x (not assessed) | native |
| labstack/echo | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| chubin/wttr.in | - | 0/0 | - | - | - | - | - | same-work: acceptance reported typecheck diagnostics on golangci (1) |
| gin-gonic/gin | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| micro-editor/micro | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| junegunn/fzf | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| jesseduffield/lazydocker | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=0) |
| go-playground/validator | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| ehang-io/nps | - | 0/0 | - | - | - | - | - | same-work: acceptance reported typecheck diagnostics on golangci (2) |
| 99designs/aws-vault | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=0) |
| glanceapp/glance | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| spf13/cobra | Intel(R) Xeon(R) 6973P-C | 1/1 | 0.49 / **0.49** / 0.49 | 0.07 / **0.07** / 0.07 | 7.00x (not assessed) | 7.00x (not assessed) | 2.98x (not assessed) | native |
| spf13/viper | AMD EPYC 9V45 96-Core Processor | 1/1 | 0.46 / **0.46** / 0.46 | 0.07 / **0.07** / 0.07 | 6.57x (not assessed) | 6.13x (not assessed) | 3.27x (not assessed) | native |
| avelino/awesome-go | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |
| XIU2/CloudflareSpeedTest | AMD EPYC 9V74 80-Core Processor | 1/1 | 0.28 / **0.28** / 0.28 | 0.05 / **0.05** / 0.05 | 5.60x (not assessed) | 6.50x (not assessed) | 3.44x (not assessed) | native |
| FiloSottile/mkcert | - | 0/0 | - | - | - | - | - | missing: missing records (golangci=0, vxc=1) |

## Not comparable repositories (63)

| Repository | Kind | Reason |
| --- | --- | --- |
| pingcap/tidb | same-work | acceptance reported typecheck diagnostics on golangci (1) |
| traefik/traefik | missing | missing records (golangci=0, vxc=1) |
| tailscale/tailscale | missing | missing records (golangci=0, vxc=1) |
| cockroachdb/cockroach | same-work | acceptance reported typecheck diagnostics on golangci (1) |
| netdata/netdata | same-work | acceptance reported typecheck diagnostics on golangci (1) |
| moby/moby | missing | missing records (golangci=0, vxc=1) |
| milvus-io/milvus | same-work | acceptance reported typecheck diagnostics on golangci (1) |
| aquasecurity/trivy | missing | missing records (golangci=0, vxc=1) |
| go-gitea/gitea | missing | missing records (golangci=0, vxc=1) |
| yetone/magpie | same-work | acceptance reported typecheck diagnostics on golangci (1) |
| mudler/LocalAI | same-work | parity run failed: golangci, vxc-readthrough |
| seaweedfs/seaweedfs | same-work | acceptance reported typecheck diagnostics on golangci (1) |
| Tencent/WeKnora | same-work | cold normalized diagnostics differ between tools; edit normalized diagnostics differ between tools; noop normalized diagnostics differ between tools |
| infiniflow/ragflow | same-work | acceptance reported typecheck diagnostics on golangci (1) |
| harness/harness | same-work | acceptance reported typecheck diagnostics on golangci (1) |
| photoprism/photoprism | same-work | acceptance reported typecheck diagnostics on golangci (3) |
| netbirdio/netbird | same-work | acceptance reported typecheck diagnostics on golangci (2) |
| multica-ai/multica | missing | missing records (golangci=0, vxc=1) |
| hashicorp/consul | missing | missing records (golangci=0, vxc=1) |
| opentofu/opentofu | missing | missing records (golangci=0, vxc=1) |
| goharbor/harbor | same-work | acceptance reported typecheck diagnostics on golangci (1) |
| podman-container-tools/podman | same-work | acceptance reported typecheck diagnostics on golangci (1) |
| v2fly/v2ray-core | same-work | cold normalized diagnostics differ between tools; edit normalized diagnostics differ between tools; noop normalized diagnostics differ between tools |
| SagerNet/sing-box | missing | missing records (golangci=0, vxc=1) |
| QuantumNous/new-api | same-work | acceptance reported typecheck diagnostics on golangci (1) |
| MHSanaei/3x-ui | same-work | acceptance reported typecheck diagnostics on golangci (1) |
| etcd-io/etcd | missing | missing records (golangci=0, vxc=1) |
| grafana/k6 | missing | missing records (golangci=0, vxc=1) |
| sipeed/picoclaw | same-work | acceptance reported typecheck diagnostics on golangci (1) |
| kubernetes/minikube | missing | missing records (golangci=0, vxc=1) |
| AlistGo/alist | same-work | acceptance reported typecheck diagnostics on golangci (1) |
| 1Panel-dev/1Panel | same-work | acceptance reported typecheck diagnostics on golangci (1) |
| prometheus/prometheus | missing | missing records (golangci=0, vxc=1) |
| vxcontrol/pentagi | missing | missing records (golangci=0, vxc=1) |
| JuliusBrussee/caveman | missing | missing records (golangci=0, vxc=1) |
| v2ray/v2ray-core | missing | missing records (golangci=0, vxc=1) |
| usememos/memos | missing | missing records (golangci=0, vxc=1) |
| syncthing/syncthing | same-work | acceptance reported typecheck diagnostics on golangci (1) |
| derailed/k9s | missing | missing records (golangci=0, vxc=1) |
| juanfont/headscale | missing | missing records (golangci=0, vxc=1) |
| TheAlgorithms/Go | missing | missing records (golangci=0, vxc=0) |
| wailsapp/wails | same-work | acceptance reported typecheck diagnostics on golangci (1) |
| gofiber/fiber | missing | missing records (golangci=0, vxc=1) |
| fatedier/frp | same-work | acceptance reported typecheck diagnostics on golangci (1) |
| binwiederhier/ntfy | same-work | acceptance reported typecheck diagnostics on golangci (1) |
| segmentio/kafka-go | missing | missing records (golangci=0, vxc=0) |
| schollz/croc | missing | missing records (golangci=0, vxc=1) |
| IceWhaleTech/CasaOS | same-work | acceptance reported typecheck diagnostics on golangci (1) |
| robertkrimen/otto | missing | missing records (golangci=0, vxc=0) |
| charmbracelet/bubbletea | missing | missing records (golangci=0, vxc=1) |
| iawia002/lux | missing | missing records (golangci=0, vxc=0) |
| labstack/echo | missing | missing records (golangci=0, vxc=1) |
| chubin/wttr.in | same-work | acceptance reported typecheck diagnostics on golangci (1) |
| gin-gonic/gin | missing | missing records (golangci=0, vxc=1) |
| micro-editor/micro | missing | missing records (golangci=0, vxc=1) |
| junegunn/fzf | missing | missing records (golangci=0, vxc=1) |
| jesseduffield/lazydocker | missing | missing records (golangci=0, vxc=0) |
| go-playground/validator | missing | missing records (golangci=0, vxc=1) |
| ehang-io/nps | same-work | acceptance reported typecheck diagnostics on golangci (2) |
| 99designs/aws-vault | missing | missing records (golangci=0, vxc=0) |
| glanceapp/glance | missing | missing records (golangci=0, vxc=1) |
| avelino/awesome-go | missing | missing records (golangci=0, vxc=1) |
| FiloSottile/mkcert | missing | missing records (golangci=0, vxc=1) |

## Excluded records (vCPU count, or CPU differs inside a job): 0

None — every record ran on the expected vCPU count and matched its job partner.

## vxc against stored golangci-lint lines (not same-job pairs)

golangci-lint was not run again for 30 repositories: their reference is the median of at least 3 golangci-lint lines measured earlier on the same machine (CPU model, vCPUs, RAM, cloud, GOMAXPROCS) with the same golangci-lint binary, Go and workload. Checked against golangci-lint measured live in the same jobs (run 48100731112, its own lines left out), the stored median was 2.1% off at the median and within 19% for 90% of 53 jobs, so a speedup within that margin is marked a tie; the headline above counts only same-job pairs.

Each wave is compared with the stored lines of the machine it ran on; the speedup is the median of the per-wave ratios.

| Repository | Wave: machine, cold vxc / stored golangci | Stored lines (fewest) | Cold speedup | Problem |
|---|---|---|---|---|
| FiloSottile/mkcert | 1: AMD EPYC 9V74 80-Core Processor, 1.73s / 9.50s | 3 | 5.49x | - |
| JuliusBrussee/caveman | 1: AMD EPYC 9V74 80-Core Processor, 40.90s / 63.79s | 7 | 1.56x | - |
| SagerNet/sing-box | 1: Intel(R) Xeon(R) 6975P-C, 28.93s / 111.73s | 3 | 3.86x | - |
| aquasecurity/trivy | 1: AMD EPYC 9V45 96-Core Processor, 34.69s / 238.61s | 4 | 6.88x | - |
| avelino/awesome-go | 1: AMD EPYC 9V74 80-Core Processor, 2.45s / 16.75s | 6 | 6.84x | - |
| charmbracelet/bubbletea | 1: AMD EPYC 7763 64-Core Processor, 2.15s / 12.73s | 3 | 5.92x | - |
| derailed/k9s | 1: AMD EPYC 9V74 80-Core Processor, 34.86s / 184.47s | 4 | 5.29x | - |
| etcd-io/etcd | 1: AMD EPYC 9V74 80-Core Processor, 4.01s / 37.00s | 4 | 9.23x | - |
| gin-gonic/gin | 1: AMD EPYC 9V74 80-Core Processor, 4.45s / 36.45s | 5 | 8.19x | - |
| glanceapp/glance | 1: AMD EPYC 9V74 80-Core Processor, 3.61s / 23.45s | 5 | 6.5x | - |
| go-gitea/gitea | 1: AMD EPYC 7763 64-Core Processor, 34.63s / 308.78s | 5 | 8.92x | - |
| go-playground/validator | 1: AMD EPYC 7763 64-Core Processor, 3.05s / 20.38s | 6 | 6.68x | - |
| gofiber/fiber | 1: AMD EPYC 9V74 80-Core Processor, 35.88s / 68.15s | 3 | 1.9x | - |
| grafana/k6 | 1: AMD EPYC 7763 64-Core Processor, 67.70s / 94.61s | 3 | 1.4x | - |
| hashicorp/consul | 1: AMD EPYC 9V45 96-Core Processor, 17.10s / 219.69s | 4 | 12.85x | - |
| juanfont/headscale | 1: AMD EPYC 9V74 80-Core Processor, 16.02s / 147.81s | 3 | 9.23x | - |
| junegunn/fzf | 1: Intel(R) Xeon(R) 6975P-C, 7.63s / 10.66s | 3 | 1.4x | - |
| kubernetes/minikube | 1: AMD EPYC 9V45 96-Core Processor, 13.46s / 124.96s | 4 | 9.28x | - |
| labstack/echo | 1: AMD EPYC 9V74 80-Core Processor, 3.42s / 19.41s | 3 | 5.68x | - |
| micro-editor/micro | 1: AMD EPYC 9V74 80-Core Processor, 2.85s / 19.24s | 4 | 6.75x | - |
| moby/moby | 1: AMD EPYC 7763 64-Core Processor, 25.64s / 213.18s | 3 | 8.31x | - |
| multica-ai/multica | 1: AMD EPYC 7763 64-Core Processor, 23.77s / 226.02s | 3 | 9.51x | - |
| opentofu/opentofu | 1: AMD EPYC 9V74 80-Core Processor, 15.00s / 187.70s | 3 | 12.51x | - |
| prometheus/prometheus | 1: Intel(R) Xeon(R) 6975P-C, 19.33s / 275.39s | 4 | 14.25x | - |
| schollz/croc | 1: AMD EPYC 7763 64-Core Processor, 6.74s / 150.77s | 4 | 22.37x | - |
| tailscale/tailscale | 1: AMD EPYC 7763 64-Core Processor, 21.64s / 613.85s | 3 | 28.37x | - |
| traefik/traefik | 1: AMD EPYC 9V74 80-Core Processor, 28.83s / 648.55s | 3 | 22.5x | - |
| usememos/memos | 1: AMD EPYC 9V74 80-Core Processor, 13.24s / 128.81s | 4 | 9.73x | - |
| v2ray/v2ray-core | 1: AMD EPYC 7763 64-Core Processor, 23.09s / 36.66s | 4 | 1.59x | - |
| vxcontrol/pentagi | 1: AMD EPYC 7763 64-Core Processor, 47.20s / 155.53s | 4 | 3.3x | - |
