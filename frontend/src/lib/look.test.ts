import { describe, expect, it } from 'vitest';
import { isLook, lookAttrs } from './look.svelte';

describe('activity looks (D-169)', () => {
	it('knows the two looks', () => {
		expect(isLook('cartoon')).toBe(true);
		expect(isLook('classic')).toBe(true);
		expect(isLook('neon')).toBe(false);
	});
	it('gives the cartoon its theme and colours, classic none', () => {
		const c = lookAttrs('cartoon');
		expect(c.cartoon).toBe(true);
		expect(c.theme).toBe('quiz');
		expect(c.style).toContain('--toon-1');
		expect(lookAttrs('classic')).toEqual({ cartoon: false, theme: undefined, style: undefined });
		expect(lookAttrs(undefined).cartoon).toBe(true); // as polls looked before D-169
	});
});
