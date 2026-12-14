package collide

var (
	flag, strconv, os, runtime, sync, fmt, strings = 1, 2, 3, 4, 5, 6, 7
	time, context, pprof, trace, metrics, strconvx = 8, 9, 10, 11, 12, 13
	bytes, errors, sort, io, sink                  = 14, 15, 16, 17, make([]byte, 0)
)

func Sum() int {
	return flag + strconv + os + runtime + sync + fmt + strings + time + context + pprof + trace + metrics + strconvx + bytes + errors + sort + io + len(sink)
}
