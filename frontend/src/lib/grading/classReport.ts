import { localeTag } from '$lib/i18n/i18n.svelte';
// A course's results (D-140, D-184): the setup a teacher edits, and the report
// built from it, from /api/teacher/classrooms/{id}/class-report.
import { toCSV } from '../tutoring/types';
import { numberCSV, numberSheet } from './reportView';
import type { AttendanceSummary } from './grading';
import { DEFAULT_BANDS, toneFor, type Bands, type Sheet, type Tone } from './reportPdf';

export type Pick = 'high' | 'low' | 'average' | 'latest';

/** The counted try in words (D-204). */
export function pickWord(p: Pick): string {
	return p === 'low' ? 'lowest' : p === 'average' ? 'average' : p === 'latest' ? 'latest' : 'highest';
}
export type Detail = '' | 'marks' | 'correctness' | 'answers';
export type Unit = 'minutes' | 'hours' | 'days';
export type GroupRule = 'average' | 'total' | 'highest' | 'lowest';

export type ReportItem = { topic_id?: string; module_id?: string; kind: 'quiz' | 'tutorial' | 'poll' | 'offline' | 'presentation' | 'peer' | 'topic' | 'module'; group_rule: GroupRule; participation?: number; id: string; title: string; topic: string; module: string; included: boolean; weight: number; pick: Pick; detail: Detail; review_minutes: number; taken: number; avg: number | null; high: number | null; low: number | null; max_marks: number; date?: string };
export type ReportMark = { score: number; max: number; pct: number; points?: number; submissions: number; pending?: boolean; done?: number; of?: number };
export type ReportStudent = { user_id: string; name: string; student_number?: string; marks: Record<string, ReportMark>; total: number; missing: number; final: number | null; average?: number | null; marks_total?: number; marks_max?: number; violations?: Record<string, number>; violations_total?: number };
export type ReportOptions = { violations: boolean; attendance: boolean; dates: boolean; attended_only?: boolean; averages?: boolean };
export type ResultException = { kind: string; id: string; user_id: string; detail: Detail; review_minutes: number | null };
export type GroupMark = { score: number; max: number; pct: number; points?: number; marked: number };
export type GroupRow = { id: string; name: string; members: string[]; marks: Record<string, GroupMark>; total: number; final: number | null };
export type ItemGroups = { kind: string; id: string; groups: GroupRow[] };
export type ClassReport = { classroom: string; items: ReportItem[]; students: ReportStudent[]; weight_total: number; out_of: number; exceptions: ResultException[]; class_groups: GroupRow[]; item_groups: ItemGroups[]; options?: ReportOptions; scope?: ReportScope; sessions?: ReportSession[]; attended_only?: boolean };

// ---------- reports of part of the classroom (D-160) ----------

/** What a report covers: all, or a module, topic, item (kind:id) or quiz session. */
export type ReportScope = { kind: 'all' | 'module' | 'topic' | 'item' | 'session'; id?: string; label: string };
export type ReportSession = { id: string; quiz_id: string; title: string; started_at: string; ended_at: string | null; students: number; status?: string; results?: number; avg?: number | null };

const SCOPE_GROUPS: Record<string, string> = { quiz: 'Quizzes', tutorial: 'Tutorials', poll: 'Polls', offline: 'Offline assignments', presentation: 'Presentations', peer: 'Peer review' };

/** The parts of the classroom a report can be of, for the "Report for" picker. */
export function reportScopeOptions(items: ReportItem[], sessions: ReportSession[], when: (iso: string) => string): { value: string; label: string; group: string }[] {
	const out = [{ value: 'all', label: 'The whole classroom', group: '' }];
	const seen = new Set<string>();
	for (const it of items) if (it.module_id && !seen.has('m' + it.module_id)) {
		seen.add('m' + it.module_id);
		out.push({ value: `module:${it.module_id}`, label: it.module || 'Module', group: 'Modules' });
	}
	for (const it of items) if (it.topic_id && !seen.has('t' + it.topic_id)) {
		seen.add('t' + it.topic_id);
		out.push({ value: `topic:${it.topic_id}`, label: it.module ? `${it.topic} (${it.module})` : it.topic, group: 'Topics' });
	}
	for (const kind of ['quiz', 'tutorial', 'poll', 'offline', 'presentation', 'peer'])
		for (const it of items) if (it.kind === kind) out.push({ value: `item:${itemKey(it)}`, label: it.title, group: SCOPE_GROUPS[kind] });
	for (const s of sessions) out.push({ value: `session:${s.id}`, label: `${s.title} · ${when(s.started_at)} · ${s.students}`, group: 'Quiz sessions (one run)' });
	return out;
}

/** "Science: class report · Plants & Matter": a scoped report's name. */
export const scopedName = (base: string, scope?: ReportScope) => (scope && scope.kind !== 'all' ? `${base} · ${scope.label}` : base);

export type DraftItem = { groupRule: GroupRule; participation: number; included: boolean; weight: number | null; pick: Pick; detail: Detail; reviewN: number | null; reviewUnit: Unit };
export type DraftException = { item: string; user_id: string; detail: Detail; reviewN: number | null; reviewUnit: Unit };
export type Draft = { items: Record<string, DraftItem>; exceptions: DraftException[]; options: ReportOptions };

export const itemKey = (it: { kind: string; id: string }) => `${it.kind}:${it.id}`;

export const DETAIL: { v: Detail; label: string; hint: string }[] = [
	{ v: '', label: 'Its own settings', hint: 'What the quiz or tutorial’s settings say' },
	{ v: 'marks', label: 'Marks only', hint: 'The score, no questions' },
	{ v: 'correctness', label: 'Marks and correctness', hint: 'Each question right or wrong, without the correct answer' },
	{ v: 'answers', label: 'Marks and correct answers', hint: 'Each question with its correct answer' }
];

export const GROUP_RULES: { v: GroupRule; label: string }[] = [
	{ v: 'average', label: 'Average' },
	{ v: 'total', label: 'Total' },
	{ v: 'highest', label: 'Highest' },
	{ v: 'lowest', label: 'Lowest' }
];

export const KIND_LABEL: Record<string, string> = { quiz: 'Quiz', tutorial: 'Tutorial', poll: 'Poll', offline: 'Offline assignment', presentation: 'Presentations', peer: 'Peer reviews', topic: 'Topic', module: 'Module' };

/** The largest unit that says a number of minutes exactly: 2880 is 2 days. */
export function reviewParts(minutes: number | null | undefined): { n: number | null; unit: Unit } {
	if (minutes == null) return { n: null, unit: 'hours' };
	if (minutes === 0) return { n: 0, unit: 'hours' };
	if (minutes % 1440 === 0) return { n: minutes / 1440, unit: 'days' };
	if (minutes % 60 === 0) return { n: minutes / 60, unit: 'hours' };
	return { n: minutes, unit: 'minutes' };
}

export const toMinutes = (n: number, unit: Unit) => Math.round(n * (unit === 'days' ? 1440 : unit === 'hours' ? 60 : 1));

const NO_OPTIONS: ReportOptions = { violations: false, attendance: false, dates: false, attended_only: false, averages: false };
export const optionsOf = (r: ClassReport): ReportOptions => ({ ...NO_OPTIONS, ...r.options });

export function draftFrom(r: ClassReport): Draft {
	const items: Record<string, DraftItem> = {};
	for (const it of r.items) {
		const p = reviewParts(it.review_minutes || null);
		items[itemKey(it)] = { groupRule: it.group_rule, participation: it.participation ?? 0, included: it.included, weight: it.weight, pick: it.pick, detail: it.detail, reviewN: p.n, reviewUnit: p.unit };
	}
	const exceptions = r.exceptions.map((x): DraftException => {
		const p = reviewParts(x.review_minutes);
		return { item: itemKey(x), user_id: x.user_id, detail: x.detail, reviewN: p.n, reviewUnit: p.unit };
	});
	return { items, exceptions, options: { ...NO_OPTIONS, ...r.options } };
}

/** Sets every quiz to the highest or lowest mark; a tutorial has one submission. */
/** Kinds a student may take more than once, so a counted try is chosen (D-204, D-206). */
export function hasTries(kind: string): boolean {
	return kind === 'quiz' || kind === 'tutorial';
}

export function setAllPicks(d: Draft, pick: Pick) {
	for (const k of Object.keys(d.items)) if (hasTries(k.split(':')[0])) d.items[k].pick = pick;
}

/** What's counted in the total: the weights of the items in the report. */
export function draftWeightTotal(d: Draft): number {
	const sum = Object.values(d.items).reduce((a, it) => a + (it.included && it.weight && it.weight > 0 ? it.weight : 0), 0);
	return Math.round(sum * 10000) / 10000;
}

const splitKey = (k: string) => {
	const i = k.indexOf(':');
	return { kind: k.slice(0, i), id: k.slice(i + 1) };
};

/** What's wrong with the setup, or empty. */
export function draftProblem(d: Draft): string {
	for (const it of Object.values(d.items)) {
		if (it.weight != null && (it.weight < 0 || it.weight > 1)) return 'A weight must be between 0 and 1, such as 0.4.';
		if (it.reviewN != null && it.reviewN < 0) return 'A review time can’t be negative.';
	}
	const seen = new Set<string>();
	for (const x of d.exceptions) {
		if (!x.item || !x.user_id) return 'Choose the item and the student for each exception.';
		if (x.detail === '' && x.reviewN == null) return 'An exception must change what the student sees or their review time.';
		const k = x.item + '|' + x.user_id;
		if (seen.has(k)) return 'A student has two exceptions for the same item.';
		seen.add(k);
	}
	return '';
}

export function setupPayload(d: Draft) {
	return {
		items: Object.entries(d.items).map(([k, it]) => ({ ...splitKey(k), group_rule: it.groupRule, participation: Number(it.participation) || 0, included: it.included, weight: it.weight ?? 0, pick: it.pick, detail: it.detail, review_minutes: it.reviewN ? toMinutes(it.reviewN, it.reviewUnit) : 0 })),
		exceptions: d.exceptions.map((x) => ({ ...splitKey(x.item), user_id: x.user_id, detail: x.detail, review_minutes: x.reviewN == null ? null : toMinutes(x.reviewN, x.reviewUnit) })),
		options: d.options
	};
}

export const columns = (r: ClassReport) => r.items.filter((i) => i.included);

/** "8 / 10 (80%)", or nothing for no mark. A topic's or module's mark is a percentage only. */
export function markText(m: ReportMark | GroupMark | undefined): string {
	return !m ? '' : m.max ? `${m.score} / ${m.max} (${m.pct}%)` : `${m.pct}%`;
}

/** The plain average and total marks show when asked for, and when there are no weights to total by. */
export const showsAverages = (r: ClassReport) => !!r.options?.averages || !(r.out_of > 0);
/** The weighted total and final result show once something has a weight. */
export const showsTotals = (r: ClassReport) => r.out_of > 0;

const r1 = (n: number) => Math.round(n * 10) / 10;
const r2 = (n: number) => Math.round(n * 100) / 100;

/** "38 / 50 (76%)": a student's marks gained of what they're out of. */
export function marksLine(s: { marks_total?: number; marks_max?: number }): string {
	if (!s.marks_max) return '—';
	return `${r2(s.marks_total ?? 0)} / ${r2(s.marks_max)} (${Math.round(((s.marks_total ?? 0) / s.marks_max) * 100)}%)`;
}

/** The class's average, highest and lowest of the students' plain averages and total marks. */
export function averageRange(r: ClassReport) {
	const of = (xs: number[], round: (n: number) => number) => (xs.length ? { avg: round(xs.reduce((a, b) => a + b, 0) / xs.length), high: Math.max(...xs), low: Math.min(...xs) } : { avg: null, high: null, low: null });
	return { average: of(r.students.flatMap((s) => (s.average == null ? [] : [s.average])), r1), marks: of(r.students.map((s) => s.marks_total ?? 0), r2) };
}

// ---------- columns by topic or module (D-184) ----------

export type ColumnsBy = 'item' | 'topic' | 'module';

/**
 * The report with a column per topic or module in place of one per item. With
 * weights, a column's percentage is what its items added to the total out of
 * what they could, so work not done counts 0 as it does in the total; without,
 * it's the average of the marks there are. Totals and finals don't change.
 */
export function rollup(r: ClassReport, by: ColumnsBy): ClassReport {
	if (by === 'item') return r;
	const parts = new Map<string, ReportItem[]>();
	for (const it of columns(r)) {
		const id = (by === 'topic' ? it.topic_id : it.module_id) || 'none';
		parts.set(id, [...(parts.get(id) ?? []), it]);
	}
	const items: ReportItem[] = [...parts].map(([id, its]) => ({
		...its[0], kind: by, id, title: id === 'none' ? `No ${by}` : by === 'topic' ? its[0].topic : its[0].module, topic: '', topic_id: undefined, module: by === 'topic' ? its[0].module : '', date: undefined,
		included: true, participation: 0, max_marks: 0, weight: Math.round(its.reduce((a, it) => a + Math.max(0, it.weight), 0) * 10000) / 10000, taken: 0, avg: null, high: null, low: null
	}));
	const sum = <M extends ReportMark | GroupMark>(marks: Record<string, M>) =>
		items.flatMap((col) => {
			const its = parts.get(col.id)!;
			const got = its.flatMap((it) => marks[itemKey(it)] ?? []);
			if (!got.length) return [];
			const points = r2(got.reduce((a, m) => a + (m.points ?? 0), 0));
			const pct = r1(col.weight > 0 ? Math.min(100, points / col.weight) : got.reduce((a, m) => a + m.pct, 0) / got.length);
			return [{ key: itemKey(col), got, of: its.length, mark: { score: 0, max: 0, pct, ...(col.weight > 0 ? { points } : {}) } }];
		});
	const students = r.students.map((s) => {
		const cells = sum(s.marks);
		const violations = Object.fromEntries(items.map((col) => [itemKey(col), parts.get(col.id)!.reduce((a, it) => a + (s.violations?.[itemKey(it)] ?? 0), 0)]).filter(([, n]) => n));
		return { ...s, violations, marks: Object.fromEntries(cells.map((c) => [c.key, { ...c.mark, submissions: 1, done: c.got.length, of: c.of, pending: c.got.some((m) => m.pending) }])) };
	});
	for (const col of items) {
		const xs = students.flatMap((s) => s.marks[itemKey(col)]?.pct ?? []);
		if (!xs.length) continue;
		col.taken = xs.length;
		col.avg = r1(xs.reduce((a, b) => a + b, 0) / xs.length);
		col.high = Math.max(...xs);
		col.low = Math.min(...xs);
	}
	const class_groups = r.class_groups.map((g) => ({ ...g, marks: Object.fromEntries(sum(g.marks).map((c) => [c.key, { ...c.mark, marked: Math.max(...c.got.map((m) => m.marked)) }])) }));
	return { ...r, items, students, class_groups, item_groups: [] };
}

/** The sessions a report covers: those of the quizzes in it, or the one it's of. */
export function reportSessions(r: ClassReport): ReportSession[] {
	const all = r.sessions ?? [];
	if (r.scope?.kind === 'session') return all.filter((s) => s.id === r.scope?.id);
	const quizzes = new Set(r.items.filter((it) => it.kind === 'quiz').map((it) => it.id));
	return all.filter((s) => quizzes.has(s.quiz_id));
}

/** A mark and, when it counts, what it adds to the total: for paper. */
export function markCell(m: ReportMark | GroupMark | undefined): string {
	if (!m) return '';
	const text = markText(m);
	return m.points == null ? text : `${text}, final mark ${m.points}`;
}

/** What a column's weight means for the total. */
export const weightText = (it: { weight: number }) => (it.weight > 0 ? `Weight ${it.weight}, ${Math.round(it.weight * 10000) / 100}%` : 'Not in the total');

/** The final percentages' class average, highest and lowest. */
export function finalRange(r: ClassReport): { avg: number | null; high: number | null; low: number | null } {
	const f = r.students.flatMap((s) => (s.final == null ? [] : [s.final]));
	if (!f.length) return { avg: null, high: null, low: null };
	return { avg: Math.round((f.reduce((a, b) => a + b, 0) / f.length) * 10) / 10, high: Math.max(...f), low: Math.min(...f) };
}

/** An item's date, for its column. */
export const dateText = (it: { date?: string }) => (it.date ? new Date(it.date).toLocaleDateString(localeTag(), { day: 'numeric', month: 'short', year: 'numeric' }) : '');

export const violationsText = (n: number) => `${n} ${n === 1 ? 'violation' : 'violations'}`;

/** "5 / 6 (83%)". */
export const attendanceText = (a: AttendanceSummary | undefined) => (a ? `${a.came} / ${a.of}${a.rate == null ? '' : ` (${a.rate}%)`}` : '—');

/** Attendance covers this long, as Results does. */
export const ATTENDANCE_SPAN = 'last 12 months';

export function classReportCSV(r: ClassReport, students: ReportStudent[] = r.students, attendance?: Map<string, AttendanceSummary> | null): string {
	const cols = columns(r);
	const o = optionsOf(r);
	const rolled = (it: ReportItem) => it.kind === 'topic' || it.kind === 'module';
	const showViolations = (it: ReportItem) => o.violations && (it.kind === 'quiz' || rolled(it));
	const averages = showsAverages(r);
	const totals = showsTotals(r);
	const head = ['Student', 'Student ID'];
	for (const it of cols) {
		if (!rolled(it)) head.push(`${it.title} (marks)`, `${it.title} (out of)`);
		head.push(`${it.title} (%)`);
		if (it.weight > 0) head.push(`${it.title} (final mark, % × ${it.weight})`);
		if (showViolations(it)) head.push(`${it.title} (violations)`);
	}
	if (averages) head.push('Average (%)', 'Total marks', 'Marks out of');
	if (totals) head.push('Total', 'Out of', 'Final (%)', 'Counted items missed');
	if (o.violations) head.push('Violations');
	if (attendance) head.push(`Sessions attended (${ATTENDANCE_SPAN})`, 'Sessions', 'Attendance (%)');
	const rows: (string | number)[][] = [head];
	for (const s of students) {
		const row: (string | number)[] = [s.name, s.student_number ?? ''];
		for (const it of cols) {
			const m = s.marks[itemKey(it)];
			if (!rolled(it)) row.push(m?.score ?? '', m?.max ?? '');
			row.push(m?.pct ?? '');
			if (it.weight > 0) row.push(m?.points ?? 0);
			if (showViolations(it)) row.push(s.violations?.[itemKey(it)] ?? 0);
		}
		if (averages) row.push(s.average ?? '', s.marks_total ?? '', s.marks_max ?? '');
		if (totals) row.push(s.total, r.out_of, s.final ?? '', s.missing);
		if (o.violations) row.push(s.violations_total ?? 0);
		if (attendance) {
			const a = attendance.get(s.user_id);
			row.push(a?.came ?? 0, a?.of ?? 0, a?.rate ?? '');
		}
		rows.push(row);
	}
	const per = (f: (it: ReportItem) => string | number) => cols.flatMap((it) => [...(rolled(it) ? [] : ['', '']), f(it), ...(it.weight > 0 ? [''] : []), ...(showViolations(it) ? [''] : [])]);
	const range = finalRange(r);
	rows.push([]);
	const av = averageRange(r);
	const tail = (k: 'avg' | 'high' | 'low') => [...(averages ? [av.average[k] ?? '', av.marks[k] ?? '', ''] : []), ...(totals ? ['', '', range[k] ?? ''] : [])];
	rows.push(['Class average (%)', '', ...per((it) => it.avg ?? ''), ...tail('avg')]);
	rows.push(['Highest (%)', '', ...per((it) => it.high ?? ''), ...tail('high')]);
	rows.push(['Lowest (%)', '', ...per((it) => it.low ?? ''), ...tail('low')]);
	rows.push(['Students with a mark', '', ...per((it) => it.taken)]);
	if (!cols.some(rolled)) rows.push(['Out of (marks)', '', ...per((it) => it.max_marks || '')]);
	rows.push(['Weight', '', ...per((it) => it.weight)]);
	if (o.dates) rows.push(['Date', '', ...per((it) => (it.date ? it.date.slice(0, 10) : ''))]);
	rows.push(['Mark used', '', ...per((it) => (rolled(it) ? '' : hasTries(it.kind) ? pickWord(it.pick) : 'only one'))]);
	return toCSV(numberCSV(rows, students.length));
}

/** A mark's colour: by how high it is, or for one that counts and is missing. */
export function markTone(m: { pct: number } | undefined, weight: number, bands: Bands = DEFAULT_BANDS): Tone | null {
	return m ? toneFor(m.pct, bands) : weight > 0 ? 'missing' : null;
}

/** The individual mark sheet, for printing and PDF. */
export function individualSheet(r: ClassReport, bands: Bands = DEFAULT_BANDS, attendance?: Map<string, AttendanceSummary> | null): Sheet {
	const cols = columns(r);
	const o = optionsOf(r);
	const att = !!attendance;
	const averages = showsAverages(r);
	const totals = showsTotals(r);
	const head = ['Student', 'ID', ...cols.map((it) => `${it.title} (${weightText(it)}${o.dates && it.date ? `, ${dateText(it)}` : ''})`), ...(averages ? ['Average', 'Total marks'] : []), ...(totals ? ['Total', 'Final'] : []), ...(o.violations ? ['Violations'] : []), ...(att ? [`Attendance (${ATTENDANCE_SPAN})`] : [])];
	const cell = (s: ReportStudent, it: ReportItem) => {
		const v = o.violations ? (s.violations?.[itemKey(it)] ?? 0) : 0;
		return [markCell(s.marks[itemKey(it)]) || '—', ...(v ? [violationsText(v)] : [])].join(', ');
	};
	const rows = r.students.map((s) => [s.name, s.student_number ?? '', ...cols.map((it) => cell(s, it)), ...(averages ? [s.average == null ? '—' : `${s.average}%`, marksLine(s)] : []), ...(totals ? [`${s.total} / ${r.out_of}`, s.final == null ? '' : `${s.final}%`] : []), ...(o.violations ? [s.violations_total ?? 0] : []), ...(att ? [attendanceText(attendance!.get(s.user_id))] : [])]);
	const tones = r.students.map((s) => [null, null, ...cols.map((it) => markTone(s.marks[itemKey(it)], it.weight, bands)), ...(averages ? [toneFor(s.average, bands), null] : []), ...(totals ? [null, toneFor(s.final, bands)] : []), ...(o.violations ? [null] : []), ...(att ? [toneFor(attendance!.get(s.user_id)?.rate, bands)] : [])]);
	return { heading: 'Individual marks', head, rows, tones, frozen: 2 };
}

/** Group names and who's in them, in the classroom's order. */
export const memberNames = (r: ClassReport, g: GroupRow) => {
	const names = new Map(r.students.map((s) => [s.user_id, s.name]));
	return g.members.map((u) => names.get(u) ?? '').filter(Boolean).join(', ');
};

/** "8 / 10 (80%)", for a group. */
export const groupMarkText = (m: GroupMark | undefined) => markText(m);

const ruleText = (it: ReportItem) => GROUP_RULES.find((x) => x.v === it.group_rule)?.label ?? 'Average';

/** The students in no group of the class. */
export function ungrouped(r: ClassReport): string[] {
	const placed = new Set(r.class_groups.flatMap((g) => g.members));
	return r.students.filter((s) => !placed.has(s.user_id)).map((s) => s.name);
}

/** The group mark sheets: the class's, then each item's own groups. */
export function groupSheets(r: ClassReport, bands: Bands = DEFAULT_BANDS): Sheet[] {
	const cols = columns(r);
	const sheets: Sheet[] = [];
	if (r.class_groups.length) {
		const head = ['Group', 'Members', ...cols.map((it) => `${it.title} (${weightText(it)}, ${ruleText(it).toLowerCase()}${optionsOf(r).dates && it.date ? `, ${dateText(it)}` : ''})`), ...(showsTotals(r) ? ['Total', 'Final'] : [])];
		const rows = r.class_groups.map((g) => [g.name, memberNames(r, g), ...cols.map((it) => markCell(g.marks[itemKey(it)]) || '—'), ...(showsTotals(r) ? [`${g.total} / ${r.out_of}`, g.final == null ? '' : `${g.final}%`] : [])]);
		const tones = r.class_groups.map((g) => [null, null, ...cols.map((it) => markTone(g.marks[itemKey(it)], 0, bands)), ...(showsTotals(r) ? [null, toneFor(g.final, bands)] : [])]);
		sheets.push({ heading: 'Marks by class group', head, rows, tones, frozen: 1 });
	}
	for (const own of r.item_groups) {
		const it = r.items.find((x) => x.kind === own.kind && x.id === own.id);
		if (!it?.included) continue;
		const head = ['Group', 'Members', `${it.title} (${ruleText(it).toLowerCase()})`, ...(it.weight > 0 ? [`Final mark (% × ${it.weight})`] : [])];
		const rows = own.groups.map((g) => {
			const m = g.marks[itemKey(it)];
			return [g.name, memberNames(r, g), groupMarkText(m) || '—', ...(it.weight > 0 ? [m?.points ?? 0] : [])];
		});
		const tones = own.groups.map((g) => [null, null, markTone(g.marks[itemKey(it)], 0, bands), null]);
		sheets.push({ heading: `Marks by ${it.title}’s own groups`, head, rows, tones, frozen: 1 });
	}
	return sheets;
}

/** Group sheets as CSV, one after another. */
export function groupsCSV(r: ClassReport): string {
	const rows: (string | number)[][] = [];
	for (const sheet of groupSheets(r)) {
		const sh = numberSheet(sheet);
		if (rows.length) rows.push([]);
		rows.push([sh.heading ?? '']);
		rows.push(sh.head);
		rows.push(...sh.rows);
	}
	return toCSV(rows);
}

/** Shares students out at random and evenly: sizes differ by at most one. */
export function splitIntoGroups(userIds: string[], count: number, random: () => number = Math.random): { name: string; members: string[] }[] {
	const n = Math.max(1, Math.floor(count));
	const shuffled = [...userIds];
	for (let i = shuffled.length - 1; i > 0; i--) {
		const j = Math.floor(random() * (i + 1));
		[shuffled[i], shuffled[j]] = [shuffled[j], shuffled[i]];
	}
	const groups = Array.from({ length: n }, (_, i) => ({ name: `Group ${i + 1}`, members: [] as string[] }));
	shuffled.forEach((u, i) => groups[i % n].members.push(u));
	return groups;
}

/** What's wrong with groups being edited, or empty. */
export function groupsProblem(groups: { name: string }[]): string {
	const seen = new Set<string>();
	for (const g of groups) {
		const name = g.name.trim().toLowerCase();
		if (!name) return 'Each group needs a name.';
		if (seen.has(name)) return `Two groups are called ${g.name.trim()}.`;
		seen.add(name);
	}
	return '';
}
