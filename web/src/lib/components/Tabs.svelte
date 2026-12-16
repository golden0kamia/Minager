<script lang="ts">
	/** Barre d'onglets (menu déroulant sur mobile). */
	let {
		tabs,
		tab,
		label,
		onselect
	}: { tabs: { id: string; label: string }[]; tab: string; label: string; onselect: (id: string) => void } = $props();
	const uid = $props.id();
</script>

<div class="tabs hide-mobile" role="group" aria-label={label}>
	{#each tabs as t (t.id)}
		<button aria-pressed={tab === t.id} onclick={() => onselect(t.id)}>
			{#if tab === t.id}<span class="led teal"></span>{/if}{t.label}
		</button>
	{/each}
</div>
<div class="tabs-mobile">
	<label for="tab-select-{uid}">Onglet</label>
	<select id="tab-select-{uid}" value={tab} onchange={(e) => onselect(e.currentTarget.value)}>
		{#each tabs as t (t.id)}<option value={t.id}>{t.label}</option>{/each}
	</select>
</div>

<style>
	.tabs {
		display: flex;
		flex-wrap: wrap;
		gap: 10px;
		margin-top: -6px;
	}
	.tabs-mobile {
		display: none;
	}
	@media (max-width: 640px) {
		.tabs-mobile {
			display: block;
		}
	}
</style>
