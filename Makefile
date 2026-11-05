# Public job zips named from version() in the job manifest.
# KIVE_GO is the engine checkout. When it is absent, public-zip uses sdk/kivewasm.
KIVE_GO ?= $(abspath $(CURDIR)/../../kive-go)

.PHONY: zip

zip:
	@if [ -d "$(KIVE_GO)/hooks/sdk/go/kivewasm" ]; then \
		KIVE_GO="$(KIVE_GO)" sh "$(CURDIR)/scripts/public-zip.sh"; \
	else \
		env -u KIVE_GO sh "$(CURDIR)/scripts/public-zip.sh"; \
	fi
