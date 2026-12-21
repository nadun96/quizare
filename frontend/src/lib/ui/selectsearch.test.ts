// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { flushSync } from 'svelte';
import { nameOf, optionsOf, searchSelects } from './selectsearch';

let stop: () => void;
beforeEach(() => (stop = searchSelects()));
afterEach(() => {
	stop();
	document.body.innerHTML = '';
});

function put(html: string) {
	document.body.innerHTML = html;
	return document.querySelector('select')!;
}
const press = (el: Element, key: string, more = {}) => {
	const e = new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true, ...more });
	el.dispatchEvent(e);
	flushSync();
	return e;
};
const click = (el: Element) => {
	const e = new MouseEvent('mousedown', { bubbles: true, cancelable: true, button: 0 });
	el.dispatchEvent(e);
	flushSync();
	return e;
};
const panel = () => document.querySelector('.select-panel');
const labels = () => [...document.querySelectorAll('.select-panel [role=option]')].map((o) => o.textContent!.trim());
const type = (text: string) => {
	const box = panel()!.querySelector('input')!;
	box.value = text;
	box.dispatchEvent(new Event('input', { bubbles: true }));
	flushSync();
};
const DEPTS = '<label>Department <select><option value="">Department: any</option><option value="b">BBA (1)</option><option value="i">Information Systems (1)</option><option value="x" disabled>Closed</option></select></label>';

describe('every drop-down can be searched (D-196)', () => {
	it('opens our list, narrows it and tells the page what was chosen', () => {
		const s = put(DEPTS);
		const seen = vi.fn();
		s.addEventListener('input', () => seen('input', s.value));
		s.addEventListener('change', () => seen('change', s.value));
		expect(click(s).defaultPrevented).toBe(true);
		expect(labels()).toEqual(['Department: any', 'BBA (1)', 'Information Systems (1)', 'Closed']);
		expect(document.activeElement).toBe(panel()!.querySelector('input'));
		type('systems inf');
		expect(labels()).toEqual(['Information Systems (1)']);
		press(panel()!.querySelector('input')!, 'Enter');
		expect(s.value).toBe('i');
		expect(seen.mock.calls).toEqual([['input', 'i'], ['change', 'i']]);
		expect(panel()).toBeNull();
		expect(document.activeElement).toBe(s);
	});

	it('says nothing when the choice is the same, or the list is only closed', () => {
		const s = put(DEPTS);
		const seen = vi.fn();
		s.addEventListener('change', seen);
		click(s);
		press(panel()!.querySelector('input')!, 'Enter');
		click(s);
		press(panel()!.querySelector('input')!, 'Escape');
		click(s);
		click(s); // a second press closes it
		expect(panel()).toBeNull();
		expect(seen).not.toHaveBeenCalled();
	});

	it('opens from the keyboard, starting the search with the letter typed', () => {
		const s = put(DEPTS);
		s.focus();
		press(s, 'b');
		expect(panel()!.querySelector('input')!.value).toBe('b');
		expect(labels()).toEqual(['BBA (1)']);
		press(panel()!.querySelector('input')!, 'Escape');
		press(s, 'ArrowDown');
		expect(labels()).toHaveLength(4);
		// Past the end it comes back to the start, skipping what can't be chosen.
		const box = panel()!.querySelector('input')!;
		for (let i = 0; i < 3; i++) press(box, 'ArrowDown');
		expect(panel()!.querySelector('[data-at=true]')!.textContent).toContain('Department: any');
		press(box, 'Escape');
		expect(press(s, 'Tab').defaultPrevented).toBe(false);
	});

	it('leaves disabled options, disabled fields and multiple choice alone', () => {
		let s = put(DEPTS);
		click(s);
		(panel()!.querySelectorAll('[role=option]')[3] as HTMLElement).click();
		expect(s.value).toBe('');
		s = put('<fieldset disabled><select><option>a</option></select></fieldset>');
		expect(click(s).defaultPrevented).toBe(false);
		s = put('<select multiple><option>a</option></select>');
		expect(click(s).defaultPrevented).toBe(false);
		expect(panel()).toBeNull();
	});

	it('opens inside a dialog, where the rest of the page can’t be used', () => {
		const s = put('<dialog open><select><option>a</option></select></dialog>');
		click(s);
		expect(document.querySelector('dialog')!.contains(panel())).toBe(true);
	});

	it('closes when its field goes away', async () => {
		const s = put(DEPTS);
		click(s);
		s.remove();
		await new Promise((r) => setTimeout(r));
		expect(panel()).toBeNull();
	});

	it('keeps groups and the field’s name', () => {
		const s = put('<label>Topic <select><option>None</option><optgroup label="Week 1"><option>Cells</option><option hidden>Old</option></optgroup></select></label>');
		expect(optionsOf(s).map((o) => [o.label, o.group])).toEqual([['None', ''], ['Cells', 'Week 1']]);
		expect(nameOf(s)).toBe('Topic');
	});
});
