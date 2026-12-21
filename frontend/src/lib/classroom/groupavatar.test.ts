// @vitest-environment jsdom
import { afterEach, describe, expect, test, vi } from 'vitest';
import { flushSync, mount, unmount } from 'svelte';
import { persona } from '../account/persona.svelte';
import { groupRanks } from '../poll/scoring';
import GroupAvatar from './GroupAvatar.svelte';
import GroupBadge from './GroupBadge.svelte';

function render(what: any, props: any) {
	const target = document.createElement('div');
	document.body.append(target);
	const c = mount(what, { target, props });
	flushSync();
	return { target, done: () => (unmount(c), target.remove()) };
}
afterEach(() => (persona.v = null));

// D-203: a group's avatar on its colour.
describe('group avatars', () => {
	test('a group shows its avatar, or its colour alone', () => {
		const a = render(GroupBadge, { color: 3, figure: '🦊' });
		expect(a.target.textContent).toBe('🦊');
		a.done();
		const b = render(GroupBadge, { color: 3 });
		expect(b.target.textContent).toBe('');
		expect(b.target.querySelector('.gb-dot')?.getAttribute('style')).toContain('--cat-3');
		b.done();
	});
	test('picking one, and going back to none', () => {
		persona.v = { username: 'u', alias: '', figure: '', avatar: '', figures: ['🦊', '🐼'] };
		const onpick = vi.fn();
		const v = render(GroupAvatar, { group: { name: 'Red', color: 1, figure: '🐼' }, onpick });
		const radios = [...v.target.querySelectorAll<HTMLButtonElement>('[role=radio]')];
		expect(v.target.querySelector('[role=radiogroup]')?.getAttribute('aria-label')).toBe('Avatar of Red');
		expect(radios.map((r) => r.getAttribute('aria-checked'))).toEqual(['false', 'false', 'true']);
		radios[1].click();
		radios[0].click();
		expect(onpick.mock.calls).toEqual([['🦊'], ['']]);
		v.done();
	});
	test('group leaderboards carry it', () => {
		expect(groupRanks([{ rank: 1, id: 'g', name: 'Red', color: 1, figure: '🦊', members: 2, score: 5, answered: 1 }])[0].figure).toBe('🦊');
	});
});
