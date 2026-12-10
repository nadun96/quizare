// Poll sessions (D-173): each time a poll is open is a run; closing it keeps
// who took part and their answers.
export type Run = { id: string; poll_id: string; n: number; started_at: string; ended_at: string | null; participants: number; answers: number; kept: boolean };
export type RunQuestion = { id: string; text: string; type: string; points: number; body?: { options?: { id: string; text: string }[] } };
export type RunPerson = { id: string; user_id: string | null; name: string; score: number; answers: Record<string, unknown> };
export type RunReport = Run & { title: string; questions: RunQuestion[]; people: RunPerson[] };

/** An answer as words: choices by their ids, text as is, numbers, words. */
export function answerText(v: unknown, q?: Pick<RunQuestion, 'body'>): string {
	if (v == null) return '';
	if (typeof v !== 'object') return String(v);
	const o = v as Record<string, unknown>;
	const opt = (id: string) => q?.body?.options?.find((x) => x.id === id)?.text ?? id;
	if (Array.isArray(o.selected)) return (o.selected as string[]).map(opt).join(', ');
	if (Array.isArray(o.words)) return (o.words as string[]).join(', ');
	if (typeof o.text === 'string') return o.text;
	if (o.value != null) return String(o.value);
	if (Array.isArray(o.order)) return (o.order as string[]).map(opt).join(' > ');
	return JSON.stringify(o);
}

/** The run as CSV: one row a person, a column a question, then the score. */
export function runCsv(r: RunReport): string {
	const esc = (s: string) => (/[",\n]/.test(s) ? `"${s.replace(/"/g, '""')}"` : s);
	const head = ['Name', ...r.questions.map((q) => q.text), 'Score'];
	const rows = r.people.map((p) => [p.name || 'Anonymous', ...r.questions.map((q) => answerText(p.answers[q.id], q)), String(p.score)]);
	return [head, ...rows].map((row) => row.map(esc).join(',')).join('\n') + '\n';
}
