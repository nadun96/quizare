<script lang="ts">
	import { tr } from '$lib/i18n/i18n.svelte';
	// The groups attached to a topic (D-192): its activities are offered them
	// first. Groups made before for something else can be attached, or new
	// ones made here.
	import { api, ApiError } from '$lib/api';
	import Icon from '$lib/ui/Icon.svelte';
	import { toast } from '$lib/ui/toast.svelte';
	import GroupSetForm from './GroupSetForm.svelte';
	import { forTopic, type GroupSet } from './groupsets';

	let { classroomId, topicId, onchange }: { classroomId: string; topicId: string; onchange?: () => void } = $props();
	let sets = $state<GroupSet[] | null>(null);
	let making = $state(false);
	let busy = $state(false);
	const split = $derived(forTopic(sets ?? [], topicId));

	$effect(() => {
		api.get<{ sets: GroupSet[] }>(`/api/teacher/classrooms/${classroomId}/group-sets`).then((r) => (sets = r.sets ?? []), () => {});
	});
	async function attach(s: GroupSet, on: boolean) {
		busy = true;
		const topics = s.topics.map((t) => t.id).filter((t) => t !== topicId);
		try {
			const now = await api.patch<GroupSet>(`/api/teacher/group-sets/${s.id}`, { topic_ids: on ? [...topics, topicId] : topics });
			sets = (sets ?? []).map((x) => (x.id === s.id ? now : x));
			onchange?.();
		} catch (e) {
			toast(e instanceof ApiError ? e.message : tr("That didn’t work. Try again."), 'error');
		} finally {
			busy = false;
		}
	}
	function pick(e: Event & { currentTarget: HTMLSelectElement }) {
		const s = split.others.find((x) => x.id === e.currentTarget.value);
		e.currentTarget.value = '';
		if (s) attach(s, true);
	}
</script>

{#if sets}
	<h2 class="mb-0 flex items-center gap-2"><Icon name="users" size={20} />{tr("Groups for this topic")}</h2>
	<p class="small muted m-0">{tr("Activities in this topic are offered these groups first. Use groups made before, or make new ones; the same groups can serve many topics.")}</p>
	<div class="card card-border bg-base-100 shadow-sm p-4 sm:p-6 vstack gap-3">
		{#if split.here.length}
			<ul class="m-0 p-0 list-none vstack gap-2">
				{#each split.here as s (s.id)}
					<li class="flex flex-wrap items-center gap-2">
						<a class="font-semibold break-words min-w-0" href={`/t/classrooms/${classroomId}?tab=groups&purpose=${s.id}`}>{s.name}</a>
						<span class="small muted">{s.groups === 1 ? tr("1 group") : tr("{0} groups", [s.groups])}</span>
						<span class="grow"></span>
						<button class="btn btn-ghost btn-xs" disabled={busy} aria-label={tr("Detach {0} from this topic", [s.name])} onclick={() => attach(s, false)}>{tr("Detach")}</button>
					</li>
				{/each}
			</ul>
		{:else}<p class="m-0 small muted">{tr("None yet: activities here start with the general groups.")}</p>{/if}
		<div class="flex flex-wrap items-center gap-2">
			{#if split.others.length}
				<select class="select select-sm w-auto max-w-full" value="" disabled={busy} aria-label={tr("Use groups made before")} onchange={pick}>
					<option value="">{tr("Use groups made before…")}</option>
					{#each split.others as s (s.id)}<option value={s.id}>{s.name} ({s.groups})</option>{/each}
				</select>
			{/if}
			<button class="btn btn-sm" aria-expanded={making} onclick={() => (making = !making)}><Icon name="plus" size={14} />{tr("New groups")}</button>
		</div>
		{#if making}<GroupSetForm {classroomId} {topicId} {sets} onmade={(s) => { sets = [s, ...(sets ?? [])]; making = false; onchange?.(); }} oncancel={() => (making = false)} />{/if}
	</div>
{/if}
