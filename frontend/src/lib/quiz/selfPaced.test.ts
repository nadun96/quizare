import { describe, expect, it } from 'vitest';
import { defaultCloses, windowProblem, windowText } from './selfPaced';

// D-205: a questionnaire open between two dates.
describe('selfPaced', () => {
	const now = new Date('2026-12-22T10:00:00');
	it('checks the dates', () => {
		expect(windowProblem('', '', now)).toBe('Choose when it closes');
		expect(windowProblem('', '2026-12-21T10:00', now)).toBe('The closing time must be in the future');
		expect(windowProblem('2026-12-25T10:00', '2026-12-24T10:00', now)).toBe('It must close after it opens');
		expect(windowProblem('', '2026-12-24T10:00', now)).toBe('');
		expect(windowProblem('2026-12-23T08:00', '2026-12-24T10:00', now)).toBe('');
	});
	it('closes in a week at 23:59 by default', () => {
		expect(defaultCloses(now)).toBe('2026-12-29T23:59');
	});
	it('describes the window', () => {
		expect(windowText({})).toBe('');
		expect(windowText({ closes_at: '2026-12-24T10:00:00' }, now)).toMatch(/^Self-paced · open until /);
		expect(windowText({ opens_at: '2026-12-23T08:00:00', closes_at: '2026-12-24T10:00:00' }, now)).toMatch(/^Self-paced · opens .+ · closes /);
		expect(windowText({ opens_at: '2026-12-21T08:00:00', closes_at: '2026-12-24T10:00:00' }, now)).toMatch(/^Self-paced · open until /);
	});
});
