# Minager — commandes de développement.
# Prérequis : Go ≥ 1.26, Node ≥ 22.17 (npm). Voir docs/DEV.md.

VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X github.com/golden0kamia/minager/agent/internal/link.Version=$(VERSION)
TEST_DB ?= postgres://minager:minager@localhost:5433/minager?sslmode=disable

.PHONY: all build panel agent web web-deps web-check test test-integration test-podman vet check devdb release clean

all: build web

build: panel agent

panel:
	go build -ldflags '$(LDFLAGS)' -o bin/minager-panel ./panel/cmd/minager-panel

agent:
	go build -ldflags '$(LDFLAGS)' -o bin/minager-agent ./agent/cmd/minager-agent

web-deps:
	cd web && npm ci

web: web-deps
	cd web && npm run build

web-check:
	cd web && npm run check

vet:
	go vet ./...

# Tests unitaires (le test d'intégration du panel est ignoré sans base).
test:
	go test -race ./...

# Tests complets avec PostgreSQL (lancer `make devdb` dans un autre terminal).
test-integration:
	MINAGER_TEST_DATABASE_URL='$(TEST_DB)' go test -race -count=1 ./...

# Runtime Podman réel (rootless) : `systemctl --user enable --now podman.socket`.
test-podman:
	MINAGER_TEST_PODMAN=1 go test -count=1 -v -run Podman ./agent/internal/runtime/

check: vet test web-check

# PostgreSQL embarqué pour le développement (port 5433).
devdb:
	cd tools/devdb && go run .

# Artefacts de release dans dist/ (binaires linux amd64/arm64 + installeurs).
release:
	scripts/release.sh $(VERSION)

clean:
	rm -rf bin dist web/build web/.svelte-kit panel/internal/webui/dist
