// Thème clair / sombre : suit prefers-color-scheme tant que l'utilisateur
// n'a pas basculé manuellement (choix mémorisé dans localStorage).
type Mode = 'light' | 'dark';
const KEY = 'minager-theme';

class ThemeState {
	mode = $state<Mode>('light');
	#manual = false;
	#started = false;

	init() {
		if (this.#started) return;
		this.#started = true;
		const mq = matchMedia('(prefers-color-scheme: dark)');
		const forced = document.documentElement.dataset.theme;
		if (forced === 'light' || forced === 'dark') {
			this.#manual = true;
			this.mode = forced;
		} else {
			this.mode = mq.matches ? 'dark' : 'light';
		}
		mq.addEventListener('change', (e) => {
			if (!this.#manual) this.mode = e.matches ? 'dark' : 'light';
		});
	}

	toggle() {
		this.mode = this.mode === 'dark' ? 'light' : 'dark';
		this.#manual = true;
		document.documentElement.dataset.theme = this.mode;
		try {
			localStorage.setItem(KEY, this.mode);
		} catch {
			/* stockage indisponible : choix limité à la session */
		}
	}
}

export const theme = new ThemeState();
