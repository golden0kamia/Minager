<script lang="ts" module>
	// Icônes au trait (2 px, extrémités arrondies), grille 24×24.
	const paths = {
		play: ['M7 4.5v15l12-7.5z'],
		stop: ['M6.5 6.5h11v11h-11z'],
		restart: ['M20 12a8 8 0 1 1-2.34-5.66', 'M20 4v5h-5'],
		power: ['M12 3v8', 'M6.6 6.6a8 8 0 1 0 10.8 0'],
		zap: ['M13 2 4 14h7l-1 8 9-12h-7z'],
		terminal: ['M4 17l6-5-6-5', 'M12 19h8'],
		plus: ['M12 5v14', 'M5 12h14'],
		copy: ['M9 9h11v11H9z', 'M5 15H4V4h11v1'],
		check: ['M5 12.5l4.5 4.5L19 7.5'],
		x: ['M6 6l12 12', 'M18 6 6 18'],
		logout: ['M9 21H5V3h4', 'M16 17l5-5-5-5', 'M21 12H9'],
		trash: ['M4 7h16', 'M10 11v6', 'M14 11v6', 'M6 7l1 13h10l1-13', 'M9 7V4h6v3'],
		key: ['M3 15.5a4.5 4.5 0 1 0 9 0a4.5 4.5 0 1 0-9 0', 'M11 12l9-9', 'M17 6l3 3'],
		sun: [
			'M8 12a4 4 0 1 0 8 0a4 4 0 1 0-8 0',
			'M12 2v2',
			'M12 20v2',
			'M4.9 4.9l1.4 1.4',
			'M17.7 17.7l1.4 1.4',
			'M2 12h2',
			'M20 12h2',
			'M4.9 19.1l1.4-1.4',
			'M17.7 6.3l1.4-1.4'
		],
		moon: ['M20 14.5A8 8 0 0 1 9.5 4a8 8 0 1 0 10.5 10.5z'],
		menu: ['M4 7h16', 'M4 12h16', 'M4 17h16'],
		user: ['M20 21a8 8 0 0 0-16 0', 'M8 7a4 4 0 1 0 8 0a4 4 0 1 0-8 0'],
		arrowLeft: ['M19 12H5', 'M11 18l-6-6 6-6'],
		arrowRight: ['M5 12h14', 'M13 6l6 6-6 6'],
		send: ['M4 12h12', 'M12 6l6 6-6 6']
	} as const;
	export type IconName = keyof typeof paths;
</script>

<script lang="ts">
	let { name, size = 20 }: { name: IconName; size?: number } = $props();
</script>

<svg
	width={size}
	height={size}
	viewBox="0 0 24 24"
	fill="none"
	stroke="currentColor"
	stroke-width="2"
	stroke-linecap="round"
	stroke-linejoin="round"
	aria-hidden="true"
	focusable="false"
>
	{#each paths[name] as d (d)}<path {d} />{/each}
</svg>

<style>
	svg {
		flex: none;
		display: block;
	}
</style>
