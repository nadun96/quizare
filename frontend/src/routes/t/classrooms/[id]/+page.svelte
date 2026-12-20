<script lang="ts">
	import CourseAssessments from '$lib/classroom/CourseAssessments.svelte';
	import CourseBatches from '$lib/org/CourseBatches.svelte';
	import { tr } from '$lib/i18n/i18n.svelte';
	import ClassPool from '$lib/pools/ClassPool.svelte';
	import ClassActivities from '$lib/classroom/ClassActivities.svelte';
	import TeachersPanel from '$lib/classroom/TeachersPanel.svelte';
	import ClassGroups from '$lib/classroom/ClassGroups.svelte';
	import ClassPresentations from '$lib/classpres/ClassPresentations.svelte';
	import ClassIcon from '$lib/classroom/ClassIcon.svelte';
	import IconPicker from '$lib/classroom/IconPicker.svelte';
	import ClassMeetings from '$lib/meet/ClassMeetings.svelte';
	import ClassroomTrends from '$lib/trends/ClassroomTrends.svelte';
	import RowMenu from '$lib/ui/RowMenu.svelte';
	import { confirmDialog, promptDialog } from '$lib/ui/dialog.svelte';
	import { toast } from '$lib/ui/toast.svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { api, ApiError } from '$lib/api';
	import { requireRole } from '$lib/guard.svelte';
	import QrCode from '$lib/QrCode.svelte';
	import SettingsEditor from '$lib/SettingsEditor.svelte';
	import type { Classroom, Module, Overrides } from '$lib/types';
	import { Paged } from '$lib/paged.svelte';
	import { urlState } from '$lib/urlstate';
	import Pager from '$lib/ui/Pager.svelte';
	import ViewToggle from '$lib/ui/ViewToggle.svelte';
	import TopicList from '$lib/TopicList.svelte';
	import ClassroomFiles from '$lib/drive/ClassroomFiles.svelte';

	import StudentsPanel, { type Enrolment } from '$lib/StudentsPanel.svelte';
	import ClassReport from '$lib/grading/ClassReport.svelte';
	import { deleteWithContents } from '$lib/deleting';
	import AttendanceReport from '$lib/grading/AttendanceReport.svelte';
	import Icon from '$lib/ui/Icon.svelte';
	import ClassroomDetails from '$lib/props/ClassroomDetails.svelte';
	import { propsLine, term } from '$lib/props/props';
	const ready = requireRole('teacher');
	const id = $derived(page.params.id ?? '');
	let c = $state<Classroom | null>(null);
	// The classroom itself is its owner's; co-teachers teach it (D-121).
	const owner = $derived(c?.role !== 'coteacher');
	// Modules one page at a time, in the teacher's order; each lists its own topics (PL-FR-02).
	const modules = new Paged<Module>(() => '/api/teacher/classrooms/' + id + '/modules', 'modules', { url: urlState, prefix: 'mod', sort: 'position' });
	let studentCount = $state(0);
	// ?tab=files: back from connecting Google Drive (D-71).
	// ?tab=groups: from the class report (D-158).
	let tab = $state<'content' | 'assessments' | 'pool' | 'students' | 'groups' | 'presentations' | 'meetings' | 'results' | 'trends' | 'teachers' | 'attendance' | 'files' | 'settings' | 'join'>(
		(['files', 'groups', 'presentations', 'meetings', 'results', 'assessments'] as const).find((t) => t === (page.url.searchParams.get('tab') === 'report' ? 'results' : page.url.searchParams.get('tab'))) ?? 'content'
	);
	let newModule = $state('');
	let errors = $state<Record<string, string>>({});
	let notice = $state('');

	async function load() {
		c = await api.get<Classroom>('/api/teacher/classrooms/' + id);
		await modules.load();
		studentCount = (await api.get<{ total: number }>('/api/teacher/classrooms/' + id + '/enrolments?size=1')).total ?? 0;
	}
	$effect(() => {
		if (ready() && id) load().catch((e) => (notice = e.message));
	});

	async function addModule(e: SubmitEvent) {
		e.preventDefault();
		await api.post('/api/teacher/classrooms/' + id + '/modules', { name: newModule });
		newModule = '';
		await modules.load();
		modules.goTo(modules.pages); // the new module is last
	}
	async function rename(kind: 'modules' | 'topics', itemId: string, current: string) {
		const name = await promptDialog({ title: kind === 'modules' ? tr("Rename module") : tr("Rename topic"), label: tr("Name"), value: current, maxlength: 200 });
		if (name && name !== current) {
			await api.patch('/api/teacher/' + kind + '/' + itemId, { name });
			modules.load();
		}
	}
	async function remove(kind: 'modules' | 'topics', itemId: string) {
		try {
			if (await deleteWithContents(kind === 'modules' ? 'module' : 'topic', itemId)) modules.load();
		} catch (e) {
			notice = e instanceof ApiError ? e.message : tr("Delete failed");
		}
	}
	async function setEnrolment(en: Enrolment, status: string) {
		await api.patch('/api/teacher/enrolments/' + en.id, { status });
	}
	async function editNumber(en: Enrolment) {
		const v = await promptDialog({ title: tr("Student ID"), body: tr("For {0}. It is attached to their answers.", [en.student_name]), label: tr("Student ID"), value: en.student_number ?? '', allowEmpty: true, maxlength: 64 });
		if (v === null) return;
		try {
			await api.patch('/api/teacher/enrolments/' + en.id, { student_number: v });
		} catch (e) {
			notice = e instanceof ApiError ? (e.fields.student_number ?? e.message) : '';
		}
	}
	async function saveSettings(o: Overrides) {
		errors = {};
		try {
			c = await api.patch<Classroom>('/api/teacher/classrooms/' + id, { settings: o });
		} catch (e) {
			if (e instanceof ApiError) errors = e.fields;
			throw e;
		}
	}
	async function newCode() {
if (!(await confirmDialog({ title: tr("Generate a new join code?"), body: tr("The old code and QR code stop working straight away."), confirm: tr("New code"), danger: true }))) return;
		await api.post('/api/teacher/classrooms/' + id + '/join-code');
		load();
	}
	async function archive(v: boolean) {
		await api.post('/api/teacher/classrooms/' + id + (v ? '/archive' : '/unarchive'));
		load();
	}
	async function del() {
		try {
			if (await deleteWithContents('classroom', id)) goto('/t');
		} catch (e) {
			notice = e instanceof ApiError ? e.message : tr("Delete failed");
		}
	}
	const joinUrl = $derived(c ? location.origin + '/c/' + c.join_code : '');
</script>

<div class="page-container vstack">
	{#if c}
		<div class="row"><a href="/t">{tr("← Classrooms")}</a></div>
		<div class="row"><ClassIcon id={c.id} icon={c.icon} size={40} /><h1 style="margin:0">{c.name}</h1>{#if c.archived}<span class="badge badge-soft">{tr("archived")}</span>{/if}{#if !owner}<span class="badge badge-soft" title={tr("You co-teach this classroom")}>{tr("Co-teacher · owned by {0}", [c.owner_name])}</span>{/if}<span class="spacer"></span>
			{#if !c.archived}<a class="btn btn-sm" href="/inbox?tab=announcements&classroom={c.id}&new=1"><Icon name="mail" size={16} />{tr("Announce")}</a>{/if}</div>
		{#if propsLine(c.props) || term(c.props) || c.props?.tags?.length}
			{@const t = term(c.props)}
			<p class="m-0 small muted flex flex-wrap items-center gap-x-2 gap-y-1">{propsLine(c.props)}{#if t}<span>{propsLine(c.props) ? '· ' : ''}{t.range} · {tr(t.label)}</span>{/if}{#each c.props.tags as tag (tag)}<span class="badge badge-ghost badge-sm">{tag}</span>{/each}</p>
		{/if}
		{#if notice}<p class="alert alert-soft alert-warning">{notice}</p>{/if}
		<div class="tabs tabs-border tabs-scroll" role="tablist">
			{#each [['content', 'Modules & topics'], ['assessments', 'Assessments'], ['pool', 'Question pool'], ['students', `Students (${studentCount})`], ['groups', 'Groups'], ['presentations', 'Presentations'], ['meetings', 'Meetings'], ['results', 'Results'], ['trends', 'Trends'], ['teachers', 'Teachers'], ['attendance', 'Attendance'], ['files', 'Files'], ...(owner ? [['settings', 'Settings']] : []), ['join', 'Join code']] as [k, l] (k)}
				<button class="tab" role="tab" aria-selected={tab === k} class:tab-active={tab === k} onclick={() => (tab = k as typeof tab)}>{l}</button>
			{/each}
		</div>

		{#if tab === 'content'}
			{#if modules.rows.length}<div class="flex justify-end"><ViewToggle name="topics" usual="list" /></div>{/if}
			{#each modules.rows as m (m.id)}
				<div class="card card-border bg-base-100 shadow-sm p-4 sm:p-6 vstack">
					<div class="row"><h3 style="margin:0">{m.name}</h3><span class="spacer"></span>
						<RowMenu hint={tr("More actions for {0}", [m.name])} actions={[
							{ label: 'Rename', icon: 'pencil', onclick: () => rename('modules', m.id, m.name) },
							{ label: 'Delete module', icon: 'trash', danger: true, onclick: () => remove('modules', m.id) }
						]} /></div>
					<TopicList moduleId={m.id} />
				</div>
			{/each}
			<Pager list={modules} label={tr("Modules")} />
			<form class="card card-border bg-base-100 shadow-sm p-4 sm:p-6 row" onsubmit={addModule}>
				<input class="input w-full" style="flex:1" placeholder={tr("New module (e.g. Term 1)")} bind:value={newModule} required aria-label={tr("New module name")} />
				<button class="btn btn-primary">{tr("Add module")}</button>
			</form>
			<ClassActivities classroomId={id} />
		{:else if tab === 'assessments'}
			<CourseAssessments classroomId={id} />
		{:else if tab === 'pool'}
			<ClassPool classroomId={id} classroomName={c.name} />
		{:else if tab === 'students'}
			<CourseBatches classroomId={id} />
			<StudentsPanel classroomId={id} bind:count={studentCount} oneditnumber={editNumber} onstatus={setEnrolment} canRemove={owner} />
		{:else if tab === 'groups'}
			<ClassGroups classroomId={id} purpose={page.url.searchParams.get('purpose') ?? ''} />
		{:else if tab === 'presentations'}
			<ClassPresentations classroomId={id} />
		{:else if tab === 'meetings'}
			<ClassMeetings classroomId={id} />
		{:else if tab === 'results'}
			<ClassReport classroomId={id} classroomName={c.name} initialScope={page.url.searchParams.get('scope') ?? 'all'} />
		{:else if tab === 'teachers'}
			<TeachersPanel classroomId={id} classroomName={c.name} {owner} />
		{:else if tab === 'trends'}
			<ClassroomTrends classroomId={id} />
		{:else if tab === 'attendance'}
			<AttendanceReport classroomId={id} classroomName={c.name} />
		{:else if tab === 'files'}
			<ClassroomFiles classroomId={id} />
		{:else if tab === 'settings' && owner}
			<IconPicker classroomId={c.id} icon={c.icon} onchange={(icon) => (c = { ...c!, icon })} />
			<ClassroomDetails classroom={c} onsaved={(x) => (c = { ...c!, ...x })} />
			<div class="card card-border bg-base-100 shadow-sm p-4 sm:p-6"><SettingsEditor level="classroom" value={c.settings} effective={c.effective} onsave={saveSettings} {errors} /></div>
			<div class="card card-border bg-base-100 shadow-sm p-4 sm:p-6 row">
				<button class="btn" onclick={() => archive(!c!.archived)}>{tr("{0} classroom", [c.archived ? tr("Unarchive") : tr("Archive")])}</button>
				<button class="btn btn-error btn-outline" onclick={del}>{tr("Delete classroom")}</button>
			</div>
		{:else}
			<div class="card card-border bg-base-100 shadow-sm p-4 sm:p-6 vstack" style="text-align:center">
				<p>{tr("Students enrol with this code, link or QR.")}</p>
				<p style="font-size:2rem;font-weight:700;letter-spacing:0.1em">{c.join_code}</p>
				<QrCode text={joinUrl} size={260} />
				<p class="small"><a href={joinUrl}>{joinUrl}</a></p>
				{#if owner}<div><button class="btn" onclick={newCode}>{tr("Generate a new code")}</button></div>{/if}
			</div>
		{/if}
	{/if}
</div>
