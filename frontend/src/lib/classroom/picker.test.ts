// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from 'vitest';
import { flushSync, mount, unmount } from 'svelte';
import StudentPicker from './StudentPicker.svelte';
import type { GroupPerson } from './groups';

const students: GroupPerson[] = Array.from({ length: 120 }, (_, i) => ({ enrolment_id: 'e' + i, user_id: 'u' + i, name: `Student ${String(i).padStart(3, '0')}`, student_number: 'ID/' + (500 + i), role: 'member' }));
let done = () => {};
afterEach(() => done());

function open(groupsOf = new Map<string, string[]>()) {
	const target = document.createElement('div');
	document.body.append(target);
	const onadd = vi.fn();
	const c = mount(StudentPicker, { target, props: { students, groupsOf, name: 'Red', onadd, oncancel: () => {} } });
	done = () => (unmount(c), target.remove());
	flushSync();
	const input = target.querySelector<HTMLInputElement>('input[type=search]')!;
	return {
		target, onadd, input,
		type: (v: string) => { input.value = v; input.dispatchEvent(new Event('input', { bubbles: true })); flushSync(); },
		key: (key: string) => { input.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true })); flushSync(); },
		paste: (text: string) => { const e = new Event('paste', { bubbles: true, cancelable: true }); Object.assign(e, { clipboardData: { getData: () => text } }); input.dispatchEvent(e); flushSync(); },
		options: () => [...target.querySelectorAll('[role=option]')],
		chips: () => [...target.querySelectorAll('.chip')].map((x) => x.textContent?.trim())
	};
}

describe('finding students for a group (D-191)', () => {
	it('adds several by typing and Enter, keeping who was chosen in view', () => {
		const p = open();
		expect(p.options()).toHaveLength(50); // not all 120
		p.type('student 07');
		p.key('ArrowDown');
		p.key('Enter');
		expect(p.input.value).toBe('');
		p.type('id/503');
		p.key('Enter');
		p.type('id/503');
		p.key('Enter'); // chosen already: stays chosen
		expect(p.chips()).toEqual(['Student 071', 'Student 003']);
		expect(p.onadd).not.toHaveBeenCalled();
		p.key('Enter'); // nothing typed: add them
		expect(p.onadd).toHaveBeenCalledWith(['e71', 'e3']);
	});
	it('takes one off again, by its chip or Backspace', () => {
		const p = open();
		p.paste('ID/501\nID/502, ID/503\nGhost');
		expect(p.chips()).toEqual(['Student 001', 'Student 002', 'Student 003']);
		expect(p.target.textContent).toContain('Ghost');
		p.target.querySelector<HTMLButtonElement>('[aria-label="Take off Student 001"]')!.click();
		flushSync();
		p.key('Backspace');
		expect(p.chips()).toEqual(['Student 002']);
	});
	it('says when a match is left out because it is in a group already', () => {
		const p = open(new Map([['u7', ['Blue']]]));
		p.type('student 007');
		expect(p.options()).toHaveLength(0);
		expect(p.target.textContent).toContain('1 match is already in a group.');
		[...p.target.querySelectorAll('button')].find((b) => b.textContent === 'Show')!.click();
		flushSync();
		expect(p.options()[0].textContent).toContain('in Blue');
	});
});
