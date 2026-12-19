import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import { lookAttrs } from '../look.svelte';
import { prefs } from './prefs.svelte';

const html = document.documentElement;

describe('one look everywhere (D-188)', () => {
	beforeEach(() => {
		localStorage.clear();
		prefs.load();
	});
	afterEach(() => prefs.reset());

	it('leaves each activity its own look by default', () => {
		expect(prefs.look).toBe('auto');
		expect(html.classList.contains('toon')).toBe(false);
		expect(lookAttrs('classic').cartoon).toBe(false);
		expect(lookAttrs('cartoon').cartoon).toBe(true);
	});
	it('puts the cartoon on every page, and gives the theme and colour back after', () => {
		prefs.set('theme', 'dark');
		prefs.set('color', '#be185d');
		prefs.set('look', 'cartoon');
		expect(html.classList.contains('toon')).toBe(true);
		expect(html.getAttribute('data-theme')).toBe('quiz');
		expect(html.style.getPropertyValue('--toon-1')).toBe('#ffc72e');
		expect(html.style.getPropertyValue('--color-primary')).toBe('');
		expect(lookAttrs('classic').cartoon).toBe(true);
		prefs.set('look', 'classic');
		expect(html.classList.contains('toon')).toBe(false);
		expect(html.getAttribute('data-theme')).toBe('quiz-dark');
		expect(html.style.getPropertyValue('--toon-1')).toBe('');
		expect(html.style.getPropertyValue('--color-primary')).not.toBe('');
		expect(lookAttrs('cartoon').cartoon).toBe(false);
	});
	it('is remembered on the device, and anything else means each its own', () => {
		prefs.set('look', 'cartoon');
		prefs.load();
		expect(prefs.look).toBe('cartoon');
		localStorage.setItem('qp:prefs', JSON.stringify({ look: 'neon' }));
		prefs.load();
		expect(prefs.look).toBe('auto');
	});
});
