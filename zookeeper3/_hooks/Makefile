# Build and test this job's hooks. Run from this directory:
#
#   make build
#   make test
#
# One hook.wasm serves every hook. A hook_*/hook.wasm would take precedence
# over it, so build removes those directories.

.PHONY: build test

build:
	GOOS=wasip1 GOARCH=wasm go build -o hook.wasm .
	@set -eu; \
	for hook in hook_*; do \
		case "$$hook" in hook_test_*) continue;; esac; \
		[ -d "$$hook" ] || continue; \
		rm -rf "$$hook"; \
	done

test:
	go test ./...
