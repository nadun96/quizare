<script lang="ts">
	import { tr } from '$lib/i18n/i18n.svelte';
	// A student's side of a task's peer review (D-174): marking classmates'
	// presentations on the teacher's criteria, and their group's reviews as
	// the teacher lets them see.
	import { api, ApiError } from '../api';
	import { toast } from '../ui/toast.svelte';
	import { peerMarkText, type MyPeer, type PeerToReview } from './peer';

	let { taskId, refreshKey = 0 }: { taskId: string; refreshKey?: number | string } = $props();
	let v = $state<MyPeer | null>(null);
	let drafts = $state<Record<string, { scores: Record<string, string>; comment: string }>>({});
	let busy = $state('');

	async function load() {
		v = await api.get<MyPeer>(`/api/my/presentation-tasks/${taskId}/peer-review`);
		for (const r of v.to_review)
			if (!drafts[r.submission_id]) drafts[r.submission_id] = { scores: Object.fromEntries(v.config.criteria.map((c) => [c.id, r.mine?.scores?.[c.id] != null ? String(r.mine.scores[c.id]) : ''])), comment: r.mine?.comment ?? '' };
	}
	$effect(() => {
		void refreshKey;
		if (taskId) load().catch(() => (v = null));
	});
	async function send(r: PeerToReview) {
		const d = drafts[r.submission_id];
		busy = r.submission_id;
		try {
			await api.put(`/api/my/group-presentations/${r.submission_id}/peer-review`, { scores: Object.fromEntries(Object.entries(d.scores).map(([k, x]) => [k, Number(String(x).replace(',', '.'))])), comment: d.comment });
			toast(tr("Review saved"));
			await load();
		} catch (e) {
			toast(e instanceof ApiError ? (Object.values(e.fields ?? {})[0] ?? e.message) : tr("That didn’t work. Try again."), 'error');
		} finally {
			busy = '';
		}
	}
	const nameOf = (id: string) => v?.config.criteria.find((c) => c.id === id)?.name ?? id;
</script>

{#if v && v.config.criteria.length}
	<div class="rounded-box border border-base-300 p-3 vstack gap-2">
		<p class="m-0 small font-semibold">{tr("Peer review")}</p>
		{#each v.mine as r (r.submission_id)}
			<div class="small vstack gap-1">
				<p class="m-0">{tr("Your group’s mark from classmates")}: <strong class="tabular">{r.reviews.length ? peerMarkText(r, v.config.combine) : tr("not shown yet")}</strong></p>
				{#each r.reviews as rv, i (i)}<p class="m-0 muted">{rv.reviewer || tr("A classmate")} · {rv.total}{#if rv.scores} ({Object.entries(rv.scores).map(([k, x]) => `${nameOf(k)} ${x}`).join(', ')}){/if}{#if rv.comment} — “{rv.comment}”{/if}</p>{/each}
			</div>
		{/each}
		{#each v.to_review as r (r.submission_id)}
			{@const d = drafts[r.submission_id]}
			<form class="vstack gap-1 border-t border-base-300 pt-2" onsubmit={(e) => { e.preventDefault(); send(r); }}>
				<p class="m-0 small"><strong>{r.group}</strong> · {r.title}{#if r.mine} · <span class="text-success">{tr("reviewed")}</span>{/if}</p>
				{#if !r.open}
					<p class="m-0 text-xs muted">{tr("You can review it once it has been presented.")}</p>
				{:else if d}
					<div class="flex flex-wrap gap-2">
						{#each v.config.criteria as c (c.id)}
							<label class="flex items-center gap-1 small">{c.name}<input class="input input-xs w-16 tabular" inputmode="decimal" bind:value={d.scores[c.id]} placeholder={`0–${c.max}`} aria-label={tr("{0} for {1}, out of {2}", [c.name, r.group, c.max])} /></label>
						{/each}
					</div>
					<input class="input input-sm w-full" bind:value={d.comment} maxlength="1000" placeholder={tr("A comment (optional)")} aria-label={tr("Comment for {0}", [r.group])} />
					<div><button class="btn btn-sm btn-primary" disabled={busy === r.submission_id}>{r.mine ? tr("Update review") : tr("Send review")}</button></div>
				{/if}
			</form>
		{/each}
	</div>
{/if}
