import { localeTag } from '$lib/i18n/i18n.svelte';
// A student's one classroom (D-138): what's on, due and coming, and what
// they've completed, from /api/my/classrooms/{id}/work, with tutoring
// sessions, which the tutoring service knows about, added here.
import type { IconName } from '../ui/Icon.svelte';
import { canJoin, toCSV, type CalendarEntry, type MyClassroomAttendance } from '../tutoring/types';

export type WorkItem = { kind: string; id: string; title: string; classroom: string; at?: string; status: string; detail?: string; href: string; self_paced?: boolean };
export type DoneItem = { kind: string; id: string; title: string; at?: string; status: string; released: boolean; score?: number; max?: number; pct?: number; passed?: boolean; pending?: boolean; tries?: number; tries_count?: string; href?: string; topic_id?: string; topic?: string; module_id?: string; module?: string };
export type ClassroomWork = {
	classroom_id: string;
	name: string;
	description: string;
	icon?: string;
	teacher: string;
	status: string;
	student_number: string | null;
	live: WorkItem[];
	due: WorkItem[];
	upcoming: WorkItem[];
	completed: DoneItem[];
};

export const KIND: Record<string, { label: string; icon: IconName }> = {
	quiz: { label: 'Quiz', icon: 'list-ordered' },
	tutorial: { label: 'Tutorial', icon: 'book' },
	presentation: { label: 'Presentation', icon: 'monitor' },
	meeting: { label: 'Meeting', icon: 'video' },
	poll: { label: 'Poll', icon: 'chart' },
	tutoring: { label: 'Tutoring', icon: 'users' },
	offline: { label: 'Offline assignment', icon: 'pencil' },
	// Group work (D-177): a presentation to upload or give, one to peer review.
	group_presentation: { label: 'Group presentation', icon: 'monitor' },
	peer_review: { label: 'Peer review', icon: 'users' },
	group_choice: { label: 'Your group', icon: 'users' } // D-187
};
export const kindOf = (k: string) => KIND[k] ?? { label: k, icon: 'list' as IconName };

export const STATUS: Record<string, { label: string; tone: string }> = {
	live: { label: 'On now', tone: 'badge-success' },
	overdue: { label: 'Overdue', tone: 'badge-error' },
	missed: { label: 'Missed', tone: 'badge-warning' },
	due_soon: { label: 'Due soon', tone: 'badge-warning' },
	due: { label: 'Due', tone: 'badge-info' },
	in_progress: { label: 'In progress', tone: 'badge-info' },
	not_started: { label: 'Not started', tone: 'badge-ghost' },
	opens: { label: 'Not open yet', tone: 'badge-ghost' },
	submitted: { label: 'Submitted', tone: 'badge-success' },
	finished: { label: 'Finished', tone: 'badge-success' },
	attended: { label: 'Attended', tone: 'badge-success' },
	invalidated: { label: 'Ended early', tone: 'badge-warning' }
};
export const statusOf = (s: string) => STATUS[s] ?? { label: s, tone: 'badge-ghost' };

const when = (iso: string) => new Date(iso).toLocaleString(localeTag(), { day: 'numeric', month: 'short', hour: 'numeric', minute: '2-digit' });

/** "Due 5 Nov, 3:00 PM": what the date beside an item means. */
export function dateLine(it: { status: string; at?: string }): string {
	if (!it.at) return '';
	const d = when(it.at);
	switch (it.status) {
		case 'overdue': return `Was due ${d}`;
		case 'missed': return `Ended ${d}`;
		case 'due':
		case 'due_soon': return `Due ${d}`;
		case 'opens': return `Opens ${d}`;
		case 'live': return `Since ${d}`;
		default: return d;
	}
}

/** The button on an item: what following its link does. */
export function action(it: WorkItem): string {
	if (it.kind === 'quiz') return it.status === 'missed' ? '' : it.href.startsWith('/attempt/') ? 'Continue' : 'Join';
	if (it.kind === 'peer_review') return 'Review';
	if (it.kind === 'group_presentation') return it.status === 'live' ? 'Watch' : 'Open';
	if (it.status === 'live') return 'Join';
	return it.status === 'in_progress' ? 'Continue' : 'Open';
}

/** "4 / 4 (100%)", or why there's no mark to show. */
export function markLine(d: DoneItem): string {
	if (d.score != null && d.max != null) return `${d.score} / ${d.max}${d.pct != null ? ` (${d.pct}%)` : ''}`;
	if (d.pending) return 'Still being marked';
	if (d.kind === 'offline') return 'No mark';
	const waiting = d.kind === 'quiz' ? d.status !== 'invalidated' : d.kind === 'tutorial' && !d.released;
	return waiting ? 'Marks not released yet' : '';
}

/** Tutoring sessions added: live or scheduled from the calendar, those attended from the attendance report. */
export function withTutoring(w: ClassroomWork, calendar: CalendarEntry[], attendance: MyClassroomAttendance[], now: number): ClassroomWork {
	const mine = calendar.filter((e) => e.classroom_id === w.classroom_id && e.status !== 'ended' && e.status !== 'cancelled');
	const item = (e: CalendarEntry, status: string, at?: string): WorkItem => ({ kind: 'tutoring', id: e.id, title: e.title, classroom: e.classroom_name, at, status, href: canJoin(e, now) ? '/tutor/' + e.join_code : '' });
	const live = mine.filter((e) => e.status === 'live' || canJoin(e, now)).map((e) => item(e, 'live', e.started_at ?? e.scheduled_at));
	const liveIds = new Set(live.map((x) => x.id));
	const coming = mine.filter((e) => !liveIds.has(e.id)).map((e) => item(e, 'opens', e.scheduled_at));
	const attended = (attendance.find((a) => a.classroom_id === w.classroom_id)?.recent ?? [])
		.filter((r) => r.attended)
		.map((r, i): DoneItem => ({ kind: 'tutoring', id: `tutoring-${i}`, title: r.title, at: r.started_at, status: 'attended', released: false }));
	const byDate = (a: { at?: string }, b: { at?: string }) => (a.at ?? '').localeCompare(b.at ?? '');
	return {
		...w,
		live: [...w.live, ...live],
		upcoming: [...w.upcoming, ...coming].sort(byDate),
		completed: [...w.completed, ...attended].sort((a, b) => byDate(b, a))
	};
}

// ---------- results by lesson, topic or module (D-185) ----------

export type ResultsBy = 'lesson' | 'topic' | 'module';
export type ResultRow = { key: string; name: string; under: string; done: number; marked: number; score: number; max: number; pct: number | null; href?: string };

const r2 = (n: number) => Math.round(n * 100) / 100;

/**
 * A student's finished work as results: one row a lesson item, or added up by
 * topic or module. The percentage is the average of the marks they may see;
 * what isn't marked or released yet counts as done only.
 */
export function resultRows(completed: DoneItem[], by: ResultsBy): ResultRow[] {
	const graded = completed.filter((d) => d.kind !== 'tutoring' && d.kind !== 'presentation' && d.status !== 'invalidated');
	const rows = new Map<string, ResultRow & { pcts: number[] }>();
	for (const d of graded) {
		const id = by === 'lesson' ? d.kind + ':' + d.id : (by === 'topic' ? d.topic_id : d.module_id) || 'none';
		let row = rows.get(id);
		if (!row) {
			const name = by === 'lesson' ? d.title : id === 'none' ? 'Other work' : ((by === 'topic' ? d.topic : d.module) ?? '');
			const under = by === 'module' || id === 'none' ? '' : by === 'topic' ? (d.module ?? '') : [d.topic, d.module].filter(Boolean).join(' · ');
			row = { key: id, name, under, done: 0, marked: 0, score: 0, max: 0, pct: null, pcts: [], href: by === 'lesson' ? d.href : undefined };
			rows.set(id, row);
		}
		row.done++;
		if (d.pct != null && d.score != null && d.max != null) {
			row.marked++;
			row.score = r2(row.score + d.score);
			row.max = r2(row.max + d.max);
			row.pcts.push(d.pct);
		}
	}
	return [...rows.values()].map(({ pcts, ...row }) => ({ ...row, pct: pcts.length ? Math.round((pcts.reduce((a, b) => a + b, 0) / pcts.length) * 10) / 10 : null }));
}

export function resultsCSV(rows: ResultRow[], by: ResultsBy): string {
	return toCSV([[by === 'lesson' ? 'Lesson' : by === 'topic' ? 'Topic' : 'Module', 'In', 'Done', 'Marked', 'Marks', 'Out of', 'Average (%)'], ...rows.map((r) => [r.name, r.under, r.done, r.marked, r.marked ? r.score : '', r.marked ? r.max : '', r.pct ?? ''])]);
}
