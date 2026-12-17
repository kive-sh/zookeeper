variable "IMAGE_REGISTRY" {
  default = "192.168.1.195:30000/kive"
}

variable "PLATFORMS" {
  default = "linux/amd64"
}

variable "BASE_IMAGE" {
  description = "Required UBI-compatible organizational golden image"
}

variable "ZOOKEEPER_SOURCE_IMAGE" {
  default = "zookeeper:3.9.5@sha256:8d0bf8af017a06043dc5800a026d17c6af37d032577cc092df978fa9efa24168"
}

variable "ZOOKEEPER_UID" {
  default = "1000"
}

variable "ZOOKEEPER_GID" {
  default = "1000"
}

variable "IMAGE_VERSION" {
  default = "3.9.5-golden2"
}

group "default" {
  targets = ["zookeeper"]
}

target "zookeeper" {
  context    = "."
  dockerfile = "Containerfile"
  labels = {
    "org.opencontainers.image.source" = "https://github.com/kive-sh/zookeeper"
  }
  args = {
    BASE_IMAGE             = BASE_IMAGE
    ZOOKEEPER_SOURCE_IMAGE = ZOOKEEPER_SOURCE_IMAGE
    ZOOKEEPER_UID          = ZOOKEEPER_UID
    ZOOKEEPER_GID          = ZOOKEEPER_GID
  }
  tags = [
    "${IMAGE_REGISTRY}/zookeeper:${IMAGE_VERSION}",
    "${IMAGE_REGISTRY}/zookeeper:latest",
  ]
  platforms = split(",", PLATFORMS)
}
