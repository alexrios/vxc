import statistics
import sys
from collections import defaultdict

outs = sys.argv[1].split(":")
base_wall = float(sys.argv[2]) if len(sys.argv) > 2 else 1.10
base_cpu = float(sys.argv[3]) if len(sys.argv) > 3 else 1.15
AA_FLOOR = 0.05
rows = defaultdict(lambda: defaultdict(list))
for out in outs:
    for line in open(out + "/times.txt"):
        repo, tag, _, wall, cpu, rss, code = line.split()
        rows[repo][tag].append((float(wall), float(cpu), float(rss)))
parity = [p for out in outs for p in open(out + "/parity.txt").read().splitlines()]
failures = []
print("| repo | tool | runs | median wall s | median cpu s | wall vs go test | cpu vs go test |")
print("| --- | --- | --- | --- | --- | --- | --- |")
for repo, tags in sorted(rows.items()):
    if "go" not in tags or "vx" not in tags:
        failures.append(f"{repo}: missing runs for {'go' if 'go' not in tags else 'vx'}")
        continue
    med = {t: (statistics.median(x[0] for x in v), statistics.median(x[1] for x in v)) for t, v in tags.items()}
    wr = med["vx"][0] / med["go"][0]
    cr = med["vx"][1] / med["go"][1]
    wall_limit, cpu_limit = base_wall, base_cpu
    if "vx2" in med:
        wall_band = max(AA_FLOOR, 3 * abs(med["vx"][0] / med["vx2"][0] - 1))
        cpu_band = max(AA_FLOOR, 3 * abs(med["vx"][1] / med["vx2"][1] - 1))
        wall_limit, cpu_limit = max(base_wall, 1 + wall_band), max(base_cpu, 1 + cpu_band)
    print(f"| {repo} | go test | {len(tags['go'])} | {med['go'][0]:.1f} | {med['go'][1]:.1f} | 1.00 | 1.00 |")
    print(f"| {repo} | vxtest | {len(tags['vx'])} | {med['vx'][0]:.1f} | {med['vx'][1]:.1f} | {wr:.2f} (limit {wall_limit:.2f}) | {cr:.2f} (limit {cpu_limit:.2f}) |")
    if "vx2" in med:
        print(f"| {repo} | A/A band (vxtest against itself, {len(tags['vx2'])} runs) | | | | {wall_band:.3f} | {cpu_band:.3f} |")
    if wr > wall_limit:
        failures.append(f"{repo}: median wall {med['vx'][0]:.1f}s is {wr:.2f}x go test {med['go'][0]:.1f}s, limit {wall_limit:.2f}x")
    if cr > cpu_limit:
        failures.append(f"{repo}: median cpu {med['vx'][1]:.1f}s is {cr:.2f}x go test {med['go'][1]:.1f}s, limit {cpu_limit:.2f}x")
bad = [p for p in parity if " parity same " not in p]
if not parity:
    bad = ["no parity lines recorded"]
failures += [f"parity: {p}" for p in bad]
print()
print("```")
print("\n".join(parity))
print("```")
if failures:
    print()
    print("Cold budget exceeded:")
    for f in failures:
        print(f"- {f}")
    sys.exit(1)
print()
print("Cold budget held.")
