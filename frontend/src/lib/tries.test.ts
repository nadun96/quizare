import { describe, expect, it } from 'vitest';
import { countLine, countText, triesBadge, tryLine } from './tries';

// D-204: saying which try counts.
describe('tries', () => {
	it('names the rule', () => {
		expect(countText('highest')).toBe('Your best try counts.');
		expect(countText('average')).toBe('The average of your tries counts.');
		expect(countText('latest')).toBe('Your latest try counts.');
		expect(countText(undefined)).toBe('Your best try counts.');
	});
	it('never says "of 0" when there is no limit', () => {
		expect(tryLine(3, 0, 'average')).toBe('Try 3. The average of your tries counts.');
		expect(tryLine(2, 5, 'highest')).toBe('Try 2 of 5. Your best try counts.');
		expect(tryLine(1, 1, 'highest')).toBe('');
	});
	it('sums several tries up for a list', () => {
		expect(countLine('average', 3)).toBe(' · average of 3 tries');
		expect(countLine('latest', 2)).toBe(' · latest of 2 tries');
		expect(countLine(undefined, 4)).toBe(' · best of 4 tries');
		expect(countLine('average', 1)).toBe('');
	});
	it('tells the teacher which try a row shows', () => {
		expect(triesBadge('highest', 3, 2)).toBe('best of 3 tries · try 2');
		expect(triesBadge(undefined, 2, 1)).toBe('best of 2 tries · try 1');
		expect(triesBadge('average', 3, 2)).toBe('average of 3 tries counts · try 2 shown');
		expect(triesBadge('latest', 4, 4)).toBe('latest of 4 tries counts · try 4 shown');
	});
});
