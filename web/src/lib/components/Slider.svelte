<script lang="ts">
	// Curseur : piste en creux de 12 px, remplissage moutarde, poignée ronde 28 px en relief.
	let {
		id,
		value = $bindable(0),
		min = 0,
		max = 100,
		step = 1,
		display
	}: { id: string; value?: number; min?: number; max?: number; step?: number; display: string } = $props();

	const frac = $derived(max > min ? (value - min) / (max - min) : 0);
</script>

<div class="slider">
	<div class="rail">
		<span class="track"><span class="fill" style="width: calc(14px + (100% - 28px) * {frac})"></span></span>
		<input type="range" {id} {min} {max} {step} bind:value aria-valuetext={display} />
	</div>
	<output for={id} class="value">{display}</output>
</div>

<style>
	.slider {
		display: flex;
		align-items: center;
		gap: 20px;
	}
	.rail {
		position: relative;
		flex: 1;
		height: 44px;
	}
	.track {
		position: absolute;
		left: 0;
		right: 0;
		top: 16px;
		height: 12px;
		border-radius: var(--r-track);
		box-shadow: var(--hollow);
		overflow: hidden;
	}
	.fill {
		display: block;
		height: 100%;
		background: var(--mustard);
		border-radius: var(--r-track);
	}
	input {
		position: absolute;
		inset: 0;
		width: 100%;
		height: 44px;
		min-height: 0;
		margin: 0;
		padding: 0;
		background: transparent;
		box-shadow: none;
		appearance: none;
		cursor: pointer;
	}
	input:focus {
		outline: none;
	}
	input::-webkit-slider-runnable-track {
		height: 44px;
		background: transparent;
	}
	input::-moz-range-track {
		height: 44px;
		background: transparent;
	}
	input::-webkit-slider-thumb {
		appearance: none;
		width: 28px;
		height: 28px;
		margin-top: 8px;
		border-radius: 50%;
		background: var(--surface);
		box-shadow: var(--relief-sm);
	}
	input::-moz-range-thumb {
		width: 28px;
		height: 28px;
		border: 0;
		border-radius: 50%;
		background: var(--surface);
		box-shadow: var(--relief-sm);
	}
	input:focus-visible::-webkit-slider-thumb {
		outline: 2px solid var(--accent);
		outline-offset: 2px;
	}
	input:focus-visible::-moz-range-thumb {
		outline: 2px solid var(--accent);
		outline-offset: 2px;
	}
	output {
		min-width: 64px;
		text-align: right;
		font-size: 13px;
		color: var(--text);
	}
</style>
