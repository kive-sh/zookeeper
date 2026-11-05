# Public job zips named from version() in the job manifest.
KIVE_GO ?= $(abspath $(CURDIR)/../../kive-go)

.PHONY: zip

zip:
	KIVE_GO="$(KIVE_GO)" sh "$(CURDIR)/scripts/public-zip.sh"
