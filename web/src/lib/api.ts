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
export const put = <T>(path: string, body: unknown) => api<T>('PUT', path, body);

/** Envoie un fichier brut (corps binaire) avec suivi de progression (0–1). */
export function upload(path: string, file: Blob, onProgress?: (p: number) => void): Promise<void> {
	return new Promise((resolve, reject) => {
		const xhr = new XMLHttpRequest();
		xhr.open('POST', path);
		xhr.withCredentials = true;
		xhr.setRequestHeader('Content-Type', 'application/octet-stream');
		if (auth.csrf) xhr.setRequestHeader('X-CSRF-Token', auth.csrf);
		xhr.upload.onprogress = (e) => {
			if (e.lengthComputable) onProgress?.(e.loaded / e.total);
		};
		xhr.onerror = () => reject(new ApiError(0, 'Panel injoignable'));
		xhr.onload = () => {
			if (xhr.status >= 200 && xhr.status < 300) return resolve();
			let msg = `Erreur ${xhr.status}`;
			try {
				msg = JSON.parse(xhr.responseText)?.error ?? msg;
			} catch {
				/* corps non JSON */
			}
			reject(new ApiError(xhr.status, msg));
		};
		xhr.send(file);
	});
}

/** Construit une query string (?a=1&b=2). */
export function qs(params: Record<string, string>): string {
	return '?' + new URLSearchParams(params).toString();
}

export function errorMessage(e: unknown): string {
	return e instanceof Error ? e.message : String(e);
}
