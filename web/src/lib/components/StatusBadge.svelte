<script lang="ts">
	import { statusLabels } from '#lib/format.ts';
	import type { Status } from '#lib/types.ts';

	let { status, title = '' }: { status: Status; title?: string } = $props();
</script>

<span class="badge s-{status}" {title}>
	<span class="dot"></span>{statusLabels[status] ?? status}
</span>

<style>
	.badge {
		display: inline-flex;
		align-items: center;
		gap: 0.4rem;
		font-size: 0.8rem;
		padding: 0.15rem 0.55rem;
		border-radius: 999px;
		background: var(--bg-3);
		border: 1px solid var(--border);
		white-space: nowrap;
	}
	.dot {
		width: 8px;
		height: 8px;
		border-radius: 50%;
		background: var(--muted);
	}
	.s-running .dot {
		background: var(--accent);
		box-shadow: 0 0 6px var(--accent);
	}
	.s-starting .dot,
	.s-stopping .dot,
	.s-installing .dot {
		background: var(--yellow);
		animation: pulse 1s infinite alternate;
	}
	.s-crashed .dot,
	.s-error .dot {
		background: var(--red);
	}
	.s-crashed,
	.s-error {
		border-color: #7f1d1d;
	}
	@keyframes pulse {
		to {
			opacity: 0.3;
		}
	}
</style>
