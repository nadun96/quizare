// @vitest-environment jsdom
import { afterEach, expect, it, vi } from 'vitest';
import { flushSync, mount, tick, unmount } from 'svelte';
import PeerReviewSetup from './PeerReviewSetup.svelte';
import { emptyPeer } from './peer';

afterEach(() => vi.unstubAllGlobals());

// The page around it reads its task again every few seconds: criteria being
// written must not go back to what was saved.
it('keeps criteria being written while the page reloads its task', async () => {
	vi.stubGlobal('fetch', async () => new Response(JSON.stringify({ config: emptyPeer(), results: [] }), { status: 200, headers: { 'Content-Type': 'application/json' } }));
	const settle = async () => {
		for (let i = 0; i < 10; i++) {
			await tick();
			await new Promise((r) => setTimeout(r));
		}
		flushSync();
	};
	const page = $state({ task: { id: 't1' } });
	const target = document.createElement('div');
	document.body.append(target);
	const c = mount(PeerReviewSetup, { target, props: { get taskId() { return page.task.id; } } });
	await settle();
	[...target.querySelectorAll('button')].find((b) => b.textContent?.includes('Criterion'))!.click();
	flushSync();
	expect(target.querySelectorAll('input[maxlength="100"]')).toHaveLength(1);
	page.task = { id: 't1' }; // read again, the same task
	await settle();
	expect(target.querySelectorAll('input[maxlength="100"]')).toHaveLength(1);
	unmount(c);
});
