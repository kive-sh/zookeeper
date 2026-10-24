# Build and test this job's hooks. Run from this directory:
#
#   make build
#   make test

.PHONY: build test

build:
	@set -eu; \
	tmp=$$(mktemp); \
	trap 'rm -f "$$tmp"' EXIT; \
	GOOS=wasip1 GOARCH=wasm go build -o "$$tmp" .; \
	found=0; \
	for hook in hook_*; do \
		[ -d "$$hook" ] || continue; \
		cp "$$tmp" "$$hook/hook.wasm"; \
		found=1; \
	done; \
	[ "$$found" = 1 ]

test:
	go test ./...
