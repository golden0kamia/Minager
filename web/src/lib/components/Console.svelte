<script lang="ts">
	import { onMount } from 'svelte';
	import { Terminal } from '@xterm/xterm';
	import { FitAddon } from '@xterm/addon-fit';
	import '@xterm/xterm/css/xterm.css';
	import { live } from '#lib/live.svelte.ts';
	import { post, errorMessage } from '#lib/api.ts';

	let { serverId, canSend }: { serverId: string; canSend: boolean } = $props();

	let el: HTMLDivElement;
	let input = $state('');
	let error = $state('');
	let sending = $state(false);
	let history: string[] = [];
	let histIdx = -1;

	// Autocomplétion basique (Tab) sur les commandes courantes.
	const commands = [
		'help', 'list', 'say ', 'tell ', 'msg ', 'kick ', 'ban ', 'ban-ip ', 'pardon ', 'pardon-ip ', 'banlist',
		'op ', 'deop ', 'whitelist on', 'whitelist off', 'whitelist add ', 'whitelist remove ', 'whitelist list',
		'whitelist reload', 'gamemode survival ', 'gamemode creative ', 'gamemode adventure ', 'gamemode spectator ',
		'difficulty ', 'time set day', 'time set night', 'weather clear', 'weather rain', 'tp ', 'give ', 'kill ',
		'save-all', 'save-off', 'save-on', 'reload confirm', 'plugins', 'version', 'tps', 'mspt', 'stop', 'seed',
		'gamerule ', 'setworldspawn', 'spawnpoint ', 'xp ', 'effect give ', 'clear ', 'title '
	];

	function colorize(line: string): string {
		if (line.startsWith('[minager]')) return `\x1b[36m${line}\x1b[0m`;
		if (line.startsWith('> ')) return `\x1b[32m${line}\x1b[0m`;
		if (/\b(ERROR|SEVERE|FATAL)\b|Exception/.test(line)) return `\x1b[31m${line}\x1b[0m`;
		if (/\bWARN(ING)?\b/.test(line)) return `\x1b[33m${line}\x1b[0m`;
		return line;
	}

	onMount(() => {
		const term = new Terminal({
			convertEol: true,
			disableStdin: true,
			cursorBlink: false,
			fontFamily: 'ui-monospace, "JetBrains Mono", Menlo, monospace',
			fontSize: 13,
			scrollback: 5000,
			theme: { background: '#0b0f14', foreground: '#d1d9e0', cursor: '#0b0f14' }
		});
		const fit = new FitAddon();
		term.loadAddon(fit);
		term.open(el);
		fit.fit();
		const ro = new ResizeObserver(() => fit.fit());
		ro.observe(el);

		const unsub = live.subscribeConsole(serverId, {
			history(lines, err) {
				term.reset();
				if (err) term.writeln(`\x1b[31m[minager] console indisponible : ${err}\x1b[0m`);
				for (const l of lines) term.writeln(colorize(l));
			},
			line(l) {
				term.writeln(colorize(l));
			}
		});
		return () => {
			unsub();
			ro.disconnect();
			term.dispose();
		};
	});

	async function send(e: SubmitEvent) {
		e.preventDefault();
		const cmd = input.trim();
		if (!cmd) return;
		sending = true;
		error = '';
		try {
			await post(`/api/servers/${serverId}/command`, { command: cmd });
			history = [cmd, ...history.filter((h) => h !== cmd)].slice(0, 100);
			histIdx = -1;
			input = '';
		} catch (err) {
			error = errorMessage(err);
		} finally {
			sending = false;
		}
	}

	function onkeydown(e: KeyboardEvent) {
		if (e.key === 'ArrowUp' && history.length) {
			histIdx = Math.min(histIdx + 1, history.length - 1);
			input = history[histIdx];
			e.preventDefault();
		} else if (e.key === 'ArrowDown') {
			histIdx = Math.max(histIdx - 1, -1);
			input = histIdx >= 0 ? history[histIdx] : '';
			e.preventDefault();
		} else if (e.key === 'Tab') {
			const v = input.replace(/^\//, '');
			const match = commands.filter((c) => c.startsWith(v));
			if (v && match.length) {
				// complète jusqu'au plus long préfixe commun
				let p = match[0];
				for (const m of match) while (!m.startsWith(p)) p = p.slice(0, -1);
				input = p.length > v.length ? p : match[0];
			}
			e.preventDefault();
		}
	}
</script>

<div class="console">
	<div class="term" bind:this={el}></div>
	{#if canSend}
		<form class="row" onsubmit={send}>
			<span class="prompt mono">&gt;</span>
			<input
				class="mono"
				bind:value={input}
				{onkeydown}
				placeholder="Commande (Tab : compléter, ↑/↓ : historique)"
				autocomplete="off"
				spellcheck="false"
				disabled={sending}
			/>
			<button type="submit" disabled={sending || !input.trim()}>Envoyer</button>
		</form>
		{#if error}<div class="error small">{error}</div>{/if}
	{/if}
</div>

<style>
	.console {
		display: flex;
		flex-direction: column;
		gap: 0.5rem;
	}
	.term {
		height: min(65vh, 640px);
		background: #0b0f14;
		border: 1px solid var(--border);
		border-radius: var(--radius);
		padding: 0.5rem;
		overflow: hidden;
	}
	form {
		flex-wrap: nowrap;
	}
	.prompt {
		color: var(--accent);
	}
	.error {
		margin: 0;
	}
</style>
