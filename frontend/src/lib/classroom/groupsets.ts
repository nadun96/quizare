// Purposes and the groups under them (D-192): "Lab work", "Field trip". Groups
// are filled by hand, copied from another purpose, or (D-187) students join
// them for a time or are spread at random, and each group's leader is voted,
// chosen or drawn. A purpose attached to topics is offered first in them.
import { tr } from '$lib/i18n/i18n.svelte';

export type Phase = 'joining' | 'leader' | 'done';
export type Leaders = 'vote' | 'teacher' | 'random' | 'none';
export type Forming = 'join' | 'random' | 'manual';
export type GroupSet = {
	id: string;
	classroom_id: string;
	name: string;
	forming: Forming;
	max_size: number | null;
	join_until: string | null;
	leaders: Leaders;
	lead_until: string | null;
	phase: Phase;
	groups: number;
	waiting: number;
	votes: number;
	created_at: string;
	topics: { id: string; name: string }[];
	uses: number; // assignments and presentation tasks using it
};
/** A set as a student of the course sees it. */
export type MySet = { id: string; name: string; classroom_id: string; classroom: string; phase: Phase; join_until: string | null; leaders: Leaders; lead_until: string | null; max_size: number | null; group_id: string | null; vote: string | null };

export type SetForm = { name: string; count: number; copy_of: string; max_size: number | null; forming: Forming | 'copy'; balance: boolean; join_minutes: number; leaders: Leaders; lead_minutes: number };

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

export const emptySet = (name = ''): SetForm => ({ name: name.slice(0, 50), count: 4, copy_of: '', max_size: null, forming: 'join', balance: true, join_minutes: 1440, leaders: 'vote', lead_minutes: 1440 });

/** What the server is sent: times, limits and leaders only where they mean something. */
export function setBody(f: SetForm, topics: string[] = []) {
	const attach = topics.length ? { topic_ids: topics } : {};
	if (f.forming === 'manual') return { name: f.name, forming: f.forming, count: Number(f.count) || 0, ...attach };
	if (f.forming === 'copy') return { name: f.name, forming: f.forming, copy_of: f.copy_of, ...attach };
	return {
		...attach,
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

/** The purposes attached to a topic, and the rest. */
export function forTopic<T extends Pick<GroupSet, 'topics'>>(sets: T[], topicId?: string | null): { here: T[]; others: T[] } {
	const at = (s: T) => !!topicId && (s.topics ?? []).some((t) => t.id === topicId);
	return { here: sets.filter(at), others: sets.filter((s) => !at(s)) };
}

/** The purpose a new activity in the topic starts with: its newest, or none (the general groups). */
export const suggested = (sets: Pick<GroupSet, 'id' | 'topics'>[], topicId?: string | null): string | null => forTopic(sets, topicId).here[0]?.id ?? null;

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
