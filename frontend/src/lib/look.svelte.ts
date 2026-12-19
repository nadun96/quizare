// How an activity looks (D-169): the cartoon look of polls (D-150), or classic.
// A teacher sets the look of their new polls, meetings and tutoring sessions;
// each can be changed afterwards.
import { api } from './api';
import { toonVars } from './poll/toon';
import { prefs } from './ui/prefs.svelte';

export type Look = 'cartoon' | 'classic';

export const LOOKS: { v: Look; label: string; hint: string }[] = [
	{ v: 'cartoon', label: 'Cartoon', hint: 'Thick outlines, bright colours and a rounded typeface.' },
	{ v: 'classic', label: 'Classic', hint: 'Your usual theme and colours.' }
];

export const isLook = (v: unknown): v is Look => v === 'cartoon' || v === 'classic';

/** The attributes of an element in that look: the toon class, and the cartoon's
 * own theme and colours. Someone who chose one look everywhere (D-188) gets that one. */
export function lookAttrs(look: Look | undefined | null) {
	const cartoon = (prefs.look === 'auto' ? look : prefs.look) !== 'classic';
	return { cartoon, theme: cartoon ? 'quiz' : undefined, style: cartoon ? toonVars : undefined };
}

let mine = $state<Look | null>(null);
let asked = false;

/** The teacher's own look for new activities, fetched once. */
export function teacherLook(): Look {
	if (!asked) {
		asked = true;
		api.get<{ effective: { activity_look?: string } }>('/api/teacher/settings').then(
			(r) => (mine = isLook(r.effective?.activity_look) ? r.effective.activity_look : 'cartoon'),
			() => (mine = 'cartoon')
		);
	}
	return mine ?? 'cartoon';
}
