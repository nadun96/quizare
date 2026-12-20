<script lang="ts">
	import { tr } from '$lib/i18n/i18n.svelte';
	// Chooses teachers by searching their name or email (D-194).
	import { api } from '../api';
	import Icon from '../ui/Icon.svelte';

	type Teacher = { id: string; name: string; email: string };
	let { value = $bindable([]) }: { value?: Teacher[] } = $props();
	let q = $state('');
	let found = $state<Teacher[]>([]);
	let total = $state(0);
	let asked = 0;
	$effect(() => {
		const n = ++asked;
		const text = q.trim();
		const timer = setTimeout(async () => {
			const r = await api.get<{ users: Teacher[]; total: number }>(`/api/admin/users?role=teacher&status=active&size=20&sort=name&dir=asc&q=${encodeURIComponent(text)}`).catch(() => null);
			if (r && n === asked) [found, total] = [r.users ?? [], r.total];
		}, text ? 250 : 0);
		return () => clearTimeout(timer);
	});
	const chosen = $derived(new Set(value.map((t) => t.id)));
	const left = $derived(found.filter((t) => !chosen.has(t.id)));
	function add(t?: Teacher) {
		if (!t) return;
		value = [...value, { id: t.id, name: t.name, email: t.email }];
		q = '';
	}
</script>

<div class="vstack gap-2">
	{#if value.length}
		<ul class="m-0 p-0 list-none flex flex-wrap gap-2" aria-label={tr("Teachers chosen")}>
			{#each value as t (t.id)}
				<li class="badge badge-soft badge-primary h-auto py-1 max-w-full"><span class="min-w-0 break-words" title={t.email}>{t.name || t.email}</span>
					<button type="button" class="btn btn-ghost btn-xs btn-circle" aria-label={tr("Take {0} off", [t.name || t.email])} onclick={() => (value = value.filter((x) => x.id !== t.id))}><Icon name="x" size={12} /></button></li>
			{/each}
		</ul>
	{:else}<p class="m-0 small muted">{tr("Nobody chosen yet, so no teacher can use it.")}</p>{/if}
	<input class="input input-sm w-full max-w-md" type="search" placeholder={tr("Search teachers by name or email")} aria-label={tr("Search teachers by name or email")} bind:value={q} onkeydown={(e) => { if (e.key === 'Enter') { e.preventDefault(); if (q.trim()) add(left[0]); } }} />
	<ul class="m-0 p-0 list-none vstack gap-1 found">
		{#each left as t (t.id)}
			<li class="flex items-center gap-2 small"><button type="button" class="btn btn-xs" aria-label={tr("Add {0}", [t.name || t.email])} onclick={() => add(t)}><Icon name="plus" size={12} />{tr("Add")}</button><span class="min-w-0 truncate">{t.name} <span class="muted">{t.email}</span></span></li>
		{:else}<li class="small muted">{q.trim() ? tr("No teacher matches.") : tr("Every teacher is chosen.")}</li>{/each}
	</ul>
	{#if total > found.length}<p class="m-0 text-xs muted">{tr("{0} of {1} shown: type to find the others.", [found.length, total])}</p>{/if}
</div>

<style>
	.found { max-height: 14rem; overflow-y: auto; }
</style>
