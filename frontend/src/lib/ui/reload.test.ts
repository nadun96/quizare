// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from 'vitest';
import { flushSync, mount, tick, unmount, type Component } from 'svelte';
import ClassReport from '../grading/ClassReport.svelte';
import PresentationsPanel from '../poll/PresentationsPanel.svelte';

// Panels that load in an effect must not depend on what the load sets (D-190).
const report = {
	classroom: 'Science', students: [], weight_total: 0, out_of: 100, exceptions: [], class_groups: [], item_groups: [],
	items: [{ kind: 'quiz', id: 'q1', title: 'Plants', module_id: 'm1', module: 'Term 1', topic_id: 't1', topic: 'Plants', weight: 0, pick: 'highest', included: true }],
	sessions: [{ id: 's1', quiz_id: 'q1', title: 'Plants, Monday', started_at: '2026-12-01T08:00:00Z', ended_at: null, students: 3 }]
};
const presentations = { settings: { mode: 'individual', upload_by: 'any', out_of: 0, rating: false, instructions: '' }, submissions: [], stage: null, presenter_id: null };

let calls: string[] = [];
const settle = async () => {
	for (let i = 0; i < 30; i++) {
		await tick();
		await new Promise((r) => setTimeout(r));
	}
	flushSync();
};
async function open(panel: Component<any>, props: Record<string, unknown>) {
	calls = [];
	vi.stubGlobal('fetch', async (url: string) => {
		calls.push(url);
		if (calls.length > 20) return new Promise<Response>(() => {}); // a relapse fails the count instead of spinning
		const body = url.includes('class-report') ? report : url.includes('/presentations') ? presentations : {};
		return new Response(JSON.stringify(body), { status: 200, headers: { 'Content-Type': 'application/json' } });
	});
	const target = document.createElement('div');
	document.body.append(target);
	const c = mount(panel, { target, props });
	flushSync();
	await settle();
	return { target, done: () => (unmount(c), target.remove()) };
}
afterEach(() => vi.unstubAllGlobals());

describe('a panel loads once', () => {
	it('the Results tab', async () => {
		const { target, done } = await open(ClassReport, { classroomId: 'c1' });
		expect(calls.filter((u) => u.includes('class-report'))).toHaveLength(1);
		const d = [...target.querySelectorAll('details')].find((x) => x.textContent?.includes('Each session'))!;
		d.querySelector('summary')!.click();
		await settle();
		expect(d.open).toBe(true); // stays as the teacher left it
		done();
	});
	it('the Results tab of one item: the whole report for the picker, then the part', async () => {
		const { done } = await open(ClassReport, { classroomId: 'c1', initialScope: 'item:quiz:q1' });
		expect(calls.filter((u) => u.includes('class-report'))).toHaveLength(2);
		done();
	});
	it("a poll's presentations", async () => {
		const { done } = await open(PresentationsPanel, { pollId: 'p1', hasClassroom: true });
		expect(calls.filter((u) => u.includes('/presentations'))).toHaveLength(1);
		done();
	});
});
