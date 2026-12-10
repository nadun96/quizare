import { describe, expect, it } from 'vitest';
import { hrefOf, kindOf, matches } from './assessments';

describe('a course’s assessments (D-172)', () => {
	it('links each kind to its page', () => {
		expect(hrefOf({ kind: 'quiz', id: 'q', ref: '' }, 'c')).toBe('/t/quizzes/q');
		expect(hrefOf({ kind: 'meeting', id: 'm', ref: 'ABC' }, 'c')).toBe('/t/classrooms/c?tab=meetings');
		expect(hrefOf({ kind: 'reading', id: 'r', ref: '' }, 'c')).toBe('/t/presentations/r');
	});
	it('names kinds and searches', () => {
		expect(kindOf('reading').label).toBe('Reading');
		expect(matches({ title: 'Cells quiz', topic: 'Biology', module: 'Term 1' }, 'cells term')).toBe(true);
		expect(matches({ title: 'Cells quiz', topic: 'Biology', module: 'Term 1' }, 'physics')).toBe(false);
	});
});
