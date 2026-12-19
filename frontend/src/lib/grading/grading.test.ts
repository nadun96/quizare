import { describe, expect, it } from 'vitest';
import { attendanceDetailCSV, attendanceSummaryCSV, mergeTutoring, printHTML, summarise, type Attendance } from './grading';

const att: Attendance = {
	classroom: 'Physics',
	from: '2026-10-01',
	to: '2026-10-31',
	events: [
		{ kind: 'quiz', id: 's1', title: 'Heat check', at: '2026-10-02T09:00:00Z' },
		{ kind: 'meeting', id: 'm1', title: 'Revision', at: '2026-10-05T09:00:00Z' }
	],
	students: [
		{ user_id: 'a', name: 'Ann', student_number: 'S1', attended: ['s1', 'm1'], minutes: { m1: 40 } },
		{ user_id: 'b', name: 'Ben', attended: [], minutes: {} }
	]
};

// CSV lines end in CRLF, as spreadsheets expect.
const rows = (csv: string) => csv.split(/\r?\n/);

describe('reports as filtered and sorted (D-154)', () => {
	const att: Attendance = { classroom: 'S', from: '2026-10-01', to: '2026-10-31', events: [{ kind: 'quiz', id: 'e1', title: 'Quiz', at: '2026-10-02T10:00:00Z' }], students: [
		{ user_id: 'a', name: 'Ann', attended: ['e1'], minutes: {} },
		{ user_id: 'b', name: 'Ben', attended: [], minutes: {} }
	] };
	it('writes attendance in the order shown, leaving out who’s filtered away', () => {
		const sum = rows(attendanceSummaryCSV(att, summarise(att).reverse().slice(0, 1)));
		expect(sum[1].startsWith('1,Ben,')).toBe(true);
		expect(sum.join()).not.toContain('Ann');
		const d = rows(attendanceDetailCSV(att, ['b', 'a']));
		expect(d[1].startsWith('1,Ben,')).toBe(true);
		expect(d[2].startsWith('2,Ann,')).toBe(true);
		// The count of who came stays the whole class's.
		expect(rows(attendanceDetailCSV(att, ['b'])).find((l) => l.startsWith(',Present'))).toBe(',Present,,1');
	});
});

describe('attendance reports (D-122)', () => {
	it('merges tutoring sessions and summarises by kind', () => {
		const m = mergeTutoring(att, { sessions: [{ id: 't9', title: 'Live lesson', started_at: '2026-10-03T09:00:00Z', seconds: 3600 }], students: [{ user_id: 'b', name: 'Ben', attended: ['t9'], seconds: 1800 }], counts_in_results: false });
		expect(m.events.map((e) => e.id)).toEqual(['s1', 't9', 'm1']);
		const [ann, ben] = summarise(m);
		expect(ann).toMatchObject({ came: 2, of: 3, rate: 67, minutes: 40 });
		expect(ben).toMatchObject({ came: 1, of: 3, rate: 33, minutes: 30 });
		expect(ben.byKind.tutoring).toEqual({ came: 1, of: 1 });
	});

	it('writes the attendance summary and the session-by-session sheet', () => {
		expect(rows(attendanceSummaryCSV(att))[1]).toBe('1,Ann,S1,1/1,1/1,,2,2,100,40');
		const d = rows(attendanceDetailCSV(att));
		expect(d[0]).toBe('No.,Student,Student ID,Quiz: Heat check (2026-10-02),Meeting: Revision (2026-10-05)');
		expect(d[1]).toBe('1,Ann,S1,present,present (40 min)');
		expect(d[2]).toBe('2,Ben,,absent,absent');
		expect(d[3]).toBe(',Present,,1,1');
	});

	it('prints safely', () => {
		const h = printHTML('Results <Physics>', 'Oct', ['A'], [['<b>x</b>', 5]]);
		expect(h).toContain('Results &lt;Physics&gt;');
		expect(h).toContain('<td>&lt;b&gt;x&lt;/b&gt;</td><td class="n">5</td>');
	});
});
