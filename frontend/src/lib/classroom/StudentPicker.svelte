<script lang="ts">
	// Finds students to put in a group (D-164, D-191), in a class of any size:
	// type part of a name or ID and press Enter, again and again, or paste a
	// list. Who is chosen stays in view above the search, whatever it shows.
	import { tr } from '$lib/i18n/i18n.svelte';
	import Icon from '$lib/ui/Icon.svelte';
	import { findStudents, pastedStudents, type GroupPerson } from './groups';

	let {
		students,
		groupsOf,
		name,
		busy = false,
		onadd,
		oncancel
	}: {
		/** Everyone who isn't in the group yet. */
		students: GroupPerson[];
		/** The groups each student is in, by user id. */
		groupsOf: Map<string, string[]>;
		name: string;
		busy?: boolean;
		onadd: (enrolments: string[]) => void;
		oncancel: () => void;
	} = $props();

	const SHOWN = 50;
	const id = $props.id();
	let q = $state('');
	let picked = $state<string[]>([]); // enrolments, in the order chosen
	let at = $state(0);
	let missing = $state<string[]>([]);
	let input = $state<HTMLInputElement>();
	let listEl = $state<HTMLUListElement>();

	const free = (s: GroupPerson) => !groupsOf.get(s.user_id)?.length;
	const anyFree = $derived(students.some(free));
	let wantFree = $state(true);
	const onlyFree = $derived(wantFree && anyFree);
	const found = $derived(findStudents(students, q));
	const list = $derived(onlyFree ? found.filter(free) : found);
	const hidden = $derived(found.length - list.length);
	const shown = $derived(list.slice(0, SHOWN));
	const chosen = $derived(picked.map((e) => students.find((s) => s.enrolment_id === e)).filter((s): s is GroupPerson => !!s));
	const all = $derived(list.length > 0 && list.every((s) => picked.includes(s.enrolment_id!)));

	$effect.pre(() => {
		void q;
		void onlyFree;
		at = 0;
	});

	function toggle(s: GroupPerson) {
		const e = s.enrolment_id!;
		picked = picked.includes(e) ? picked.filter((x) => x !== e) : [...picked, e];
	}
	function tickAll() {
		const es = list.map((s) => s.enrolment_id!);
		picked = all ? picked.filter((e) => !es.includes(e)) : [...picked, ...es.filter((e) => !picked.includes(e))];
	}
	function move(to: number) {
		at = Math.max(0, Math.min(shown.length - 1, to));
		queueMicrotask(() => listEl?.children[at]?.scrollIntoView?.({ block: 'nearest' }));
	}
	function key(e: KeyboardEvent) {
		if (e.isComposing) return;
		if (e.key === 'ArrowDown') move(at + 1);
		else if (e.key === 'ArrowUp') move(at - 1);
		else if (e.key === 'Enter') {
			if (q.trim() && shown[at]) {
				// Enter only adds; a chosen student is taken off with the mouse or the chip.
				if (!picked.includes(shown[at].enrolment_id!)) toggle(shown[at]);
				q = '';
			} else if (!q.trim() && chosen.length && !busy) add();
		} else if (e.key === 'Backspace' && !q && picked.length) picked = picked.slice(0, -1);
		else if (e.key === 'Escape' && q) q = '';
		else if (e.key === 'Escape') oncancel();
		else return;
		e.preventDefault();
	}
	function paste(e: ClipboardEvent) {
		const text = e.clipboardData?.getData('text') ?? '';
		if (!/[\n\t,;]/.test(text.trim())) return; // one name: an ordinary search
		e.preventDefault();
		const r = pastedStudents(students, text);
		picked = [...picked, ...r.found.map((s) => s.enrolment_id!).filter((x) => !picked.includes(x))];
		missing = r.missing;
		q = '';
	}
	const add = () => onadd(chosen.map((s) => s.enrolment_id!));
</script>

<div class="vstack gap-2 rounded-box border border-base-300 p-2" role="group" aria-label={tr("Add students to {0}", [name])}>
	{#if chosen.length}
		<ul class="chips" aria-label={tr("Chosen")}>
			{#each chosen as s (s.enrolment_id)}
				<li class="chip small"><span class="truncate">{s.name}</span><button type="button" aria-label={tr("Take off {0}", [s.name])} onclick={() => { toggle(s); input?.focus(); }}><Icon name="x" size={12} /></button></li>
			{/each}
		</ul>
	{/if}
	<label class="input input-sm w-full">
		<Icon name="search" size={14} />
		<!-- svelte-ignore a11y_autofocus -->
		<input type="search" bind:this={input} bind:value={q} autofocus autocomplete="off" enterkeyhint="done" onkeydown={key} onpaste={paste} role="combobox" aria-expanded="true" aria-autocomplete="list" aria-controls="{id}-list" aria-activedescendant={q.trim() && shown[at] ? `${id}-${at}` : undefined} placeholder={tr("Search by name or ID")} aria-label={tr("Find students to add to {0}", [name])} />
	</label>
	<p class="m-0 text-xs muted">{tr("Enter chooses the first match. You can also paste a list of names or IDs.")}</p>
	{#if missing.length}
		<p class="m-0 small text-warning" role="status">{tr("Not found, or more than one match: {0}", [missing.join(', ')])} <button type="button" class="link" onclick={() => (missing = [])}>{tr("OK")}</button></p>
	{/if}
	<div class="flex flex-wrap items-center gap-2 small">
		{#if anyFree}<label class="flex items-center gap-1"><input type="checkbox" class="checkbox checkbox-xs" bind:checked={wantFree} />{tr("Only those in no group")}</label>{/if}
		<span class="grow"></span>
		{#if list.length > 1}<button type="button" class="btn btn-ghost btn-xs" onclick={tickAll}>{all ? tr("Clear these") : tr("Tick all {0}", [list.length])}</button>{/if}
	</div>
	<ul class="pick" id="{id}-list" role="listbox" aria-multiselectable="true" aria-label={tr("Students")} bind:this={listEl}>
		{#each shown as s, i (s.user_id)}
			{@const on = picked.includes(s.enrolment_id!)}
			<!-- The search box has the keyboard: arrows move, Enter chooses. -->
			<!-- svelte-ignore a11y_click_events_have_key_events -->
			<li id="{id}-{i}" role="option" aria-selected={on} class="small" class:at={!!q.trim() && i === at} onmousedown={(e) => e.preventDefault()} onclick={() => { toggle(s); input?.select(); }}>
				<input type="checkbox" class="checkbox checkbox-xs" checked={on} tabindex="-1" aria-hidden="true" />
				<span class="min-w-0 grow break-words">{s.name}{#if s.student_number && s.student_number !== s.name}<span class="muted">{" · "}{s.student_number}</span>{/if}</span>
				{#if !free(s)}<span class="text-xs muted truncate max-w-32">{tr("in {0}", [groupsOf.get(s.user_id)!.join(', ')])}</span>{/if}
			</li>
		{/each}
	</ul>
	{#if list.length > SHOWN}<p class="m-0 text-xs muted">{tr("{0} more. Type to narrow it down.", [list.length - SHOWN])}</p>{/if}
	{#if !list.length && !hidden}<p class="m-0 small muted" role="status">{tr("Nobody matches.")}</p>{/if}
	{#if hidden && q.trim()}<p class="m-0 small muted" role="status">{hidden === 1 ? tr("1 match is already in a group.") : tr("{0} matches are already in a group.", [hidden])} <button type="button" class="link" onclick={() => { wantFree = false; input?.focus(); }}>{tr("Show")}</button></p>{/if}
	<div class="flex gap-2">
		<button type="button" class="btn btn-primary btn-sm" disabled={busy || !chosen.length} onclick={add}>{chosen.length ? tr("Add {0}", [chosen.length]) : tr("Add")}</button>
		<button type="button" class="btn btn-ghost btn-sm" onclick={oncancel}>{tr("Cancel")}</button>
	</div>
</div>

<style>
	.chips { list-style: none; margin: 0; padding: 0; display: flex; flex-wrap: wrap; gap: 0.35rem; max-height: 8rem; overflow-y: auto; }
	.chip { display: inline-flex; align-items: center; gap: 0.25rem; max-width: 100%; padding: 0.15rem 0.25rem 0.15rem 0.6rem; border-radius: 999px; background: color-mix(in oklab, var(--color-primary) 16%, var(--color-base-100)); }
	.chip button { display: grid; place-items: center; width: 1.5rem; height: 1.5rem; border-radius: 999px; cursor: pointer; }
	.chip button:hover { background: color-mix(in oklab, var(--color-base-content) 12%, transparent); }
	.pick { list-style: none; margin: 0; padding: 0; max-height: 16rem; overflow-y: auto; }
	.pick li { display: flex; align-items: center; gap: 0.5rem; min-height: 2.25rem; padding: 0.25rem 0.4rem; border-radius: var(--radius-field); cursor: pointer; }
	.pick li:hover { background: var(--color-base-200); }
	.pick li.at { background: color-mix(in oklab, var(--color-primary) 14%, var(--color-base-100)); }
	.pick .checkbox { pointer-events: none; }
</style>
