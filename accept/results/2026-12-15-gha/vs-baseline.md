# vxaccept on GitHub-hosted runners

Run: https://github.com/versatile-labs/acceptance/actions/runs/49431022517. vxc `f8b513090e29fd086af4a6c7bfbf18efdd91f54b`, release `vxaccept-f8b51309`, 100 repositories. Started 2026-12-15T00:39:09Z, aggregated 2026-12-15T01:38:07Z (58 min wall).

Timings here are from the same runner, run sequentially (golangci-lint first, then vxc with warm caches): not a speed comparison. Use `vxaccept-bench.yml` for fair speed and memory measurements.

## Headline

| Path | Identical | Known | Different | Failed |
| --- | --- | --- | --- | --- |
| vxc-readthrough | 91 | 9 | 0 | 0 |
| vxc-migrate | 90 | 10 | 0 | 0 |

## Classes

| Class | Repositories |
| --- | --- |
| identical | 90 |
| known | 10 |

## Robustness per tool

How each side ended on each repository, whatever the verdict.

| Tool | ok | crash | timeout | OOM | environment |
| --- | --- | --- | --- | --- | --- |
| golangci | 99 | 1 | 0 | 0 | 0 |
| vxc-readthrough | 99 | 1 | 0 | 0 | 0 |
| vxc-migrate | 99 | 1 | 0 | 0 | 0 |

## One tool completes, the other fails

| Repository | golangci-lint | vxc side | vxc | Who completes | Reason of the failing side |
| --- | --- | --- | --- | --- | --- |

## Against local `2026-11-28-rerun2`

A verdict is `failed` when the comparison has a failed side; `known` counts as `identical` here, because the local run is older than the known verdict. Only the cells that differ are listed.

| Repository | Path | Local | Actions | Class | Reason |
| --- | --- | --- | --- | --- | --- |
| kubernetes/kubernetes | vxc-readthrough | different | identical | identical |  |
| kubernetes/kubernetes | vxc-migrate | different | identical | identical |  |
| netdata/netdata | vxc-readthrough | different | identical | known | vxc-migrate: 1 known;vxc-readthrough: 1 known |
| netdata/netdata | vxc-migrate | different | identical | known | vxc-migrate: 1 known;vxc-readthrough: 1 known |
| mudler/LocalAI | vxc-readthrough | failed | identical | known | vxc-migrate: 2 known;vxc-readthrough: 2 known |
| mudler/LocalAI | vxc-migrate | failed | identical | known | vxc-migrate: 2 known;vxc-readthrough: 2 known |
| yetone/magpie | vxc-readthrough | different | identical | identical |  |
| yetone/magpie | vxc-migrate | different | identical | identical |  |
| photoprism/photoprism | vxc-readthrough | different | identical | known | vxc-migrate: 2 known;vxc-readthrough: 2 known |
| photoprism/photoprism | vxc-migrate | different | identical | known | vxc-migrate: 2 known;vxc-readthrough: 2 known |
| tailscale/tailscale | vxc-migrate | different | identical | identical |  |
| k3s-io/k3s | vxc-readthrough | different | identical | identical |  |
| k3s-io/k3s | vxc-migrate | different | identical | identical |  |
| cockroachdb/cockroach | vxc-readthrough | different | identical | known | vxc-migrate: 2 known;vxc-readthrough: 2 known |
| cockroachdb/cockroach | vxc-migrate | different | identical | known | vxc-migrate: 2 known;vxc-readthrough: 2 known |
| netbirdio/netbird | vxc-readthrough | different | identical | identical |  |
| netbirdio/netbird | vxc-migrate | different | identical | identical |  |
| robertkrimen/otto | vxc-readthrough | different | identical | identical |  |
| robertkrimen/otto | vxc-migrate | different | identical | identical |  |
| fatedier/frp | vxc-readthrough | different | identical | known | vxc-migrate: 1 known;vxc-readthrough: 1 known |
| fatedier/frp | vxc-migrate | different | identical | known | vxc-migrate: 1 known;vxc-readthrough: 1 known |
| MHSanaei/3x-ui | vxc-readthrough | different | identical | identical |  |
| MHSanaei/3x-ui | vxc-migrate | different | identical | identical |  |
| wailsapp/wails | vxc-migrate | different | identical | identical |  |
| binwiederhier/ntfy | vxc-readthrough | different | identical | known | vxc-migrate: 2 known;vxc-readthrough: 2 known |
| binwiederhier/ntfy | vxc-migrate | different | identical | known | vxc-migrate: 2 known;vxc-readthrough: 2 known |
| chubin/wttr.in | vxc-migrate | different | identical | identical |  |
| sipeed/picoclaw | vxc-readthrough | different | identical | known | vxc-migrate: 1 known;vxc-readthrough: 0 known |
| sipeed/picoclaw | vxc-migrate | different | identical | known | vxc-migrate: 1 known;vxc-readthrough: 0 known |
| goharbor/harbor | vxc-readthrough | different | identical | known | vxc-migrate: 1 known;vxc-readthrough: 1 known |
| goharbor/harbor | vxc-migrate | different | identical | known | vxc-migrate: 1 known;vxc-readthrough: 1 known |

Same verdict as local in 169 of 200 cells.

## Every repository

| Repository | vxc-readthrough | vxc-migrate | Class | Ran on | Sides (golangci / readthrough / migrate) | Cell wall (same runner, sequential: not a speed comparison) | Artifact |
| --- | --- | --- | --- | --- | --- | --- | --- |
| 1Panel-dev/1Panel | identical | identical | identical | actions | ok / ok / ok | 2m11s | [vxaccept-1Panel-dev__1Panel](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16830476678) |
| 99designs/aws-vault | identical | identical | identical | actions | ok / ok / ok | 0m32s | [vxaccept-99designs__aws-vault](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16829084202) |
| abiosoft/colima | identical | identical | identical | actions | ok / ok / ok | 0m24s | [vxaccept-abiosoft__colima](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16831555405) |
| alibaba/open-code-review | identical | identical | identical | actions | ok / ok / ok | 1m49s | [vxaccept-alibaba__open-code-review](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16830047342) |
| AlistGo/alist | identical | identical | identical | actions | ok / ok / ok | 3m16s | [vxaccept-AlistGo__alist](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16829882969) |
| aquasecurity/trivy | identical | identical | identical | actions | ok / ok / ok | 6m28s | [vxaccept-aquasecurity__trivy](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16829908831) |
| authelia/authelia | identical | identical | identical | actions | ok / ok / ok | 3m54s | [vxaccept-authelia__authelia](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16829248827) |
| avelino/awesome-go | identical | identical | identical | actions | ok / ok / ok | 0m22s | [vxaccept-avelino__awesome-go](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16829832003) |
| beego/beego | identical | identical | identical | actions | ok / ok / ok | 1m27s | [vxaccept-beego__beego](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16828919928) |
| binwiederhier/ntfy | known | known | known | actions | ok / ok / ok | 2m16s | [vxaccept-binwiederhier__ntfy](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16831275011) |
| caddyserver/caddy | identical | identical | identical | actions | ok / ok / ok | 1m21s | [vxaccept-caddyserver__caddy](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16830258298) |
| charmbracelet/bubbletea | identical | identical | identical | actions | ok / ok / ok | 0m18s | [vxaccept-charmbracelet__bubbletea](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16828882725) |
| chubin/wttr.in | identical | identical | identical | actions | ok / ok / ok | 1m1s | [vxaccept-chubin__wttr.in](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16831085590) |
| cli/cli | identical | identical | identical | actions | ok / ok / ok | 1m14s | [vxaccept-cli__cli](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16828978899) |
| cockroachdb/cockroach | known | known | known | actions | ok / ok / ok | 6m45s | [vxaccept-cockroachdb__cockroach](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16830555183) |
| danielmiessler/Fabric | identical | identical | identical | actions | ok / ok / ok | 2m24s | [vxaccept-danielmiessler__Fabric](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16829643245) |
| derailed/k9s | identical | identical | identical | actions | ok / ok / ok | 4m3s | [vxaccept-derailed__k9s](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16830771444) |
| docker/compose | identical | identical | identical | actions | ok / ok / ok | 1m23s | [vxaccept-docker__compose](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16828894583) |
| ehang-io/nps | known | known | known | actions | ok / ok / ok | 0m42s | [vxaccept-ehang-io__nps](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16830655982) |
| etcd-io/etcd | identical | identical | identical | actions | ok / ok / ok | 0m59s | [vxaccept-etcd-io__etcd](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16829233528) |
| ethereum/go-ethereum | identical | identical | identical | actions | ok / ok / ok | 3m39s | [vxaccept-ethereum__go-ethereum](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16829862971) |
| evanw/esbuild | identical | identical | identical | actions | ok / ok / ok | 0m29s | [vxaccept-evanw__esbuild](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16830565877) |
| fatedier/frp | known | known | known | actions | ok / ok / ok | 1m0s | [vxaccept-fatedier__frp](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16830182981) |
| FiloSottile/mkcert | identical | identical | identical | actions | ok / ok / ok | 0m18s | [vxaccept-FiloSottile__mkcert](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16828793876) |
| gin-gonic/gin | identical | identical | identical | actions | ok / ok / ok | 0m58s | [vxaccept-gin-gonic__gin](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16830595025) |
| github/github-mcp-server | identical | identical | identical | actions | ok / ok / ok | 1m39s | [vxaccept-github__github-mcp-server](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16830411838) |
| gitleaks/gitleaks | identical | identical | identical | actions | ok / ok / ok | 0m34s | [vxaccept-gitleaks__gitleaks](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16831590560) |
| glanceapp/glance | identical | identical | identical | actions | ok / ok / ok | 0m29s | [vxaccept-glanceapp__glance](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16830381397) |
| go-gitea/gitea | identical | identical | identical | actions | ok / ok / ok | 4m46s | [vxaccept-go-gitea__gitea](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16828153083) |
| go-gorm/gorm | identical | identical | identical | actions | ok / ok / ok | 1m7s | [vxaccept-go-gorm__gorm](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16830556122) |
| go-playground/validator | identical | identical | identical | actions | ok / ok / ok | 0m27s | [vxaccept-go-playground__validator](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16828403019) |
| gofiber/fiber | identical | identical | identical | actions | ok / ok / ok | 2m20s | [vxaccept-gofiber__fiber](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16830740634) |
| gogs/gogs | identical | identical | identical | actions | ok / ok / ok | 1m32s | [vxaccept-gogs__gogs](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16829474856) |
| goharbor/harbor | known | known | known | actions | ok / ok / ok | 4m27s | [vxaccept-goharbor__harbor](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16831845617) |
| gohugoio/hugo | identical | identical | identical | actions | ok / ok / ok | 20m56s | [vxaccept-gohugoio__hugo](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16830339045) |
| grafana/k6 | identical | identical | identical | actions | ok / ok / ok | 2m21s | [vxaccept-grafana__k6](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16829738998) |
| halfrost/LeetCode-Go | identical | identical | identical | actions | ok / ok / ok | 0m45s | [vxaccept-halfrost__LeetCode-Go](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16830790931) |
| harness/harness | identical | identical | identical | actions | ok / ok / ok | 4m17s | [vxaccept-harness__harness](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16828099140) |
| hashicorp/consul | identical | identical | identical | actions | ok / ok / ok | 4m51s | [vxaccept-hashicorp__consul](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16830637502) |
| hashicorp/terraform | identical | identical | identical | actions | ok / ok / ok | 4m36s | [vxaccept-hashicorp__terraform](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16830685708) |
| hashicorp/vault | identical | identical | identical | actions | ok / ok / ok | 7m53s | [vxaccept-hashicorp__vault](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16829404458) |
| helm/helm | identical | identical | identical | actions | ok / ok / ok | 2m51s | [vxaccept-helm__helm](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16830651954) |
| iawia002/lux | identical | identical | identical | actions | ok / ok / ok | 0m59s | [vxaccept-iawia002__lux](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16830736362) |
| IceWhaleTech/CasaOS | identical | identical | identical | actions | ok / ok / ok | 0m39s | [vxaccept-IceWhaleTech__CasaOS](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16830456421) |
| infiniflow/ragflow | identical | identical | identical | actions | ok / ok / ok | 8m43s | [vxaccept-infiniflow__ragflow](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16829621735) |
| istio/istio | identical | identical | identical | actions | ok / ok / ok | 11m9s | [vxaccept-istio__istio](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16830398360) |
| jesseduffield/lazydocker | identical | identical | identical | actions | ok / ok / ok | 0m42s | [vxaccept-jesseduffield__lazydocker](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16829363627) |
| jesseduffield/lazygit | identical | identical | identical | actions | ok / ok / ok | 1m6s | [vxaccept-jesseduffield__lazygit](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16829912235) |
| juanfont/headscale | identical | identical | identical | actions | ok / ok / ok | 3m7s | [vxaccept-juanfont__headscale](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16830496220) |
| JuliusBrussee/caveman | identical | identical | identical | actions | ok / ok / ok | 1m18s | [vxaccept-JuliusBrussee__caveman](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16829931913) |
| junegunn/fzf | identical | identical | identical | actions | ok / ok / ok | 0m27s | [vxaccept-junegunn__fzf](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16829028592) |
| k3s-io/k3s | identical | identical | identical | actions | ok / ok / ok | 9m8s | [vxaccept-k3s-io__k3s](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16830074006) |
| kubernetes/kubernetes | identical | identical | identical | actions | ok / ok / ok | 18m1s | [vxaccept-kubernetes__kubernetes](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16828294928) |
| kubernetes/minikube | identical | identical | identical | actions | ok / ok / ok | 3m19s | [vxaccept-kubernetes__minikube](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16829559722) |
| labstack/echo | identical | identical | identical | actions | ok / ok / ok | 0m39s | [vxaccept-labstack__echo](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16830861059) |
| MHSanaei/3x-ui | identical | identical | identical | actions | ok / ok / ok | 2m30s | [vxaccept-MHSanaei__3x-ui](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16829213790) |
| micro-editor/micro | identical | identical | identical | actions | ok / ok / ok | 0m26s | [vxaccept-micro-editor__micro](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16830841518) |
| milvus-io/milvus | identical | identical | identical | actions | ok / ok / ok | 9m51s | [vxaccept-milvus-io__milvus](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16829298071) |
| moby/moby | identical | identical | identical | actions | ok / ok / ok | 4m50s | [vxaccept-moby__moby](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16830191457) |
| mudler/LocalAI | known | known | known | actions | crash / crash / crash | 5m29s | [vxaccept-mudler__LocalAI](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16828168020) |
| multica-ai/multica | identical | identical | identical | actions | ok / ok / ok | 4m14s | [vxaccept-multica-ai__multica](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16828323072) |
| nektos/act | identical | identical | identical | actions | ok / ok / ok | 1m10s | [vxaccept-nektos__act](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16829259728) |
| netbirdio/netbird | identical | identical | identical | actions | ok / ok / ok | 7m59s | [vxaccept-netbirdio__netbird](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16829667841) |
| netdata/netdata | known | known | known | actions | ok / ok / ok | 5m54s | [vxaccept-netdata__netdata](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16828198145) |
| ollama/ollama | identical | identical | identical | actions | ok / ok / ok | 2m2s | [vxaccept-ollama__ollama](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16830118149) |
| opentofu/opentofu | identical | identical | identical | actions | ok / ok / ok | 3m57s | [vxaccept-opentofu__opentofu](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16831516417) |
| photoprism/photoprism | known | known | known | actions | ok / ok / ok | 2m39s | [vxaccept-photoprism__photoprism](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16828902243) |
| pingcap/tidb | identical | identical | identical | actions | ok / ok / ok | 56m2s | [vxaccept-pingcap__tidb](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16832911941) |
| podman-container-tools/podman | known | known | known | actions | ok / ok / ok | 1m50s | [vxaccept-podman-container-tools__podman](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16830716321) |
| projectdiscovery/nuclei | identical | identical | identical | actions | ok / ok / ok | 6m38s | [vxaccept-projectdiscovery__nuclei](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16831856117) |
| prometheus/prometheus | identical | identical | identical | actions | ok / ok / ok | 6m7s | [vxaccept-prometheus__prometheus](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16829084519) |
| QuantumNous/new-api | identical | identical | identical | actions | ok / ok / ok | 2m33s | [vxaccept-QuantumNous__new-api](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16829642890) |
| rclone/rclone | identical | identical | identical | actions | ok / ok / ok | 4m18s | [vxaccept-rclone__rclone](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16828933212) |
| restic/restic | identical | identical | identical | actions | ok / ok / ok | 1m49s | [vxaccept-restic__restic](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16828584916) |
| robertkrimen/otto | identical | identical | identical | actions | ok / ok / ok | 0m52s | [vxaccept-robertkrimen__otto](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16830272489) |
| router-for-me/CLIProxyAPI | identical | identical | identical | actions | ok / ok / ok | 4m42s | [vxaccept-router-for-me__CLIProxyAPI](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16828892505) |
| SagerNet/sing-box | identical | identical | identical | actions | ok / ok / ok | 3m7s | [vxaccept-SagerNet__sing-box](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16830965153) |
| schollz/croc | identical | identical | identical | actions | ok / ok / ok | 3m9s | [vxaccept-schollz__croc](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16828709777) |
| seaweedfs/seaweedfs | identical | identical | identical | actions | ok / ok / ok | 8m4s | [vxaccept-seaweedfs__seaweedfs](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16829558212) |
| segmentio/kafka-go | identical | identical | identical | actions | ok / ok / ok | 0m32s | [vxaccept-segmentio__kafka-go](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16828808452) |
| sipeed/picoclaw | identical | known | known | actions | ok / ok / ok | 3m11s | [vxaccept-sipeed__picoclaw](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16831361593) |
| spf13/cobra | identical | identical | identical | actions | ok / ok / ok | 0m16s | [vxaccept-spf13__cobra](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16829997549) |
| spf13/viper | identical | identical | identical | actions | ok / ok / ok | 0m36s | [vxaccept-spf13__viper](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16829963820) |
| syncthing/syncthing | identical | identical | identical | actions | ok / ok / ok | 2m0s | [vxaccept-syncthing__syncthing](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16828509043) |
| tailscale/tailscale | identical | identical | identical | actions | ok / ok / ok | 12m23s | [vxaccept-tailscale__tailscale](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16829103385) |
| Tencent/WeKnora | identical | identical | identical | actions | ok / ok / ok | 9m10s | [vxaccept-Tencent__WeKnora](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16828768648) |
| The-Vibe-Company/quivr | identical | identical | identical | actions | ok / ok / ok | 1m39s | [vxaccept-The-Vibe-Company__quivr](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16830103082) |
| TheAlgorithms/Go | identical | identical | identical | actions | ok / ok / ok | 0m16s | [vxaccept-TheAlgorithms__Go](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16828653279) |
| traefik/traefik | identical | identical | identical | actions | ok / ok / ok | 17m9s | [vxaccept-traefik__traefik](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16831381030) |
| usememos/memos | identical | identical | identical | actions | ok / ok / ok | 2m56s | [vxaccept-usememos__memos](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16828274291) |
| v2fly/v2ray-core | identical | identical | identical | actions | ok / ok / ok | 2m5s | [vxaccept-v2fly__v2ray-core](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16831780076) |
| v2ray/v2ray-core | identical | identical | identical | actions | ok / ok / ok | 0m53s | [vxaccept-v2ray__v2ray-core](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16830203947) |
| vxcontrol/pentagi | identical | identical | identical | actions | ok / ok / ok | 2m47s | [vxaccept-vxcontrol__pentagi](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16830656294) |
| wagoodman/dive | identical | identical | identical | actions | ok / ok / ok | 0m47s | [vxaccept-wagoodman__dive](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16828749010) |
| wailsapp/wails | identical | identical | identical | actions | ok / ok / ok | 0m57s | [vxaccept-wailsapp__wails](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16830078243) |
| Wei-Shaw/sub2api | identical | identical | identical | actions | ok / ok / ok | 5m23s | [vxaccept-Wei-Shaw__sub2api](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16829093245) |
| XIU2/CloudflareSpeedTest | identical | identical | identical | actions | ok / ok / ok | 0m18s | [vxaccept-XIU2__CloudflareSpeedTest](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16831355897) |
| XTLS/Xray-core | identical | identical | identical | actions | ok / ok / ok | 1m15s | [vxaccept-XTLS__Xray-core](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16830037830) |
| yetone/magpie | identical | identical | identical | actions | ok / ok / ok | 1m36s | [vxaccept-yetone__magpie](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16828682324) |
| zeromicro/go-zero | identical | identical | identical | actions | ok / ok / ok | 2m23s | [vxaccept-zeromicro__go-zero](https://github.com/versatile-labs/acceptance/actions/runs/49431022517/artifacts/16830038627) |
