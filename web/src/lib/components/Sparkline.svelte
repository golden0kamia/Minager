<script lang="ts">
	// Petit graphique SVG sans dépendance (séries de la session courante).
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
			.map((v, i) => `${i ? 'L' : 'M'}${(i * step).toFixed(1)},${(height - (Math.min(v, m) / m) * height).toFixed(1)}`)
			.join(' ');
	});
</script>

<svg viewBox="0 0 {w} {height}" preserveAspectRatio="none" style="height: {height}px">
	{#if path}
		<path d="{path} L{w},{height} L0,{height} Z" fill={color} opacity="0.12" />
		<path d={path} fill="none" stroke={color} stroke-width="1.5" vector-effect="non-scaling-stroke" />
	{:else}
		<text x="50%" y="55%" text-anchor="middle" fill="var(--muted)" font-size="11">en attente de données…</text>
	{/if}
</svg>

<style>
	svg {
		width: 100%;
		display: block;
	}
</style>
