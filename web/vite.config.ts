import { defineConfig } from 'vite';
import { sveltekit } from '@sveltejs/kit/vite';
import adapter from '@sveltejs/adapter-static';

// SPA statique servie par le panel (MINAGER_WEB_DIR=web/build).
// En dev, /api (HTTP + WebSocket) est relayé vers le panel local.
export default defineConfig({
	plugins: [
		sveltekit({
			adapter: adapter({ fallback: 'index.html' })
		})
	],
	server: {
		proxy: {
			'/api': { target: process.env.MINAGER_PANEL_URL ?? 'http://localhost:8080', ws: true }
		}
	}
});
