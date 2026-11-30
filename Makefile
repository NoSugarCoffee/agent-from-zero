.PHONY: check test

check:
	cd checks && go test ./... && go run . check --root ..

test:
	cd checks && go run . test --root ..
