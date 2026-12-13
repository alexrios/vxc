import statistics
import sys
from collections import defaultdict

out = sys.argv[1]
rows = defaultdict(list)
for line in open(out + "/times.txt"):
    repo, scenario, tool, _, wall, cpu, rss, code = line.split()
    rows[(repo, scenario, tool)].append((float(wall), float(cpu), float(rss) / 1024, int(code)))
print("Median of the timed runs. Wall and CPU in ms; peak RSS in MiB (the largest process of the tree, GNU time). Tests are not run (-run '^$'): the numbers are the build, vet, link and start of each test binary.")
print()
print("| repo | scenario | tool | runs | non-zero | wall ms | cpu ms | peak rss MiB |")
print("| --- | --- | --- | --- | --- | --- | --- | --- |")
for (repo, scenario, tool), v in sorted(rows.items()):
    w, c, m = (statistics.median(x[i] for x in v) for i in range(3))
    bad = sum(1 for x in v if x[3] != 0)
    print(f"| {repo} | {scenario} | {tool} | {len(v)} | {bad} | {w * 1000:.0f} | {c * 1000:.0f} | {m:.0f} |")
print()
print("Fallbacks of -build scheduled (cold diagnostic run):")
print("```")
print(open(out + "/fallbacks.txt").read())
print("```")
