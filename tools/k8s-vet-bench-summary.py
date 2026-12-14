import collections
import statistics
import sys

work = sys.argv[1]
runs = {}
with open(f"{work}/cells.tsv", encoding="utf-8") as fh:
    for line in fh:
        part, label, mode, i, wall, rss, sysmb, rc = line.rstrip("\n").split("\t")
        runs.setdefault((part, label, mode), []).append((float(wall), int(rss) / 1024, int(sysmb), int(rc)))

print("| bar | tool | mode | n | median wall s | min-max s | median peak RSS MiB (largest process) | median peak system MiB | exits |")
print("|---|---|---|---|---|---|---|---|---|")
for (part, label, mode), rows in runs.items():
    walls = [r[0] for r in rows]
    print(
        f"| {part} | {label} | {mode} | {len(rows)} | {statistics.median(walls):.1f} | {min(walls):.1f}-{max(walls):.1f} "
        f"| {statistics.median(r[1] for r in rows):.0f} | {statistics.median(r[2] for r in rows):.0f} "
        f"| {','.join(str(r[3]) for r in rows)} |"
    )

print()
print("| bar | side A | side B | findings A | findings B | only in A | only in B |")
print("|---|---|---|---|---|---|---|")
for part, a, b in (("vet", "go-vet", "vxlint-govet"), ("staticcheck", "staticcheck", "vxlint-staticcheck")):
    try:
        la = open(f"{work}/findings/{a}.txt", encoding="utf-8").read().splitlines()
        lb = open(f"{work}/findings/{b}.txt", encoding="utf-8").read().splitlines()
    except FileNotFoundError:
        continue
    ca, cb = collections.Counter(la), collections.Counter(lb)
    only_a = sorted((ca - cb).elements())
    only_b = sorted((cb - ca).elements())
    with open(f"{work}/findings/{part}.only-{a}.txt", "w", encoding="utf-8") as fh:
        fh.write("\n".join(only_a) + ("\n" if only_a else ""))
    with open(f"{work}/findings/{part}.only-{b}.txt", "w", encoding="utf-8") as fh:
        fh.write("\n".join(only_b) + ("\n" if only_b else ""))
    print(f"| {part} | {a} | {b} | {len(la)} | {len(lb)} | {len(only_a)} | {len(only_b)} |")
