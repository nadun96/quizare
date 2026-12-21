<script lang="ts">
	import { localeTag, tr } from '$lib/i18n/i18n.svelte';
	// Presentations on the server (D-202): slides take the most space, so the
	// admin sees them largest first and deletes the ones no longer needed.
	// Marks, notes and viewing records stay; what's on a screen is left alone.
	import { onMount } from 'svelte';
	import { api, ApiError } from '../api';
	import { fmtBytes } from '../staff';
	import { confirmDialog } from '../ui/dialog.svelte';
	import EmptyState from '../ui/EmptyState.svelte';
	import Icon from '../ui/Icon.svelte';
	import { toast } from '../ui/toast.svelte';

	type SlideSet = { kind: string; id: string; title: string; in: string; course: string; teacher: string; slides: number; bytes: number; at: string; live: boolean };
	type Page = { presentations: SlideSet[]; total: number; bytes: number; page: number; size: number };

	let { ondeleted }: { ondeleted?: () => void } = $props();

	const KINDS: Record<string, string> = { lecture: 'Topic presentation', group: 'Group presentation', poll: 'Poll presentation', meeting: 'Meeting slides', tutoring: 'Tutoring slides' };
	const SIZE = 25;
	let d = $state<Page | null>(null);
	let kind = $state('');
	let q = $state('');
	let sort = $state('bytes');
	let page = $state(1);
	let picked = $state(new Set<string>());
	let busy = $state(false);
	let error = $state('');
	let asked = 0;

	async function load() {
		const mine = ++asked;
		const dir = sort === 'bytes' ? 'desc' : 'asc';
		try {
			const r = await api.get<Page>(`/api/admin/storage/presentations?${new URLSearchParams({ kind, q, sort, dir, page: String(page), size: String(SIZE) })}`);
			if (mine !== asked) return; // a later search has gone out
			d = r;
			error = '';
			picked = new Set([...picked].filter((id) => r.presentations.some((x) => x.id === id && !x.live)));
		} catch (err) {
			if (mine === asked) error = err instanceof ApiError ? err.message : tr("Could not load the presentations");
		}
	}
	onMount(load);
	let timer: ReturnType<typeof setTimeout> | undefined;
	function again(wait = 0) {
		page = 1;
		clearTimeout(timer);
		timer = setTimeout(load, wait);
	}
	const open = $derived((d?.presentations ?? []).filter((x) => !x.live));
	const chosen = $derived(open.filter((x) => picked.has(x.id)));
	const space = $derived(chosen.reduce((n, x) => n + x.bytes, 0));
	const all = $derived(open.length > 0 && chosen.length === open.length);
	const pages = $derived(d ? Math.max(1, Math.ceil(d.total / SIZE)) : 1);
	function toggle(id: string, on: boolean) {
		const s = new Set(picked);
		if (on) s.add(id);
		else s.delete(id);
		picked = s;
	}

	async function remove(list: SlideSet[]) {
		if (!list.length) return;
		const ok = await confirmDialog({
			title: list.length === 1 ? tr("Delete the slides of “{0}”?", [list[0].title]) : tr("Delete the slides of {0} presentations?", [list.length]),
			body: tr("This frees about {0} and can't be undone. Marks, presenter notes and viewing records stay, and the teacher or group can upload the file again. Slides in meetings and tutoring go completely.", [fmtBytes(list.reduce((n, x) => n + x.bytes, 0))]),
			confirm: tr("Delete"),
			danger: true
		});
		if (!ok) return;
		busy = true;
		try {
			const r = await api.post<{ items: number; bytes: number; skipped: number }>('/api/admin/storage/presentations/delete', { ids: list.map((x) => x.id) });
			toast(r.skipped ? tr("Deleted {0}, freeing {1}. {2} on a screen now were left.", [r.items, fmtBytes(r.bytes), r.skipped]) : tr("Deleted {0}, freeing {1}", [r.items, fmtBytes(r.bytes)]));
			picked = new Set();
			if (page > 1 && list.length >= (d?.presentations.length ?? 0)) page--;
			await load();
			ondeleted?.();
		} catch (err) {
			toast(err instanceof ApiError ? err.message : tr("Could not delete"), 'error');
		} finally {
			busy = false;
		}
	}
</script>

<section class="card card-border bg-base-100 shadow-sm p-4 sm:p-6 vstack" aria-labelledby="slides-h">
	<h2 id="slides-h" class="m-0 text-base">{tr("Presentations")}</h2>
	<p class="small muted m-0">{tr("Every presentation with slides on the server, largest first. Deleting one frees its space for new uploads; the database file itself doesn't get smaller.")}</p>
	<div class="flex flex-wrap items-end gap-2">
		<div class="grow min-w-48"><label for="sl-q">{tr("Search")}</label><input id="sl-q" class="input input-sm w-full" type="search" bind:value={q} oninput={() => again(250)} placeholder={tr("Title, course or teacher")} /></div>
		<div><label for="sl-kind">{tr("Kind")}</label>
			<select id="sl-kind" class="select select-sm" bind:value={kind} onchange={() => again()}>
				<option value="">{tr("All kinds")}</option>
				{#each Object.entries(KINDS) as [k, l] (k)}<option value={k}>{tr(l)}</option>{/each}
			</select></div>
		<div><label for="sl-sort">{tr("Sort by")}</label>
			<select id="sl-sort" class="select select-sm" bind:value={sort} onchange={() => again()}>
				<option value="bytes">{tr("Largest first")}</option><option value="at">{tr("Oldest first")}</option><option value="title">{tr("Title")}</option><option value="course">{tr("Course")}</option><option value="teacher">{tr("Teacher")}</option>
			</select></div>
	</div>
	{#if error}<p class="alert alert-soft alert-error m-0" role="alert">{error}</p>{/if}
	{#if d}
		{#if !d.presentations.length}
			<EmptyState icon="book" title={q || kind ? tr("Nothing matches") : tr("No presentations on the server")} />
		{:else}
			<div class="flex flex-wrap items-center gap-3">
				<label class="m-0 flex items-center gap-2 font-normal small"><input type="checkbox" class="checkbox checkbox-sm" checked={all} disabled={!open.length} onchange={(e) => (picked = new Set(e.currentTarget.checked ? open.map((x) => x.id) : []))} />{tr("All on this page")}</label>
				<span class="small muted grow" aria-live="polite">{chosen.length ? tr("{0} chosen, {1}", [chosen.length, fmtBytes(space)]) : tr("{0} altogether, {1}", [d.total, fmtBytes(d.bytes)])}</span>
				<button class="btn btn-sm btn-error btn-outline" disabled={busy || !chosen.length} onclick={() => remove(chosen)}><Icon name="trash" size={14} />{tr("Delete chosen…")}</button>
			</div>
			<ul class="list-none m-0 p-0 divide-y divide-base-300">
				{#each d.presentations as x (x.id)}
					<li class="flex items-center gap-3 py-2">
						<input type="checkbox" class="checkbox checkbox-sm" checked={picked.has(x.id)} disabled={x.live} onchange={(e) => toggle(x.id, e.currentTarget.checked)} aria-label={tr("Select {0}", [x.title])} />
						<div class="grow min-w-0">
							<p class="m-0 break-words"><strong>{x.title}</strong> <span class="badge badge-soft badge-sm">{tr(KINDS[x.kind] ?? x.kind)}</span>{#if x.live}{' '}<span class="badge badge-error badge-sm">{tr("On screen now")}</span>{/if}</p>
							<p class="m-0 small muted break-words">{[x.in, x.course, x.teacher].filter(Boolean).join(' · ')}{x.in || x.course || x.teacher ? ' · ' : ''}{x.slides === 1 ? tr("1 slide") : tr("{0} slides", [x.slides])} · {new Date(x.at).toLocaleDateString(localeTag())}</p>
						</div>
						<span class="tabular whitespace-nowrap">{fmtBytes(x.bytes)}</span>
						<button class="btn btn-ghost btn-sm" disabled={busy || x.live} onclick={() => remove([x])} aria-label={tr("Delete the slides of {0}", [x.title])} title={x.live ? tr("On a screen now; delete it afterwards") : tr("Delete the slides")}><Icon name="trash" size={15} /></button>
					</li>
				{/each}
			</ul>
			{#if pages > 1}
				<div class="flex items-center justify-center gap-3 small">
					<button class="btn btn-sm" disabled={page <= 1} onclick={() => { page--; load(); }}>{tr("Previous")}</button>
					<span class="tabular">{tr("Page {0} of {1}", [page, pages])}</span>
					<button class="btn btn-sm" disabled={page >= pages} onclick={() => { page++; load(); }}>{tr("Next")}</button>
				</div>
			{/if}
		{/if}
	{:else if !error}
		<p class="muted m-0">{tr("Loading…")}</p>
	{/if}
</section>
