<script lang="ts">
	import { goto } from '$app/navigation';
	import { post, errorMessage } from '#lib/api.ts';
	import { auth, roleLabels } from '#lib/auth.svelte.ts';

	let current = $state('');
	let next = $state('');
	let confirmPw = $state('');
	let error = $state('');

	async function submit(e: SubmitEvent) {
		e.preventDefault();
		error = '';
		if (next !== confirmPw) {
			error = 'Les mots de passe ne correspondent pas.';
			return;
		}
		try {
			await post('/api/auth/password', { current, new: next });
			// toutes les sessions sont fermées : reconnexion
			auth.user = null;
			await goto('/login');
		} catch (err) {
			error = errorMessage(err);
		}
	}
</script>

<div class="page-head">
	<div>
		<span class="label">Session</span>
		<h1>Mon compte</h1>
	</div>
	{#if auth.user}
		<div class="screen who">
			<span class="label">Utilisateur</span>
			<span class="value">{auth.user.username}</span>
			<span class="label">Rôle</span>
			<span class="value">{roleLabels[auth.user.role]}</span>
		</div>
	{/if}
</div>

<form class="panel form" onsubmit={submit}>
	<span class="label">Sécurité</span>
	<h2>Changer le mot de passe</h2>
	{#if error}<p class="alert" role="alert"><span class="led rec"></span><span>{error}</span></p>{/if}
	<div class="field">
		<label for="cur">Mot de passe actuel</label>
		<input id="cur" type="password" bind:value={current} autocomplete="current-password" required />
	</div>
	<div class="field">
		<label for="new">Nouveau mot de passe (10 caractères minimum)</label>
		<input id="new" type="password" bind:value={next} autocomplete="new-password" minlength="10" required />
	</div>
	<div class="field">
		<label for="conf">Confirmation</label>
		<input id="conf" type="password" bind:value={confirmPw} autocomplete="new-password" required />
	</div>
	<button class="primary" type="submit">Enregistrer</button>
</form>

<style>
	.page-head .label {
		margin-bottom: 6px;
	}
	.who {
		display: grid;
		grid-template-columns: auto auto;
		gap: 4px 16px;
		align-items: baseline;
	}
	.who .label {
		margin: 0;
		font-size: 11px;
	}
	.who .value {
		color: var(--mustard);
	}
	.form {
		max-width: 520px;
	}
	.form > .label {
		margin-bottom: 6px;
	}
	.alert {
		margin: 0 0 24px;
	}
</style>
