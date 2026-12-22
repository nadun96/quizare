import { tr } from '$lib/i18n/i18n.svelte';
// Tries (D-131, D-204): how many a student may take, 0 for no limit, and
// which one counts.

export type TriesCount = 'highest' | 'average' | 'latest';

/** The rule in one sentence, for the student. */
export function countText(c: TriesCount | string | undefined): string {
	if (c === 'average') return tr("The average of your tries counts.");
	if (c === 'latest') return tr("Your latest try counts.");
	return tr("Your best try counts.");
}

/** "Try 2 of 5. …", or "Try 3. …" with no limit; nothing when only one try is allowed. */
export function tryLine(n: number, tries: number, c: TriesCount | string | undefined): string {
	if (tries === 0) return tr("Try {0}. {1}", [n, countText(c)]);
	if (tries > 1) return tr("Try {0} of {1}. {2}", [n, tries, countText(c)]);
	return '';
}

/** " · average of 3 tries" beside an item in a list, when there were several. */
export function countLine(c: TriesCount | string | undefined, n: number): string {
	if (n <= 1) return '';
	if (c === 'average') return tr(" · average of {0} tries", [n]);
	if (c === 'latest') return tr(" · latest of {0} tries", [n]);
	return tr(" · best of {0} tries", [n]);
}

/** The teacher's badge on a student's row, which shows one of their tries. */
export function triesBadge(c: TriesCount | string | undefined, tries: number, shown: number): string {
	if (c === 'average') return tr("average of {0} tries counts · try {1} shown", [tries, shown]);
	if (c === 'latest') return tr("latest of {0} tries counts · try {1} shown", [tries, shown]);
	return tr("best of {0} tries · try {1}", [tries, shown]);
}
