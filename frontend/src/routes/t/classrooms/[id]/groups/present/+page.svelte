<script lang="ts">
	import { tr } from '$lib/i18n/i18n.svelte';
	// Presenting a course's groups (D-195): their rank over every group
	// assessment of a purpose, and in each one, kept up to date while a quiz or
	// poll runs or marks are entered. Keys: ← → assessment, T table, C choose, F full screen.
	import { untrack } from 'svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { api, ApiError } from '$lib/api';
	import { requireRole } from '$lib/guard.svelte';
	import { lookAttrs, teacherLook } from '$lib/look.svelte';
	import type { GroupsView } from '$lib/classroom/groups';
	import { counted, inItem, itemKey, KIND, moves, overall, presentUrl, waiting, type Moves, type Standings } from '$lib/classroom/standings';
	import Leaderboard from '$lib/poll/Leaderboard.svelte';
	import { fmtPoints } from '$lib/poll/scoring';
	import type { Rank } from '$lib/poll/types';
	import '@fontsource-variable/fredoka';
	import '$lib/poll/toon.css';
	import EmptyState from '$lib/ui/EmptyState.svelte';
	import Icon from '$lib/ui/Icon.svelte';
	import IconBtn from '$lib/ui/IconBtn.svelte';
	import { flyIn } from '$lib/ui/motion';
	import Skeleton from '$lib/ui/Skeleton.svelte';

	const ready = requireRole('teacher');
	const id = $derived(page.params.id ?? '');
	const purpose = $derived(page.url.searchParams.get('purpose') ?? '');
	const la = $derived(lookAttrs(teacherLook()));
	const EVERY = 4000;

	let data = $state<Standings | null>(null);
	let sets = $state<{ id: string; name: string }[]>([]);
	let problem = $state('');
	let offline = $state(false);
	let at = $state(''); // the assessment shown; '' is all together
	let table = $state(false);
	let choosing = $state(false);
	let off = $state<string[]>([]); // assessments left out of the total
	let onlyMarked = $state(false);
	let went = $state<Record<string, Moves>>({});

	const chosen = $derived((data?.items ?? []).filter((i) => !off.includes(itemKey(i))));
	const item = $derived(chosen.find((i) => itemKey(i) === at));
	const all = $derived(data ? overall(data, chosen, onlyMarked) : []);
	const ranks = $derived(data && item ? inItem(data, item) : all);
	const shown = $derived(ranks.map((r) => ({ ...r, move: went[item ? at : '']?.[r.key] })));
	const steps = $derived(['', ...chosen.map(itemKey)]);
	const pos = $derived(Math.max(0, steps.indexOf(item ? at : '')));
	const anyLive = $derived(chosen.some((i) => i.live));

	const store = $derived(`standings:${id}:${purpose}`);
	function remember() {
		went = {};
		try {
			localStorage.setItem(store, JSON.stringify({ off, onlyMarked }));
		} catch { /* private window: this screen only */ }
	}

	async function load(forId: string, forPurpose: string) {
		try {
			const v = await api.get<Standings>(`/api/teacher/classrooms/${forId}/group-standings${forPurpose ? '?set_id=' + forPurpose : ''}`);
			if (forId !== id || forPurpose !== purpose) return;
			const now: Record<string, Rank[]> = { '': overall(v, v.items.filter((i) => !off.includes(itemKey(i))), onlyMarked) };
			for (const i of v.items) now[itemKey(i)] = inItem(v, i);
			if (data) {
				const before: Record<string, Rank[]> = { '': all };
				for (const i of data.items) before[itemKey(i)] = inItem(data, i);
				went = Object.fromEntries(Object.entries(now).map(([k, r]) => [k, moves(before[k] ?? [], r, went[k])]));
			}
			data = v;
			offline = false;
			problem = '';
		} catch (e) {
			if (e instanceof ApiError && !data) problem = e.message;
			else offline = true; // the next one tries again
		}
	}

	$effect(() => {
		if (!ready() || !id) return;
		const [i, p, key] = [id, purpose, store];
		let timer: ReturnType<typeof setTimeout>;
		let stopped = false;
		untrack(() => {
			data = null;
			at = '';
			went = {};
			let kept: { off?: string[]; onlyMarked?: boolean } = {};
			try {
				kept = JSON.parse(localStorage.getItem(key) ?? '{}');
			} catch { /* start afresh */ }
			off = Array.isArray(kept.off) ? kept.off : [];
			onlyMarked = kept.onlyMarked === true;
			const round = async () => {
				if (!document.hidden || !data) await load(i, p);
				if (!stopped) timer = setTimeout(round, EVERY);
			};
			round();
		});
		return () => {
			stopped = true;
			clearTimeout(timer);
		};
	});
	$effect(() => {
		if (ready() && id) api.get<GroupsView>(`/api/teacher/classrooms/${id}/groups`).then((v) => (sets = v.sets), () => {});
	});

	function go(n: number) {
		if (n < 0 || n >= steps.length) return;
		table = false;
		at = steps[n];
	}
	function toggle(k: string) {
		off = off.includes(k) ? off.filter((x) => x !== k) : [...off, k];
		remember();
	}
	const full = () => (document.fullscreenElement ? document.exitFullscreen() : document.documentElement.requestFullscreen?.().catch(() => {}));
	function key(e: KeyboardEvent) {
		if (e.ctrlKey || e.metaKey || e.altKey || (e.target as HTMLElement)?.closest('input, textarea, select')) return;
		const k = e.key.toLowerCase();
		if (e.key === 'ArrowRight' || e.key === 'PageDown') (e.preventDefault(), go(pos + 1));
		else if (e.key === 'ArrowLeft' || e.key === 'PageUp') (e.preventDefault(), go(pos - 1));
		else if (k === 't') table = !table;
		else if (k === 'c') choosing = !choosing;
		else if (k === 'f') full();
	}
	const pctOf = (group: string, i: Standings['items'][number]) => i.marks.find((m) => m.group_id === group);
</script>

<svelte:window onkeydown={key} />
<svelte:head><title>{data ? tr("{0} · Group results", [data.classroom]) : tr("Group results")}</title></svelte:head>

<div class="stage toon" class:classic={!la.cartoon} data-theme={la.theme} style={la.style}>
	<header class="bar">
		<IconBtn icon="arrow-left" label={tr("Back")} hint={tr("Back to the groups")} size={18} tip="right" href="/t/classrooms/{id}?tab=groups{purpose ? '&purpose=' + purpose : ''}" />
		<strong class="truncate text-lg min-w-0">{data?.classroom ?? ''}</strong>
		{#if sets.length}
			<select class="select select-sm w-auto max-w-[45vw]" aria-label={tr("Groups of")} value={purpose} onchange={(e) => goto(presentUrl(id, e.currentTarget.value), { replaceState: true })}>
				<option value="">{tr("General groups")}</option>
				{#each sets as s (s.id)}<option value={s.id}>{s.name}</option>{/each}
			</select>
		{/if}
		<span class="grow"></span>
		{#if offline}<span class="badge badge-soft badge-warning gap-1"><Icon name="wifi-off" size={14} />{tr("Reconnecting")}</span>
		{:else if anyLive}<span class="badge badge-soft badge-lg gap-2"><span class="pulse" aria-hidden="true"></span>{tr("Live")}</span>{/if}
		<IconBtn icon="maximize" label={tr("Full screen")} hint={tr("Full screen (F)")} size={18} tip="left" onclick={full} />
	</header>

	<main class="main">
		{#if problem}
			<p class="alert alert-soft alert-warning">{problem}</p>
		{:else if !data}
			<Skeleton lines={6} />
		{:else if !data.groups.length}
			<div class="toon-panel p-6"><EmptyState icon="users" title={tr("No groups yet")}>{tr("Make groups for this purpose first.")}</EmptyState></div>
		{:else if !data.items.length}
			<div class="toon-panel p-6"><EmptyState icon="trophy" title={tr("No group assessments yet")}>{tr("Group assignments, presentations, quizzes and scored polls that use these groups show here as soon as they are made.")}</EmptyState></div>
		{:else}
			<div class="toon-panel head">
				<div class="min-w-0 grow">
					<p class="m-0 muted">{#if item}{tr(KIND[item.kind])}{#if item.live}{' · '}<strong>{tr("running now")}</strong>{/if}{:else}{tr("{0} of {1} assessments have marks", [counted(chosen).length, chosen.length])}{/if}</p>
					<h1 class="m-0 title break-words">{item ? item.title : (data.purpose || tr("Group results"))}</h1>
				</div>
				<button class="btn" aria-expanded={choosing} onclick={() => (choosing = !choosing)}><Icon name="sliders" size={18} />{tr("What counts")}</button>
			</div>

			{#if choosing}
				<div class="toon-panel p-4 vstack gap-2" in:flyIn>
					<fieldset class="m-0 p-0 border-0 grid grid-cols-1 sm:grid-cols-2 gap-x-6 gap-y-2">
						<legend class="font-semibold mb-2">{tr("Assessments that count")}</legend>
						{#each data.items as i (itemKey(i))}
							<label class="flex items-center gap-2 min-w-0"><input type="checkbox" class="checkbox checkbox-sm" checked={!off.includes(itemKey(i))} onchange={() => toggle(itemKey(i))} /><span class="truncate">{i.title}</span><span class="small muted shrink-0">{tr(KIND[i.kind])}{i.marks.length ? '' : ' · ' + tr("no marks yet")}</span></label>
						{/each}
					</fieldset>
					<label class="flex items-center gap-2"><input type="checkbox" class="toggle toggle-sm" bind:checked={onlyMarked} onchange={remember} />{tr("Leave out what a group has no mark for, instead of counting it as 0")}</label>
				</div>
			{/if}

			{#if table}
				<div class="toon-panel overflow-x-auto" in:flyIn>
					<table class="table table-lg">
						<thead><tr><th>#</th><th>{tr("Group")}</th>{#each chosen as i (itemKey(i))}<th class="text-right">{i.title}<span class="block font-normal normal-case">{tr(KIND[i.kind])}</span></th>{/each}<th class="text-right">{tr("Average")}</th></tr></thead>
						<tbody>
							{#each all as r (r.key)}
								<tr>
									<td class="tabular font-bold">{r.rank}</td>
									<td class="font-semibold"><span class="gdot" style:background="var(--cat-{r.color})" aria-hidden="true"></span>{r.name}</td>
									{#each chosen as i (itemKey(i))}{@const m = pctOf(r.key, i)}<td class="text-right tabular" title={m ? `${fmtPoints(m.score)} / ${fmtPoints(m.max)}` : tr("No mark yet")}>{m ? fmtPoints(m.pct) + '%' : '–'}</td>{/each}
									<td class="text-right tabular font-bold">{fmtPoints(r.score)}%</td>
								</tr>
							{/each}
						</tbody>
					</table>
				</div>
			{:else}
				{#key item ? at : ''}
					<section in:flyIn={{ x: 30, y: 0, duration: 260 }} aria-live="polite">
						{#if ranks.length}<Leaderboard ranks={shown} unit="percent" big={ranks.length <= 8} limit={100} full />
						{:else}<p class="toon-panel p-6 m-0 text-center text-xl">{tr("No marks yet. They show here as they come in.")}</p>{/if}
						{#if item && ranks.length && waiting(data, item).length}<p class="m-0 mt-3 muted">{tr("No mark yet: {0}", [waiting(data, item).map((g) => g.name).join(', ')])}</p>{/if}
					</section>
				{/key}
			{/if}
		{/if}
	</main>

	{#if data?.items.length && data.groups.length}
		<footer class="controls">
			<button class="btn" disabled={pos === 0} onclick={() => go(pos - 1)}><Icon name="arrow-left" size={18} />{tr("Previous")}</button>
			<div class="dots" role="group" aria-label={tr("Assessments")}>
				{#each steps as k, i (k)}
					{@const it = chosen.find((x) => itemKey(x) === k)}
					<button class="dot" class:on={i === pos} aria-label={it?.title ?? tr("All together")} title={it?.title ?? tr("All together")} aria-current={i === pos ? 'step' : undefined} onclick={() => go(i)}></button>
				{/each}
			</div>
			<button class="btn" aria-pressed={table} onclick={() => (table = !table)}><Icon name="table" size={18} />{table ? tr("Ranking") : tr("Table")}</button>
			<button class="btn btn-primary" disabled={pos >= steps.length - 1} onclick={() => go(pos + 1)}>{tr("Next")}<Icon name="arrow-right" size={18} /></button>
		</footer>
		<p class="keys small muted">{tr("← → assessment · T table · C what counts · F full screen")}</p>
	{/if}
</div>

<style>
	.stage { min-height: 100dvh; display: flex; flex-direction: column; overflow-x: clip; }
	.bar { display: flex; align-items: center; gap: 0.75rem; padding: 0.6rem 1.25rem; background: var(--color-base-100); border-bottom: var(--toon-line); }
	.main { flex: 1; width: 100%; max-width: 78rem; margin: 0 auto; padding: 1.5rem 1.25rem 1rem; display: grid; grid-template-columns: minmax(0, 1fr); gap: 1rem; align-content: start; }
	.head { display: flex; flex-wrap: wrap; align-items: center; gap: 1rem; padding: 0.9rem 1.25rem; }
	.title { font-size: clamp(1.5rem, 1rem + 2vw, 2.5rem); line-height: 1.2; }
	.gdot { display: inline-block; width: 0.7rem; height: 0.7rem; border-radius: 999px; margin-right: 0.5rem; }
	.pulse { width: 0.65rem; height: 0.65rem; border-radius: 999px; background: var(--color-error); animation: beat 1.4s ease-in-out infinite; }
	@keyframes beat { 50% { opacity: 0.25; } }
	@media (prefers-reduced-motion: reduce) { .pulse { animation: none; } }
	.controls { display: flex; align-items: center; gap: 0.75rem; padding: 0.75rem 1.25rem; flex-wrap: wrap; justify-content: center; }
	.dots { display: flex; gap: 0.4rem; flex-wrap: wrap; justify-content: center; flex: 1; }
	.dot { width: 1.5rem; height: 1.5rem; border: 0; padding: 0; background: transparent; cursor: pointer; display: grid; place-items: center; }
	.dot::before { content: ''; width: 0.75rem; height: 0.75rem; border-radius: 999px; background: var(--color-base-100); border: 2px solid var(--toon-ink); transition: transform var(--motion-fast), background-color var(--motion-fast); }
	.dot.on::before { background: var(--color-primary); transform: scale(1.4); }
	.keys { text-align: center; margin: 0 0 0.75rem; }
	@media (max-width: 640px) { .dots { order: 3; flex-basis: 100%; } .keys { display: none; } }
</style>
