import { describe, expect, it } from 'vitest';
import { MAX_ICON_BYTES, iconProblem } from './icon';

describe('classroom icons (D-167)', () => {
	it('takes small pictures only', () => {
		expect(iconProblem({ size: 1000, type: 'image/png' })).toBe('');
		expect(iconProblem({ size: MAX_ICON_BYTES, type: 'image/jpeg' })).toBe('');
		expect(iconProblem({ size: MAX_ICON_BYTES + 1, type: 'image/png' })).toBe('Icons must be 256 KB or smaller');
		expect(iconProblem({ size: 10, type: 'image/svg+xml' })).toBe('Use a PNG, JPEG, WebP or GIF picture');
		expect(iconProblem({ size: 10, type: '' })).toBe('');
	});
});
