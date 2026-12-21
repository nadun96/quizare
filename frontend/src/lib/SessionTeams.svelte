<script lang="ts">
	import { tr } from '$lib/i18n/i18n.svelte';
	// Teams in a live session (V2-06, V2-07, D-44): form them, move students,
	// pick captains, and follow the standings as members finish.
	import { api, ApiError } from './api';
	import { suggested, type GroupSet } from './classroom/groupsets';
	import SetOptions from './classroom/SetOptions.svelte';
	import Avatar from './ui/Avatar.svelte';
	import Icon from './ui/Icon.svelte';
	import IconBtn from './ui/IconBtn.svelte';
	import { confirmDialog, promptDialog } from './ui/dialog.svelte';
	import { flyIn } from './ui/motion';
	import { toast } from './ui/toast.svelte';
	import type { TeamMember, TeamStanding, TeamsView } from './types';

	let { sessionId, classroomId = null, quizId = '', version = 0, ended = false }: { sessionId: string; classroomId?: string | null; quizId?: string; version?: number; ended?: boolean } = $props();

	let view = $state<TeamsView | null>(null);
	let standings = $state<TeamStanding[]>([]);
	let count = $state(4);
	let reassign = $state(false);
	// D-162: at most so many a team (empty: no limit), each gender spread evenly.
	let most = $state<number | null>(null);
	let balance = $state(true);
	let busy = $state(false);
	// Any purpose's groups can be used (D-187, D-192); the topic's are suggested.
	let sets = $state<GroupSet[]>([]);
	let setId = $state('');
	let topicId = $state<string | null>(null); // the quiz's
	const quiz = $derived(quizId);
	$effect(() => {
		if (quiz) api.get<{ topic_id: string | null }>('/api/teacher/quizzes/' + quiz).then((q) => (topicId = q.topic_id), () => {});
	});
	const course = $derived(classroomId); // once a course, though the page around it keeps reloading
	$effect(() => {
		if (course) api.get<{ sets: GroupSet[] }>(`/api/teacher/classrooms/${course}/group-sets`).then((r) => (sets = r.sets ?? []), () => {});
	});
	$effect(() => {
		setId = suggested(sets, topicId) ?? '';
	});

	async function load() {
		try {
			const [v, s] = await Promise.all([
				api.get<TeamsView>('/api/teacher/sessions/' + sessionId + '/teams'),
				api.get<{ teams: TeamStanding[] }>('/api/teacher/sessions/' + sessionId + '/teams/standings')
			]);
			view = v;
			standings = s.teams;
		} catch {
			/* the next dashboard update tries again */
		}
	}
	// The dashboard changes whenever someone joins, moves or finishes.
	let pending: ReturnType<typeof setTimeout> | null = null;
	$effect(() => {
		void version;
		if (pending) return;
		pending = setTimeout(() => {
			pending = null;
			load();
		}, view ? 1500 : 0);
	});

	async function run(f: () => Promise<unknown>, ok?: string) {
		busy = true;
		try {
			await f();
			if (ok) toast(ok);
			await load();
		} catch (e) {
			toast(e instanceof ApiError ? (Object.values(e.fields)[0] ?? e.message) : tr("Something went wrong"), 'error');
		} finally {
			busy = false;
		}
	}
	const base = $derived('/api/teacher/sessions/' + sessionId + '/teams');
	const generate = (from: 'random' | 'categories') => run(() => api.post(base + '/generate', { from, ...(from === 'categories' && setId ? { set_id: setId } : {}), count: Number(count), reassign, max: Number(most) || 0, balance }), from === 'random' ? 'Teams shuffled' : 'Teams made from categories');
	const add = () => run(() => api.post(base, {}), 'Team added');
	const move = (m: TeamMember, team: string) => run(() => api.post(base + '/members', { attempt_ids: [m.attempt_id], team_id: team }));
	const captain = (m: TeamMember) => run(() => api.post(base + '/members', { attempt_ids: [m.attempt_id], captain: !m.captain }));
	async function rename(id: string, name: string) {
		const n = await promptDialog({ title: tr("Rename team"), label: tr("Team name"), value: name, maxlength: 40 });
		if (n?.trim() && n !== name) await run(() => api.patch('/api/teacher/session-teams/' + id, { name: n }));
	}
	async function remove(id: string, name: string) {
		if (await confirmDialog({ title: tr("Delete {0}?", [name]), body: tr("Its members carry on with the quiz without a team. Their marks are kept."), confirm: tr("Delete team"), danger: true }))
			await run(() => api.del('/api/teacher/session-teams/' + id), 'Team deleted');
	}
	const RULE: Record<string, string> = {
		all: "every member's mark counts", first: "each question's first answer in the team counts", captain: "the captain's marks count", best: "the team's best mark on each question counts"
	};
	const CALC: Record<string, string> = { sum: 'added up', average: 'averaged over all members', max: 'highest', min: 'lowest (0 if someone skips)' };
	const fmt = (n: number) => (Number.isInteger(n) ? String(n) : n.toFixed(1));
</script>

{#snippet member(m: TeamMember, teamId: string)}
	<li class="member">
		<Avatar id={m.user_id ?? ''} name={m.name} avatar={m.avatar} size={26} />
		<span class="min-w-0 flex-1"><span class="block truncate">{m.name}</span>{#if m.student_number}<span class="small muted">{m.student_number}</span>{/if}</span>
		{#if teamId}
			<IconBtn icon="star" label={m.captain ? tr("Captain") : tr("Make captain")} hint={m.captain ? tr("{0} is captain", [m.name]) : tr("Make {0} captain", [m.name])} class="btn-ghost btn-xs {m.captain ? 'text-warning' : ''}" size={14} aria-pressed={m.captain} disabled={busy || ended} onclick={() => captain(m)} />
		{/if}
		<select class="select select-xs w-28" aria-label={tr("Move {0} to", [m.name])} value={teamId} disabled={busy || ended} onchange={(e) => move(m, e.currentTarget.value)}>
			<option value="">{tr("No team")}</option>
			{#each view?.teams ?? [] as t (t.id)}<option value={t.id}>{t.name}</option>{/each}
		</select>
	</li>
{/snippet}

<section class="card card-border bg-base-100 p-4 shadow-sm sm:p-6 vstack" aria-labelledby="teams-h">
	<div class="flex flex-wrap items-center gap-2">
		<h2 id="teams-h" class="m-0 flex items-center gap-2 text-lg"><Icon name="users" size={18} />{tr("Teams")}</h2>
		{#if view}<span class="small muted">{RULE[view.acceptance]}{view.acceptance === 'all' ? `, ${CALC[view.calc]}` : ''}</span>{/if}
	</div>

	{#if standings.length}
		<ol class="standings" aria-label={tr("Team standings")}>
			{#each standings as s (s.id)}
				<li class="stand" in:flyIn>
					<span class="pos tabular" class:m1={s.rank === 1}>{s.rank}</span>
					<span class="min-w-0">
						<span class="flex items-center gap-2 font-semibold"><span class="dot" style:background="var(--cat-{s.color})" aria-hidden="true"></span><span class="truncate">{s.name}</span></span>
						<span class="track" aria-hidden="true"><span class="fill" style:width="{s.pct}%"></span></span>
					</span>
					<span class="text-right tabular">
						<strong>{fmt(s.pct)}%</strong>
						<span class="small muted block">{tr("{0}/{1} · {2}/{3} done", [fmt(s.score), fmt(s.max_score), s.finished, s.members])}{#if !s.complete}{' · '}<span class="text-warning">{tr("marking")}</span>{/if}</span>
					</span>
				</li>
			{/each}
		</ol>
		<p class="small muted m-0">{tr("Marks arrive as each member finishes. Teams are ranked by percentage, so team size doesn't decide the winner.")}</p>
	{/if}

	{#if !ended}
		<div class="flex flex-wrap items-end gap-2">
			<div class="w-20"><label for="st-n">{tr("Teams")}</label><input id="st-n" class="input input-sm w-full" type="number" min="2" max="50" bind:value={count} /></div>
			<div class="w-28"><label for="st-max">{tr("Most a team")}</label><input id="st-max" class="input input-sm w-full" type="number" min="1" max="1000" placeholder={tr("No limit")} bind:value={most} /></div>
			<label class="m-0 flex items-center gap-2 font-normal small pb-1"><input type="checkbox" class="checkbox checkbox-sm" bind:checked={balance} />{tr("Spread genders evenly")}</label>
			<button class="btn btn-sm btn-primary" disabled={busy} onclick={() => generate('random')}><Icon name="shuffle" size={14} />{tr("Random teams")}</button>
			{#if sets.length}<select class="select select-sm w-auto max-w-48" bind:value={setId} aria-label={tr("Which groups")}><SetOptions {sets} {topicId} /></select>{/if}<button class="btn btn-sm" disabled={busy} onclick={() => generate('categories')}>{tr("From the course’s groups")}</button>
			<button class="btn btn-sm" disabled={busy} onclick={add}><Icon name="plus" size={14} />{tr("Add a team")}</button>
			<label class="m-0 flex items-center gap-2 font-normal small"><input type="checkbox" class="checkbox checkbox-sm" bind:checked={reassign} />{tr("Also move students who have a team")}</label>
		</div>
	{/if}

	{#if view}
		<div class="teams">
			{#each view.teams as t (t.id)}
				<div class="team" aria-label={t.name}>
					<div class="flex items-center gap-2">
						<span class="dot" style:background="var(--cat-{t.color})" aria-hidden="true"></span>
						<strong class="min-w-0 flex-1 truncate">{t.name}</strong>
						<span class="badge badge-soft badge-sm tabular">{t.member_list.length}</span>
						{#if !ended}
							<IconBtn icon="pencil" label={tr("Rename")} hint={tr("Rename {0}", [t.name])} class="btn-ghost btn-xs" size={13} onclick={() => rename(t.id, t.name)} />
							<IconBtn icon="x" label={tr("Delete")} hint={tr("Delete {0}", [t.name])} class="btn-ghost btn-xs text-error" size={13} onclick={() => remove(t.id, t.name)} />
						{/if}
					</div>
					<ul class="members">{#each t.member_list as m (m.attempt_id)}{@render member(m, t.id)}{:else}<li class="small muted py-1">{tr("Nobody yet")}</li>{/each}</ul>
				</div>
			{/each}
		</div>
		{#if !view.teams.length}<p class="small muted m-0">{tr("No teams yet.{0}", [view.mode === 'self' ? tr(" Students choose from your teams when they join, so add some first.") : ''])}</p>{/if}
		{#if view.unassigned.length}
			<div class="team">
				<strong>{tr("No team")} <span class="badge badge-soft badge-sm tabular">{view.unassigned.length}</span></strong>
				<ul class="members">{#each view.unassigned as m (m.attempt_id)}{@render member(m, '')}{/each}</ul>
			</div>
		{/if}
	{/if}
</section>

<style>
	.teams { display: grid; gap: 0.75rem; grid-template-columns: repeat(auto-fill, minmax(min(15rem, 100%), 1fr)); }
	.team { padding: 0.65rem 0.75rem; border-radius: var(--radius-box); border: 1px solid var(--color-base-300); }
	.dot { width: 0.8rem; height: 0.8rem; border-radius: 999px; flex: none; display: inline-block; }
	.members { list-style: none; margin: 0.4rem 0 0; padding: 0; }
	.member { display: flex; align-items: center; gap: 0.4rem; padding: 0.2rem 0; border-top: 1px solid var(--color-base-200); }
	.standings { list-style: none; margin: 0; padding: 0; display: grid; grid-template-columns: minmax(0, 1fr); gap: 0.35rem; }
	.stand { display: grid; grid-template-columns: 2rem minmax(0, 1fr) auto; gap: 0.75rem; align-items: center; padding: 0.45rem 0.7rem; border-radius: var(--radius-box); background: var(--color-base-200); }
	.pos { width: 2rem; height: 2rem; border-radius: 999px; display: grid; place-items: center; font-weight: 750; background: var(--color-base-100); }
	.pos.m1 { background: #f5c542; color: #3d2f00; }
	.track { display: block; height: 0.3rem; margin-top: 0.3rem; border-radius: 999px; background: var(--color-base-100); overflow: hidden; }
	.fill { display: block; height: 100%; background: var(--color-primary); transition: width 600ms var(--ease-out); }
	@media (prefers-reduced-motion: reduce) { .fill { transition: none; } }
</style>
