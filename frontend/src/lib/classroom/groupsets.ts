// Groups made for an assessment (D-187): students join them for a time or
// are spread at random; each group's leader is voted, chosen or drawn.
import { tr } from '$lib/i18n/i18n.svelte';

export type Phase = 'joining' | 'leader' | 'done';
export type Leaders = 'vote' | 'teacher' | 'random' | 'none';
export type GroupSet = {
	id: string;
	classroom_id: string;
	name: string;
	forming: 'join' | 'random';
	max_size: number | null;
	join_until: string | null;
	leaders: Leaders;
	lead_until: string | null;
	phase: Phase;
	groups: number;
	waiting: number;
	votes: number;
	created_at: string;
};
/** A set as a student of the course sees it. */
export type MySet = { id: string; name: string; classroom_id: string; classroom: string; phase: Phase; join_until: string | null; leaders: Leaders; lead_until: string | null; max_size: number | null; group_id: string | null; vote: string | null };

export type SetForm = { name: string; count: number; max_size: number | null; forming: 'join' | 'random'; balance: boolean; join_minutes: number; leaders: Leaders; lead_minutes: number };

/** How long a phase can last; 0 is "until I close it". */
export const TIMES: { v: number; label: string }[] = [
	{ v: 2, label: '2 minutes' },
	{ v: 5, label: '5 minutes' },
	{ v: 10, label: '10 minutes' },
	{ v: 30, label: '30 minutes' },
	{ v: 60, label: '1 hour' },
	{ v: 1440, label: '1 day' },
	{ v: 2880, label: '2 days' },
	{ v: 10080, label: '1 week' }
];

export const emptySet = (name = ''): SetForm => ({ name: name.slice(0, 50), count: 4, max_size: null, forming: 'join', balance: true, join_minutes: 1440, leaders: 'vote', lead_minutes: 1440 });

/** What the server is sent: times only where they mean something. */
export function setBody(f: SetForm) {
	return {
		name: f.name,
		count: Number(f.count),
		max_size: Number(f.max_size) || null,
		forming: f.forming,
		balance: f.balance,
		join_minutes: f.forming === 'join' && f.join_minutes ? f.join_minutes : null,
		leaders: f.leaders,
		lead_minutes: (f.leaders === 'vote' || f.leaders === 'teacher') && f.lead_minutes ? f.lead_minutes : null
	};
}

/** Where a set stands, in a few words; when formats a time. */
export function phaseText(s: Pick<GroupSet, 'phase' | 'join_until' | 'lead_until' | 'leaders'>, when: (iso: string) => string): string {
	if (s.phase === 'joining') return s.join_until ? tr('Students are joining until {0}', [when(s.join_until)]) : tr('Students are joining');
	if (s.phase === 'done') return tr('Ready');
	if (s.leaders === 'vote') return s.lead_until ? tr('Groups are voting for leaders until {0}', [when(s.lead_until)]) : tr('Groups are voting for leaders');
	return s.lead_until ? tr('Choose each group’s leader by {0}', [when(s.lead_until)]) : tr('Choose each group’s leader');
}

/** What a student still has to do about a set now. */
export function todo(s: MySet): 'join' | 'vote' | '' {
	if (s.phase === 'joining') return s.group_id ? '' : 'join';
	if (s.phase === 'leader' && s.leaders === 'vote' && s.group_id) return s.vote ? '' : 'vote';
	return '';
}
