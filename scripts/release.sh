#!/usr/bin/env bash
# Construit les artefacts de release dans dist/.
#   scripts/release.sh v0.1.0          (ou : make release VERSION=v0.1.0)
# Variables : ARCHES (défaut « amd64 arm64 »), SKIP_WEB=1 pour réutiliser web/build.
set -euo pipefail

VERSION=${1:?usage : scripts/release.sh vX.Y.Z}
ARCHES=${ARCHES:-amd64 arm64}
ROOT=$(cd "$(dirname "$0")/.." && pwd)
DIST=$ROOT/dist
cd "$ROOT"

echo "==> Minager $VERSION ($ARCHES)"
rm -rf "$DIST" panel/internal/webui/dist
mkdir -p "$DIST" panel/internal/webui/dist

if [ "${SKIP_WEB:-}" != 1 ]; then
	echo "==> front"
	(cd web && npm ci --no-audit --no-fund && npm run build)
fi
[ -f web/build/index.html ] || { echo "web/build absent" >&2; exit 1; }
cp -r web/build/. panel/internal/webui/dist/

LD_AGENT="-s -w -X github.com/golden0kamia/minager/agent/internal/link.Version=$VERSION"
LD_PANEL="-s -w -X main.version=$VERSION"

for arch in $ARCHES; do
	echo "==> linux/$arch"
	stage=$(mktemp -d)
	# noms sans version : URL stables …/releases/latest/download/<fichier>
	a=$stage/minager-agent_linux_$arch
	p=$stage/minager-panel_linux_$arch
	mkdir -p "$a" "$p"
	CGO_ENABLED=0 GOOS=linux GOARCH=$arch go build -trimpath -ldflags "$LD_AGENT" -o "$a/minager-agent" ./agent/cmd/minager-agent
	CGO_ENABLED=0 GOOS=linux GOARCH=$arch go build -trimpath -tags embedweb -ldflags "$LD_PANEL" -o "$p/minager-panel" ./panel/cmd/minager-panel

	cp deploy/systemd/minager-agent.service deploy/agent.env.example "$a/"
	cp deploy/systemd/minager-panel.service deploy/panel.env.example "$p/"
	cp README.md "$a/" && cp README.md "$p/"

	tar -C "$stage" --owner=0 --group=0 -czf "$DIST/$(basename "$a").tar.gz" "$(basename "$a")"
	tar -C "$stage" --owner=0 --group=0 -czf "$DIST/$(basename "$p").tar.gz" "$(basename "$p")"
	rm -rf "$stage"
done

# Installeurs (version figée par défaut sur celle de la release)
for f in install-agent.sh install-panel.sh; do
	sed "s/^VERSION=latest\$/VERSION=\${MINAGER_VERSION:-$VERSION}/" "deploy/$f" > "$DIST/$f"
	grep -q "MINAGER_VERSION:-$VERSION" "$DIST/$f" || { echo "version non injectée dans $f" >&2; exit 1; }
done
chmod +x "$DIST"/*.sh

(cd "$DIST" && sha256sum -- * > SHA256SUMS)
rm -rf panel/internal/webui/dist
echo "==> dist/"
ls -lh "$DIST"
