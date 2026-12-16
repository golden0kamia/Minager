<script lang="ts">
	import type { Snippet } from 'svelte';

	// Interrupteur 48×24 (zone cliquable 36 px, 44 px au tactile) : piste en creux, pastille sarcelle à droite quand activé.
	let {
		id,
		checked = $bindable(false),
		disabled = false,
		onchange,
		children
	}: { id: string; checked?: boolean; disabled?: boolean; onchange?: (checked: boolean) => void; children: Snippet } =
		$props();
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
		onclick={() => {
			checked = !checked;
			onchange?.(checked);
		}}
	>
		<span class="track"><span class="knob"></span></span>
	</button>
	<label id="{id}-label" for={id}>{@render children()}</label>
</div>

<style>
	.switch-row {
		display: flex;
		align-items: center;
		gap: 10px;
		margin-bottom: 6px;
	}
	label {
		margin: 0;
		font-family: var(--font);
		font-size: 14px;
		letter-spacing: 0;
		text-transform: none;
		color: var(--text);
		cursor: pointer;
	}
	.switch {
		width: 48px;
		min-height: 36px;
		height: 36px;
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
		width: 48px;
		height: 24px;
		border-radius: 12px;
		box-shadow: var(--hollow);
	}
	.knob {
		position: absolute;
		top: 3px;
		left: 3px;
		width: 18px;
		height: 18px;
		border-radius: 50%;
		background: var(--led-off);
		box-shadow: var(--relief-sm);
		transition:
			transform var(--ease),
			background var(--ease);
	}
	.on .knob {
		transform: translateX(24px);
		background: var(--teal);
		box-shadow: 0 0 8px var(--teal);
	}
	@media (pointer: coarse) {
		.switch {
			min-height: 44px;
			height: 44px;
		}
	}
</style>
