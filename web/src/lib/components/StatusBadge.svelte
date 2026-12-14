<script lang="ts">
	import { statusLabels } from '#lib/format.ts';
	import type { Status } from '#lib/types.ts';

	let { status, title = '' }: { status: Status; title?: string } = $props();

	// Voyant + libellé : l'état ne repose jamais sur la couleur seule.
	const led: Record<Status, string> = {
		running: 'ok',
		starting: 'mustard blink',
		stopping: 'mustard blink',
		installing: 'mustard blink',
		crashed: 'rec',
		error: 'rec',
		stopped: '',
		unknown: ''
	};
</script>

<span class="badge" {title}>
	<span class="led {led[status] ?? ''}"></span>{statusLabels[status] ?? status}
</span>

<style>
	.badge {
		display: inline-flex;
		align-items: center;
		gap: 10px;
		font-family: var(--mono);
		font-size: 13px;
		letter-spacing: 0.14em;
		text-transform: uppercase;
		color: var(--text-muted);
		white-space: nowrap;
	}
</style>
