mutate:
	go-mutesting --disable "branch/*" --disable expression/remove --disable numbers/* --exec-timeout 20 --do-not-remove-tmp-folder --blacklist .mutesting.blacklist --exec ./exec.sh --match 'Foo.*' --test-recursive ./pkg/...
	go-mutesting --list-mutators
	go-mutesting main.go
