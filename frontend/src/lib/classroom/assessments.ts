// A course's assessments (D-172): every kind, in one list.
import type { IconName } from '../ui/Icon.svelte';

export type Assessment = { kind: string; id: string; title: string; topic: string; module: string; topic_id: string; status: string; sessions: number; people: number; last_at: string | null; archived: boolean; ref: string };

export const KINDS: { v: string; label: string; icon: IconName }[] = [
	{ v: 'quiz', label: 'Quiz', icon: 'check-circle' },
	{ v: 'tutorial', label: 'Tutorial', icon: 'book' },
	{ v: 'poll', label: 'Poll', icon: 'chart' },
	{ v: 'presentation', label: 'Presentation', icon: 'monitor' },
	{ v: 'meeting', label: 'Meeting', icon: 'video' },
	{ v: 'reading', label: 'Reading', icon: 'eye' },
	{ v: 'offline', label: 'Offline', icon: 'pencil' }
];

export const kindOf = (k: string) => KINDS.find((x) => x.v === k) ?? { v: k, label: k, icon: 'list' as IconName };

/** Where an assessment's sessions, reports and attendance are. */
export function hrefOf(a: Pick<Assessment, 'kind' | 'id' | 'ref'>, classroomId: string): string {
	switch (a.kind) {
		case 'quiz': return '/t/quizzes/' + a.id;
		case 'tutorial': return '/t/tutorials/' + a.id;
		case 'poll': return '/t/polls/' + a.id;
		case 'presentation': return `/t/classrooms/${classroomId}?tab=presentations`;
		case 'meeting': return `/t/classrooms/${classroomId}?tab=meetings`;
		case 'reading': return '/t/presentations/' + a.id;
		case 'offline': return '/t/offline/' + a.id;
	}
	return '';
}

/** Matches the search words in its title, topic or module. */
export const matches = (a: Pick<Assessment, 'title' | 'topic' | 'module'>, q: string) =>
	q.trim().toLowerCase().split(/\s+/).filter(Boolean).every((w) => `${a.title} ${a.topic} ${a.module}`.toLowerCase().includes(w));
