<script lang="ts">
	import { tr } from '$lib/i18n/i18n.svelte';
	// The groups a student is in, in every course (D-185), on their dashboard.
	import { api } from '$lib/api';
	import EmptyState from '$lib/ui/EmptyState.svelte';
	import GroupFaces from './GroupFaces.svelte';
	import Icon from '$lib/ui/Icon.svelte';
	import type { GroupPerson, Role } from './groups';
	import { todo, type MySet } from './groupsets';

	type Mine = { id: string; name: string; color: number; role: Role; classroom_id: string; classroom: string; purpose?: string; members: GroupPerson[] };
	/** `todo`: only what waits for the student (D-197). `full`: also says when there is nothing. */
	let { show = 'groups' }: { show?: 'todo' | 'groups' | 'full' } = $props();
	let loaded = $state(false);
	let groups = $state<Mine[]>([]);
	let sets = $state<MySet[]>([]); // being made, with something for the student to do (D-187)
	$effect(() => {
		api.get<{ groups: Mine[]; sets?: MySet[] }>('/api/my/groups').then((r) => {
			groups = r.groups ?? [];
			sets = (r.sets ?? []).filter(todo);
		}, () => (groups = [])).finally(() => (loaded = true));
	});
</script>

{#if show === 'todo' ? sets.length : groups.length || sets.length}
	<section class="card card-border bg-base-100 shadow-sm p-4 sm:p-5 vstack gap-3" aria-labelledby="dash-groups">
		<h2 id="dash-groups" class="m-0 text-lg">{tr("Your groups")}</h2>
		{#each sets as s (s.id)}
			<p class="m-0 flex flex-wrap items-center gap-2 rounded-field bg-base-200 p-3"><Icon name="users" size={16} /><span class="grow min-w-0">{todo(s) === 'join' ? tr("Choose your group for {0}", [s.name]) : tr("Vote for your group’s leader: {0}", [s.name])} <span class="small muted">· {s.classroom}</span></span>
				<a class="btn btn-sm btn-primary" href={'/my/classrooms/' + s.classroom_id + '#groups-h'}>{todo(s) === 'join' ? tr("Choose") : tr("Vote")}</a></p>
		{/each}
		{#if show !== 'todo'}<ul class="groups">
			{#each groups as g (g.id)}
				<li>
					<p class="m-0 flex flex-wrap items-center gap-2"><span class="dot" style:background="var(--cat-{g.color})" aria-hidden="true"></span><strong class="break-words">{g.name}</strong>
						{#if g.role === 'leader'}<span class="badge badge-primary badge-soft badge-sm">{tr("Leader")}</span>{:else if g.role === 'assistant'}<span class="badge badge-primary badge-soft badge-sm">{tr("Assistant leader")}</span>{/if}</p>
					<p class="m-0 small"><a href={'/my/classrooms/' + g.classroom_id}>{g.classroom}</a>{#if g.purpose} · {g.purpose}{/if}</p>
					<GroupFaces members={g.members} />
				</li>
			{/each}
		</ul>{/if}
	</section>
{:else if show === 'full' && loaded}
	<div class="card card-border bg-base-100"><EmptyState icon="users" title={tr("You aren’t in a group yet")}>{tr("When your teacher puts you in a group, or asks you to choose one, it shows here.")}</EmptyState></div>
{/if}

<style>
	.groups { list-style: none; margin: 0; padding: 0; display: grid; gap: 0.5rem; grid-template-columns: repeat(auto-fill, minmax(min(100%, 16rem), 1fr)); }
	.groups li { padding: 0.65rem 0.8rem; border-radius: var(--radius-field); background: var(--color-base-200); min-width: 0; }
	.dot { width: 0.7rem; height: 0.7rem; border-radius: 999px; flex: none; }
</style>
