import json
import sys


def strip(path, root):
    if path.startswith(root):
        path = path[len(root):]
    return path[2:] if path.startswith("./") else path


def vet(text, root):
    out = []
    dec = json.JSONDecoder()
    pos = 0
    n = len(text)
    while pos < n:
        if text[pos] in " \n\t\r":
            pos += 1
        elif text[pos] == "#":
            nl = text.find("\n", pos)
            pos = n if nl < 0 else nl + 1
        elif text[pos] == "{":
            try:
                obj, pos = dec.raw_decode(text, pos)
            except ValueError:
                nl = text.find("\n", pos)
                pos = n if nl < 0 else nl + 1
                continue
            for pkg in obj.values():
                for analyzer, diags in pkg.items():
                    for d in diags:
                        f, line, col = d["posn"].rsplit(":", 2)
                        out.append(f"{strip(f, root)}:{line}:{col}:{analyzer}")
        else:
            nl = text.find("\n", pos)
            pos = n if nl < 0 else nl + 1
    return out


def staticcheck(text, root):
    out = []
    for raw in text.splitlines():
        raw = raw.strip()
        if not raw.startswith("{"):
            continue
        d = json.loads(raw)
        loc = d["location"]
        out.append(f"{strip(loc['file'], root)}:{loc['line']}:{loc['column']}:{d['code']}")
    return out


def vxlint(text, root):
    start = text.find("[")
    if start < 0:
        return []
    out = []
    for d in json.loads(text[start:]):
        check = d["message"].split(":", 1)[0]
        out.append(f"{strip(d['file'], root)}:{d['line']}:{d['col']}:{check}")
    return out


def main():
    kind, path, root = sys.argv[1], sys.argv[2], sys.argv[3].rstrip("/") + "/"
    with open(path, encoding="utf-8", errors="replace") as fh:
        text = fh.read()
    parse = {"vet": vet, "sc": staticcheck, "vx": vxlint}[kind]
    for line in sorted(parse(text, root)):
        print(line)


main()
