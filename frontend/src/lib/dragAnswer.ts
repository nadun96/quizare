// Drag answers (D-178): keeping an order in step with the question, and
// putting a dragged element back where Svelte keeps it.
import type { Response } from './types';

/** The order to show: the student's, less items that are gone, then any new ones. */
export function orderFor(optionIds: string[], order: string[] | undefined): string[] {
	const known = new Set(optionIds);
	const kept = [...new Set(order ?? [])].filter((id) => known.has(id));
	return [...kept, ...optionIds.filter((id) => !kept.includes(id))];
}

/** Pairs whose two sides are still in the question; undefined when there were none. */
export function pairsFor(fromIds: string[], toIds: string[], pairs: Record<string, string> | undefined): Record<string, string> | undefined {
	return pairs && Object.fromEntries(Object.entries(pairs).filter(([f, t]) => fromIds.includes(f) && toIds.includes(t)));
}

/** Whether an answer holds anything (as the server's Answered). */
export function holdsAnswer(r: Response | null | undefined): boolean {
	if (!r) return false;
	const full = (v: unknown) => (Array.isArray(v) ? v.length > 0 : typeof v === 'object' && v ? Object.keys(v).length > 0 : typeof v === 'string' ? !!v.trim() : v != null);
	return !!(Object.values(r.input ?? {}).some(full) || r.selected?.length || r.order?.length || r.text?.trim() || Object.values(r.pairs ?? {}).some(Boolean) || Object.values(r.blanks ?? {}).some((v) => v.trim()));
}

/**
 * SortableJS moves the element itself, but the list belongs to Svelte, which
 * removes and redraws items when the answer changes. Left where it was
 * dropped, a moved element could stay behind as a second copy. So it goes
 * home first, and the answer then draws it in its new place.
 */
export function homing() {
	let parent: Node | null = null;
	let next: Node | null = null;
	return {
		start(el: HTMLElement) {
			parent = el.parentNode;
			next = el.nextSibling;
		},
		back(el: HTMLElement) {
			if (parent && (!next || next.parentNode === parent)) parent.insertBefore(el, next);
		}
	};
}

/** The ids of a list's own rows, leaving out anything with an id inside a row. */
export function rowIds(list: Pick<HTMLElement, 'children'>): string[] {
	return [...list.children].map((el) => (el as HTMLElement).dataset?.id).filter((id) => id !== undefined);
}
