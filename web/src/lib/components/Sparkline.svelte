<script lang="ts">
	// Petit graphique SVG sans dépendance (séries de la session courante), tracé sur un écran.
	let {
		values,
		max = undefined,
		color = 'var(--accent)',
		height = 60
	}: { values: number[]; max?: number; color?: string; height?: number } = $props();

	const w = 300;
	const path = $derived.by(() => {
		if (values.length < 2) return '';
		const m = max ?? Math.max(1, ...values) * 1.1;
		const step = w / (values.length - 1);
		return values
			.map((v, i) => `${i ? 'L' : 'M'}${(i * step).toFixed(1)},${(height - (Math.min(v, m) / m) * (height - 4) - 2).toFixed(1)}`)
			.join(' ');
	});
</script>

<div class="plot" style="height: {height}px">
	{#if path}
		<svg viewBox="0 0 {w} {height}" preserveAspectRatio="none" aria-hidden="true">
			{#each [0.25, 0.5, 0.75] as g (g)}
				<line x1="0" x2={w} y1={height * g} y2={height * g} class="grid" vector-effect="non-scaling-stroke" />
			{/each}
			<path d="{path} L{w},{height} L0,{height} Z" fill={color} opacity="0.14" />
			<path
				d={path}
				fill="none"
				stroke={color}
				stroke-width="2"
				stroke-linecap="round"
				stroke-linejoin="round"
				vector-effect="non-scaling-stroke"
			/>
		</svg>
	{:else}
		<span class="wait">EN ATTENTE DE DONNÉES</span>
	{/if}
</div>

<style>
	.plot {
		position: relative;
		display: grid;
		place-items: center;
	}
	svg {
		position: absolute;
		inset: 0;
		width: 100%;
		height: 100%;
		display: block;
	}
	.grid {
		stroke: var(--scr-off);
		stroke-width: 1;
		stroke-dasharray: 2 4;
	}
	.wait {
		font-family: var(--mono);
		font-size: 11px;
		letter-spacing: 0.14em;
		color: var(--scr-muted);
	}
</style>
