import { describe, expect, it } from 'vitest';
import { tabFrom, tabKey } from './tabs';

const tabs = [{ v: 'overview' }, { v: 'groups' }];

describe('tabs of a page (D-197)', () => {
	it('opens the one in the address, or the first', () => {
		expect(tabFrom('groups', tabs)).toBe('groups');
		expect(tabFrom('nonsense', tabs)).toBe('overview');
		expect(tabFrom(null, tabs)).toBe('overview');
		expect(tabFrom('x', [])).toBe('');
	});
	it('moves with the arrow keys, around the ends', () => {
		expect(tabKey('ArrowRight', 1, 2)).toBe(0);
		expect(tabKey('ArrowLeft', 0, 2)).toBe(1);
		expect(tabKey('End', 0, 5)).toBe(4);
		expect(tabKey('Home', 3, 5)).toBe(0);
		expect(tabKey('a', 0, 2)).toBeNull();
	});
});
