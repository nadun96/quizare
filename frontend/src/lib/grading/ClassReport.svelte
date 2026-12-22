<script lang="ts">
	import { tr } from '$lib/i18n/i18n.svelte';
	// A course's results (D-140, D-184): the teacher chooses which quizzes,
	// tutorials and other marked work are in them, each one's weight (0: shown,
	// not in the total) and the mark it uses; the same setup says what students
	// see of their results, for how long. Columns can be items, topics or modules.
	import { untrack } from 'svelte';
	import { api, ApiError } from '../api';
	import Icon from '../ui/Icon.svelte';
	import Skeleton from '../ui/Skeleton.svelte';
	import { toast } from '../ui/toast.svelte';
	import { TutorClient, tutoringConfig } from '../tutoring/client';
	import type { ClassroomReport as TutorReport } from '../tutoring/types';
	import { mergeTutoring, summarise, type Attendance, type AttendanceSummary } from './grading';
	import { saveFile } from '../tutoring/types';
	import GroupsEditor from './GroupsEditor.svelte';
	import ReportControls from './ReportControls.svelte';
	import ReportPdfButton from './ReportPdfButton.svelte';
	import ScopePicker from './ScopePicker.svelte';
	import { localeTag } from '$lib/i18n/i18n.svelte';
	import ReportTh from './ReportTh.svelte';
	import { bandOptions, inBand, matches, newView, numberSheet, shownNote, sortRows, type ViewCol } from './reportView';
	import { DEFAULT_BANDS, toned, toneFor, type Bands } from './reportPdf';
	import { averageRange, marksLine, reportSessions, rollup, showsAverages, showsTotals, type ColumnsBy, reportScopeOptions, scopedName, ATTENDANCE_SPAN, attendanceText, dateText, optionsOf, violationsText, classReportCSV, columns, DETAIL, draftFrom, draftProblem, draftWeightTotal, finalRange, GROUP_RULES, groupMarkText, groupSheets, groupsCSV, individualSheet, itemKey, KIND_LABEL, markText, markTone, memberNames, setAllPicks, pickWord, hasTries, setupPayload, ungrouped, weightText, type ClassReport, type Draft, type GroupRow, type ReportStudent, type Unit } from './classReport';

	let { classroomId, classroomName = 'classroom', initialScope = 'all' }: { classroomId: string; classroomName?: string; initialScope?: string } = $props();
	let rep = $state<ClassReport | null>(null);
	let draft = $state<Draft | null>(null);
	let error = $state('');
	let saving = $state(false);
	let setupOpen = $state(false);
	let view = $state<'individual' | 'groups'>('individual');
	let bands = $state<Bands>(DEFAULT_BANDS);
	let managing = $state(false);
	const url = $derived(`/api/teacher/classrooms/${classroomId}/class-report`);
	// Part of the classroom (D-160): all, module:, topic:, item:kind:id or session:.
	// svelte-ignore state_referenced_locally
	let scope = $state(initialScope);
	// Only students who took part, for this view (D-163); '' follows the saved option.
	let attended = $state<'' | '0' | '1'>('');
	const scoped = $derived(scope !== 'all');
	const when = (iso: string) => new Date(iso).toLocaleString(localeTag(), { day: 'numeric', month: 'short', year: 'numeric', hour: '2-digit', minute: '2-digit' });
	let scopeChoices = $state<{ value: string; label: string; group: string }[]>([]);
	// Lesson by lesson, or added up by topic or module (D-184).
	let by = $state<ColumnsBy>('item');
	const table = $derived(rep ? rollup(rep, by) : null);
	const cols = $derived(table ? columns(table) : []);
	const range = $derived(rep ? finalRange(rep) : null);
	const averages = $derived(!!rep && showsAverages(rep));
	const totals = $derived(!!rep && showsTotals(rep));
	const avgRange = $derived(rep ? averageRange(rep) : null);
	const sessions = $derived(rep ? reportSessions(rep) : []);
	const fmt = (v: number | null | undefined, unit = '') => (v == null ? '—' : `${v}${unit}`);
	// Open for a report of one item; after that, as the teacher leaves it while the report reloads.
	let sessionsOpen = $derived(scope.startsWith('item:'));
	const problem = $derived(draft ? draftProblem(draft) : '');
	const units: { v: Unit; label: string }[] = [{ v: 'minutes', label: 'minutes' }, { v: 'hours', label: 'hours' }, { v: 'days', label: 'days' }];

	async function load() {
		error = '';
		try {
			// The picker's choices come from the whole report, even when the link starts with part of it.
			if (!scopeChoices.length && scoped) {
				const whole = await api.get<ClassReport>(url);
				draft = draftFrom(whole);
				scopeChoices = reportScopeOptions(whole.items, whole.sessions ?? [], when);
			}
			const r = await api.get<ClassReport>(scoped ? `${url}?scope=${encodeURIComponent(scope)}${attended ? `&attended=${attended}` : ''}` : url);
			// A run's date in the viewer's time, as the picker shows it.
			const choice = scopeChoices.find((o) => o.value === scope);
			if (r.scope?.kind === 'session' && choice) r.scope.label = choice.label.replace(/ · \d+$/, '');
			rep = r;
			if (!scoped) {
				draft = draftFrom(r);
				scopeChoices = reportScopeOptions(r.items, r.sessions ?? [], when);
			}
		} catch (e) {
			error = e instanceof ApiError ? e.message : tr("The report didn’t load");
		}
	}
	$effect(() => {
		void url;
		void scope;
		void attended;
		// Not what load() itself reads: it sets those, and would start again without end (D-190).
		untrack(load);
	});
	function chooseScope(v: string) {
		scope = v;
		attended = '';
		setupOpen = managing = false;
	}

	async function save() {
		if (!draft || problem) return;
		saving = true;
		try {
			const r = await api.put<ClassReport>(url, setupPayload(draft));
			rep = r;
			draft = draftFrom(r);
			setupOpen = false;
			toast(tr("Report saved"));
		} catch (e) {
			toast(e instanceof ApiError ? e.message : tr("The report didn’t save"), 'error');
		} finally {
			saving = false;
		}
	}
	// What else it shows (D-156). Attendance comes from the Attendance report's figures,
	// so the two agree; it's fetched when asked for, or when the Attendance tab
	// counts it in the results (TS-FR-82).
	const options = $derived(rep ? optionsOf(rep) : null);
	const wantsAttendance = $derived(!!options?.attendance);
	let attendanceAll = $state<Map<string, AttendanceSummary> | null>(null);
	let countsInResults = $state(false);
	const attendance = $derived(wantsAttendance || (countsInResults && !scoped) ? attendanceAll : null);
	$effect(() => {
		loadAttendance(classroomId, wantsAttendance);
	});
	async function loadAttendance(id: string, wanted: boolean) {
		const to = new Date(Date.now() + 864e5);
		const from = new Date(to.getTime() - 365 * 864e5);
		const day = (d: Date) => d.toISOString().slice(0, 10);
		try {
			const tutoring = (await tutoringConfig()).enabled
				? await new TutorClient().get<TutorReport>(`/api/classrooms/${id}/attendance?from=${from.toISOString()}&to=${to.toISOString()}`).catch(() => null)
				: null;
			countsInResults = !!tutoring?.counts_in_results;
			if (!wanted && !countsInResults) return;
			const a = await api.get<Attendance>(`/api/teacher/classrooms/${id}/attendance?from=${day(from)}&to=${day(to)}`);
			attendanceAll = new Map(summarise(mergeTutoring(a, tutoring)).map((s) => [s.user_id, s]));
		} catch {
			if (wanted) toast(tr("The attendance didn’t load"), 'error');
		}
	}

	// Search, filter and sort (D-154). The class figures below stay the whole class's.
	let peopleView = $state(newView());
	let groupsView = $state(newView('group'));
	const peopleCols = $derived<ViewCol<ReportStudent>[]>([
		{ key: 'student', label: 'Student', value: (s) => s.name },
		{ key: 'id', label: 'Student ID', value: (s) => s.student_number },
		...cols.map((it) => ({ key: itemKey(it), label: it.title, value: (s: ReportStudent) => s.marks[itemKey(it)]?.pct, numeric: true })),
		...(averages ? [{ key: 'average', label: 'Average', value: (s: ReportStudent) => s.average, numeric: true }, { key: 'marks', label: 'Total marks', value: (s: ReportStudent) => s.marks_total, numeric: true }] : []),
		...(totals ? [{ key: 'total', label: 'Total', value: (s: ReportStudent) => s.total, numeric: true }, { key: 'final', label: 'Final', value: (s: ReportStudent) => s.final, numeric: true }] : []),
		...(options?.violations ? [{ key: 'violations', label: 'Violations', value: (s: ReportStudent) => s.violations_total ?? 0, numeric: true }] : []),
		...(attendance ? [{ key: 'attendance', label: 'Attendance', value: (s: ReportStudent) => attendance?.get(s.user_id)?.rate, numeric: true }] : [])
	]);
	const groupCols = $derived<ViewCol<GroupRow>[]>([
		{ key: 'group', label: 'Group', value: (g) => g.name },
		...cols.map((it) => ({ key: itemKey(it), label: it.title, value: (g: GroupRow) => g.marks[itemKey(it)]?.pct, numeric: true })),
		...(totals ? [{ key: 'total', label: 'Total', value: (g: GroupRow) => g.total, numeric: true }, { key: 'final', label: 'Final', value: (g: GroupRow) => g.final, numeric: true }] : [])
	]);
	const peopleShow = $derived([...bandOptions(bands, totals ? 'Final' : 'Average'), { v: 'missing', label: 'Has work missing' }, ...(options?.violations ? [{ v: 'violations', label: 'Has violations' }] : [])]);
	const shownStudents = $derived.by(() => {
		if (!table) return [];
		const r = table;
		const inGroup = view === 'individual' && peopleView.group ? new Set(r.class_groups.find((g) => g.id === peopleView.group)?.members ?? []) : null;
		const kept = r.students.filter((s) =>
			matches(`${s.name} ${s.student_number ?? ''}`, peopleView.q) &&
			(!inGroup || inGroup.has(s.user_id)) &&
			(!peopleView.show || (peopleView.show === 'missing' ? cols.some((it) => !s.marks[itemKey(it)]) : peopleView.show === 'violations' ? (s.violations_total ?? 0) > 0 : inBand(totals ? s.final : s.average, peopleView.show, bands))));
		return sortRows(kept, peopleCols, peopleView.sort, peopleView.dir);
	});
	const groupMatch = (g: GroupRow) => !!rep && matches(`${g.name} ${memberNames(rep, g)}`, groupsView.q);
	const shownGroups = $derived.by(() => {
		if (!table) return [];
		const kept = table.class_groups.filter((g) => groupMatch(g) && (!groupsView.show || inBand(g.final, groupsView.show, bands)));
		return sortRows(kept, groupCols, groupsView.sort, groupsView.dir);
	});
	// The report as filtered: what its sheets and files are made from.
	const groupsRep = $derived(table ? { ...table, class_groups: shownGroups, item_groups: table.item_groups.map((o) => ({ ...o, groups: o.groups.filter(groupMatch) })) } : null);
	const peopleNote = $derived(rep ? shownNote(shownStudents.length, rep.students.length, 'students') : '');
	const groupsNote = $derived(rep ? shownNote(shownGroups.length, rep.class_groups.length, 'groups') : '');
	function csv() {
		if (!rep || !table || !groupsRep) return;
		if (view === 'groups') saveFile(`${scopedName(`${classroomName} group marks`, rep.scope)}.csv`, groupsCSV(groupsRep));
		else saveFile(`${scopedName(`${classroomName} results`, rep.scope)}.csv`, classReportCSV(table, shownStudents, attendance));
	}
	const noted = (heading: string | undefined, note: string) => (note ? `${heading ?? ''}. ${note}` : heading);
	const sheets = () => {
		if (!rep || !table || !groupsRep) return [];
		if (view === 'groups') return groupSheets(groupsRep, bands).map((s, i) => (i === 0 && rep?.class_groups.length ? { ...s, heading: noted(s.heading, groupsNote) } : s));
		const sheet = individualSheet({ ...table, students: shownStudents }, bands, attendance);
		return [{ ...sheet, heading: noted(sheet.heading, peopleNote) }];
	};
	function addException() {
		draft?.exceptions.push({ item: '', user_id: '', detail: '', reviewN: null, reviewUnit: 'hours' });
	}
</script>

{#if error}
	<p class="alert alert-soft alert-warning">{error}</p>
{:else if !rep || !draft}
	<Skeleton lines={6} />
{:else if !rep.items.length && !scoped}
	<p class="muted">{tr("Run a quiz or publish a tutorial with questions in this classroom, and it appears here.")}</p>
{:else}
	<div class="vstack">
		<div class="flex flex-wrap items-center gap-2">
			{#if scopeChoices.length > 1}<ScopePicker options={scopeChoices} value={scope} onchange={chooseScope} />{/if}
			<p class="m-0 small muted grow">{#if scoped && rep.scope}<strong>{tr(rep.scope.label)}</strong>{rep.scope.kind === 'session' ? tr(": only the marks from this run of the quiz") : ''}{#if totals} · {tr("total out of {0}", [rep.out_of])}{/if}{:else}{#if totals}{tr("{0} of {1} in the report · total out of {2}", [columns(rep).length, rep.items.length, rep.out_of])}{:else}{tr("Each student’s mark on each item. Set weights in Set up to work out a final result.")}{/if}{/if}</p>
			{#if scoped}<label class="flex items-center gap-2 small"><input class="checkbox checkbox-sm" type="checkbox" checked={!!rep.attended_only} onchange={(e) => (attended = e.currentTarget.checked ? '1' : '0')} />{rep.scope?.kind === 'session' ? tr("Only students who came") : tr("Only students with a mark")}</label>{/if}
			{#if !scoped}<button class="btn btn-sm" class:btn-primary={!setupOpen} aria-expanded={setupOpen} onclick={() => (setupOpen = !setupOpen)}><Icon name="settings" size={16} />{tr("Set up")}</button>{/if}
			<button class="btn btn-sm" onclick={csv}><Icon name="download" size={16} />{tr("CSV")}</button>
			<ReportPdfButton {classroomId} title={scopedName(`${classroomName}: ${view === 'groups' ? 'group marks' : 'results'}`, rep.scope)} fileName={scopedName(`${classroomName} ${view === 'groups' ? 'group marks' : 'results'}`, rep.scope)} {sheets} disabled={!cols.length || (view === 'groups' ? !sheets().length : !shownStudents.length)} onbands={(b) => (bands = b)} />
		</div>

		{#if setupOpen}
			<section class="card card-border bg-base-100 p-4 vstack" aria-label={tr("Set up the report")}>
				<div class="flex flex-wrap items-center gap-2">
					<h2 class="m-0 text-base grow">{tr("Set up the report")}</h2>
					<span class="small muted">{tr("Use on every quiz:")}</span>
					<button class="btn btn-xs" onclick={() => draft && setAllPicks(draft, 'high')}>{tr("Highest mark")}</button>
					<button class="btn btn-xs" onclick={() => draft && setAllPicks(draft, 'low')}>{tr("Lowest mark")}</button>
					<button class="btn btn-xs" onclick={() => draft && setAllPicks(draft, 'average')}>{tr("Average of tries")}</button>
					<button class="btn btn-xs" onclick={() => draft && setAllPicks(draft, 'latest')}>{tr("Latest try")}</button>
				</div>
				<div class="overflow-x-auto">
					<table class="table table-sm">
						<thead><tr><th>{tr("In report")}</th><th>{tr("Quiz, tutorial or poll")}</th><th>{tr("Mark used")}</th><th>{tr("Weight")}</th><th title={tr("The percent of the mark every student who took part gets")}>{tr("For taking part")}</th><th>{tr("Group mark")}</th><th>{tr("Students see")}</th><th>{tr("Review time")}</th></tr></thead>
						<tbody>
							{#each rep.items as it (itemKey(it))}
								{@const d = draft.items[itemKey(it)]}
								<tr>
									<td><input class="checkbox checkbox-sm" type="checkbox" bind:checked={d.included} aria-label={tr("Include {0}", [it.title])} /></td>
									<td class="min-w-48"><span class="font-semibold">{it.title}</span><br /><span class="text-xs muted">{KIND_LABEL[it.kind]}{#if it.topic}{' · '}{it.topic}{/if}</span></td>
									<td>
										{#if hasTries(it.kind)}
											<select class="select select-sm w-32" bind:value={d.pick} aria-label={tr("Mark used for {0}", [it.title])}><option value="high">{tr("Highest")}</option><option value="low">{tr("Lowest")}</option><option value="average">{tr("Average")}</option><option value="latest">{tr("Latest")}</option></select>
										{:else}<span class="small muted">{tr("One submission")}</span>{/if}
									</td>
									<td><input class="input input-sm w-20 tabular" type="number" min="0" max="1" step="any" placeholder="0.4" bind:value={d.weight} aria-label={tr("Weight of {0}", [it.title])} /></td>
									<td><label class="flex items-center gap-1"><input class="input input-sm w-16 tabular" type="number" min="0" max="100" step="any" placeholder="0" bind:value={d.participation} aria-label={tr("Percent for taking part in {0}", [it.title])} /><span class="small muted">%</span></label></td>
									<td><select class="select select-sm w-28" bind:value={d.groupRule} aria-label={tr("Group mark for {0}", [it.title])}>{#each GROUP_RULES as o (o.v)}<option value={o.v}>{tr(o.label)}</option>{/each}</select></td>
									{#if it.kind === 'poll'}
										<td colspan="2"><span class="small muted">{tr("The poll’s own settings")}</span></td>
									{:else if it.kind === 'peer'}
										<td colspan="2"><span class="small muted">{tr("Students’ marks on the task’s peer review")}</span></td>
									{:else if it.kind === 'presentation'}
										<td colspan="2"><span class="small muted">{tr("Marks on the poll’s Presentations tab")}</span></td>
									{:else if it.kind === 'offline'}
										<td colspan="2"><a class="small" href={'/t/offline/' + it.id}>{tr("Shown when you release its marks")}</a></td>
									{:else}
										<td><select class="select select-sm w-52" bind:value={d.detail} aria-label={tr("What students see of {0}", [it.title])}>{#each DETAIL as o (o.v)}<option value={o.v} title={tr(o.hint)}>{tr(o.label)}</option>{/each}</select></td>
										<td class="whitespace-nowrap">
											<input class="input input-sm w-20 tabular" type="number" min="0" step="any" placeholder={tr("None")} bind:value={d.reviewN} aria-label={tr("Review time for {0}", [it.title])} />
											<select class="select select-sm w-24" bind:value={d.reviewUnit} aria-label={tr("Review time unit for {0}", [it.title])}>{#each units as u (u.v)}<option value={u.v}>{tr(u.label)}</option>{/each}</select>
										</td>
									{/if}
								</tr>
							{/each}
						</tbody>
					</table>
				</div>
				<p class="m-0 small muted">
					{tr("A weight is between 0 and 1, so 0.1 is 10%: a mark of 30 / 40 is 75%, and at weight 0.1 it adds a final mark of 7.5 to the total. Weights add up to")} <strong class="tabular">{draftWeightTotal(draft)}</strong>{tr(", so the total is out of")} <strong class="tabular">{Math.round(draftWeightTotal(draft) * 10000) / 100}</strong>{tr(". Weight 0 shows an item but leaves it out of the total. A group’s mark comes from its members’; a member with no mark counts 0. A review time runs from when a student gets their results. When it ends the score stays and the question detail closes; blank means no limit.")}
				</p>

				<fieldset class="flex flex-wrap items-center gap-x-5 gap-y-2 small">
					<legend class="mb-1 font-semibold">{tr("Also show in the report")}</legend>
					<label class="flex items-center gap-2 font-normal"><input class="checkbox checkbox-sm" type="checkbox" bind:checked={draft.options.averages} />{tr("Plain averages and total marks, beside the weighted total")}</label>
					<label class="flex items-center gap-2 font-normal"><input class="checkbox checkbox-sm" type="checkbox" bind:checked={draft.options.dates} />{tr("Date of each item")}</label>
					<label class="flex items-center gap-2 font-normal"><input class="checkbox checkbox-sm" type="checkbox" bind:checked={draft.options.violations} />{tr("Violations")}</label>
					<label class="flex items-center gap-2 font-normal"><input class="checkbox checkbox-sm" type="checkbox" bind:checked={draft.options.attendance} />{tr("Attendance ({0})", [ATTENDANCE_SPAN])}</label>
					<label class="flex items-center gap-2 font-normal"><input class="checkbox checkbox-sm" type="checkbox" bind:checked={draft.options.attended_only} />{tr("In a report of one session, item, topic or module: only students who took part")}</label>
				</fieldset>

				<h3 class="m-0 text-sm">{tr("Exceptions for one student")}</h3>
				{#if draft.exceptions.length}
					<ul class="vstack gap-2 list-none m-0 p-0">
						{#each draft.exceptions as x, i (i)}
							<li class="flex flex-wrap items-center gap-2">
								<select class="select select-sm w-48" bind:value={x.user_id} aria-label={tr("Student")}><option value="">{tr("Student…")}</option>{#each rep.students as s (s.user_id)}<option value={s.user_id}>{s.name}</option>{/each}</select>
								<select class="select select-sm w-48" bind:value={x.item} aria-label={tr("Quiz or tutorial")}><option value="">{tr("Quiz or tutorial…")}</option>{#each rep.items.filter((x) => x.kind !== 'poll' && x.kind !== 'offline' && x.kind !== 'presentation') as it (itemKey(it))}<option value={itemKey(it)}>{it.title}</option>{/each}</select>
								<select class="select select-sm w-52" bind:value={x.detail} aria-label={tr("What this student sees")}><option value="">{tr("Same as the class")}</option>{#each DETAIL.slice(1) as o (o.v)}<option value={o.v}>{tr(o.label)}</option>{/each}</select>
								<input class="input input-sm w-20 tabular" type="number" min="0" step="any" placeholder={tr("Same")} bind:value={x.reviewN} aria-label={tr("This student's review time; 0 is no limit")} title={tr("Blank: same as the class. 0: no limit.")} />
								<select class="select select-sm w-24" bind:value={x.reviewUnit} aria-label={tr("Review time unit")}>{#each units as u (u.v)}<option value={u.v}>{tr(u.label)}</option>{/each}</select>
								<button class="btn btn-ghost btn-sm" aria-label={tr("Remove exception")} onclick={() => draft?.exceptions.splice(i, 1)}><Icon name="x" size={16} /></button>
							</li>
						{/each}
					</ul>
				{/if}
				<div><button class="btn btn-sm" onclick={addException}>{tr("Add an exception")}</button></div>

				{#if problem}<p class="m-0 small text-error" role="alert">{problem}</p>{/if}
				<div class="flex gap-2">
					<button class="btn btn-primary btn-sm" disabled={saving || !!problem} onclick={save}>{saving ? tr("Saving…") : tr("Save")}</button>
					<button class="btn btn-sm" onclick={() => { if (rep) draft = draftFrom(rep); setupOpen = false; }}>{tr("Cancel")}</button>
				</div>
			</section>
		{/if}

		<div class="flex flex-wrap items-center gap-2">
			<div class="join" role="group" aria-label={tr("Mark sheet")}>
				<button class="btn btn-sm join-item" class:btn-primary={view === 'individual'} aria-pressed={view === 'individual'} onclick={() => (view = 'individual')}>{tr("Individual")}</button>
				<button class="btn btn-sm join-item" class:btn-primary={view === 'groups'} aria-pressed={view === 'groups'} onclick={() => (view = 'groups')}>{tr("Groups")}</button>
			</div>
			<div class="join" role="group" aria-label={tr("Columns")}>
				{#each [['item', tr("By item")], ['topic', tr("By topic")], ['module', tr("By module")]] as [v, l] (v)}
					<button class="btn btn-sm join-item" class:btn-primary={by === v} aria-pressed={by === v} onclick={() => (by = v as ColumnsBy)}>{l}</button>
				{/each}
			</div>
			{#if view === 'groups' && !scoped}<button class="btn btn-sm" aria-expanded={managing} onclick={() => (managing = !managing)}><Icon name="users" size={16} />{tr("Manage groups")}</button>{/if}
		</div>
		{#if view === 'individual' && cols.length && rep.students.length}
			<ReportControls bind:view={peopleView} cols={peopleCols} show={peopleShow} groups={rep.class_groups} shown={shownStudents.length} total={rep.students.length} noun="students" />
		{:else if view === 'groups' && rep.class_groups.length}
			<ReportControls bind:view={groupsView} cols={groupCols} show={totals ? bandOptions(bands, 'Final') : []} shown={shownGroups.length} total={rep.class_groups.length} noun="groups" placeholder={tr("Group or member")} />
		{/if}

		{#if view === 'groups'}
			{#if managing}<GroupsEditor {classroomId} report={rep} onsaved={(r) => { rep = r; draft = draftFrom(r); }} />{/if}
			{@const list = groupsRep ? groupSheets(groupsRep, bands) : []}
			{#if list.length}
				{#if rep.class_groups.length}
					<h2 class="m-0 text-base">{tr("By class group")}</h2>
					<div class="card card-border bg-base-100 overflow-x-auto">
						<table class="table table-sm">
							<thead><tr><th>{tr("No.")}</th><ReportTh bind:view={groupsView} cols={groupCols} col="group" label={tr("Group")} />{#each cols as it (itemKey(it))}<ReportTh bind:view={groupsView} cols={groupCols} col={itemKey(it)} label={it.title} class="min-w-32"><span class="font-normal text-xs muted normal-case">{weightText(it)} · {it.group_rule}{#if options?.dates && it.date}<br />{dateText(it)}{/if}</span></ReportTh>{/each}{#if totals}<ReportTh bind:view={groupsView} cols={groupCols} col="total" label={tr("Total")} /><ReportTh bind:view={groupsView} cols={groupCols} col="final" label={tr("Final")} />{/if}</tr></thead>
							<tbody>
								{#each shownGroups as g, n (g.id)}
									<tr>
										<td class="tabular muted">{n + 1}</td>
										<td class="min-w-40"><span class="font-semibold">{g.name}</span><br /><span class="text-xs muted">{memberNames(rep, g) || tr("No students")}</span></td>
										{#each cols as it (itemKey(it))}
											{@const m = g.marks[itemKey(it)]}
											<td class="tabular whitespace-nowrap" use:toned={markTone(m, 0, bands)}>{#if m}{groupMarkText(m)}{#if m.points != null}<br /><span class="text-xs muted">{tr("final mark {0}", [m.points])}</span>{/if}<br /><span class="text-xs muted">{tr("{0} of {1} marked", [m.marked, g.members.length])}</span>{:else}<span class="muted">—</span>{/if}</td>
										{/each}
										{#if totals}
											<td class="tabular whitespace-nowrap font-semibold">{g.total} / {rep.out_of}</td>
											<td class="tabular font-semibold" use:toned={toneFor(g.final, bands)}>{g.final == null ? '—' : `${g.final}%`}</td>
										{/if}
									</tr>
								{:else}
									<tr><td colspan={cols.length + 4} class="muted">{tr("No group matches. Clear the filters to see them all.")}</td></tr>
								{/each}
							</tbody>
						</table>
					</div>
					{#if ungrouped(rep).length}<p class="m-0 small text-warning">{tr("Not in a group: {0}", [ungrouped(rep).join(', ')])}</p>{/if}
				{/if}
				{#each list.filter((s) => s.heading !== 'Marks by class group').map(numberSheet) as sh (sh.heading)}
					<h2 class="m-0 text-base">{sh.heading}</h2>
					<div class="card card-border bg-base-100 overflow-x-auto">
						<table class="table table-sm">
							<thead><tr>{#each sh.head as h (h)}<th>{h}</th>{/each}</tr></thead>
							<tbody>{#each sh.rows as r, i (i)}<tr>{#each r as c, j (j)}<td class="tabular" use:toned={sh.tones?.[i]?.[j]} class:font-semibold={j === 0}>{c}</td>{/each}</tr>{/each}</tbody>
						</table>
					</div>
				{/each}
			{:else}
				<p class="muted">{tr("No groups yet. Use Manage groups to split the class into groups.")}</p>
			{/if}
		{:else if cols.length}
			<div class="card card-border bg-base-100 overflow-x-auto">
				<table class="table table-sm">
					<thead>
						<tr>
							<th>{tr("No.")}</th>
							<ReportTh bind:view={peopleView} cols={peopleCols} col="student" label={tr("Student")} />
							{#each cols as it (itemKey(it))}
								<ReportTh bind:view={peopleView} cols={peopleCols} col={itemKey(it)} label={it.title} class="min-w-32"><span class="font-normal text-xs muted normal-case">{weightText(it)}{#if hasTries(it.kind)}{' · '}{pickWord(it.pick)}{/if}{#if options?.dates && it.date}<br />{dateText(it)}{/if}</span></ReportTh>
							{/each}
							{#if averages}<ReportTh bind:view={peopleView} cols={peopleCols} col="average" label={tr("Average")} /><ReportTh bind:view={peopleView} cols={peopleCols} col="marks" label={tr("Total marks")} />{/if}
							{#if totals}<ReportTh bind:view={peopleView} cols={peopleCols} col="total" label={tr("Total")} /><ReportTh bind:view={peopleView} cols={peopleCols} col="final" label={tr("Final")} />{/if}
							{#if options?.violations}<ReportTh bind:view={peopleView} cols={peopleCols} col="violations" label={tr("Violations")} />{/if}
							{#if attendance}<ReportTh bind:view={peopleView} cols={peopleCols} col="attendance" label={tr("Attendance")}><span class="font-normal text-xs muted normal-case">{ATTENDANCE_SPAN}</span></ReportTh>{/if}
						</tr>
					</thead>
					<tbody>
						{#each shownStudents as s, n (s.user_id)}
							<tr>
								<td class="tabular muted">{n + 1}</td>
								<td class="whitespace-nowrap"><span class="font-semibold">{s.name}</span>{#if s.student_number}<br /><span class="text-xs muted tabular">{s.student_number}</span>{/if}</td>
								{#each cols as it (itemKey(it))}
									{@const m = s.marks[itemKey(it)]}
									<td class="tabular whitespace-nowrap" use:toned={markTone(m, it.weight, bands)}>
										{#if m}
											{markText(m)}
											{#if m.points != null}<br /><span class="text-xs muted">{tr("final mark {0}", [m.points])}</span>{/if}
											{#if m.submissions > 1}<br /><span class="text-xs muted">{tr("of {0} submissions", [m.submissions])}</span>{/if}
											{#if m.of && m.of > 1}<br /><span class="text-xs muted">{tr("{0} of {1} done", [m.done ?? 0, m.of])}</span>{/if}
											{#if m.pending}<br /><span class="text-xs text-warning">{tr("still being marked")}</span>{/if}
										{:else if it.weight > 0}<span class="text-xs text-warning">{tr("Missing: counts 0")}</span>
										{:else}<span class="muted">—</span>{/if}
										{#if options?.violations && s.violations?.[itemKey(it)]}<br /><span class="text-xs text-error"><Icon name="flag" size={11} /> {violationsText(s.violations[itemKey(it)])}</span>{/if}
									</td>
								{/each}
								{#if averages}
									<td class="tabular" use:toned={toneFor(s.average, bands)}>{fmt(s.average, '%')}</td>
									<td class="tabular whitespace-nowrap">{marksLine(s)}</td>
								{/if}
								{#if totals}
									<td class="tabular whitespace-nowrap font-semibold">{s.total} / {rep.out_of}{#if s.missing}<br /><span class="text-xs text-warning font-normal">{tr("{0} missed", [s.missing])}</span>{/if}</td>
									<td class="tabular font-semibold" use:toned={toneFor(s.final, bands)}>{fmt(s.final, '%')}</td>
								{/if}
								{#if options?.violations}<td class="tabular" class:text-error={!!s.violations_total}>{s.violations_total ?? 0}</td>{/if}
								{#if attendance}<td class="tabular whitespace-nowrap" use:toned={toneFor(attendance.get(s.user_id)?.rate, bands)}>{attendanceText(attendance.get(s.user_id))}</td>{/if}
							</tr>
						{:else}
							<tr><td colspan={cols.length + 2 + (averages ? 2 : 0) + (totals ? 2 : 0) + (options?.violations ? 1 : 0) + (attendance ? 1 : 0)} class="muted">{rep.students.length ? tr("Nobody matches. Clear the filters to see everyone.") : tr("No students are active in this classroom yet.")}</td></tr>
						{/each}
					</tbody>
					<tfoot>
						{#each [['avg', tr("Class average")], ['high', tr("Highest")], ['low', tr("Lowest")]] as const as [k, label] (k)}
							<tr>
								<td></td><th>{label}</th>
								{#each cols as it (itemKey(it))}<td class="tabular">{fmt(it[k], '%')}{#if k === 'avg'}<br /><span class="text-xs muted font-normal">{tr("{0} took it", [it.taken])}{#if it.max_marks} {tr("· out of {0}", [it.max_marks])}{/if}</span>{/if}</td>{/each}
								{#if averages}<td class="tabular">{fmt(avgRange?.average[k], '%')}</td><td class="tabular">{fmt(avgRange?.marks[k])}</td>{/if}
								{#if totals}<td></td><td class="tabular">{fmt(range?.[k], '%')}</td>{/if}
								{#if options?.violations}<td></td>{/if}{#if attendance}<td></td>{/if}
							</tr>
						{/each}
					</tfoot>
				</table>
			</div>
		{:else}
			<p class="muted">{tr("Nothing is in the report. Set it up to choose what’s in it.")}</p>
		{/if}

		{#if sessions.length}
			<details class="card card-border bg-base-100" bind:open={sessionsOpen}>
				<summary class="p-3 sm:px-4 cursor-pointer font-semibold">{tr("Each session’s report")} <span class="badge badge-soft badge-sm">{sessions.length}</span></summary>
				<div class="overflow-x-auto px-2 pb-2 sm:px-4">
					<table class="table table-sm">
						<thead><tr><th>{tr("No.")}</th><th>{tr("Session")}</th><th>{tr("When")}</th><th>{tr("Took part")}</th><th>{tr("Results")}</th><th>{tr("Average")}</th><th><span class="sr-only">{tr("Reports")}</span></th></tr></thead>
						<tbody>
							{#each sessions as x, n (x.id)}
								<tr>
									<td class="tabular muted">{n + 1}</td>
									<td>{x.title}{#if x.status && x.status !== 'ended'} <span class="badge badge-soft badge-sm">{x.status}</span>{/if}</td>
									<td class="small whitespace-nowrap">{when(x.started_at)}</td>
									<td class="tabular">{x.students}</td>
									<td class="tabular">{x.results ?? 0}</td>
									<td class="tabular">{fmt(x.avg, '%')}</td>
									<td class="text-right whitespace-nowrap">{#if scope !== 'session:' + x.id}<button class="btn btn-xs" onclick={() => chooseScope('session:' + x.id)}>{tr("Report")}</button>{/if} <a class="btn btn-xs" href={'/t/sessions/' + x.id + '/results'}>{tr("Answers")}</a> <a class="btn btn-xs btn-ghost" href={'/api/teacher/sessions/' + x.id + '/export.csv'} download><Icon name="download" size={13} />{tr("CSV")}</a></td>
								</tr>
							{/each}
						</tbody>
					</table>
				</div>
			</details>
		{/if}
	</div>
{/if}
