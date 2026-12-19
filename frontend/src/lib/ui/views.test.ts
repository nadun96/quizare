// @vitest-environment jsdom
import { readFileSync } from 'node:fs';
import { flushSync, mount, unmount } from 'svelte';
import { beforeEach, describe, expect, it } from 'vitest';
import ViewToggle from './ViewToggle.svelte';
import { views } from './views.svelte';

describe('cards or a list (D-189)', () => {
	beforeEach(() => {
		localStorage.clear();
		views.load();
	});

	it('keeps the usual look until someone chooses, and remembers the choice per list', () => {
		expect(views.of('polls', 'cards')).toBe('cards');
		expect(views.of('meetings', 'list')).toBe('list');
		views.set('polls', 'list');
		expect(views.of('polls', 'cards')).toBe('list');
		expect(views.of('meetings', 'list')).toBe('list');
		views.load(); // as after a reload
		expect(views.of('polls', 'cards')).toBe('list');
	});
	it('ignores what it does not know in storage', () => {
		localStorage.setItem('qp:views', JSON.stringify({ polls: 'mosaic', topics: 'cards' }));
		views.load();
		expect(views.of('polls', 'cards')).toBe('cards');
		expect(views.of('topics', 'list')).toBe('cards');
		localStorage.setItem('qp:views', 'not json');
		views.load();
		expect(views.of('topics', 'list')).toBe('list');
	});
	it('switches from the toolbar and says which one is on', () => {
		const target = document.createElement('div');
		document.body.append(target);
		const c = mount(ViewToggle, { target, props: { name: 'polls', usual: 'cards' } });
		const pressed = () => [...target.querySelectorAll('button')].map((b) => b.getAttribute('aria-label') + ' ' + b.getAttribute('aria-pressed'));
		expect(pressed()).toEqual(['Cards true', 'List false']);
		target.querySelectorAll('button')[1].click();
		flushSync();
		expect(pressed()).toEqual(['Cards false', 'List true']);
		expect(views.of('polls', 'cards')).toBe('list');
		unmount(c);
	});
	it('names every column of the tables that turn into cards', () => {
		for (const f of ['src/routes/t/topics/[id]/+page.svelte', 'src/routes/t/tutoring/+page.svelte', 'src/lib/meet/ClassMeetings.svelte']) {
			const src = readFileSync(f, 'utf8');
			const body = src.slice(src.indexOf('class:as-cards'));
			for (const row of body.split('<tr>').slice(1).filter((r) => !r.includes('<th>') && !r.includes('colspan'))) {
				const cells = row.split('</tr>')[0].match(/<td[^>]*/g) ?? [];
				for (const td of cells.slice(1)) expect(td, f).toMatch(/data-label|class="actions/);
			}
		}
	});
});
