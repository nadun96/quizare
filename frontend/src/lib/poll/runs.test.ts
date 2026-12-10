import { describe, expect, it } from 'vitest';
import { answerText, runCsv, type RunReport } from './runs';

describe('poll sessions (D-173)', () => {
	it('writes answers as words', () => {
		expect(answerText({ selected: ['o1', 'o2'] })).toBe('o1, o2');
		expect(answerText({ words: ['fun'] })).toBe('fun');
		expect(answerText({ text: 'Fine' })).toBe('Fine');
		expect(answerText(undefined)).toBe('');
		expect(answerText({ selected: ['o1'] }, { body: { options: [{ id: 'o1', text: 'Yes' }] } })).toBe('Yes');
	});
	it('makes a CSV of a run', () => {
		const r = { id: 'r', poll_id: 'p', n: 1, started_at: '', ended_at: '', participants: 1, answers: 1, kept: true, title: 'T',
			questions: [{ id: 'q1', text: 'How, really?', type: 'ESSAY', points: 0 }], people: [{ id: 'a', user_id: null, name: '', score: 2, answers: { q1: { text: 'Good' } } }] } as RunReport;
		expect(runCsv(r)).toBe('Name,"How, really?",Score\nAnonymous,Good,2\n');
	});
});
