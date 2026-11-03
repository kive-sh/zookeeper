.DEFAULT_GOAL := build

IMAGE_REGISTRY ?= 192.168.1.195:30000/kive
IMAGE_VERSION ?= 3.9.5-golden2
PLATFORMS ?= linux/amd64
ZOOKEEPER_SOURCE_IMAGE ?= zookeeper:3.9.5@sha256:8d0bf8af017a06043dc5800a026d17c6af37d032577cc092df978fa9efa24168
BASE_IMAGE ?=

.PHONY: check-base print build ci push

check-base:
	@test -n "$(BASE_IMAGE)" || { \
		echo "BASE_IMAGE is required; use an approved UBI-compatible image digest" >&2; \
		exit 1; \
	}

print: check-base
	BASE_IMAGE="$(BASE_IMAGE)" \
	IMAGE_REGISTRY="$(IMAGE_REGISTRY)" \
	IMAGE_VERSION="$(IMAGE_VERSION)" \
	PLATFORMS="$(PLATFORMS)" \
	ZOOKEEPER_SOURCE_IMAGE="$(ZOOKEEPER_SOURCE_IMAGE)" \
	docker buildx bake zookeeper --print

build: check-base
	BASE_IMAGE="$(BASE_IMAGE)" \
	IMAGE_REGISTRY="$(IMAGE_REGISTRY)" \
	IMAGE_VERSION="$(IMAGE_VERSION)" \
	PLATFORMS="$(PLATFORMS)" \
	ZOOKEEPER_SOURCE_IMAGE="$(ZOOKEEPER_SOURCE_IMAGE)" \
	docker buildx bake zookeeper --load

# Multi-arch bake without --load/--push (CI PR validation).
ci: check-base
	BASE_IMAGE="$(BASE_IMAGE)" \
	IMAGE_REGISTRY="$(IMAGE_REGISTRY)" \
	IMAGE_VERSION="$(IMAGE_VERSION)" \
	PLATFORMS="$(PLATFORMS)" \
	ZOOKEEPER_SOURCE_IMAGE="$(ZOOKEEPER_SOURCE_IMAGE)" \
	docker buildx bake zookeeper --set "*.output=type=cacheonly"

push: check-base
	BASE_IMAGE="$(BASE_IMAGE)" \
	IMAGE_REGISTRY="$(IMAGE_REGISTRY)" \
	IMAGE_VERSION="$(IMAGE_VERSION)" \
	PLATFORMS="$(PLATFORMS)" \
	ZOOKEEPER_SOURCE_IMAGE="$(ZOOKEEPER_SOURCE_IMAGE)" \
	docker buildx bake zookeeper --push
