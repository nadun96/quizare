import { describe, expect, it } from 'vitest';
import { attendanceScopes, scopedAttendance, scopeFrom, scopeOptions, scopeValue, type Attendance, type Item } from './grading';

// Two modules: Physics (topics Heat, Light) and Biology (Cells).
const items: Item[] = [
	{ kind: 'quiz', id: 'q1', title: 'Heat check', topic: 'Heat', topic_id: 'heat', module_id: 'phy', module: 'Physics' },
	{ kind: 'quiz', id: 'q2', title: 'Light quiz', topic: 'Light', topic_id: 'light', module_id: 'phy', module: 'Physics' },
	{ kind: 'tutorial', id: 't1', title: 'Cells, part 1', topic: 'Cells', topic_id: 'cells', module_id: 'bio', module: 'Biology' }
];

describe('reports of part of a classroom (D-130)', () => {
	it('offers the modules, topics and each quiz or tutorial', () => {
		const o = scopeOptions(items);
		expect(o.map((x) => x.value)).toEqual(['all', 'module:phy', 'module:bio', 'topic:heat', 'topic:light', 'topic:cells', 'item:quiz:q1', 'item:quiz:q2', 'item:tutorial:t1']);
		expect(o.find((x) => x.value === 'topic:heat')?.label).toBe('Heat (Physics)');
		expect(scopeFrom('item:quiz:q1')).toEqual({ kind: 'item', id: 'quiz:q1' });
		expect(scopeFrom('nonsense')).toEqual({ kind: 'all' });
		expect(scopeValue(scopeFrom('module:phy'))).toBe('module:phy');
	});

	it('keeps attendance to the scope’s quiz sessions', () => {
		const a: Attendance = {
			classroom: 'Science', from: '2026-10-01', to: '2026-10-31',
			events: [
				{ kind: 'quiz', id: 's1', title: 'Heat check', at: '2026-10-02T09:00:00Z', quiz_id: 'q1', topic_id: 'heat', topic: 'Heat', module_id: 'phy', module: 'Physics' },
				{ kind: 'quiz', id: 's3', title: 'Cell check', at: '2026-10-03T09:00:00Z', quiz_id: 'q3', topic_id: 'cells', topic: 'Cells', module_id: 'bio', module: 'Biology' },
				{ kind: 'meeting', id: 'm1', title: 'Revision', at: '2026-10-05T09:00:00Z' }
			],
			students: [{ user_id: 'a', name: 'Ann', attended: ['s1', 's3', 'm1'], minutes: { m1: 40 } }]
		};
		const phy = scopedAttendance(a, { kind: 'module', id: 'phy' });
		expect(phy.events.map((e) => e.id)).toEqual(['s1']);
		expect(phy.students[0].attended).toEqual(['s1']);
		expect(scopedAttendance(a, { kind: 'all' }).events).toHaveLength(3);
		expect(attendanceScopes(a).map((o) => o.value)).toEqual(['all', 'module:phy', 'module:bio', 'topic:heat', 'topic:cells', 'item:quiz:q1', 'item:quiz:q3']);
	});
});
