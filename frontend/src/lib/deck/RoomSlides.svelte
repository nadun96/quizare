<script lang="ts">
	import { tr } from '$lib/i18n/i18n.svelte';
	// A meeting's or tutoring session's slides (D-170): for its teacher, the
	// slide sets to show (their presentations, uploads, students' own), whether
	// students may upload, and handing the controls over; for a student, their
	// own uploads when the teacher allows it.
	import { api, ApiError } from '../api';
	import { ACCEPT } from '../presentation/presentation';
	import { confirmDialog } from '../ui/dialog.svelte';
	import Icon from '../ui/Icon.svelte';
	import { toast } from '../ui/toast.svelte';
	import { roomPath, uploadDeck, type Deck, type RoomKind, type RoomPresentation, type RoomView, type Screen } from './deck.svelte';

	let { kind, roomId, classroomId = '', teacher = false, screen = null, onscreen }: {
		kind: RoomKind;
		roomId: string;
		/** A tutoring session's classroom: its teacher opens the room's slides with it. */
		classroomId?: string;
		teacher?: boolean;
		screen?: Screen | null;
		onscreen?: (s: Screen | null) => void;
	} = $props();
	let v = $state<RoomView | null>(null);
	let missing = $state(false);
	let busy = $state(false);
	let pres = $state<RoomPresentation[] | null>(null);
	let pick = $state('');
	let title = $state('');
	let file = $state<File | null>(null);
	let progress = $state({ done: 0, total: 0, stage: '' });
	let formEl = $state<HTMLFormElement | null>(null);
	const base = $derived(roomPath(kind, roomId));

	async function load() {
		try {
			v = await api.get<RoomView>(base + '/slides');
			missing = false;
		} catch (e) {
			if (e instanceof ApiError && e.status === 404 && teacher && kind === 'tutoring' && classroomId) {
				v = await api.put<RoomView>(base + '/slides', { classroom_id: classroomId }); // the first time here
				return;
			}
			missing = true;
		}
	}
	$effect(() => {
		if (roomId) load();
	});
	$effect(() => {
		if (v?.can_control && pres === null) api.get<{ presentations: RoomPresentation[] }>(base + '/presentations').then((r) => (pres = r.presentations), () => (pres = []));
	});

	async function run(f: () => Promise<unknown>, done?: string) {
		busy = true;
		try {
			await f();
			if (done) toast(done);
			await load();
		} catch (e) {
			toast(e instanceof ApiError ? (Object.values(e.fields ?? {})[0] ?? e.message) : e instanceof Error ? e.message : tr("That didn’t work. Try again."), 'error');
		} finally {
			busy = false;
			progress = { done: 0, total: 0, stage: '' };
		}
	}
	const show = (d: Deck, presenter: '' | 'owner' = '') =>
		run(async () => onscreen?.((await api.put<{ screen: Screen | null }>(base + '/screen', { deck_id: d.id, presenter })).screen), presenter ? tr("{0} has the controls", [d.owner]) : tr("On the screen"));
	const stop = () => run(async () => { await api.del(base + '/screen'); onscreen?.(null); }, tr("Off the screen"));
	const setStudents = (on: boolean) => run(() => api.put(base + '/slides', { student_decks: on }), on ? tr("Students can upload slides") : tr("Students can’t upload slides"));
	const copy = () => pick && run(async () => { await api.post(base + '/decks/from-presentation', { presentation_id: pick }); pick = ''; }, tr("Added"));
	async function remove(d: Deck) {
		if (await confirmDialog({ title: tr("Delete “{0}”?", [d.title]), body: tr("Its slides go from this room."), confirm: tr("Delete"), danger: true }))
			run(() => api.del('/api/decks/' + d.id), tr("Deleted"));
	}
	function send(e: SubmitEvent) {
		e.preventDefault();
		const f = file;
		if (!f) return;
		run(async () => {
			await uploadDeck(kind, roomId, f, title.trim(), (done, total, stage) => (progress = { done, total, stage }));
			file = null;
			title = '';
			formEl?.reset();
		}, tr("Uploaded"));
	}
	const onScreen = (d: Deck) => screen?.deck_id === d.id;
</script>

{#if missing}
	<p class="small muted m-0">{tr("Your teacher hasn’t shown any slides here yet.")}</p>
{:else if v}
	<div class="vstack gap-3">
		{#if v.can_control}
			<label class="flex items-center gap-2 small"><input type="checkbox" class="toggle toggle-sm" checked={v.student_decks} disabled={busy} onchange={(e) => setStudents(e.currentTarget.checked)} />{tr("Students can upload their own slides")}</label>
			{#if pres && pres.length}
				<div class="flex flex-wrap items-end gap-2">
					<label class="vstack gap-1 small grow">{tr("One of your presentations")}
						<select class="select select-sm w-full" bind:value={pick}><option value="">{tr("Choose…")}</option>{#each pres as p (p.id)}<option value={p.id}>{p.title} · {p.topic} ({p.slides})</option>{/each}</select>
					</label>
					<button class="btn btn-sm" disabled={!pick || busy} onclick={copy}>{tr("Add")}</button>
				</div>
			{/if}
		{:else if !v.can_upload}
			<p class="small muted m-0">{tr("Your teacher shows slides here. When they ask for yours, you can upload them here.")}</p>
		{/if}

		{#if v.can_upload}
			<form class="vstack gap-2" onsubmit={send} bind:this={formEl}>
				<div class="flex flex-wrap items-end gap-2">
					<label class="vstack gap-1 small grow">{tr("Title")}<input class="input input-sm w-full" bind:value={title} maxlength="200" placeholder={tr("From the file’s name")} /></label>
					<input class="file-input file-input-sm" type="file" accept={ACCEPT} aria-label={tr("A PDF or PowerPoint file")} onchange={(e) => (file = e.currentTarget.files?.[0] ?? null)} />
					<button class="btn btn-primary btn-sm" disabled={!file || busy}><Icon name="upload" size={15} />{tr("Upload")}</button>
				</div>
				<p class="m-0 text-xs muted">{v.can_convert ? tr("PDF or PowerPoint, up to 100 slides.") : tr("A PDF, up to 100 slides: save PowerPoint as PDF first.")}</p>
				{#if busy && progress.stage}
					<div class="small">{tr(progress.stage)}{#if progress.total} {progress.done} / {progress.total}{/if}</div>
					{#if progress.total}<progress class="progress progress-primary w-full" value={progress.done} max={progress.total}></progress>{/if}
				{/if}
			</form>
		{/if}

		{#if v.decks.length}
			<ul class="m-0 p-0 list-none vstack gap-2" aria-label={tr("Slides in this room")}>
				{#each v.decks as d (d.id)}
					<li class="rounded-box border border-base-300 p-2 vstack gap-1" class:on={onScreen(d)}>
						<div class="flex items-center gap-2">
							<strong class="grow min-w-0 truncate">{d.title}</strong>
							{#if onScreen(d)}<span class="badge badge-primary badge-sm">{tr("on screen")}</span>{/if}
						</div>
						<span class="text-xs muted">{d.slides} {d.slides === 1 ? tr("slide") : tr("slides")}{#if !d.mine && d.owner} · {d.owner}{/if}{#if !d.ready} · <span class="text-warning">{tr("uploading")}</span>{/if}</span>
						<div class="flex flex-wrap gap-1">
							{#if v.can_control && d.ready}
								{#if onScreen(d)}
									<button class="btn btn-xs" disabled={busy} onclick={stop}>{tr("Stop presenting")}</button>
								{:else}
									<button class="btn btn-xs btn-primary" disabled={busy} onclick={() => show(d)}>{tr("Show")}</button>
									{#if !d.mine && d.owner_id}<button class="btn btn-xs" disabled={busy} onclick={() => show(d, 'owner')} title={tr("They turn the slides on their own device")}>{tr("Let {0} present", [d.owner])}</button>{/if}
								{/if}
							{/if}
							{#if v.can_control || (d.mine && !onScreen(d))}<button class="btn btn-ghost btn-xs" disabled={busy} onclick={() => remove(d)} aria-label={tr("Delete {0}", [d.title])}><Icon name="trash" size={13} /></button>{/if}
						</div>
					</li>
				{/each}
			</ul>
		{:else if v.can_control}
			<p class="small muted m-0">{tr("Add one of your presentations or upload a PDF or PowerPoint file to show it here.")}</p>
		{/if}
	</div>
{:else}
	<p class="small muted m-0">{tr("Loading…")}</p>
{/if}

<style>
	li.on { border-color: var(--color-primary); }
</style>
