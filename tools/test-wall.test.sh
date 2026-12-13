#!/usr/bin/env bash
set -euo pipefail
guard=$(cd "$(dirname "$0")" && pwd)/test-wall.sh
event() { printf '{"Action":"%s","Package":"%s","Elapsed":%s}\n' "$1" "$2" "$3"; }
{ event pass p/a 100; event pass p/b 899.9; printf '{"Action":"pass","Package":"p/c","Test":"TestX","Elapsed":5000}\n'; } | "$guard" 30 || { echo "FAIL: packages under half the timeout refused" >&2; exit 1; }
if { event pass p/a 100; event pass p/b 901; } | "$guard" 30 2>/dev/null; then echo "FAIL: package over half the timeout accepted" >&2; exit 1; fi
if { event fail p/a 1000; } | "$guard" 30 2>/dev/null; then echo "FAIL: failing package over half the timeout accepted" >&2; exit 1; fi
if { event pass p/a 400; } | "$guard" 10 2>/dev/null; then echo "FAIL: package over half of a 10m timeout accepted" >&2; exit 1; fi
if { event pass p/a 599; } | TEST_WALL_LIMIT_SECS=600 "$guard" 2>/dev/null; then :; else echo "FAIL: package under the 600s ceiling refused" >&2; exit 1; fi
if { event pass p/a 100; event pass p/b 601; } | TEST_WALL_LIMIT_SECS=600 "$guard" 2>/dev/null; then echo "FAIL: package over the 600s ceiling accepted" >&2; exit 1; fi
out=$({ event pass p/a 100; event pass p/b 601; } | TEST_WALL_LIMIT_SECS=600 "$guard" 2>&1 || true)
grep -q 'p/b took 601s, over the 600s ceiling of one package' <<<"$out" || { echo "FAIL: ceiling message missing" >&2; exit 1; }
out=$({ event pass p/a 100; event pass p/b 300; } | "$guard" 30 2>&1)
grep -q 'test-wall:       300.0 p/b' <<<"$out" || { echo "FAIL: per-package seconds not printed" >&2; exit 1; }
echo ok
