<script lang="ts">
	import { onMount } from 'svelte';
	import { Terminal, type ITheme } from '@xterm/xterm';
	import { FitAddon } from '@xterm/addon-fit';
	import '@xterm/xterm/css/xterm.css';
	import Icon from './Icon.svelte';
	import { live } from '#lib/live.svelte.ts';
	import { theme } from '#lib/theme.svelte.ts';
	import { post, errorMessage } from '#lib/api.ts';

	let { serverId, canSend }: { serverId: string; canSend: boolean } = $props();

	let el: HTMLDivElement;
	let term: Terminal | undefined;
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
		if (line.startsWith('> ')) return `\x1b[33m${line}\x1b[0m`;
		if (/\b(ERROR|SEVERE|FATAL)\b|Exception/.test(line)) return `\x1b[31m${line}\x1b[0m`;
		if (/\bWARN(ING)?\b/.test(line)) return `\x1b[35m${line}\x1b[0m`;
		return line;
	}

	// Palette de l'écran (--screen-deep) : chaque couleur ≥ 4,5:1 sur le fond.
	function termTheme(): ITheme {
		const bg = getComputedStyle(document.documentElement).getPropertyValue('--screen-deep').trim() || '#1e1b17';
		return {
			background: bg,
			foreground: '#EDE5D3',
			cursor: bg,
			selectionBackground: '#4A443B',
			cyan: '#4FB3AB',
			yellow: '#E9A93B',
			red: '#E5604B',
			magenta: '#E8692A',
			green: '#2F9C93'
		};
	}

	onMount(() => {
		const t = new Terminal({
			convertEol: true,
			disableStdin: true,
			cursorBlink: false,
			fontFamily: '"Share Tech Mono", ui-monospace, Menlo, monospace',
			fontSize: 13,
			lineHeight: 1.25,
			scrollback: 5000,
			theme: termTheme()
		});
		term = t;
		const fit = new FitAddon();
		t.loadAddon(fit);
		t.open(el);
		fit.fit();
		// la police mono peut arriver après l'ouverture : on remesure
		document.fonts?.ready.then(() => {
			t.options.fontFamily = '"Share Tech Mono", ui-monospace, Menlo, monospace';
			fit.fit();
		});
		const ro = new ResizeObserver(() => fit.fit());
		ro.observe(el);

		const unsub = live.subscribeConsole(serverId, {
			history(lines, err) {
				t.reset();
				if (err) t.writeln(`\x1b[31m[minager] console indisponible : ${err}\x1b[0m`);
				for (const l of lines) t.writeln(colorize(l));
			},
			line(l) {
				t.writeln(colorize(l));
			}
		});
		return () => {
			unsub();
			ro.disconnect();
			t.dispose();
			term = undefined;
		};
	});

	// Suit le thème (fond d'écran clair/sombre).
	$effect(() => {
		void theme.mode;
		if (term) term.options.theme = termTheme();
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

<section class="panel console" aria-label="Console du serveur">
	<div class="screen deep term-screen">
		<div class="stripes" aria-hidden="true"><span></span><span></span><span></span></div>
		<div class="term" bind:this={el}></div>
	</div>
	{#if canSend}
		<form onsubmit={send}>
			<label class="sr-only" for="console-cmd">Commande</label>
			<span class="prompt value" aria-hidden="true">&gt;</span>
			<input
				id="console-cmd"
				class="mono"
				bind:value={input}
				{onkeydown}
				placeholder="Commande (Tab : compléter, ↑/↓ : historique)"
				autocomplete="off"
				spellcheck="false"
				disabled={sending}
			/>
			<button type="submit" class="round" aria-label="Envoyer la commande" disabled={sending || !input.trim()}>
				<Icon name="send" />
			</button>
		</form>
		{#if error}<p class="alert small"><span class="led rec"></span><span>{error}</span></p>{/if}
	{/if}
</section>

<style>
	.console {
		display: flex;
		flex-direction: column;
		gap: 14px;
	}
	.term-screen {
		position: relative;
		padding: 17px 11px 10px;
	}
	.term-screen .stripes {
		position: absolute;
		top: 10px;
		right: 18px;
		width: 48px;
		gap: 3px;
	}
	.term-screen .stripes > span {
		height: 3px;
	}
	.term {
		height: min(62vh, 620px);
		overflow: hidden;
	}
	form {
		position: relative;
		display: flex;
		align-items: center;
		gap: 10px;
	}
	.prompt {
		position: absolute;
		left: 16px;
		color: var(--text-muted);
		pointer-events: none;
	}
	form input {
		padding-left: 22px;
		font-size: 13px;
	}
	.alert {
		margin: 0;
	}
</style>
