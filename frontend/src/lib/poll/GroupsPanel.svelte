<script lang="ts">
	import { tr } from '$lib/i18n/i18n.svelte';
	// The teacher's groups for a poll (V2-06, D-43): make them at random or
	// from classroom categories, move people between them, pick captains.
	import { api, ApiError } from '../api';
	import { suggested, type GroupSet } from '../classroom/groupsets';
	import SetOptions from '../classroom/SetOptions.svelte';
	import Avatar from '../ui/Avatar.svelte';
	import Icon from '../ui/Icon.svelte';
	import IconBtn from '../ui/IconBtn.svelte';
	import { confirmDialog, promptDialog } from '../ui/dialog.svelte';
	import { flyIn } from '../ui/motion';
	import { toast } from '../ui/toast.svelte';
	import type { GroupMember, GroupsView, PollSettings } from './types';

	let { pollId, settings, classroomId = null, topicId = null, participants = 0 }: { pollId: string; settings: PollSettings; classroomId?: string | null; topicId?: string | null; participants?: number } = $props();

	let view = $state<GroupsView | null>(null);
	let count = $state(4);
	let reassign = $state(false);
	// D-162: at most so many a group (empty: no limit), each gender spread evenly.
	let most = $state<number | null>(null);
	let balance = $state(true);
	let busy = $state(false);
	// Any purpose's groups can be used (D-187, D-192); the topic's are suggested.
	let sets = $state<GroupSet[]>([]);
	let setId = $state('');
	const course = $derived(classroomId); // once a course, though the page around it keeps reloading
	$effect(() => {
		if (course) api.get<{ sets: GroupSet[] }>(`/api/teacher/classrooms/${course}/group-sets`).then((r) => (sets = r.sets ?? []), () => {});
	});
	const topic = $derived(topicId);
	$effect(() => {
		setId = suggested(sets, topic) ?? '';
	});
	let selected = $state<Set<string>>(new Set());

	async function load() {
		try {
			view = await api.get<GroupsView>('/api/teacher/polls/' + pollId + '/groups');
		} catch {
			toast(tr("Could not load the groups"), 'error');
		}
	}
	// Reload when people join or leave.
	$effect(() => {
		void participants;
		load();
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
	const generate = (from: 'random' | 'categories') =>
		run(() => api.post('/api/teacher/polls/' + pollId + '/groups/generate', { from, ...(from === 'categories' && setId ? { set_id: setId } : {}), count: Number(count), reassign, max: Number(most) || 0, balance }), from === 'random' ? 'Groups shuffled' : 'Groups made from categories');
	const add = () => run(() => api.post('/api/teacher/polls/' + pollId + '/groups', {}), 'Group added');
	const move = (ids: string[], group: string) => run(async () => {
		await api.post('/api/teacher/polls/' + pollId + '/groups/members', { participant_ids: ids, group_id: group });
		selected = new Set();
	});
	const makeCaptain = (m: GroupMember) => run(() => api.post('/api/teacher/polls/' + pollId + '/groups/members', { participant_ids: [m.participant_id], captain: !m.captain }));
	async function rename(id: string, name: string) {
		const n = await promptDialog({ title: tr("Rename group"), label: tr("Group name"), value: name, maxlength: 40 });
		if (n?.trim() && n !== name) await run(() => api.patch('/api/teacher/poll-groups/' + id, { name: n }));
	}
	const recolour = (id: string, color: number) => run(() => api.patch('/api/teacher/poll-groups/' + id, { color }));
	async function remove(id: string, name: string) {
		if (await confirmDialog({ title: tr("Delete {0}?", [name]), body: tr("Its members stay in the poll without a group. Their answers are kept."), confirm: tr("Delete group"), danger: true }))
			await run(() => api.del('/api/teacher/poll-groups/' + id), 'Group deleted');
	}
	function toggle(id: string, on: boolean) {
		const s = new Set(selected);
		if (on) s.add(id);
		else s.delete(id);
		selected = s;
	}
	const ACCEPT = { all: "every member's answer counts", first: "the group's first answer counts", captain: 'only captains answer', best: "the best member's answer counts" };
</script>

{#snippet member(m: GroupMember, groupId: string)}
	<li class="member">
		<input type="checkbox" class="checkbox checkbox-xs" aria-label={tr("Select {0}", [m.name])} checked={selected.has(m.participant_id)} onchange={(e) => toggle(m.participant_id, e.currentTarget.checked)} />
		<Avatar id={m.user_id ?? ''} name={m.real_name || m.name} avatar={m.avatar} size={26} />
		<span class="min-w-0 flex-1">
			<span class="block truncate">{m.name}</span>
			{#if m.real_name && m.real_name !== m.name}<span class="small muted block truncate">{m.real_name}</span>{/if}
		</span>
		{#if groupId}
			<IconBtn icon="star" label={m.captain ? tr("Captain") : tr("Make captain")} hint={m.captain ? tr("{0} is captain", [m.name]) : tr("Make {0} captain", [m.name])} class="btn-ghost btn-xs {m.captain ? 'text-warning' : ''}" size={14} aria-pressed={m.captain} disabled={busy} onclick={() => makeCaptain(m)} />
		{/if}
		<select class="select select-xs w-28" aria-label={tr("Move {0} to", [m.name])} value={groupId} disabled={busy} onchange={(e) => move([m.participant_id], e.currentTarget.value)}>
			<option value="">{tr("No group")}</option>
			{#each view?.groups ?? [] as g (g.id)}<option value={g.id}>{g.name}</option>{/each}
		</select>
	</li>
{/snippet}

<div class="vstack">
	<div class="card card-border bg-base-100 p-4 shadow-sm">
		<div class="flex flex-wrap items-end gap-2">
			<div class="w-24"><label for="gp-n">{tr("Groups")}</label><input id="gp-n" class="input input-sm w-full" type="number" min="2" max="50" bind:value={count} /></div>
			<div class="w-28"><label for="gp-max">{tr("Most a group")}</label><input id="gp-max" class="input input-sm w-full" type="number" min="1" max="1000" placeholder={tr("No limit")} bind:value={most} /></div>
			{#if settings.identity !== 'anonymous'}<label class="m-0 flex items-center gap-2 font-normal small pb-1"><input type="checkbox" class="checkbox checkbox-sm" bind:checked={balance} />{tr("Spread genders evenly")}</label>{/if}
			<button class="btn btn-sm btn-primary" disabled={busy} onclick={() => generate('random')}><Icon name="shuffle" size={14} />{tr("Make random groups")}</button>
			{#if classroomId && settings.identity !== 'anonymous'}{#if sets.length}<select class="select select-sm w-auto max-w-48" bind:value={setId} aria-label={tr("Which groups")}><SetOptions {sets} {topicId} /></select>{/if}<button class="btn btn-sm" disabled={busy} onclick={() => generate('categories')}><Icon name="users" size={14} />{tr("From the course’s groups")}</button>{/if}
			<button class="btn btn-sm" disabled={busy} onclick={add}><Icon name="plus" size={14} />{tr("Add a group")}</button>
			<label class="m-0 flex items-center gap-2 font-normal small"><input type="checkbox" class="checkbox checkbox-sm" bind:checked={reassign} />{tr("Also move people who have a group")}</label>
		</div>
		<p class="small muted m-0 mt-2">{tr("Groups {0}; {1}.", [settings.groups === 'self' ? tr("are chosen by participants when they join") : settings.groups === 'random' ? tr("fill up at random as people join") : settings.groups === 'categories' ? tr("follow students' classroom categories") : tr("are up to you"), ACCEPT[settings.group_acceptance]])}</p>
		{#if selected.size}
			<div class="mt-3 flex flex-wrap items-center gap-2" in:flyIn>
				<span class="small font-semibold">{tr("{0} selected", [selected.size])}</span>
				<select class="select select-sm w-40" aria-label={tr("Move selected to")} disabled={busy} onchange={(e) => e.currentTarget.value !== '-' && move([...selected], e.currentTarget.value)}>
					<option value="-">{tr("Move to…")}</option>
					<option value="">{tr("No group")}</option>
					{#each view?.groups ?? [] as g (g.id)}<option value={g.id}>{g.name}</option>{/each}
				</select>
				<button class="btn btn-ghost btn-sm" onclick={() => (selected = new Set())}>{tr("Clear")}</button>
			</div>
		{/if}
	</div>

	{#if !view}
		<span class="loading loading-dots"></span>
	{:else}
		<div class="groups">
			{#each view.groups as g (g.id)}
				<section class="card card-border bg-base-100 p-3 shadow-sm" aria-labelledby="g-{g.id}" in:flyIn>
					<div class="flex items-center gap-2">
						<span class="dot" style:background="var(--cat-{g.color})" aria-hidden="true"></span>
						<h3 id="g-{g.id}" class="m-0 min-w-0 flex-1 truncate text-base">{g.name}</h3>
						<span class="badge badge-soft badge-sm tabular">{g.members?.length ?? 0}</span>
						<div class="dropdown dropdown-end">
							<IconBtn icon="pencil" label={tr("Edit")} hint={tr("Edit {0}", [g.name])} class="btn-ghost btn-xs" size={14} />
							<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
							<div tabindex="0" class="dropdown-content z-10 w-52 rounded-box bg-base-100 p-2 shadow-lg">
								<button class="btn btn-ghost btn-sm w-full justify-start" onclick={() => rename(g.id, g.name)}>{tr("Rename")}</button>
								<p class="small muted m-0 px-3 pt-1">{tr("Colour")}</p>
								<div class="flex flex-wrap gap-1 px-2 py-1">
									{#each [1, 2, 3, 4, 5, 6, 7, 8] as c (c)}
										<button type="button" class="swatch" class:on={g.color === c} style:background="var(--cat-{c})" aria-label={tr("Colour {0}", [c])} aria-pressed={g.color === c} onclick={() => recolour(g.id, c)}></button>
									{/each}
								</div>
								<button class="btn btn-ghost btn-sm w-full justify-start text-error" onclick={() => remove(g.id, g.name)}>{tr("Delete group")}</button>
							</div>
						</div>
					</div>
					<ul class="members">
						{#each g.members ?? [] as m (m.participant_id)}{@render member(m, g.id)}{:else}<li class="small muted py-1">{tr("Nobody yet")}</li>{/each}
					</ul>
				</section>
			{/each}
		</div>
		{#if !view.groups.length}<p class="muted m-0">{tr("No groups yet. Make random groups or add one.")}</p>{/if}
		{#if view.ungrouped.length}
			<section class="card card-border bg-base-100 p-3 shadow-sm" aria-labelledby="g-none">
				<h3 id="g-none" class="m-0 text-base">{tr("Not in a group")} <span class="badge badge-soft badge-sm tabular">{view.ungrouped.length}</span></h3>
				<p class="small muted m-0">{tr("They answer for themselves only.")}</p>
				<ul class="members">{#each view.ungrouped as m (m.participant_id)}{@render member(m, '')}{/each}</ul>
			</section>
		{/if}
	{/if}
</div>

<style>
	.groups { display: grid; gap: 0.75rem; grid-template-columns: repeat(auto-fill, minmax(min(17rem, 100%), 1fr)); }
	.dot { width: 0.85rem; height: 0.85rem; border-radius: 999px; flex: none; }
	.members { list-style: none; margin: 0.5rem 0 0; padding: 0; display: grid; grid-template-columns: minmax(0, 1fr); gap: 0.15rem; }
	.member { display: flex; align-items: center; gap: 0.5rem; padding: 0.25rem 0; border-top: 1px solid var(--color-base-200); }
	.swatch { width: 1.5rem; height: 1.5rem; border-radius: 999px; border: 2px solid transparent; cursor: pointer; }
	.swatch.on { border-color: var(--color-base-content); }
</style>
