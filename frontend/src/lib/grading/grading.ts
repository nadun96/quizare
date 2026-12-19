// A classroom's attendance (D-122): the data from
// /api/teacher/classrooms/{id}/attendance, tutoring sessions merged in, and
// the reports built from it. Marks are in classReport.ts (D-184).
import type { ClassroomReport } from '../tutoring/types';
import { numberCSV } from './reportView';
import { toCSV } from '../tutoring/types';

/** Something attendance can be limited to: a quiz, and where it sits. */
export type Item = { kind: string; id: string; title: string; topic: string; topic_id?: string; module_id?: string; module?: string };

export type Event = { kind: 'quiz' | 'meeting' | 'tutoring'; id: string; title: string; at: string; quiz_id?: string; topic_id?: string; topic?: string; module_id?: string; module?: string };
export type Attendee = { user_id: string; name: string; student_number?: string; attended: string[]; minutes: Record<string, number> };
export type Attendance = { classroom: string; from: string; to: string; events: Event[]; students: Attendee[] };

export const key = (it: { kind: string; id: string }) => `${it.kind}:${it.id}`;
const KIND: Record<Event['kind'], string> = { quiz: 'Quiz', meeting: 'Meeting', tutoring: 'Tutoring' };

/** The platform's quiz sessions and meetings, with the tutoring service's sessions added. */
export function mergeTutoring(a: Attendance, t: ClassroomReport | null): Attendance {
	if (!t) return a;
	const events: Event[] = [...a.events, ...t.sessions.map((s) => ({ kind: 'tutoring' as const, id: s.id, title: s.title, at: s.started_at }))];
	events.sort((x, y) => x.at.localeCompare(y.at));
	const came = new Map(t.students.map((s) => [s.user_id, s]));
	return {
		...a,
		events,
		students: a.students.map((s) => {
			const x = came.get(s.user_id);
			if (!x) return s;
			// The tutoring report gives each student's total time; it's shared out evenly here only for display totals.
			return { ...s, attended: [...s.attended, ...x.attended], minutes: { ...s.minutes, ['tutoring']: Math.round(x.seconds / 60) } };
		})
	};
}

export type AttendanceSummary = { user_id: string; name: string; number: string; byKind: Record<Event['kind'], { came: number; of: number }>; came: number; of: number; rate: number | null; minutes: number };

/** Per student: sessions came to, of how many, by kind and in all. */
export function summarise(a: Attendance): AttendanceSummary[] {
	const of: Record<Event['kind'], number> = { quiz: 0, meeting: 0, tutoring: 0 };
	const kindOf = new Map<string, Event['kind']>();
	for (const e of a.events) {
		of[e.kind]++;
		kindOf.set(e.id, e.kind);
	}
	const total = a.events.length;
	return a.students.map((s) => {
		const byKind = { quiz: { came: 0, of: of.quiz }, meeting: { came: 0, of: of.meeting }, tutoring: { came: 0, of: of.tutoring } };
		const seen = new Set<string>();
		for (const id of s.attended) {
			const k = kindOf.get(id);
			if (k && !seen.has(id)) {
				seen.add(id);
				byKind[k].came++;
			}
		}
		const came = seen.size;
		const minutes = Math.round(Object.values(s.minutes).reduce((x, v) => x + v, 0));
		return { user_id: s.user_id, name: s.name, number: s.student_number ?? '', byKind, came, of: total, rate: total ? Math.round((came / total) * 100) : null, minutes };
	});
}

const dateOf = (iso: string) => iso.slice(0, 10);

/** The attendance summary: per student, by kind and in all. */
export function attendanceSummaryCSV(a: Attendance, summaries: AttendanceSummary[] = summarise(a)): string {
	const rows: (string | number)[][] = [['Student', 'Student ID', 'Quiz sessions', 'Meetings', 'Tutoring sessions', 'Attended', 'Of', 'Attendance (%)', 'Minutes (meetings, tutoring)']];
	for (const s of summaries) {
		const f = (k: Event['kind']) => (s.byKind[k].of ? `${s.byKind[k].came}/${s.byKind[k].of}` : '');
		rows.push([s.name, s.number, f('quiz'), f('meeting'), f('tutoring'), s.came, s.of, s.rate ?? '', s.minutes]);
	}
	return toCSV(numberCSV(rows, summaries.length));
}

/** Every session as a column: present or absent, with meeting minutes. */
export function attendanceDetailCSV(a: Attendance, order: string[] = a.students.map((s) => s.user_id)): string {
	const head = ['Student', 'Student ID', ...a.events.map((e) => `${KIND[e.kind]}: ${e.title} (${dateOf(e.at)})`)];
	const rows: (string | number)[][] = [head];
	const byId = new Map(a.students.map((s) => [s.user_id, s]));
	const listed = order.flatMap((id) => byId.get(id) ?? []);
	for (const s of listed) {
		const came = new Set(s.attended);
		rows.push([s.name, s.student_number ?? '', ...a.events.map((e) => (came.has(e.id) ? (s.minutes[e.id] != null ? `present (${Math.round(s.minutes[e.id])} min)` : 'present') : 'absent'))]);
	}
	rows.push(['Present', '', ...a.events.map((e) => a.students.filter((s) => s.attended.includes(e.id)).length)]);
	return toCSV(numberCSV(rows, listed.length));
}

const esc = (s: string | number) => String(s).replace(/[&<>"]/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' })[c]!);

/** A printable page of one table (the browser's Print saves it as PDF). */
export function printHTML(title: string, subtitle: string, head: string[], rows: (string | number)[][]): string {
	return `<!doctype html><html><head><meta charset="utf-8"><title>${esc(title)}</title><style>
body{font:12px/1.4 system-ui,sans-serif;margin:24px;color:#111}h1{font-size:18px;margin:0}p{margin:4px 0 12px;color:#555}
table{border-collapse:collapse;width:100%}th,td{border:1px solid #ccc;padding:4px 6px;text-align:left}th{background:#f2f2f2}
td.n{text-align:right;font-variant-numeric:tabular-nums}@page{size:landscape;margin:12mm}</style></head><body>
<h1>${esc(title)}</h1><p>${esc(subtitle)}</p><table><thead><tr>${head.map((h) => `<th>${esc(h)}</th>`).join('')}</tr></thead><tbody>
${rows.map((r) => `<tr>${r.map((c) => `<td${typeof c === 'number' ? ' class="n"' : ''}>${esc(c)}</td>`).join('')}</tr>`).join('\n')}
</tbody></table></body></html>`;
}

export function openPrint(html: string) {
	const w = window.open('', '_blank');
	if (!w) return false;
	w.document.write(html);
	w.document.close();
	// Called from here: the site's content policy stops a script inside the page.
	w.focus();
	w.print();
	return true;
}

// ---------- reports of part of a classroom (D-130) ----------

/** What a report covers: the whole classroom, a module, a topic, or one quiz or tutorial (by key). */
export type Scope = { kind: 'all' } | { kind: 'module'; id: string } | { kind: 'topic'; id: string } | { kind: 'item'; id: string };
export type ScopeOption = { value: string; label: string; group: string };

export const scopeValue = (s: Scope) => (s.kind === 'all' ? 'all' : `${s.kind}:${s.id}`);
export function scopeFrom(v: string | null | undefined): Scope {
	const [kind, ...rest] = (v ?? '').split(':');
	const id = rest.join(':');
	return (kind === 'module' || kind === 'topic' || kind === 'item') && id ? { kind, id } : { kind: 'all' };
}

/** The scopes a classroom's items offer: its modules, its topics, then each quiz and tutorial. */
export function scopeOptions(items: Item[]): ScopeOption[] {
	const out: ScopeOption[] = [{ value: 'all', label: 'The whole classroom', group: '' }];
	const seen = new Set<string>();
	for (const it of items) if (it.module_id && !seen.has('m' + it.module_id)) {
		seen.add('m' + it.module_id);
		out.push({ value: `module:${it.module_id}`, label: it.module || 'Module', group: 'Modules' });
	}
	for (const it of items) if (it.topic_id && !seen.has('t' + it.topic_id)) {
		seen.add('t' + it.topic_id);
		out.push({ value: `topic:${it.topic_id}`, label: it.module ? `${it.topic} (${it.module})` : it.topic, group: 'Topics' });
	}
	for (const it of items) out.push({ value: `item:${key(it)}`, label: `${it.title} · ${it.kind === 'quiz' ? 'quiz' : 'tutorial'}`, group: 'Quizzes and tutorials' });
	return out;
}

export function inScope(it: Pick<Item, 'kind' | 'id' | 'topic_id' | 'module_id'>, s: Scope): boolean {
	switch (s.kind) {
		case 'all': return true;
		case 'module': return it.module_id === s.id;
		case 'topic': return it.topic_id === s.id;
		case 'item': return key(it) === s.id;
	}
}

/**
 * Attendance for part of the classroom: the scope's quiz sessions. Meetings
 * and tutoring sessions belong to no module, so they count only for the
 * whole classroom.
 */
export function scopedAttendance(a: Attendance, s: Scope): Attendance {
	if (s.kind === 'all') return a;
	const events = a.events.filter((e) => e.kind === 'quiz' && inScope({ kind: 'quiz', id: e.quiz_id ?? '', topic_id: e.topic_id, module_id: e.module_id }, s));
	const ids = new Set(events.map((e) => e.id));
	return { ...a, events, students: a.students.map((st) => ({ ...st, attended: st.attended.filter((id) => ids.has(id)) })) };
}

/** The scopes attendance offers, from its quiz sessions: modules, topics, quizzes. */
export function attendanceScopes(a: Attendance): ScopeOption[] {
	const items: Item[] = [];
	const seen = new Set<string>();
	for (const e of a.events) if (e.kind === 'quiz' && e.quiz_id && !seen.has(e.quiz_id)) {
		seen.add(e.quiz_id);
		items.push({ kind: 'quiz', id: e.quiz_id, title: e.title, topic: e.topic ?? '', topic_id: e.topic_id, module_id: e.module_id, module: e.module });
	}
	return scopeOptions(items);
}
