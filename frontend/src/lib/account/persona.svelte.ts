// How the person appears (D-201): a username of their own, an alias for
// boards that don't show names, and an avatar. Shared by the account page's
// cards.
import { api } from '../api';
import { auth } from '../session.svelte';

export type Persona = { username: string; alias: string; figure: string; avatar: string; figures: string[] };

export const persona = $state<{ v: Persona | null }>({ v: null });

export async function loadPersona() {
	persona.v = await api.get<Persona>('/api/auth/me/identity');
}

export async function savePersona(part: Partial<Pick<Persona, 'username' | 'alias' | 'figure'>>) {
	persona.v = await api.put<Persona>('/api/auth/me/identity', part);
	if (auth.user) auth.user = { ...auth.user, avatar: persona.v.avatar };
}
