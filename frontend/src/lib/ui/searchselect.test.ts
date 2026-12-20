// @vitest-environment jsdom
import { describe, expect, it, vi } from 'vitest';
import { flushSync, mount, tick, unmount } from 'svelte';
import SearchSelect from './SearchSelect.svelte';
import { matching } from './searchselect';

const options = [
	{ value: 'all', label: 'The whole course', group: '' },
	{ value: 'm1', label: 'Web Development', group: 'Modules' },
	{ value: 's1', label: 'HTML CSS and JS · Nov 3 · 61', group: 'Quiz sessions (one run)' },
	{ value: 's2', label: 'HTML CSS and JS · Nov 10 · 58', group: 'Quiz sessions (one run)' }
];

describe('a select with a search (D-193)', () => {
	it('matches every word, in any order, in the label or its group', () => {
		expect(matching(options, ' 10  html').map((o) => o.value)).toEqual(['s2']);
		expect(matching(options, 'sessions css').map((o) => o.value)).toEqual(['s1', 's2']);
		expect(matching(options, '')).toHaveLength(4);
		expect(matching(options, 'zzz')).toEqual([]);
	});

	it('opens, narrows and chooses with the keyboard', async () => {
		const onchange = vi.fn();
		const target = document.createElement('div');
		document.body.append(target);
		const c = mount(SearchSelect, { target, props: { options, value: 'all', label: 'Report for', onchange } });
		target.querySelector('button')!.click();
		await tick();
		await new Promise((r) => setTimeout(r));
		const box = target.querySelector('input')!;
		expect(document.activeElement).toBe(box);
		expect(target.querySelectorAll('[role=option]')).toHaveLength(4);
		box.value = 'html';
		box.dispatchEvent(new Event('input', { bubbles: true }));
		flushSync();
		expect(target.querySelectorAll('[role=option]')).toHaveLength(2);
		const press = (key: string) => box.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true }));
		press('ArrowDown');
		press('Enter');
		flushSync();
		expect(onchange).toHaveBeenCalledExactlyOnceWith('s2');
		expect(target.querySelector('[role=listbox]')).toBeNull();
		target.querySelector('button')!.click();
		await tick();
		await new Promise((r) => setTimeout(r));
		target.querySelector('input')!.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
		flushSync();
		expect(target.querySelector('[role=listbox]')).toBeNull();
		expect(onchange).toHaveBeenCalledTimes(1);
		unmount(c);
	});
});
