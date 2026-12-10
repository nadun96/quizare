import { describe, expect, it } from 'vitest';
import { maxTotal, newCriterionId, peerMarkText } from './peer';

describe('peer-reviewed presentations (D-174)', () => {
	it('adds up the criteria', () => {
		expect(maxTotal({ criteria: [{ id: 'a', name: 'A', max: 5 }, { id: 'b', name: 'B', max: 10 }] })).toBe(15);
	});
	it('shows the mark as combined', () => {
		expect(peerMarkText({ mark: 9, out_of: 15, count: 2 }, 'average')).toBe('9 / 15');
		expect(peerMarkText({ mark: 60, out_of: 100, count: 2 }, 'percent')).toBe('60 %');
		expect(peerMarkText({ mark: 0, out_of: 15, count: 0 }, 'sum')).toBe('—');
	});
	it('names new criteria uniquely', () => {
		expect(newCriterionId([{ id: 'c2', name: '', max: 1 }])).toBe('c3');
		expect(newCriterionId([])).toBe('c1');
	});
});
