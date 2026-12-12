import json
import statistics
import sys
from collections import defaultdict

out = sys.argv[1]
runs = defaultdict(list)
with open(f"{out}/runs.txt") as fh:
    for line in fh:
        repo, commit, arm, run, wall, ran, failed, code = line.split()
        runs[(repo, commit, arm)].append((float(wall), int(ran), int(failed), int(code)))

per_repo = defaultdict(lambda: defaultdict(list))
rows = []
for (repo, commit, arm), values in sorted(runs.items()):
    wall = statistics.median(v[0] for v in values)
    ran = statistics.median(v[1] for v in values)
    per_repo[repo][arm].append((wall, ran))
    rows.append({"repo": repo, "commit": commit, "arm": arm, "runs": len(values), "wall_median_s": round(wall, 3), "tests_ran": ran, "failed": values[0][2], "exit": values[0][3]})

summary = []
print("| repository | commits | wall package (s) | wall test (s) | tests package | tests test | test wall / package wall |")
print("| --- | --- | --- | --- | --- | --- | --- |")
for repo, arms in sorted(per_repo.items()):
    p = arms["package"]
    t = arms["test"]
    wp = statistics.median(x[0] for x in p)
    wt = statistics.median(x[0] for x in t)
    tp = statistics.median(x[1] for x in p)
    tt = statistics.median(x[1] for x in t)
    ratio = wt / wp if wp else 0
    summary.append({"repo": repo, "commits": len(p), "wall_package_s": round(wp, 3), "wall_test_s": round(wt, 3), "tests_package": tp, "tests_test": tt, "wall_ratio": round(ratio, 3)})
    print(f"| {repo} | {len(p)} | {wp:.2f} | {wt:.2f} | {tp:.0f} | {tt:.0f} | {ratio:.2f} |")

with open(f"{out}/results.json", "w") as fh:
    json.dump({"rows": rows, "summary": summary}, fh, indent=1)
