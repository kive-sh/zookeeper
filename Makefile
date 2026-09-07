.PHONY: start stop restart fix-certs-perms tune-host

ZOOKEEPER_UID := 1000

tune-host:
	@chmod 0755 ./tune-host.sh
	@./tune-host.sh

# Always force-recreate: deploy rsync can replace ./certs or ./data under a
# running container, leaving Docker mounts on deleted inodes (`…//deleted`).
start: tune-host fix-certs-perms
	docker compose up -d --force-recreate --remove-orphans

stop:
	docker compose down --remove-orphans -t 30

restart: tune-host fix-certs-perms
	docker compose up -d --force-recreate --remove-orphans

status:
	docker compose logs

# ZooKeeper PEM keystore needs cert+key in one file; kive stages them separately.
# Image runs as uid 1000 — pem/key/data must be owned by that user.
fix-certs-perms:
	@mkdir -p ./data
	@if [ ! -d ./certs ]; then echo "missing ./certs" >&2; exit 1; fi
	@test -f ./certs/quorum.crt && test -f ./certs/quorum.key && test -f ./certs/ca-trust.crt
	@cat ./certs/quorum.crt ./certs/quorum.key > ./certs/quorum.pem
	@chmod 0644 ./certs/*.crt 2>/dev/null || true
	@chmod 0600 ./certs/quorum.key ./certs/quorum.pem 2>/dev/null || true
	@chown -R $(ZOOKEEPER_UID):$(ZOOKEEPER_UID) ./certs ./data 2>/dev/null || true
	# Drop leftover ./logs from older compose that bind-mounted it (txn logs are in ./data).
	@rm -rf ./logs 2>/dev/null || true
