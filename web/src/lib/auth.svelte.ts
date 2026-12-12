import type { Role, User } from './types.ts';

// Session courante (rempli par le layout via /api/auth/me ou la connexion).
export const auth = $state({
	ready: false,
	user: null as User | null,
	csrf: ''
});

const levels: Record<Role, number> = { viewer: 1, moderator: 2, admin: 3 };

/** Vrai si l'utilisateur courant a au moins le rôle demandé (cf. SPEC §2). */
export function can(min: Role): boolean {
	return !!auth.user && levels[auth.user.role] >= levels[min];
}

export const roleLabels: Record<Role, string> = {
	admin: 'Administrateur',
	moderator: 'Modérateur',
	viewer: 'Lecture seule'
};
