import { describe, expect, it } from 'vitest';
import { counted, inItem, moves, overall, presentUrl, waiting, type Standings, type StandingItem } from './standings';

const item = (id: string, marks: Record<string, number>): StandingItem => ({
	kind: 'offline', id, title: id, at: '2026-12-01T00:00:00Z', live: false,
	marks: Object.entries(marks).map(([group_id, pct]) => ({ group_id, pct, score: pct / 10, max: 10 }))
});
const s: Standings = {
	classroom: 'Science', purpose: 'Lab work',
	groups: ['a', 'b', 'c', 'd'].map((id, i) => ({ id, name: id.toUpperCase(), color: i + 1, members: 2 })),
	items: [item('poster', { a: 80, b: 60, c: 70 }), item('quiz', { b: 100 }), item('later', {})]
};
const line = (rs: { rank: number; name: string; score: number }[]) => rs.map((r) => `${r.rank}${r.name}=${r.score}`).join(' ');

describe('group standings (D-195)', () => {
	it('averages over the assessments that have marks, a missing one counting as 0', () => {
		expect(counted(s.items).map((i) => i.id)).toEqual(['poster', 'quiz']);
		expect(line(overall(s, s.items))).toBe('1B=80 2A=40 3C=35 4D=0');
		expect(overall(s, s.items)[1].detail).toBe('1 of 2 marked');
	});
	it('can count only what each group has marks in, and only the chosen assessments', () => {
		expect(line(overall(s, s.items, true))).toBe('1A=80 1B=80 3C=70 4D=0');
		expect(line(overall(s, [s.items[0]]))).toBe('1A=80 2C=70 3B=60 4D=0');
		expect(line(overall(s, []))).toBe('1A=0 1B=0 1C=0 1D=0');
	});
	it('ranks one assessment, leaving out groups not marked yet', () => {
		expect(line(inItem(s, s.items[0]))).toBe('1A=80 2C=70 3B=60');
		expect(inItem(s, s.items[0])[0].detail).toBe('8 / 10');
		expect(waiting(s, s.items[0]).map((g) => g.id)).toEqual(['d']);
	});
	it('shows who went up and down until the next change', () => {
		const one = overall(s, [s.items[0]]), two = overall(s, s.items);
		const m = moves(one, two);
		expect(m).toEqual({ b: 2, a: -1, c: -1 });
		expect(moves(two, two, m)).toBe(m);
		expect(moves([], two)).toEqual({});
	});
	it('links to the screen of a purpose', () => {
		expect(presentUrl('c1')).toBe('/t/classrooms/c1/groups/present');
		expect(presentUrl('c1', 's1')).toBe('/t/classrooms/c1/groups/present?purpose=s1');
	});
});
