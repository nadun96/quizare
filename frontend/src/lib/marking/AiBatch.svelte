<script lang="ts">
	import { localeTag, tr } from '$lib/i18n/i18n.svelte';
	// A session's AI marking (D-179): how many answers wait or are being
	// marked, starting the batch now or at a time, and AI feedback for the
	// questions the teacher picks (D-180).
	import { api, ApiError } from '../api';
	import { count } from '../words';
	import { toast } from '../ui/toast.svelte';
	import Icon from '../ui/Icon.svelte';

	type State = { mode: string; waiting: number; in_queue: number; run_at: string | null; ran_at: string | null; queued: number };
	let { sessionId, questions, onmarked }: { sessionId: string; questions: { id: string; code: string; text: string }[]; onmarked: () => void } = $props();
	const url = $derived('/api/teacher/sessions/' + sessionId + '/ai-batch');
	let st = $state<State | null>(null);
	let at = $state('');
	let busy = $state(false);
	let picking = $state(false);
	let picked = $state<string[]>([]);
	let lastInQueue = 0;

	async function load() {
		const s = await api.get<State>(url);
		if (s.in_queue < lastInQueue) onmarked(); // some came back
		lastInQueue = s.in_queue;
		st = s;
	}
	$effect(() => {
		void url;
		load().catch(() => {});
	});
	// Looks again while the AI works, so marks appear without reloading.
	const working = $derived(!!st && st.in_queue > 0);
	$effect(() => {
		if (!working) return;
		const t = setInterval(() => load().catch(() => {}), 4000);
		return () => clearInterval(t);
	});
	async function send(body: Record<string, unknown>, done: string) {
		busy = true;
		try {
			st = await api.post<State>(url, body);
			lastInQueue = st.in_queue;
			toast(done);
			onmarked();
		} catch (e) {
			toast(e instanceof ApiError ? (Object.values(e.fields)[0] ?? e.message) : tr("That didn’t work"), 'error');
		} finally {
			busy = false;
		}
	}
	async function schedule() {
		if (at) await send({ at: new Date(at).toISOString() }, tr("The AI will start at that time"));
	}
	async function feedback() {
		await send({ feedback_for: picked }, tr("The AI is writing the feedback. Reload in a moment to read it."));
		picking = false;
		picked = [];
	}
	async function cancel() {
		st = await api.del<State>(url);
		toast(tr("Not scheduled any more; the answers keep waiting"), 'info');
	}
	const when = (t: string) => new Date(t).toLocaleString(localeTag(), { dateStyle: 'medium', timeStyle: 'short' });
</script>

{#if st}
	<section class="card card-border bg-base-100 shadow-sm p-4 vstack" aria-label={tr("AI marking")} style="gap:0.6rem">
		<div class="row">
			<Icon name="sparkles" size={18} /><strong>{tr("AI marking")}</strong>
			<span class="small" aria-live="polite">
				{#if st.in_queue}<span class="loading loading-dots loading-xs align-middle"></span> {tr("{0} being marked", [count(st.in_queue, 'answer')])}{/if}
				{#if st.waiting}<span class="badge badge-soft badge-warning">{tr("{0} waiting", [count(st.waiting, 'answer')])}</span>{/if}
				{#if !st.in_queue && !st.waiting}<span class="muted">{st.ran_at ? tr("Last batch {0}: {1}", [when(st.ran_at), count(st.queued, 'answer')]) : tr("Nothing waiting")}</span>{/if}
			</span>
			<span class="spacer"></span>
			{#if questions.length}<button class="btn btn-sm" aria-expanded={picking} onclick={() => (picking = !picking)}>{tr("Add AI feedback…")}</button>{/if}
			{#if st.waiting}<button class="btn btn-sm btn-primary" disabled={busy} onclick={() => send({}, tr("Sent to the AI"))}>{tr("Mark all now")}</button>{/if}
		</div>
		{#if st.run_at}
			<p class="small m-0">{tr("Scheduled for {0}.", [when(st.run_at)])} <button class="link" onclick={cancel}>{tr("Cancel")}</button></p>
		{:else if st.waiting || st.mode === 'manual'}
			<div class="row small">
				<label for="ai-at" class="m-0">{tr("Or mark them all at")}</label>
				<input id="ai-at" class="input input-sm w-auto" type="datetime-local" bind:value={at} />
				<button class="btn btn-sm" disabled={!at || busy} onclick={schedule}>{tr("Schedule")}</button>
			</div>
		{:else if st.mode === 'on_session_end'}<p class="small muted m-0">{tr("The AI marks everyone’s answers together when you end the session.")}</p>{/if}
		{#if picking}
			<div class="vstack" style="gap:0.4rem">
				<p class="small m-0">{tr("Choose the questions. The AI writes feedback for every answer to them; the marks stay as they are.")}</p>
				<div class="picks">
					{#each questions as q (q.id)}
						<label class="row small" style="font-weight:400;flex-wrap:nowrap"><input class="checkbox checkbox-sm" type="checkbox" value={q.id} bind:group={picked} /><span class="truncate"><strong>{q.code}</strong> {q.text}</span></label>
					{/each}
				</div>
				<div><button class="btn btn-sm btn-primary" disabled={!picked.length || busy} onclick={feedback}>{tr("Write feedback for {0}", [count(picked.length, 'question')])}</button></div>
			</div>
		{/if}
	</section>
{/if}

<style>
	.picks { display: grid; grid-template-columns: repeat(auto-fill, minmax(min(100%, 18rem), 1fr)); gap: 0.3rem 1rem; max-height: 14rem; overflow: auto; }
</style>
