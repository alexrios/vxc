.PHONY: mutate
mutate:
	@vxaudit -mutate -operators boundary,arith,logic,incdec,invert-assignments,invert-bwassign,remove-self-assignments -tags tagx -j 2 -timeout-factor 3 -min-timeout 7s -max-timeout 1m -test-memory-limit 2G -select all -scope module -since main -cache=.cache/verdicts -format json -o out/gremlins.json -env GOMAXPROCS=2 ./... && echo done
