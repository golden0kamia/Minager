// Package webui fournit le front (build SvelteKit) intégré au binaire.
//
// Le build n'est embarqué qu'avec le tag `embedweb` (binaires de release, voir
// scripts/release.sh) : `dist/` est alors une copie de web/build. Sans le tag,
// FS renvoie nil et le panel sert MINAGER_WEB_DIR (ou l'API seule).
package webui
