# Public job zips named from version() in the job manifest.
# KIVE_GO is the engine checkout used to rebuild public hook modules.
KIVE_GO ?= $(abspath $(CURDIR)/../../kive-go)

.PHONY: zip release release-dry publish-public publish-public-dry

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

publish-public:
	REF="$(or $(REF),HEAD)" KIVE_GO="$(KIVE_GO)" PUBLIC_REMOTE="$(or $(PUBLIC_REMOTE),public)" bash "$(CURDIR)/scripts/publish-public-kit.sh"

publish-public-dry:
	DRY_RUN=1 REF="$(or $(REF),HEAD)" KIVE_GO="$(KIVE_GO)" PUBLIC_REMOTE="$(or $(PUBLIC_REMOTE),public)" bash "$(CURDIR)/scripts/publish-public-kit.sh"
