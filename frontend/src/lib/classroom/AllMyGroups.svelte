<script lang="ts">
	import { tr } from '$lib/i18n/i18n.svelte';
	// The groups a student is in, in every course (D-185), on their dashboard.
	import { api } from '$lib/api';
	import Icon from '$lib/ui/Icon.svelte';
	import type { GroupPerson, Role } from './groups';

	type Mine = { id: string; name: string; color: number; role: Role; classroom_id: string; classroom: string; members: GroupPerson[] };
	let groups = $state<Mine[]>([]);
	$effect(() => {
		api.get<{ groups: Mine[] }>('/api/my/groups').then((r) => (groups = r.groups ?? []), () => (groups = []));
	});
</script>

{#if groups.length}
	<section class="card card-border bg-base-100 shadow-sm p-4 sm:p-5 vstack gap-3" aria-labelledby="dash-groups">
		<h2 id="dash-groups" class="m-0 text-lg">{tr("Your groups")}</h2>
		<ul class="groups">
			{#each groups as g (g.id)}
				<li>
					<p class="m-0 flex flex-wrap items-center gap-2"><span class="dot" style:background="var(--cat-{g.color})" aria-hidden="true"></span><strong class="break-words">{g.name}</strong>
						{#if g.role === 'leader'}<span class="badge badge-primary badge-soft badge-sm">{tr("Leader")}</span>{:else if g.role === 'assistant'}<span class="badge badge-primary badge-soft badge-sm">{tr("Assistant leader")}</span>{/if}</p>
					<p class="m-0 small"><a href={'/my/classrooms/' + g.classroom_id}>{g.classroom}</a></p>
					<p class="m-0 small muted"><Icon name="users" size={13} /> {g.members.map((m) => (m.role === 'leader' ? `${m.name} ★` : m.name)).join(', ')}</p>
				</li>
			{/each}
		</ul>
	</section>
{/if}

<style>
	.groups { list-style: none; margin: 0; padding: 0; display: grid; gap: 0.5rem; grid-template-columns: repeat(auto-fill, minmax(min(100%, 16rem), 1fr)); }
	.groups li { padding: 0.65rem 0.8rem; border-radius: var(--radius-field); background: var(--color-base-200); min-width: 0; }
	.dot { width: 0.7rem; height: 0.7rem; border-radius: 999px; flex: none; }
</style>
