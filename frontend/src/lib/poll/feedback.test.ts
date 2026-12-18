// @vitest-environment jsdom
import { flushSync, mount, unmount } from 'svelte';
import { afterEach, describe, expect, it, vi } from 'vitest';
import FeedbackNote from './FeedbackNote.svelte';
import FeedbackQueue from './FeedbackQueue.svelte';
import { nextCheck, type Feedback } from './feedback';

afterEach(() => {
	vi.unstubAllGlobals();
	document.body.innerHTML = '';
});

function show(feedback: Feedback): HTMLElement {
	const target = document.createElement('div');
	document.body.append(target);
	const c = mount(FeedbackNote, { target, props: { feedback } });
	flushSync();
	const el = target.cloneNode(true) as HTMLElement;
	unmount(c);
	return el;
}

describe('AI feedback in polls (D-182)', () => {
	it('asks again sooner near the front of the queue', () => {
		expect(nextCheck({})).toBeNull();
		expect(nextCheck({ a: { status: 'done' }, b: { status: 'held' } })).toBeNull();
		expect(nextCheck({ a: { status: 'pending' } })).toBe(3);
		expect(nextCheck({ a: { status: 'pending', ahead: 200 } })).toBe(15);
		expect(nextCheck({ a: { status: 'pending', ahead: 200 }, b: { status: 'pending', ahead: 4 } })).toBe(5);
	});

	it('tells a participant where they are, and shows the feedback as plain text', () => {
		expect(show({ status: 'pending', ahead: 3 }).textContent).toContain('3 ahead of you');
		expect(show({ status: 'held' }).textContent).toContain('when the right answer is shown');
		const done = show({ status: 'done', text: 'Good. <b>Say why</b>' });
		expect(done.textContent).toContain('Good. <b>Say why</b>');
		expect(done.querySelector('b')).toBeNull();
	});

	it('shows the teacher the queue and asks for what is missing', async () => {
		const calls: { url: string; body?: string }[] = [];
		vi.stubGlobal('fetch', vi.fn(async (url: string, init?: RequestInit) => {
			calls.push({ url: String(url), body: init?.body as string });
			return new Response(JSON.stringify({ queued: 2 }), { status: 200, headers: { 'Content-Type': 'application/json' } });
		}));
		const onchange = vi.fn();
		const target = document.createElement('div');
		document.body.append(target);
		const c = mount(FeedbackQueue, { target, props: { pollId: 'p1', questionId: 'q1', hasKey: true, count: { waiting: 0, done: 5, failed: 1, none: 1, error: 'bad key' }, onchange } });
		flushSync();
		expect(target.textContent).toContain('5 done');
		expect(target.textContent).toContain('bad key');
		const ask = [...target.querySelectorAll('button')].find((b) => b.textContent?.includes('Ask for 2 more'))!;
		ask.click();
		await vi.waitFor(() => expect(onchange).toHaveBeenCalled());
		expect(calls[0].url).toContain('/api/teacher/polls/p1/feedback');
		expect(JSON.parse(calls[0].body!)).toEqual({ question_id: 'q1', again: false });
		unmount(c);
	});
});
