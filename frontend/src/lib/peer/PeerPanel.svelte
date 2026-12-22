<script lang="ts">
	import { untrack } from 'svelte';
	import { tr } from '$lib/i18n/i18n.svelte';
	// An activity's peer review, for its teacher (D-207): criteria, how many
	// pieces of work each student reviews, who reviews, when, how marks
	// combine and count, what students see; then progress, every review with
	// the reviewer's name, and leaving an unfair one out.
	import { api, ApiError } from '../api';
	import { COMBINES, maxTotal, newCriterionId, peerMarkText } from '../classpres/peer';
	import { fromLocalInput, toLocalInput } from '../tutorial/tutorial';
	import Icon from '../ui/Icon.svelte';
	import { toast } from '../ui/toast.svelte';
	import { blankRound, blendText, COUNTS, criteriaFor, formsFor, peerState, progressText, ROUND_RELEASES, roundProblem, windowLine, type PeerForm, type PeerKind, type Round, type RoundView } from './peer';

	let { kind, itemId, group = false }: { kind: PeerKind; itemId: string; group?: boolean } = $props();
	const forms = $derived(formsFor(kind, group));
	const FORM_LABEL: Record<PeerForm, string> = { work: 'Whole work', answers: 'Single answers', contribution: 'Teammates’ contribution' };
	let v = $state<RoundView | null>(null);
	let r = $state<Round>(blankRound('session', ''));
	let opens = $state('');
	let closes = $state('');
	let busy = $state(false);
	let loadErr = $state('');
	let open = $state('');
	let form = $state<PeerForm>(untrack(() => formsFor(kind, group)[0]));
	const contrib = $derived(form === 'contribution');
	const base = $derived(`/api/teacher/peer-review/${kind}/${itemId}`);
	const url = $derived(`${base}?form=${form}`);

	function take(x: RoundView) {
		v = x;
		r = { ...x.round, criteria: x.round.criteria.map((c) => ({ ...c })) };
		opens = toLocalInput(x.round.opens_at);
		closes = toLocalInput(x.round.closes_at);
	}
	async function load() {
		take(await api.get<RoundView>(url));
	}
	$effect(() => {
		void form;
		loadErr = '';
		if (itemId) load().catch((e) => ((v = null), (loadErr = e instanceof ApiError ? e.message : tr("That didn’t work. Try again."))));
	});

	function fail(e: unknown) {
		toast(e instanceof ApiError ? (Object.values(e.fields ?? {})[0] ?? e.message) : tr("That didn’t work. Try again."), 'error');
	}
	async function save(extra: Partial<Round> = {}, done = tr("Saved")) {
		if (form === 'answers' && !r.questions.length) return toast(tr("Pick the questions to review"), 'error');
		const next: Round = { ...r, ...extra, opens_at: fromLocalInput(opens) ?? null, closes_at: fromLocalInput(closes) ?? null, criteria: r.criteria.map((c) => ({ ...c, max: Number(c.max) || 0 })) };
		const problem = roundProblem(next);
		if (problem) return toast(problem, 'error');
		busy = true;
		try {
			await api.put<Round>(url, { ...next, reviews_each: contrib ? 0 : Number(next.reviews_each) || 0, blend_weight: Number(next.blend_weight) || 0, factor_min: Number(next.factor_min), factor_max: Number(next.factor_max) });
			toast(done);
			await load();
		} catch (e) {
			fail(e);
		} finally {
			busy = false;
		}
	}
	async function reshare() {
		busy = true;
		try {
			take(await api.post<RoundView>(`${base}/allocate?form=${form}`));
			toast(tr("Shared out again"));
		} catch (e) {
			fail(e);
		} finally {
			busy = false;
		}
	}
	async function exclude(id: string, excluded: boolean) {
		try {
			await api.put(`/api/teacher/peer-marks/${id}/excluded`, { excluded });
			toast(excluded ? tr("Left out") : tr("Counted again"));
			await load();
		} catch (e) {
			fail(e);
		}
	}
	const add = () => (r.criteria = [...r.criteria, { id: newCriterionId(r.criteria), name: r.criteria.length ? '' : tr("Quality"), max: 10 }]);
	const drop = (id: string) => (r.criteria = r.criteria.filter((c) => c.id !== id));
	const nameOf = (id: string) => r.criteria.find((c) => c.id === id)?.name ?? id;
	function pick(id: string, on: boolean) {
		r.questions = on ? [...r.questions, id] : r.questions.filter((x) => x !== id);
		const q = v?.questions.find((x) => x.id === id);
		if (on && q && !r.criteria.length) r.criteria = criteriaFor(q);
	}
	const phase = $derived(v ? peerState(v.round) : 'off');
</script>

<section class="card card-border bg-base-100 p-4 vstack gap-3" aria-labelledby="peer-round-h">
	<div class="flex flex-wrap items-center gap-2">
		<h2 id="peer-round-h" class="m-0 text-base flex items-center gap-2 grow"><Icon name="users" size={16} />{tr("Peer review")}</h2>
		{#if v && v.round.id}<span class="badge badge-soft" class:badge-success={phase === 'open'}>{windowLine(v.round) || tr("Off")}</span>{/if}
	</div>
	<p class="m-0 small muted">{tr("Classmates mark each other’s work on your criteria, without seeing names. With no criteria, there’s no peer review.")}</p>
	{#if forms.length > 1}
		<div class="join" role="tablist" aria-label={tr("What classmates review")}>
			{#each forms as f (f)}<button class="btn btn-sm join-item" class:btn-primary={form === f} role="tab" aria-selected={form === f} onclick={() => (form = f)}>{tr(FORM_LABEL[f])}</button>{/each}
		</div>
	{/if}
	{#if contrib}<p class="m-0 small muted">{tr("Each member rates the others in their group on how much they gave to the group’s work.")}</p>{/if}
	{#if !v}
		<p class="m-0 small muted">{loadErr || tr("Loading…")}</p>
	{:else}
		{#if form === 'answers'}
			<fieldset class="vstack gap-1">
				<legend class="small font-semibold mb-1">{tr("Questions to review")}</legend>
				{#each v.questions as q, i (q.id)}
					<label class="flex items-start gap-2 small"><input type="checkbox" class="checkbox checkbox-sm mt-0.5" checked={r.questions.includes(q.id)} onchange={(e) => pick(q.id, e.currentTarget.checked)} /><span><span class="muted">Q{i + 1}.</span> {q.text}</span></label>
				{:else}<p class="m-0 small muted">{tr("No questions.")}</p>{/each}
			</fieldset>
		{/if}
		<div class="vstack gap-2">
			{#each r.criteria as c, i (c.id)}
				<div class="flex flex-wrap items-center gap-2">
					<input class="input input-sm grow min-w-40" bind:value={c.name} maxlength="100" placeholder={tr("e.g. Clarity")} aria-label={tr("Criterion {0}", [i + 1])} />
					<label class="flex items-center gap-1 small">{tr("out of")}<input class="input input-sm w-20 tabular" type="number" min="0" max="1000" step="any" bind:value={c.max} aria-label={tr("Most marks for criterion {0}", [i + 1])} /></label>
					<button class="btn btn-ghost btn-xs" onclick={() => drop(c.id)} aria-label={tr("Remove criterion {0}", [i + 1])}><Icon name="x" size={13} /></button>
				</div>
			{/each}
			<div><button class="btn btn-sm" onclick={add}><Icon name="plus" size={14} />{tr("Criterion")}</button>{#if r.criteria.length}<span class="small muted ml-2">{tr("{0} marks from each reviewer", [maxTotal(r)])}</span>{/if}</div>
		</div>
		{#if r.criteria.length}
			<div class="grid gap-2 sm:grid-cols-2">
				{#if !contrib}
				<label class="vstack gap-1 small">{form === 'answers' ? tr("For each question, each student reviews") : tr("Each student reviews")}
					<select class="select select-sm w-full" bind:value={r.reviews_each}>
						{#each [1, 2, 3, 4, 5, 6, 8, 10] as n (n)}<option value={n}>{form === 'answers' ? (n === 1 ? tr("1 classmate’s answer") : tr("{0} classmates’ answers", [n])) : n === 1 ? tr("1 classmate’s work") : tr("{0} classmates’ work", [n])}</option>{/each}
						<option value={0}>{form === 'answers' ? tr("Every classmate’s answer") : tr("Every classmate’s work")}</option>
					</select>
				</label>
				<label class="vstack gap-1 small">{tr("Who reviews")}
					<select class="select select-sm w-full" bind:value={r.reviewers}>
						<option value="takers">{kind === 'offline' ? tr("Everyone in the course") : tr("Those who took part")}</option>
						<option value="course">{tr("Everyone in the course")}</option>
					</select>
				</label>
				{/if}
				<label class="vstack gap-1 small">{tr("Opens")}<input class="input input-sm w-full" type="datetime-local" bind:value={opens} /><span class="text-xs muted">{tr("Empty: as soon as you save")}</span></label>
				<label class="vstack gap-1 small">{tr("Closes")}<input class="input input-sm w-full" type="datetime-local" bind:value={closes} /></label>
				<label class="vstack gap-1 small">{tr("A piece of work’s peer mark")}<select class="select select-sm w-full" bind:value={r.combine}>{#each COMBINES as o (o.v)}<option value={o.v}>{tr(o.label)}</option>{/each}</select></label>
				<label class="vstack gap-1 small">{tr("How it counts")}<select class="select select-sm w-full" bind:value={r.counts}>{#each COUNTS as o (o.v)}<option value={o.v}>{tr(o.label)}</option>{/each}</select></label>
				{#if r.counts === 'blend' && !contrib}
					<label class="vstack gap-1 small">{tr("Classmates’ share of the mark")}<select class="select select-sm w-full" bind:value={r.blend_weight}>{#each [0.1, 0.2, 0.25, 0.3, 0.4, 0.5, 0.6, 0.75, 1] as w (w)}<option value={w}>{Math.round(w * 100)}%</option>{/each}</select></label>
				{/if}
				{#if r.counts === 'blend' && contrib}
					<label class="vstack gap-1 small">{tr("Lowest share (× the group’s mark)")}<input class="input input-sm w-full tabular" type="number" min="0" max="1" step="0.05" bind:value={r.factor_min} /></label>
					<label class="vstack gap-1 small">{tr("Highest share (× the group’s mark)")}<input class="input input-sm w-full tabular" type="number" min="1" max="5" step="0.05" bind:value={r.factor_max} /></label>
				{/if}
				<label class="vstack gap-1 small">{tr("Students see the reviews of their work")}<select class="select select-sm w-full" bind:value={r.release}>{#each ROUND_RELEASES as o (o.v)}<option value={o.v}>{tr(o.label)}</option>{/each}</select></label>
			</div>
			{#if blendText({ ...r, form })}<p class="m-0 small muted">{blendText({ ...r, form })}</p>{/if}
			<div class="flex flex-wrap gap-x-4 gap-y-1 small">
				{#if contrib}<label class="flex items-center gap-2"><input type="checkbox" class="checkbox checkbox-sm" bind:checked={r.self_rating} />{tr("Members rate themselves too")}</label>{/if}
				<label class="flex items-center gap-2"><input type="checkbox" class="checkbox checkbox-sm" bind:checked={r.show_names} />{tr("Show who gave each review")}</label>
				<label class="flex items-center gap-2"><input type="checkbox" class="checkbox checkbox-sm" bind:checked={r.per_criterion} />{tr("Show each criterion’s marks")}</label>
				<label class="flex items-center gap-2"><input type="checkbox" class="checkbox checkbox-sm" bind:checked={r.show_comments} />{tr("Show comments")}</label>
			</div>
		{/if}
		<div class="flex flex-wrap gap-2">
			<button class="btn btn-primary btn-sm" disabled={busy} onclick={() => save()}>{tr("Save peer review")}</button>
			{#if v.round.id && r.release === 'manual'}
				{#if v.round.released_at}<button class="btn btn-sm" disabled={busy} onclick={() => save({ released_at: null }, tr("Hidden again"))}>{tr("Hide reviews")}</button>
				{:else}<button class="btn btn-sm" disabled={busy} onclick={() => save({ released_at: new Date().toISOString() }, tr("Released"))}>{tr("Release reviews")}</button>{/if}
			{/if}
			{#if v.round.id && v.round.reviews_each > 0 && v.round.allocated_at}<button class="btn btn-sm" disabled={busy} onclick={reshare} title={tr("Reviews not given yet are handed out afresh, to everyone who reviews now")}><Icon name="undo" size={14} />{tr("Share out again")}</button>{/if}
		</div>

		{#if v.round.id && v.round.criteria.length}
			<div class="vstack gap-1">
				<h3 class="m-0 text-sm">{tr("Progress")} <span class="muted font-normal">· {phase === 'waiting' ? tr("shared out when it opens") : progressText(v.reviewers)}</span></h3>
				{#if v.reviewers.length}
					<ul class="m-0 p-0 list-none flex flex-wrap gap-1">
						{#each v.reviewers as rv (rv.id)}<li class="badge badge-soft" class:badge-success={rv.owed > 0 && rv.done >= rv.owed}>{rv.name} {rv.done}/{rv.owed}</li>{/each}
					</ul>
				{/if}
			</div>
			<div class="table-wrap">
				<table class="table table-sm">
					<thead><tr><th>{contrib ? tr("Member") : tr("Work of")}</th><th>{tr("Reviews")}</th><th>{tr("Peer mark")}</th></tr></thead>
					<tbody>
						{#each v.targets as t (t.target_id)}
							<tr><td><button class="link text-left" onclick={() => (open = open === t.target_id ? '' : t.target_id)} aria-expanded={open === t.target_id}>{tr(t.label)}</button></td><td class="tabular">{t.count}</td><td class="tabular">{peerMarkText(t, v.round.combine)}</td></tr>
							{#if open === t.target_id}
								<tr><td colspan="3">
									<ul class="m-0 p-0 list-none vstack gap-1 small">
										{#each t.reviews as rw (rw.id)}
											<li class="flex flex-wrap items-baseline gap-2" class:line-through={rw.excluded}>
												<span><strong>{rw.reviewer}</strong> · {rw.total}{#if rw.scores && v.round.criteria.length > 1} <span class="muted">({Object.entries(rw.scores).map(([k, x]) => `${nameOf(k)} ${x}`).join(', ')})</span>{/if}{#if rw.comment} — {rw.comment}{/if}</span>
												<button class="btn btn-ghost btn-xs" onclick={() => exclude(rw.id, !rw.excluded)}>{rw.excluded ? tr("Count it") : tr("Leave out")}</button>
											</li>
										{:else}<li class="muted">{tr("No reviews yet.")}</li>{/each}
									</ul>
								</td></tr>
							{/if}
						{:else}<tr><td colspan="3" class="muted">{tr("No work to review yet.")}</td></tr>{/each}
					</tbody>
				</table>
			</div>
		{/if}
	{/if}
</section>
