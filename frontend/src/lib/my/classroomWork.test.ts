import { describe, expect, it } from 'vitest';
import type { CalendarEntry } from '../tutoring/types';
import { action, dateLine, kindOf, markLine, withTutoring, type ClassroomWork, type DoneItem, type WorkItem, resultRows, resultsCSV } from './classroomWork';

const item = (more: Partial<WorkItem>): WorkItem => ({ kind: 'tutorial', id: 'x', title: 'T', classroom: 'C', status: 'not_started', href: '/learn/x', ...more });
const work = (): ClassroomWork => ({ classroom_id: 'c1', name: 'Science', description: '', teacher: 'Ms P', status: 'active', student_number: null, live: [], due: [], upcoming: [], completed: [{ kind: 'quiz', id: 'a', title: 'Old quiz', at: '2026-10-01T09:00:00Z', status: 'submitted', released: true, score: 3, max: 4, pct: 75 }] });
const entry = (more: Partial<CalendarEntry>): CalendarEntry => ({ id: 's', title: 'Lesson', classroom_id: 'c1', classroom_name: 'Science', teacher_name: 'Ms P', join_code: 'ABC', status: 'open', duration_min: 60, time_zone: 'UTC', role: 'student', ...more });

describe('a student’s classroom (D-138)', () => {
	it('says what an item’s date means', () => {
		expect(dateLine({ status: 'overdue', at: '2026-11-01T09:00:00Z' })).toMatch(/^Was due /);
		expect(dateLine({ status: 'due_soon', at: '2026-11-01T09:00:00Z' })).toMatch(/^Due /);
		expect(dateLine({ status: 'opens', at: '2026-11-01T09:00:00Z' })).toMatch(/^Opens /);
		expect(dateLine({ status: 'not_started' })).toBe('');
	});

	it('names the button', () => {
		expect(action(item({ kind: 'quiz', status: 'live', href: '/j/ABC' }))).toBe('Join');
		expect(action(item({ kind: 'quiz', status: 'live', href: '/attempt/1' }))).toBe('Continue');
		expect(action(item({ kind: 'quiz', status: 'missed', href: '/my' }))).toBe('');
		expect(action(item({ status: 'in_progress' }))).toBe('Continue');
		expect(action(item({}))).toBe('Open');
	});

	it('shows a mark only when there is one', () => {
		expect(markLine({ kind: 'quiz', id: 'a', title: '', status: 'submitted', released: true, score: 3, max: 4, pct: 75 })).toBe('3 / 4 (75%)');
		expect(markLine({ kind: 'quiz', id: 'a', title: '', status: 'submitted', released: true, pending: true })).toBe('Still being marked');
		expect(markLine({ kind: 'quiz', id: 'a', title: '', status: 'submitted', released: false })).toBe('Marks not released yet');
		expect(markLine({ kind: 'presentation', id: 'a', title: '', status: 'finished', released: false })).toBe('');
		expect(markLine({ kind: 'tutoring', id: 'a', title: '', status: 'attended', released: false })).toBe('');
	});

	it('adds this classroom’s tutoring sessions, and no other’s', () => {
		const now = Date.parse('2026-11-04T09:00:00Z');
		const w = withTutoring(work(), [
			entry({ id: 'live', status: 'live', started_at: '2026-11-04T08:50:00Z' }),
			entry({ id: 'later', scheduled_at: '2026-11-08T09:00:00Z', opens_at: '2026-11-08T08:45:00Z' }),
			entry({ id: 'other', classroom_id: 'c2', status: 'live' }),
			entry({ id: 'gone', status: 'cancelled' })
		], [{ classroom_id: 'c1', classroom_name: 'Science', sessions: 2, attended: 1, seconds: 60, recent: [{ title: 'Came', started_at: '2026-11-02T09:00:00Z', attended: true, seconds: 60 }, { title: 'Absent', started_at: '2026-11-03T09:00:00Z', attended: false, seconds: 0 }] }], now);
		expect(w.live.map((x) => x.id)).toEqual(['live']);
		expect(w.live[0].href).toBe('/tutor/ABC');
		expect(w.upcoming.map((x) => x.id)).toEqual(['later']);
		expect(w.upcoming[0].href).toBe(''); // not open yet
		expect(w.completed.map((x) => x.title)).toEqual(['Came', 'Old quiz']); // newest first; absent left out
	});
});

describe('group work in the to-do list (D-177)', () => {
	it('names it and says what to do', () => {
		expect(kindOf('peer_review').label).toBe('Peer review');
		expect(kindOf('group_presentation').label).toBe('Group presentation');
		expect(action({ kind: 'peer_review', id: 'x', title: 'T', status: 'due', href: '/my/classrooms/c#pres-h' } as never)).toBe('Review');
		expect(action({ kind: 'group_presentation', id: 'stage', title: 'T', status: 'live', href: '/my/classrooms/c#pres-h' } as never)).toBe('Watch');
	});
});

describe('results by lesson, topic and module (D-185)', () => {
	const d = (id: string, more: Partial<DoneItem>): DoneItem => ({ kind: 'quiz', id, title: id, status: 'submitted', released: true, ...more });
	const heat = { topic_id: 'h', topic: 'Heat', module_id: 'p', module: 'Physics' };
	const done = [
		d('One', { ...heat, score: 8, max: 10, pct: 80 }),
		d('Two', { ...heat, kind: 'tutorial', score: 1, max: 4, pct: 25 }),
		d('Held', { ...heat, topic_id: 'l', topic: 'Light', released: false }),
		d('Loose', { score: 5, max: 5, pct: 100 }),
		d('Cheated', { ...heat, status: 'invalidated' }),
		d('Lesson', { kind: 'tutoring', status: 'attended' })
	];
	it('adds up a topic, and says what is still waiting for marks', () => {
		const rows = resultRows(done, 'topic');
		expect(rows.map((r) => [r.name, r.done, r.marked, r.pct])).toEqual([['Heat', 2, 2, 52.5], ['Light', 1, 0, null], ['Other work', 1, 1, 100]]);
		expect(rows[0]).toMatchObject({ score: 9, max: 14, under: 'Physics' });
	});
	it('adds up a module, and lists each lesson', () => {
		expect(resultRows(done, 'module').map((r) => [r.name, r.done, r.pct])).toEqual([['Physics', 3, 52.5], ['Other work', 1, 100]]);
		expect(resultRows(done, 'lesson').map((r) => r.name)).toEqual(['One', 'Two', 'Held', 'Loose']);
		expect(resultsCSV(resultRows(done, 'topic'), 'topic').split(/\r?\n/)[1]).toBe('Heat,Physics,2,2,9,14,52.5');
	});
});
