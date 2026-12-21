import { describe, expect, it } from 'vitest';
import { overall, share, stillAnswering, type SessionProgress } from './progress';

const view = (over: Partial<SessionProgress>): SessionProgress => ({ title: 'T', status: 'live', states: {}, questions: [], refresh_ms: 2000, updated_at: 0, ...over });
const q = (given: number, answered: number) => ({ given, answered }) as SessionProgress['questions'][number];

describe('a running quiz session (D-198)', () => {
	it('adds up how far everyone is', () => {
		const p = view({ states: { in_progress: 3, submitted: 1, invalidated: 1 }, questions: [q(5, 5), q(5, 2)] });
		expect(overall(p)).toEqual({ joined: 5, finished: 2, pct: 70 });
	});
	it('copes with nobody yet', () => {
		expect(overall(view({}))).toEqual({ joined: 0, finished: 0, pct: 0 });
		expect(share(3, 0)).toBe(0);
	});
	it('knows when results could still help someone', () => {
		expect(stillAnswering(view({ states: { in_progress: 1, submitted: 4 } }))).toBe(true);
		expect(stillAnswering(view({ states: { submitted: 5 } }))).toBe(false);
		expect(stillAnswering(view({ status: 'ended', states: { in_progress: 1 } }))).toBe(false);
	});
});
