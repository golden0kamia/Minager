<script lang="ts">
	// Jauge à segments façon vumètre, à placer sur un écran encastré.
	let {
		value,
		label,
		readout = '',
		segments = 20
	}: { value: number | null | undefined; label: string; readout?: string; segments?: number } = $props();

	const pct = $derived(value == null || isNaN(value) ? 0 : Math.max(0, Math.min(100, value)));
	const lit = $derived(Math.round((pct / 100) * segments));

	function tone(i: number): string {
		const f = (i + 1) / segments;
		return f > 0.85 ? 'rec' : f > 0.6 ? 'mustard' : 'ok';
	}
</script>

<div class="meter">
	<div class="head">
		<span class="label">{label}</span>
		<span class="value">{readout}</span>
	</div>
	<div
		class="segs"
		role="meter"
		aria-label={label}
		aria-valuemin={0}
		aria-valuemax={100}
		aria-valuenow={Math.round(pct)}
		aria-valuetext={readout || `${Math.round(pct)} %`}
	>
		{#each { length: segments } as _, i (i)}
			<span class="seg {i < lit ? tone(i) : ''}"></span>
		{/each}
	</div>
</div>

<style>
	.meter {
		display: flex;
		flex-direction: column;
		gap: 8px;
	}
	.head {
		display: flex;
		justify-content: space-between;
		align-items: baseline;
		gap: 12px;
	}
	.head .label {
		font-size: 12px;
	}
	.value {
		color: var(--scr-text);
		white-space: nowrap;
	}
	.segs {
		display: flex;
		gap: 3px;
		height: 14px;
	}
	.seg {
		flex: 1;
		border-radius: 2px;
		background: #4a443b;
		transition: background 0.2s;
	}
	.seg.ok {
		background: var(--ok);
	}
	.seg.mustard {
		background: var(--mustard);
	}
	.seg.rec {
		background: var(--rec);
	}
</style>
