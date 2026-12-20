<script lang="ts">
	import { tr } from '$lib/i18n/i18n.svelte';
	// A task's peer review, for its teacher (D-174): the criteria and their
	// most marks, how reviewers' marks combine, what students see and when,
	// and every group's reviews.
	import { api, ApiError } from '../api';
	import Icon from '../ui/Icon.svelte';
	import { toast } from '../ui/toast.svelte';
	import { COMBINES, emptyPeer, maxTotal, newCriterionId, peerMarkText, RELEASES, type PeerConfig, type PeerResult } from './peer';

	let { taskId }: { taskId: string } = $props();
	let cfg = $state<PeerConfig>(emptyPeer());
	let results = $state<PeerResult[]>([]);
	let busy = $state(false);
	let open = $state('');
	const url = $derived(`/api/teacher/presentation-tasks/${taskId}/peer-review`);

	async function load() {
		const r = await api.get<{ config: PeerConfig; results: PeerResult[] }>(url);
		cfg = r.config;
		results = r.results;
	}
	// The page reads its task again every few seconds, which makes taskId look
	// new with the same value; the derived lets only another task through.
	// Otherwise criteria being written would go back to what was saved.
	const task = $derived(taskId);
	$effect(() => {
		if (task) load().catch(() => {});
	});
	// Reviews keep coming in while groups present; the form is left alone.
	$effect(() => {
		const timer = setInterval(async () => {
			if (document.hidden || busy || !cfg.criteria.length) return;
			const r = await api.get<{ results: PeerResult[] }>(url).catch(() => null);
			if (r) results = r.results;
		}, 8000);
		return () => clearInterval(timer);
	});
	async function save(extra: Partial<PeerConfig> = {}, done = tr("Saved")) {
		busy = true;
		try {
			cfg = await api.put<PeerConfig>(url, { ...cfg, ...extra, criteria: cfg.criteria.map((c) => ({ ...c, max: Number(c.max) || 0 })) });
			toast(done);
			await load();
		} catch (e) {
			toast(e instanceof ApiError ? (Object.values(e.fields ?? {})[0] ?? e.message) : tr("That didn’t work. Try again."), 'error');
		} finally {
			busy = false;
		}
	}
	const add = () => (cfg.criteria = [...cfg.criteria, { id: newCriterionId(cfg.criteria), name: '', max: 5 }]);
	const drop = (id: string) => (cfg.criteria = cfg.criteria.filter((c) => c.id !== id));
	const nameOf = (id: string) => cfg.criteria.find((c) => c.id === id)?.name ?? id;
</script>

<section class="card card-border bg-base-100 p-4 vstack gap-3" aria-labelledby="peer-h">
	<h3 id="peer-h" class="m-0 text-base flex items-center gap-2"><Icon name="users" size={16} />{tr("Peer review")}</h3>
	<p class="m-0 small muted">{tr("Classmates outside a group mark its presentation on these criteria once it has been presented (or while it’s on the screen). With no criteria, there’s no peer review.")}</p>
	<div class="vstack gap-2">
		{#each cfg.criteria as c, i (c.id)}
			<div class="flex flex-wrap items-center gap-2">
				<input class="input input-sm grow min-w-40" bind:value={c.name} maxlength="100" placeholder={tr("e.g. Clarity")} aria-label={tr("Criterion {0}", [i + 1])} />
				<label class="flex items-center gap-1 small">{tr("out of")}<input class="input input-sm w-20 tabular" type="number" min="0" max="1000" step="any" bind:value={c.max} aria-label={tr("Most marks for criterion {0}", [i + 1])} /></label>
				<button class="btn btn-ghost btn-xs" onclick={() => drop(c.id)} aria-label={tr("Remove criterion {0}", [i + 1])}><Icon name="x" size={13} /></button>
			</div>
		{/each}
		<div><button class="btn btn-sm" onclick={add}><Icon name="plus" size={14} />{tr("Criterion")}</button>{#if cfg.criteria.length}<span class="small muted ml-2">{tr("{0} marks from each reviewer", [maxTotal(cfg)])}</span>{/if}</div>
	</div>
	<div class="grid gap-2 sm:grid-cols-2">
		<label class="vstack gap-1 small">{tr("A presentation’s mark")}<select class="select select-sm w-full" bind:value={cfg.combine}>{#each COMBINES as o (o.v)}<option value={o.v}>{tr(o.label)}</option>{/each}</select></label>
		<label class="vstack gap-1 small">{tr("Students see their reviews")}<select class="select select-sm w-full" bind:value={cfg.release}>{#each RELEASES as o (o.v)}<option value={o.v}>{tr(o.label)}</option>{/each}</select></label>
	</div>
	<div class="flex flex-wrap gap-x-4 gap-y-1 small">
		<label class="flex items-center gap-2"><input type="checkbox" class="checkbox checkbox-sm" bind:checked={cfg.show_names} />{tr("Show who gave each review")}</label>
		<label class="flex items-center gap-2"><input type="checkbox" class="checkbox checkbox-sm" bind:checked={cfg.per_criterion} />{tr("Show each criterion’s marks")}</label>
		<label class="flex items-center gap-2"><input type="checkbox" class="checkbox checkbox-sm" bind:checked={cfg.show_comments} />{tr("Show comments")}</label>
	</div>
	<div class="flex flex-wrap gap-2">
		<button class="btn btn-primary btn-sm" disabled={busy} onclick={() => save()}>{tr("Save peer review")}</button>
		{#if cfg.release === 'manual'}
			{#if cfg.released_at}<button class="btn btn-sm" disabled={busy} onclick={() => save({ released_at: null }, tr("Hidden again"))}>{tr("Hide reviews")}</button>
			{:else}<button class="btn btn-sm" disabled={busy} onclick={() => save({ released_at: new Date().toISOString() }, tr("Released"))}>{tr("Release reviews")}</button>{/if}
		{/if}
	</div>

	{#if cfg.criteria.length && results.length}
		<table class="table table-sm">
			<thead><tr><th>{tr("Group")}</th><th>{tr("Reviews")}</th><th>{tr("Peer mark")}</th></tr></thead>
			<tbody>
				{#each results as r (r.submission_id)}
					<tr><td><button class="link text-left" onclick={() => (open = open === r.submission_id ? '' : r.submission_id)} aria-expanded={open === r.submission_id}>{r.group}</button>{#if !r.presented} <span class="text-xs muted">{tr("not presented")}</span>{/if}</td><td class="tabular">{r.count}</td><td class="tabular">{peerMarkText(r, cfg.combine)}</td></tr>
					{#if open === r.submission_id}
						<tr><td colspan="3">
							<ul class="m-0 p-0 list-none vstack gap-1 small">
								{#each r.reviews as rv (rv.reviewer_id)}<li><strong>{rv.reviewer}</strong> · {rv.total}{#if rv.scores} <span class="muted">({Object.entries(rv.scores).map(([k, v]) => `${nameOf(k)} ${v}`).join(', ')})</span>{/if}{#if rv.comment} — {rv.comment}{/if}</li>{:else}<li class="muted">{tr("No reviews yet.")}</li>{/each}
							</ul>
						</td></tr>
					{/if}
				{/each}
			</tbody>
		</table>
	{/if}
</section>
