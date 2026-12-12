import { goto } from '$app/navigation';
import { auth } from './auth.svelte.ts';

export class ApiError extends Error {
	constructor(
		public status: number,
		message: string
	) {
		super(message);
	}
}

/** Appel JSON à l'API du panel ; ajoute l'en-tête CSRF aux requêtes modifiantes. */
export async function api<T = unknown>(method: string, path: string, body?: unknown): Promise<T> {
	const headers: Record<string, string> = {};
	if (body !== undefined) headers['Content-Type'] = 'application/json';
	if (method !== 'GET' && auth.csrf) headers['X-CSRF-Token'] = auth.csrf;
	let res: Response;
	try {
		res = await fetch(path, {
			method,
			headers,
			body: body === undefined ? undefined : JSON.stringify(body),
			credentials: 'same-origin'
		});
	} catch {
		throw new ApiError(0, 'Panel injoignable');
	}
	if (res.status === 401 && path !== '/api/auth/login') {
		auth.user = null;
		if (location.pathname !== '/login') await goto('/login');
		throw new ApiError(401, 'Session expirée');
	}
	if (!res.ok) {
		let msg = `Erreur ${res.status}`;
		try {
			const j = await res.json();
			if (j?.error) msg = j.error;
		} catch {
			/* corps non JSON */
		}
		throw new ApiError(res.status, msg);
	}
	if (res.status === 204) return undefined as T;
	return (await res.json()) as T;
}

export const get = <T>(path: string) => api<T>('GET', path);
export const post = <T>(path: string, body?: unknown) => api<T>('POST', path, body ?? {});
export const del = <T>(path: string) => api<T>('DELETE', path);
export const patch = <T>(path: string, body: unknown) => api<T>('PATCH', path, body);

export function errorMessage(e: unknown): string {
	return e instanceof Error ? e.message : String(e);
}
