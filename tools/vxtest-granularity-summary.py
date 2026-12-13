import json
import statistics
import sys
from collections import defaultdict

out = sys.argv[1]
arms = ["package", "test", "auto"]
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
print("| repository | commits | wall package (s) | wall test (s) | wall auto (s) | tests package | tests auto | auto / package wall |")
print("| --- | --- | --- | --- | --- | --- | --- | --- |")
for repo, by_arm in sorted(per_repo.items()):
    wall = {a: statistics.median(x[0] for x in by_arm[a]) for a in arms}
    tests = {a: statistics.median(x[1] for x in by_arm[a]) for a in arms}
    ratio = wall["auto"] / wall["package"] if wall["package"] else 0
    summary.append({"repo": repo, "commits": len(by_arm["package"]), "wall_s": {a: round(wall[a], 3) for a in arms}, "tests": tests, "auto_over_package": round(ratio, 3)})
    print(f"| {repo} | {len(by_arm['package'])} | {wall['package']:.2f} | {wall['test']:.2f} | {wall['auto']:.2f} | {tests['package']:.0f} | {tests['auto']:.0f} | {ratio:.2f} |")

with open(f"{out}/results.json", "w") as fh:
    json.dump({"rows": rows, "summary": summary}, fh, indent=1)
