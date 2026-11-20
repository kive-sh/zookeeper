# Public job zips named from version() in the job manifest.
# KIVE_GO is the engine checkout used to rebuild public hook modules.
KIVE_GO ?= $(abspath $(CURDIR)/../../kive-go)

.PHONY: zip release release-dry

zip:
	@if [ -d "$(KIVE_GO)/hooks/sdk/go/kivewasm" ]; then \
		KIVE_GO="$(KIVE_GO)" sh "$(CURDIR)/scripts/public-zip.sh"; \
	else \
		env -u KIVE_GO sh "$(CURDIR)/scripts/public-zip.sh"; \
	fi

release: zip
	sh "$(CURDIR)/scripts/release.sh"

release-dry: zip
	DRY_RUN=1 sh "$(CURDIR)/scripts/release.sh"
