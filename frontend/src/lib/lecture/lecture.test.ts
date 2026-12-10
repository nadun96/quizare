import { describe, expect, it } from 'vitest';
import { modeOf, settingsFor } from './lecture';

describe('a lecture’s polls (D-176)', () => {
	it('sets polls up for how the class takes part', () => {
		expect(settingsFor('class').pacing).toBe('presenter');
		expect(settingsFor('groups').groups).toBe('categories');
		expect(settingsFor('individual').groups).toBe('off');
		expect(settingsFor('individual').audience).toBe('classroom');
	});
	it('reads it back', () => {
		for (const m of ['class', 'individual', 'groups'] as const) expect(modeOf(settingsFor(m) as never)).toBe(m);
	});
});
