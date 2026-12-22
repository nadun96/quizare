<script lang="ts">
	import { tr } from '$lib/i18n/i18n.svelte';
	// A student's peer review (D-207): the classmates' work they were given,
	// one piece at a time and without names, marked on the teacher's
	// criteria; then the reviews of their own work, once the teacher shows them.
	import { page } from '$app/state';
	import { api, ApiError } from '$lib/api';
	import { requireLogin } from '$lib/guard.svelte';
	import AnswerView from '$lib/marking/AnswerView.svelte';
	import MathText from '$lib/richtext/MathText.svelte';
	import { peerMarkText } from '$lib/classpres/peer';
	import { markPicks, pollAnswerText, windowLine, type MyRound, type TargetWork } from '$lib/peer/peer';
	import type { Body, QType, Response } from '$lib/types';
	import Icon from '$lib/ui/Icon.svelte';
	import Skeleton from '$lib/ui/Skeleton.svelte';
	import { toast } from '$lib/ui/toast.svelte';

	const ready = requireLogin();
	const id = $derived(page.params.id ?? '');
	let v = $state<MyRound | null>(null);
	let error = $state('');
	let current = $state('');
	let work = $state<TargetWork | null>(null);
	let scores = $state<Record<string, string>>({});
	let comment = $state('');
	let busy = $state(false);

	async function load() {
		v = await api.get<MyRound>(`/api/my/peer-rounds/${id}`);
		if (!current) current = (v.to_review.find((t) => !t.done) ?? v.to_review[0])?.target_id ?? '';
	}
	$effect(() => {
		if (!ready() || !id) return;
		load().catch((e) => (error = e instanceof ApiError && e.status === 404 ? tr("This peer review isn’t in any of your courses.") : tr("That didn’t work. Try again.")));
	});
	$effect(() => {
		if (!current || !id) return;
		const target = current;
		work = null;
		api.get<TargetWork>(`/api/my/peer-rounds/${id}/targets/${target}`).then((w) => {
			if (target !== current) return;
			work = w;
			scores = Object.fromEntries((v?.round.criteria ?? []).map((c) => [c.id, w.mine?.scores?.[c.id] != null ? String(w.mine.scores[c.id]) : '']));
			comment = w.mine?.comment ?? '';
		}, () => toast(tr("That didn’t work. Try again."), 'error'));
	});

	async function send(e: SubmitEvent) {
		e.preventDefault();
		if (!v) return;
		busy = true;
		try {
			await api.put(`/api/my/peer-rounds/${id}/targets/${current}`, { scores: Object.fromEntries(Object.entries(scores).map(([k, x]) => [k, Number(String(x).replace(',', '.'))])), comment });
			toast(tr("Review saved"));
			await load();
			const next = v.to_review.find((t) => !t.done);
			if (next) current = next.target_id;
		} catch (err) {
			toast(err instanceof ApiError ? (Object.values(err.fields ?? {})[0] ?? err.message) : tr("That didn’t work. Try again."), 'error');
		} finally {
			busy = false;
		}
	}
	const nameOf = (cid: string) => v?.round.criteria.find((c) => c.id === cid)?.name ?? cid;
	const left = $derived(v ? v.to_review.filter((t) => !t.done).length : 0);
	type Answer = { question: { type: string; text: string; body: unknown }; response: unknown };
	const fileOf = (a: Answer) => (a.response as Response | null)?.input?.file;
</script>

<svelte:head><title>{v?.round.title ?? tr("Peer review")}</title></svelte:head>

<div class="page-container vstack max-w-3xl">
	{#if error}
		<p class="alert alert-soft alert-warning">{error}</p>
	{:else if !v}
		<Skeleton lines={5} />
	{:else}
		<p class="small m-0"><a href={'/my/classrooms/' + v.round.classroom_id}>{tr("← Back to the course")}</a></p>
		<h1 class="m-0 flex items-center gap-2"><Icon name="users" size={22} />{v.round.title}</h1>
		<p class="m-0 small muted">{tr("Peer review")} · {windowLine(v.round)}</p>

		{#if v.to_review.length}
			<section class="vstack gap-2" aria-labelledby="review-h">
				<h2 id="review-h" class="m-0 text-base">{left ? (left === 1 ? tr("1 review to give") : tr("{0} reviews to give", [left])) : tr("All your reviews are given")}</h2>
				<div class="flex flex-wrap gap-1" role="tablist" aria-label={tr("Work to review")}>
					{#each v.to_review as t (t.target_id)}
						<button class="btn btn-sm" class:btn-primary={current === t.target_id} role="tab" aria-selected={current === t.target_id} onclick={() => (current = t.target_id)}>
							{#if t.done}<Icon name="check" size={14} />{/if}{tr(t.label)}
						</button>
					{/each}
				</div>
				{#if !work}
					<Skeleton lines={3} />
				{:else}
					{#if v.round.form === 'contribution'}
						<p class="m-0 small muted">{tr("Rate how much {0} gave to your group’s work.", [work.label])}</p>
					{:else}
					<div class="card card-border bg-base-100 p-4 vstack gap-3">
						{#each work.answers as a, i (i)}
							<div class="vstack gap-1">
								<p class="m-0 small font-semibold"><span class="muted">{i + 1}.</span> <MathText text={a.question.text} /></p>
								<div class="small">
									{#if !a.response}<span class="muted">{tr("No answer")}</span>
									{:else if (a.question as { poll?: boolean }).poll}<span class="whitespace-pre-wrap">{pollAnswerText(a.question.body, a.response)}</span>
									{:else if fileOf(a)}<span>{fileOf(a)?.name}</span> <span class="muted">{tr("(a file: ask your teacher to see it)")}</span>
									{:else}<AnswerView type={a.question.type as QType} body={a.question.body as Body} response={a.response as Response} files="" />{/if}
								</div>
							</div>
						{:else}
							<p class="m-0 small muted">{tr("This work was handed in or shown in class. Mark it on what you saw.")}</p>
						{/each}
					</div>
					{/if}
					{#if v.round.open}
						<form class="card card-border bg-base-100 p-4 vstack gap-3" onsubmit={send} aria-label={tr("Your review of {0}", [work.label])}>
							{#each v.round.criteria as c (c.id)}
								{@const picks = markPicks(c.max)}
								<div class="vstack gap-1">
									<span class="small font-semibold">{c.name} <span class="muted font-normal">{tr("out of {0}", [c.max])}</span></span>
									{#if picks}
										<div class="flex flex-wrap gap-1" role="radiogroup" aria-label={c.name}>
											{#each picks as n (n)}<button type="button" class="btn btn-sm tabular w-10" class:btn-primary={scores[c.id] === String(n)} role="radio" aria-checked={scores[c.id] === String(n)} onclick={() => (scores[c.id] = String(n))}>{n}</button>{/each}
										</div>
									{:else}
										<input class="input input-sm w-24 tabular" inputmode="decimal" bind:value={scores[c.id]} placeholder={`0–${c.max}`} aria-label={tr("{0}, out of {1}", [c.name, c.max])} />
									{/if}
								</div>
							{/each}
							<label class="vstack gap-1 small">{tr("A comment (optional)")}<textarea class="textarea textarea-sm w-full" rows="2" maxlength="1000" bind:value={comment}></textarea></label>
							<div><button class="btn btn-primary btn-sm" disabled={busy}>{work.mine ? tr("Update review") : tr("Save review")}</button></div>
						</form>
					{:else if work.mine}
						<p class="m-0 small muted">{tr("Your review: {0}", [work.mine.total])}{#if work.mine.comment} — “{work.mine.comment}”{/if}</p>
					{:else}
						<p class="m-0 small muted">{tr("Reviews can’t be given now.")}</p>
					{/if}
				{/if}
			</section>
		{:else}
			<p class="m-0 muted">{tr("You have no classmates’ work to review here.")}</p>
		{/if}

		{#if v.received}
			{@const rec = v.received}
			<section class="card card-border bg-base-100 p-4 vstack gap-1" aria-labelledby="about-h">
				<h2 id="about-h" class="m-0 text-base">{tr("About your work")}</h2>
				{#if !rec.released}
					<p class="m-0 muted">{rec.count === 1 ? tr("1 review so far. You’ll see it when your teacher shows the reviews.") : tr("{0} reviews so far. You’ll see them when your teacher shows the reviews.", [rec.count])}</p>
				{:else if !rec.count}
					<p class="m-0 muted">{tr("No reviews yet.")}</p>
				{:else}
					<p class="m-0 text-xl font-semibold tabular">{peerMarkText(rec, 'average')}</p>
					<ul class="m-0 p-0 list-none vstack gap-1 small">
						{#each rec.reviews as rw, i (i)}<li>{#if rw.about}<span class="muted">{rw.about}:</span> {/if}{rw.reviewer || tr("A classmate")} · {rw.total}{#if rw.scores && v.round.criteria.length > 1} <span class="muted">({Object.entries(rw.scores).map(([k, x]) => `${nameOf(k)} ${x}`).join(', ')})</span>{/if}{#if rw.comment} — “{rw.comment}”{/if}</li>{/each}
					</ul>
				{/if}
			</section>
		{/if}
	{/if}
</div>
