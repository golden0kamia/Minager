<script lang="ts">
	import { onMount } from 'svelte';
	import { get, post, patch, del, errorMessage } from '#lib/api.ts';
	import { auth, can, roleLabels } from '#lib/auth.svelte.ts';
	import { fmtDate } from '#lib/format.ts';
	import type { Role, User } from '#lib/types.ts';

	let users = $state<User[]>([]);
	let error = $state('');
	let info = $state('');
	let username = $state('');
	let password = $state('');
	let role = $state<Role>('viewer');

	async function load() {
		try {
			users = await get<User[]>('/api/users');
		} catch (e) {
			error = errorMessage(e);
		}
	}
	onMount(load);

	async function create(e: SubmitEvent) {
		e.preventDefault();
		error = info = '';
		try {
			await post('/api/users', { username, password, role });
			info = `Utilisateur « ${username} » créé.`;
			username = password = '';
			await load();
		} catch (err) {
			error = errorMessage(err);
		}
	}

	async function setRole(u: User, r: Role) {
		error = info = '';
		try {
			await patch(`/api/users/${u.id}`, { role: r });
			await load();
		} catch (e) {
			error = errorMessage(e);
			await load();
		}
	}

	async function resetPassword(u: User) {
		const pw = prompt(`Nouveau mot de passe pour « ${u.username} » (10 caractères minimum) :`);
		if (!pw) return;
		error = info = '';
		try {
			await patch(`/api/users/${u.id}`, { password: pw });
			info = `Mot de passe de « ${u.username} » modifié ; ses sessions ont été fermées.`;
		} catch (e) {
			error = errorMessage(e);
		}
	}

	async function remove(u: User) {
		if (!confirm(`Supprimer « ${u.username} » ?`)) return;
		error = info = '';
		try {
			await del(`/api/users/${u.id}`);
			await load();
		} catch (e) {
			error = errorMessage(e);
		}
	}
</script>

<h1>Utilisateurs</h1>
{#if !can('admin')}
	<div class="error">Réservé aux administrateurs.</div>
{:else}
	{#if error}<div class="error">{error}</div>{/if}
	{#if info}<div class="notice">{info}</div>{/if}

	<form class="card row add" onsubmit={create}>
		<input bind:value={username} placeholder="Nom d'utilisateur" autocomplete="off" required />
		<input bind:value={password} type="password" placeholder="Mot de passe (10+ caractères)" autocomplete="new-password" required minlength="10" />
		<select bind:value={role}>
			{#each Object.entries(roleLabels) as [k, v] (k)}<option value={k}>{v}</option>{/each}
		</select>
		<button class="primary" type="submit">Créer</button>
	</form>

	<div class="card table-wrap">
		<table>
			<thead><tr><th>Utilisateur</th><th>Rôle</th><th class="hide-mobile">Créé le</th><th></th></tr></thead>
			<tbody>
				{#each users as u (u.id)}
					<tr>
						<td>{u.username}{#if u.id === auth.user?.id} <span class="muted small">(vous)</span>{/if}</td>
						<td>
							<select value={u.role} onchange={(e) => setRole(u, e.currentTarget.value as Role)} disabled={u.id === auth.user?.id}>
								{#each Object.entries(roleLabels) as [k, v] (k)}<option value={k}>{v}</option>{/each}
							</select>
						</td>
						<td class="hide-mobile muted small">{fmtDate(u.created_at)}</td>
						<td class="actions">
							<button class="small" onclick={() => resetPassword(u)}>Mot de passe</button>
							<button class="small danger" onclick={() => remove(u)} disabled={u.id === auth.user?.id}>Supprimer</button>
						</td>
					</tr>
				{/each}
			</tbody>
		</table>
	</div>
	<p class="muted small">
		Administrateur : tout. Modérateur : console, démarrage/arrêt, joueurs, lancement de sauvegardes. Lecture seule :
		consultation.
	</p>
{/if}

<style>
	.add {
		margin-bottom: 1rem;
	}
	.add input {
		flex: 1;
		min-width: 160px;
	}
	.add select {
		width: auto;
	}
	td select {
		width: auto;
	}
	.actions {
		text-align: right;
		white-space: nowrap;
	}
</style>
