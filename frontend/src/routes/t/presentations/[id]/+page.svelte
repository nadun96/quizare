<script lang="ts">
	import LecturePolls from '$lib/lecture/LecturePolls.svelte';
	import { tr } from '$lib/i18n/i18n.svelte';
	// A presentation's page for its teacher (D-76): its slides and file, its
	// settings, and who saw which slides for how long.
	import { goto } from '$app/navigation';
	import { page as appPage } from '$app/state';
	import { api, ApiError } from '$lib/api';
	import { requireRole } from '$lib/guard.svelte';
	import { fmtBytes } from '$lib/staff';
	import { driveStatus, pickFiles } from '$lib/drive';
	import NoteField from '$lib/presentation/NoteField.svelte';
	import PresentationAnalysis from '$lib/presentation/Analysis.svelte';
	import { ACCEPT, countPages, deckToPdf, drivePdf, fileKind, MAX_PDF_BYTES, slideAlt, uploadPdf, type Note, type Presentation, type Slide } from '$lib/presentation/presentation';
	import { duration, fromLocalInput, toLocalInput } from '$lib/tutorial/tutorial';
	import { confirmDialog } from '$lib/ui/dialog.svelte';
	import Icon from '$lib/ui/Icon.svelte';
	import IconBtn from '$lib/ui/IconBtn.svelte';
	import OptionGroup from '$lib/ui/OptionGroup.svelte';
	import Skeleton from '$lib/ui/Skeleton.svelte';
	import { toast } from '$lib/ui/toast.svelte';
	import { count } from '$lib/words';

	type Student = { user_id: string; viewer_id?: string; name: string; student_number?: string; started: boolean; seen: number; seconds: number; live_seconds: number; current: number; finished: boolean };
	type SlideViews = { n: number; text: string; viewers: number; median_seconds: number; total_seconds: number; live_viewers: number; live_median_seconds: number };
	type Report = { slides: SlideViews[]; students: Student[] };
	type Detail = { viewer_id: string; name: string; slides: { n: number; seconds: number; live_seconds: number; first_at?: string }[] };

	const ready = requireRole('teacher');
	const id = $derived(appPage.params.id ?? '');
	let p = $state<Presentation | null>(null);
	let slides = $state<Slide[]>([]);
	let tab = $state<'slides' | 'activities' | 'settings' | 'students' | 'analysis'>('slides');
	let errors = $state<Record<string, string>>({});

	let notes = $state<Record<number, string>>({});
	const leftNotes = $derived(Object.keys(notes).map(Number).filter((n) => n > slides.length && notes[n]));
	let liveNow = $state(false);
	async function load() {
		p = await api.get<Presentation>('/api/teacher/presentations/' + id);
		liveNow = await api.get(`/api/teacher/presentations/${id}/live`).then(() => true, () => false);
		slides = (await api.get<{ slides: Slide[] }>(`/api/teacher/presentations/${id}/slides`)).slides;
		notes = Object.fromEntries((await api.get<{ notes: Note[] }>(`/api/teacher/presentations/${id}/notes`)).notes.map((x) => [x.n, x.text]));
	}
	$effect(() => {
		if (ready() && id) load();
	});
	function fail(e: unknown, what: string) {
		if (e instanceof ApiError) {
			errors = e.fields;
			toast(Object.keys(e.fields).length ? Object.values(e.fields)[0] : e.message, 'error');
		} else toast(e instanceof Error ? e.message : what, 'error');
	}

	// ---- the file ----
	// A PDF is turned into slides here; PowerPoint and Google Slides go
	// through the teacher's Google Drive first (D-78).
	let uploading = $state<{ done: number; total: number } | null>(null);
	let converting = $state(false);
	let drive = $state(false);
	$effect(() => {
		driveStatus().then((s) => (drive = s.connected && !s.reconnect), () => {});
	});
	async function choose(e: Event) {
		const input = e.currentTarget as HTMLInputElement;
		const file = input.files?.[0];
		input.value = '';
		if (!file) return;
		const kind = fileKind(file.name);
		if (!kind) return toast(tr("Choose a PDF, or a PowerPoint (.pptx, .ppt), OpenDocument or Keynote file"), 'error');
		if (kind === 'deck' && !drive) return toast(tr("PowerPoint files go through Google Drive: connect it in Settings, or save the file as a PDF and upload that"), 'error');
		await convert(() => (kind === 'deck' ? deckToPdf(file) : Promise.resolve(file)));
	}
	async function fromDrive() {
		try {
			const [f] = await pickFiles({ kind: 'slides', title: 'Choose a presentation' });
			if (f) await convert(() => drivePdf(f.id, f.name));
		} catch (e) {
			fail(e, 'Google Drive didn’t answer');
		}
	}
	async function convert(get: () => Promise<File>) {
		let file: File;
		converting = true;
		try {
			file = await get();
		} catch (e) {
			return fail(e, 'Google Drive couldn’t convert it');
		} finally {
			converting = false;
		}
		await use(file);
	}
	async function use(file: File) {
		if (!p) return;
		if (file.size > MAX_PDF_BYTES) return toast(tr("A PDF of at most 50 MB, please"), 'error');
		try {
			if (p.slide_count) {
				const n = await countPages(file);
				const body = n === p.slide_count
					? 'Students see the new slides once the upload finishes. Their viewing records stay.'
					: `The new file has ${count(n, 'slide')}; this one has ${p.slide_count}. Viewing records stay with their slide numbers, so they may no longer match the same content.`;
				if (!(await confirmDialog({ title: tr("Replace “{0}”?", [p.file_name]), body, confirm: tr("Replace") }))) return;
			}
			uploading = { done: 0, total: 0 };
			p = await uploadPdf(id, file, (done, total) => (uploading = { done, total }));
			await load();
			toast(tr("{0} ready", [count(p.slide_count, 'slide')]));
		} catch (err) {
			fail(err, 'Could not read that PDF');
		} finally {
			uploading = null;
		}
	}

	async function clearNote(n: number) {
		try {
			await api.put(`/api/teacher/presentations/${id}/notes/${n}`, { text: '' });
			delete notes[n];
		} catch (e) {
			fail(e, 'Could not clear it');
		}
	}

	// ---- settings ----
	let form = $state<{ title: string; description: string; allow_jump: boolean; allow_download: boolean; opens: string; due: string } | null>(null);
	$effect(() => {
		if (p && !form) form = { title: p.title, description: p.description, allow_jump: p.allow_jump, allow_download: p.allow_download, opens: toLocalInput(p.opens_at), due: toLocalInput(p.due_at) };
	});
	async function saveSettings(e: SubmitEvent) {
		e.preventDefault();
		if (!form) return;
		errors = {};
		try {
			p = await api.put<Presentation>('/api/teacher/presentations/' + id, {
				title: form.title, description: form.description, allow_jump: form.allow_jump, allow_download: form.allow_download,
				clear_dates: true, opens_at: fromLocalInput(form.opens), due_at: fromLocalInput(form.due)
			});
			toast(tr("Settings saved"));
		} catch (err) {
			fail(err, 'Could not save');
		}
	}
	async function setStatus(status: 'draft' | 'published') {
		try {
			p = await api.post<Presentation>(`/api/teacher/presentations/${id}/status`, { status });
			toast(status === 'published' ? tr("Published: the classroom’s students can open it") : tr("Back to a draft: students can’t open it"));
		} catch (e) {
			fail(e, 'Could not change it');
		}
	}
	async function remove() {
		if (!p) return;
		if (!(await confirmDialog({ title: tr("Delete this presentation?"), body: tr("Its file, slides and the record of who saw them are deleted."), confirm: tr("Delete"), danger: true }))) return;
		await api.del('/api/teacher/presentations/' + id);
		goto('/t/topics/' + p.topic_id);
	}

	// ---- students ----
	let report = $state<Report | null>(null);
	let detail = $state<Detail | null>(null);
	$effect(() => {
		if (tab === 'students' && ready()) api.get<Report>(`/api/teacher/presentations/${id}/report`).then((r) => (report = r));
	});
	async function openDetail(s: Student) {
		if (s.viewer_id) detail = await api.get<Detail>(`/api/teacher/presentations/${id}/viewers/${s.viewer_id}`);
	}
	const progress = (s: Student) => (s.finished ? 'Seen to the end' : s.started ? `Slide ${s.current} of ${p?.slide_count}` : 'Not started');
	const thumb = (n: number) => `/api/teacher/presentations/${id}/slides/${n}?v=${p?.version}`;
</script>

<svelte:head><title>{p?.title ?? tr("Presentation")}</title></svelte:head>

<div class="page-container vstack">
	{#if !p}
		<Skeleton lines={6} />
	{:else}
		<p class="small m-0"><a href={'/t/topics/' + p.topic_id}>{tr("← Back to the topic")}</a></p>
		<div class="flex flex-wrap items-center gap-3">
			<h1 class="m-0">{p.title}</h1>
			<span class="badge badge-soft" class:ok={p.status === 'published'}>{p.status === 'published' ? tr("Published") : tr("Draft")}</span>
			<span class="spacer"></span>
			{#if p.slide_count}<a class="btn" class:btn-error={liveNow} href={`/t/presentations/${id}/present`}><Icon name="play" size={16} />{liveNow ? tr("Live now: back to presenting") : tr("Present live")}</a>{/if}
			{#if p.status === 'published'}<button class="btn" onclick={() => setStatus('draft')}>{tr("Unpublish")}</button>
			{:else}<button class="btn btn-primary" disabled={!p.slide_count} onclick={() => setStatus('published')}><Icon name="check" size={16} />{tr("Publish to the class")}</button>{/if}
		</div>
		<div class="tabs tabs-border" role="tablist">
			{#each [['slides', p.slide_count ? `Slides (${p.slide_count})` : 'Slides'], ['activities', 'Polls and whiteboards'], ['settings', 'Settings'], ['students', 'Students'], ['analysis', 'Against marks']] as [k, l] (k)}
				<button class="tab" role="tab" aria-selected={tab === k} class:tab-active={tab === k} onclick={() => (tab = k as typeof tab)}>{l}</button>
			{/each}
		</div>

		{#if tab === 'slides'}
			<div class="card card-border bg-base-100 shadow-sm p-4 sm:p-6 vstack gap-3">
				{#if converting}
					<p class="m-0 font-semibold"><span class="loading loading-spinner loading-xs"></span> {tr("Converting it in your Google Drive…")}</p>
					<p class="small muted m-0">{tr("Google turns it into a PDF; the copy made in your Drive is deleted afterwards.")}</p>
				{:else if uploading}
					<p class="m-0 font-semibold">{uploading.total ? tr("Preparing slide {0} of {1}…", [Math.min(uploading.done + 1, uploading.total), uploading.total]) : tr("Reading the PDF…")}</p>
					<progress class="progress progress-primary w-full" value={uploading.done} max={uploading.total || 1} aria-label={tr("Upload progress")}></progress>
					<p class="small muted m-0">{tr("Keep this page open until it finishes. Students keep the current slides until then.")}</p>
				{:else}
					<div class="flex flex-wrap items-center gap-3">
						{#if p.slide_count}
							<span class="flex-1 min-w-0"><Icon name="book" size={16} /> <strong>{p.file_name}</strong> <span class="small muted">· {count(p.slide_count, 'slide')} · {fmtBytes(p.file_bytes)}</span></span>
							<a class="btn btn-sm btn-ghost" href={`/api/teacher/presentations/${id}/pdf`} download><Icon name="download" size={14} />{tr("PDF")}</a>
						{:else}
							<span class="flex-1">{#if p.version}<strong>{tr("An administrator deleted these slides to free space.")}</strong> {tr("Your notes and the viewing records are still here.")}{' '}{/if}{tr("Upload a PDF{0}. Each page becomes a slide.", [drive ? tr(" or PowerPoint file, or choose one in Google Drive") : ''])}</span>
						{/if}
						<label class="btn btn-sm" class:btn-primary={!p.slide_count}><Icon name="upload" size={14} />{p.slide_count ? tr("Replace") : tr("Upload")}
							<input class="sr-only" type="file" accept={drive ? ACCEPT : '.pdf,application/pdf'} onchange={choose} aria-label={tr("Choose a presentation file")} /></label>
						{#if drive}<button class="btn btn-sm" onclick={fromDrive}><Icon name="cloud" size={14} />{tr("From Drive")}</button>{/if}
					</div>
					<p class="small muted m-0">
						{tr("PDF up to 50 MB and 300 pages; your browser turns the pages into pictures, so big files take a moment.")}
						{#if drive}{tr("PowerPoint, OpenDocument, Keynote and Google Slides are converted in your Google Drive first.")}{:else}{tr("For PowerPoint or Google Slides,")} <a href="/t/settings">{tr("connect Google Drive")}</a>{tr(", or save the file as a PDF.")}{/if}
					</p>
				{/if}
			</div>
			{#if slides.length}
				<p class="small muted m-0"><Icon name="eye-off" size={14} /> {tr("Presenter notes are for you: you see them while presenting, and students never do. They save as you type.")}</p>
				<ol class="thumbs" aria-label={tr("Slides")}>
					{#each slides as s (s.n)}
						<li>
							<img src={thumb(s.n)} alt={slideAlt(s, slides.length)} width={s.width} height={s.height} loading="lazy" />
							<span class="small"><strong>{s.n}</strong>{#if s.text}<span class="muted">{' · '}{s.text.slice(0, 60)}</span>{/if}</span>
							{#key p.version}<NoteField presentationId={id} n={s.n} text={notes[s.n] ?? ''} onsaved={(n, t) => (notes[n] = t)} />{/key}
						</li>
					{/each}
				</ol>
				{#if leftNotes.length}
					<section class="card card-border bg-base-100 p-4 vstack gap-3" aria-labelledby="left-notes">
						<div><h2 id="left-notes" class="m-0 text-base">{tr("Notes without a slide")}</h2>
							<p class="small muted m-0">{tr("The file you uploaded has fewer slides than the one these were written for. Copy what you need to another slide, then clear them.")}</p></div>
						{#each leftNotes as n (n)}
							<div class="flex flex-wrap items-start gap-3"><span class="badge badge-soft">{tr("Slide {0}", [n])}</span><p class="m-0 grow basis-60 small whitespace-pre-wrap break-words">{notes[n]}</p>
								<button class="btn btn-sm" onclick={() => clearNote(n)}>{tr("Clear")}</button></div>
						{/each}
					</section>
				{/if}
			{/if}
		{:else if tab === 'settings' && form}
			<form class="card card-border bg-base-100 shadow-sm p-4 sm:p-6 vstack" onsubmit={saveSettings}>
				<div><label for="pt">{tr("Title")}</label><input id="pt" class="input w-full" class:input-error={errors.title} bind:value={form.title} maxlength="200" required /></div>
				<div><label for="pd">{tr("Description")} <span class="muted">{tr("(shown above the slides)")}</span></label><textarea id="pd" class="textarea w-full" rows="2" bind:value={form.description}></textarea></div>
				<div class="vstack gap-1">
					<span class="font-semibold">{tr("Moving through it")}</span>
					<OptionGroup label={tr("Moving through it")} value={String(form.allow_jump)} onchange={(v) => form && (form.allow_jump = v === 'true')} options={[
						{ v: 'true', label: 'Any slide', icon: 'arrow-up-down', hint: 'Students can go to any slide, for example to look something up again.' },
						{ v: 'false', label: 'In order', icon: 'arrow-right', hint: 'Students see each slide before the next; they can always go back.' }
					]} />
				</div>
				<div class="vstack gap-1">
					<span class="font-semibold">{tr("Downloading the PDF")}</span>
					<OptionGroup label={tr("Downloading the PDF")} value={String(form.allow_download)} onchange={(v) => form && (form.allow_download = v === 'true')} options={[
						{ v: 'false', label: 'Not allowed', icon: 'eye', hint: 'Students see the slides here only.' },
						{ v: 'true', label: 'Allowed', icon: 'download', hint: 'Students can download the PDF, for example to print it.' }
					]} />
				</div>
				<div class="flex flex-wrap gap-4">
					<div><label for="po">{tr("Opens")} <span class="muted">{tr("(optional)")}</span></label><input id="po" class="input" type="datetime-local" bind:value={form.opens} /></div>
					<div><label for="pdue">{tr("See by")} <span class="muted">{tr("(optional)")}</span></label><input id="pdue" class="input" class:input-error={errors.due_at} type="datetime-local" bind:value={form.due} />{#if errors.due_at}<p class="field-error m-0">{errors.due_at}</p>{/if}</div>
				</div>
				<p class="small muted m-0">{tr("Students are told that you see which slides they view and for how long.")}</p>
				<div class="flex flex-wrap gap-2"><button class="btn btn-primary">{tr("Save settings")}</button><span class="spacer"></span><button type="button" class="btn btn-error btn-outline" onclick={remove}>{tr("Delete presentation")}</button></div>
			</form>
		{:else if tab === 'activities'}
			<LecturePolls presentationId={id} />
		{:else if tab === 'analysis'}
			<PresentationAnalysis {id} />
		{:else if tab === 'students'}
			{#if !report}<Skeleton lines={4} />
			{:else}
				<div class="card card-border bg-base-100 shadow-sm p-4 sm:p-6 table-wrap">
					<table class="table">
						<thead><tr><th>{tr("Student")}</th><th>{tr("Progress")}</th><th class="text-right">{tr("Slides seen")}</th><th class="text-right">{tr("Own pace")}</th><th class="text-right">{tr("Live")}</th><th><span class="sr-only">{tr("Actions")}</span></th></tr></thead>
						<tbody>
							{#each report.students as s (s.user_id)}
								<tr>
									<td>{s.name}{#if s.student_number}<span class="small muted">{' · '}{s.student_number}</span>{/if}</td>
									<td><span class="badge badge-soft" class:ok={s.finished}>{progress(s)}</span></td>
									<td class="text-right tabular">{s.started ? tr("{0} of {1}", [s.seen, p.slide_count]) : '—'}</td>
									<td class="text-right tabular">{s.started ? duration(s.seconds) : '—'}</td>
									<td class="text-right tabular">{s.live_seconds ? duration(s.live_seconds) : '—'}</td>
									<td>{#if s.viewer_id}<button class="btn btn-sm" onclick={() => openDetail(s)}>{tr("By slide")}</button>{/if}</td>
								</tr>
							{:else}<tr><td colspan="6" class="muted">{tr("No students in this classroom yet.")}</td></tr>{/each}
						</tbody>
					</table>
				</div>
				{#if detail}
					<div class="card card-border bg-base-100 shadow-sm p-4 sm:p-6 vstack">
						<div class="flex items-center gap-2"><h3 class="m-0">{tr("{0}, slide by slide", [detail.name])}</h3><span class="spacer"></span><IconBtn icon="x" label={tr("Close")} hint={tr("Close the slide times")} onclick={() => (detail = null)} /></div>
						<div class="table-wrap">
							<table class="table table-sm">
								<thead><tr><th>{tr("Slide")}</th><th class="text-right">{tr("Own pace")}</th><th class="text-right">{tr("Live")}</th><th class="text-right">{tr("First seen")}</th></tr></thead>
								<tbody>
									{#each detail.slides as st (st.n)}
										<tr class:muted={!st.first_at}><td>{st.n}</td><td class="text-right tabular">{st.first_at ? duration(st.seconds) : '—'}</td><td class="text-right tabular">{st.live_seconds ? duration(st.live_seconds) : '—'}</td>
											<td class="text-right small tabular">{st.first_at ? new Date(st.first_at).toLocaleString([], { dateStyle: 'medium', timeStyle: 'short' }) : tr("Not seen")}</td></tr>
									{/each}
								</tbody>
							</table>
						</div>
					</div>
				{/if}
				<div class="card card-border bg-base-100 shadow-sm p-4 sm:p-6 table-wrap">
					<table class="table table-sm">
						<caption class="text-left font-semibold pb-2">{tr("Each slide")}</caption>
						<thead><tr><th>{tr("Slide")}</th><th class="text-right">{tr("Students")}</th><th class="text-right">{tr("Median time")}</th><th class="text-right">{tr("Live: students")}</th><th class="text-right">{tr("Live: median")}</th></tr></thead>
						<tbody>
							{#each report.slides as sv (sv.n)}
								<tr><td>{sv.n}{#if sv.text}<span class="small muted">{' · '}{sv.text.slice(0, 60)}</span>{/if}</td><td class="text-right tabular">{sv.viewers}</td><td class="text-right tabular">{sv.viewers ? duration(sv.median_seconds) : '—'}</td><td class="text-right tabular">{sv.live_viewers}</td><td class="text-right tabular">{sv.live_viewers ? duration(sv.live_median_seconds) : '—'}</td></tr>
							{/each}
						</tbody>
					</table>
				</div>
			{/if}
		{/if}
	{/if}
</div>

<style>
	.thumbs { list-style: none; margin: 0; padding: 0; display: grid; grid-template-columns: repeat(auto-fill, minmax(14rem, 1fr)); gap: 1rem; }
	.thumbs li { display: grid; grid-template-columns: minmax(0, 1fr); gap: 0.35rem; min-width: 0; }
	.thumbs img { width: 100%; height: auto; border-radius: 0.5rem; border: 1px solid var(--color-base-300); background: #fff; }
	.thumbs li > span { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
</style>
