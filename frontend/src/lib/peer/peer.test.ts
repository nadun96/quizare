import { describe, expect, it } from 'vitest';
import { blankRound, roundInput, markPicks, peerState, progressText, roundProblem, windowLine, type Round } from './peer';

const now = new Date('2026-12-22T10:00:00');
const at = (h: number) => new Date(now.getTime() + h * 3600_000).toISOString();
const round = (r: Partial<Round>): Round => ({ ...blankRound('session', 's1'), criteria: [{ id: 'q', name: 'Quality', max: 10 }], ...r });

describe('peer review helpers (D-207)', () => {
	it('knows whether a round is off, waiting, open or closed', () => {
		expect(peerState(round({ criteria: [] }), now)).toBe('off');
		expect(peerState(round({ opens_at: at(1) }), now)).toBe('waiting');
		expect(peerState(round({ opens_at: at(-1), closes_at: at(1) }), now)).toBe('open');
		expect(peerState(round({ closes_at: at(-1) }), now)).toBe('closed');
		expect(peerState(round({}), now)).toBe('open');
	});

	it('describes the window', () => {
		expect(windowLine(round({ criteria: [] }), now)).toBe('');
		expect(windowLine(round({}), now)).toBe('Open, no closing time');
		expect(windowLine(round({ opens_at: at(1), closes_at: at(5) }), now)).toMatch(/^Opens .* · closes /);
		expect(windowLine(round({ closes_at: at(5) }), now)).toMatch(/^Open until /);
		expect(windowLine(round({ closes_at: at(-5) }), now)).toMatch(/^Closed /);
	});

	it('checks the settings before saving', () => {
		expect(roundProblem(round({ closes_at: at(5) }))).toBe('');
		expect(roundProblem(round({ criteria: [{ id: 'a', name: ' ', max: 5 }] }))).toBe('Give every criterion a name');
		expect(roundProblem(round({ criteria: [{ id: 'a', name: 'A', max: 0 }] }))).toBe('Each criterion is out of more than 0');
		expect(roundProblem(round({ release: 'closed', closes_at: null }))).toBe('Choose when it closes, so reviews can be shown then');
		expect(roundProblem(round({ release: 'immediate', opens_at: at(2), closes_at: at(1) }))).toBe('It must close after it opens');
	});

	it('counts reviews given', () => {
		expect(progressText([{ id: 'a', name: 'A', done: 2, owed: 3 }, { id: 'b', name: 'B', done: 3, owed: 3 }])).toBe('5 of 6 reviews given');
		expect(progressText([])).toBe('Nobody to review yet');
	});

	it('offers buttons for small whole-number marks only', () => {
		expect(markPicks(5)).toEqual([0, 1, 2, 3, 4, 5]);
		expect(markPicks(10)).toHaveLength(11);
		expect(markPicks(20)).toBeNull();
		expect(markPicks(2.5)).toBeNull();
	});
});

describe('answer review (D-208)', () => {
	it('starts the criteria from a picked question', async () => {
		const { criteriaFor } = await import('./peer');
		expect(criteriaFor({ id: 'q', text: 'Why?', type: 'ESSAY', marks: 4, criteria: [] })).toEqual([{ id: 'c1', name: 'Answer', max: 4 }]);
		expect(criteriaFor({ id: 'q', text: 'Why?', type: 'ESSAY', marks: 4, criteria: [{ id: 'r1', name: 'Reasons', max: 3 }] })).toEqual([{ id: 'r1', name: 'Reasons', max: 3 }]);
		expect(criteriaFor({ id: 'q', text: 'Idea', type: 'TEXT', marks: 0, criteria: [] })).toEqual([{ id: 'c1', name: 'Answer', max: 5 }]);
	});
});

describe('poll answers', () => {
	it('reads as words', async () => {
		const { pollAnswerText } = await import('./peer');
		expect(pollAnswerText({ options: [{ id: 'o1', text: 'Rome' }] }, { selected: ['o1'] })).toBe('Rome');
		expect(pollAnswerText({}, { text: 'An idea' })).toBe('An idea');
		expect(pollAnswerText({}, 7)).toBe('7');
		expect(pollAnswerText({}, null)).toBe('');
	});
});

describe('contribution and blend (D-209)', () => {
	it('offers the forms each activity has', async () => {
		const { formsFor } = await import('./peer');
		expect(formsFor('presentation')).toEqual(['contribution']);
		expect(formsFor('offline')).toEqual(['work']);
		expect(formsFor('offline', true)).toEqual(['work', 'contribution']);
		expect(formsFor('poll')).toEqual(['work', 'answers']);
	});
	it('explains a blend', async () => {
		const { blendText } = await import('./peer');
		expect(blendText({ form: 'work', counts: 'blend', blend_weight: 0.3, factor_min: 0.5, factor_max: 1.5 })).toBe('The mark counts 70% yours and 30% classmates’');
		expect(blendText({ form: 'contribution', counts: 'blend', blend_weight: 0, factor_min: 0.5, factor_max: 1.5 })).toMatch(/×0.5 and ×1.5/);
		expect(blendText({ form: 'work', counts: 'separate', blend_weight: 0, factor_min: 0.5, factor_max: 1.5 })).toBe('');
	});
});

describe('roundInput (the body of PUT peer-review)', () => {
	it('sends only what the teacher sets, as numbers', () => {
		const r = round({ id: 'r1', title: 'T', allocated_at: 'x', reviews_each: '2' as unknown as number, blend_weight: '0.3' as unknown as number, factor_min: '0.5' as unknown as number, factor_max: 1.5 });
		const body = roundInput(r, 'work');
		expect(Object.keys(body).sort()).toEqual(['blend_weight', 'closes_at', 'combine', 'counts', 'criteria', 'factor_max', 'factor_min', 'opens_at', 'per_criterion', 'questions', 'release', 'released_at', 'reviewers', 'reviews_each', 'self_rating', 'show_comments', 'show_names']);
		expect(body.reviews_each).toBe(2);
		expect(body.blend_weight).toBe(0.3);
		expect(body.factor_min).toBe(0.5);
	});
	it('shares nothing out for contribution', () => {
		expect(roundInput(round({ reviews_each: 3 }), 'contribution').reviews_each).toBe(0);
	});
});
