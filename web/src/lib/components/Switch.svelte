<script lang="ts">
	import type { Snippet } from 'svelte';

	// Interrupteur 64×32 : piste en creux, pastille sarcelle à droite quand activé.
	let {
		id,
		checked = $bindable(false),
		disabled = false,
		children
	}: { id: string; checked?: boolean; disabled?: boolean; children: Snippet } = $props();
</script>

<div class="switch-row">
	<button
		type="button"
		{id}
		role="switch"
		aria-checked={checked}
		aria-labelledby="{id}-label"
		{disabled}
		class="switch"
		class:on={checked}
		onclick={() => (checked = !checked)}
	>
		<span class="track"><span class="knob"></span></span>
	</button>
	<label id="{id}-label" for={id}>{@render children()}</label>
</div>

<style>
	.switch-row {
		display: flex;
		align-items: center;
		gap: 16px;
		margin-bottom: 12px;
	}
	label {
		margin: 0;
		font-family: var(--font);
		font-size: 16px;
		letter-spacing: 0;
		text-transform: none;
		color: var(--text);
		cursor: pointer;
	}
	.switch {
		width: 64px;
		min-height: 44px;
		height: 44px;
		padding: 0;
		background: transparent;
		box-shadow: none;
		border-radius: 16px;
		flex: none;
	}
	.switch:active:not(:disabled),
	.switch:disabled {
		box-shadow: none;
	}
	.track {
		position: relative;
		display: block;
		width: 64px;
		height: 32px;
		border-radius: 16px;
		box-shadow: var(--hollow);
	}
	.knob {
		position: absolute;
		top: 4px;
		left: 4px;
		width: 24px;
		height: 24px;
		border-radius: 50%;
		background: var(--led-off);
		box-shadow: var(--relief-sm);
		transition:
			transform var(--ease),
			background var(--ease);
	}
	.on .knob {
		transform: translateX(32px);
		background: var(--teal);
		box-shadow: 0 0 8px var(--teal);
	}
</style>
