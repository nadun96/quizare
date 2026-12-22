import { localeTag, tr } from '$lib/i18n/i18n.svelte';
import { toLocalInput } from '$lib/tutorial/tutorial';
// Self-paced questionnaires (D-205): a quiz session open between two dates.

/** What is wrong with the dates typed (datetime-local values), or ''. */
export function windowProblem(opens: string, closes: string, now = new Date()): string {
	if (!closes) return tr("Choose when it closes");
	const c = new Date(closes);
	if (!(c > now)) return tr("The closing time must be in the future");
	if (opens && !(c > new Date(opens))) return tr("It must close after it opens");
	return '';
}

/** A week from now at 23:59, as a datetime-local value. */
export function defaultCloses(now = new Date()): string {
	const d = new Date(now);
	d.setDate(d.getDate() + 7);
	d.setHours(23, 59, 0, 0);
	return toLocalInput(d.toISOString());
}

const when = (iso: string) => new Date(iso).toLocaleString(localeTag(), { day: 'numeric', month: 'short', hour: 'numeric', minute: '2-digit' });

/** "Self-paced · open until 24 Dec, 10:00", or with the opening still ahead; '' for a live session. */
export function windowText(s: { opens_at?: string | null; closes_at?: string | null }, now = new Date()): string {
	if (!s.closes_at) return '';
	if (s.opens_at && new Date(s.opens_at) > now) return tr("Self-paced · opens {0} · closes {1}", [when(s.opens_at), when(s.closes_at)]);
	return tr("Self-paced · open until {0}", [when(s.closes_at)]);
}
