.PHONY: check test site serve

check:
	cd checks && go test ./... && go run . check --root ..
	cd site && go test ./...

test:
	cd checks && go run . test --root ..

site:
	cd site && go run . build --chapters ../chapters --out build

serve: site
	cd site && go run . serve --dir build
