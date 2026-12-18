// Quizzes and polls on paper (D-183): one shape for a quiz session, a poll as
// it stands and a poll's earlier session, so one page prints them all.
import type { PollAnswer, PollBody, PollKey, PollType } from '../poll/types';
import { isInput, type Body, type Choice, type CriterionMark, type Key, type QType, type Resource, type Response, type TextFormat } from '../types';

export type PaperQuestion = { id: string; type: QType; text: string; format: TextFormat; body: Body; key: Key | null; max: number | null; resources: Resource[] };
export type PaperAnswer = { response: Response | null; score: number | null; feedback: string; ai: string; criteria?: CriterionMark[]; pending?: boolean };
export type PaperPerson = { id: string; name: string; number: string; score: number | null; max: number | null; pct: number | null; note?: string; /** Where this person's files are; '' when they're no longer kept. */ files: string; answers: Record<string, PaperAnswer> };
export type Paper = { title: string; classroomId: string | null; date: string | null; questions: PaperQuestion[]; people: PaperPerson[]; /** Marks are shown out of a total. */ marked: boolean };

export type SessionMark = { question_id: string; type: QType; text: string; format?: TextFormat; body: Body; response: Response | null; key?: Key | null; status: string; score: number | null; max_score: number; feedback: string; ai_feedback: string; criteria?: CriterionMark[]; resources?: Resource[] | null };
export type SessionResult = { attempt_id: string; user_id: string; name?: string; student_number: string | null; score: number; max_score: number; pct: number; complete: boolean; invalidated: boolean; marks: SessionMark[] };
export type QuizQuestion = { id: string; type: QType; text: string; body: Body; key: Key; marks: number; resources: Resource[] | null };
export type RunLike = {
	title: string;
	classroom_id?: string | null;
	scoring?: boolean;
	questions: { id: string; text: string; type: string; points: number; body?: PollBody; key?: PollKey | null }[];
	people: { id: string; name: string; score: number; answers: Record<string, PollAnswer>; scores?: Record<string, number>; feedback?: Record<string, string> }[];
};

/**
 * A quiz session's paper. The questions are those the session asked, in the
 * quiz's order; `quiz` (the quiz as it is now) gives that order, and stands in
 * for a session nobody took.
 */
export function fromSession(title: string, classroomId: string | null, date: string | null, results: SessionResult[], quiz: QuizQuestion[]): Paper {
	const asked = new Map<string, PaperQuestion>();
	for (const r of results) for (const m of r.marks) if (!asked.has(m.question_id)) {
		asked.set(m.question_id, { id: m.question_id, type: m.type, text: m.text, format: m.format ?? m.body?.format ?? '', body: m.body ?? {}, key: m.key ?? null, max: m.max_score, resources: m.resources ?? [] });
	}
	if (!asked.size) for (const q of quiz) asked.set(q.id, { id: q.id, type: q.type, text: q.text, format: q.body.format ?? '', body: q.body, key: q.key, max: q.marks, resources: q.resources ?? [] });
	const at = new Map(quiz.map((q, i) => [q.id, i]));
	const questions = [...asked.values()].sort((a, b) => (at.get(a.id) ?? Infinity) - (at.get(b.id) ?? Infinity) || 0);
	return {
		title, classroomId, date, questions, marked: true,
		people: results.map((r) => ({
			id: r.attempt_id, name: r.name ?? '', number: r.student_number ?? '', score: r.score, max: r.max_score, pct: r.pct,
			note: r.invalidated ? 'invalidated' : r.complete ? undefined : 'incomplete',
			files: '/api/teacher/attempts/' + r.attempt_id + '/files',
			answers: Object.fromEntries(r.marks.map((m) => [m.question_id, { response: m.response, score: m.score, feedback: m.feedback, ai: m.ai_feedback, criteria: m.criteria, pending: m.status === 'pending' || m.status === 'needs_manual' }]))
		}))
	};
}

function pollQuestion(q: RunLike['questions'][number], scoring: boolean): PaperQuestion {
	const type = q.type as QType;
	const b = q.body ?? {};
	const shared = isInput(type);
	const body: Body = shared ? { format: b.format, input: b } : { format: b.format, options: b.options, left: b.left, right: b.right, zones: b.zones, blanks: b.blanks, word_limit: b.max_words };
	const k = q.key;
	const key: Key | null = !k ? null : shared ? { input: k } : { correct: k.correct, pairs: k.pairs, blanks: k.blanks, order: k.order };
	return { id: q.id, type, text: q.text, format: b.format ?? '', body, key, max: scoring && k ? q.points : null, resources: [] };
}

/** An answer to a poll question in the shape quizzes keep it. */
export function pollResponse(type: PollType | QType, a: PollAnswer | undefined): Response | null {
	if (!a) return null;
	if (isInput(type as QType)) return { input: a };
	return { selected: a.selected, pairs: a.pairs, blanks: a.blanks, order: a.order, text: a.text };
}

/** A poll's paper: as it stands, or an earlier session of it. `files` is where its files are, if they're still kept. */
export function fromPoll(r: RunLike, date: string | null, files: string): Paper {
	const questions = r.questions.map((q) => pollQuestion(q, !!r.scoring));
	const total = questions.reduce((s, q) => s + (q.max ?? 0), 0);
	return {
		title: r.title, classroomId: r.classroom_id ?? null, date, questions, marked: !!r.scoring && total > 0,
		people: r.people.map((p) => ({
			id: p.id, name: p.name, number: '', score: r.scoring ? p.score : null, max: r.scoring ? total : null, pct: null, files,
			answers: Object.fromEntries(Object.entries(p.answers ?? {}).map(([id, a]) => [id, { response: pollResponse(questions.find((q) => q.id === id)?.type ?? 'ESSAY', a), score: p.scores?.[id] ?? null, feedback: '', ai: p.feedback?.[id] ?? '' }]))
		}))
	};
}

const hash = (s: string) => {
	let h = 2166136261;
	for (let i = 0; i < s.length; i++) h = Math.imul(h ^ s.charCodeAt(i), 16777619);
	return h >>> 0;
};
/** Choices in a fixed mixed order: the teacher's order of matches and ranked items gives the answer away (D-178). */
export function mixed(cs: Choice[] | undefined, seed: string): Choice[] {
	const list = cs ?? [];
	const out = list.map((c) => ({ c, h: hash(seed + c.id) })).sort((a, b) => a.h - b.h).map((x) => x.c);
	return out.length > 1 && out.every((c, i) => c.id === list[i].id) ? [...out.slice(1), out[0]] : out;
}

/** How many ruled lines a written answer gets on a blank paper. */
export const answerLines = (q: PaperQuestion) => (q.type === 'ESSAY' ? Math.min(24, Math.max(8, Math.ceil((q.body.word_limit || 120) / 12))) : q.type === 'CODE' ? 14 : q.type === 'WORD_CLOUD' ? Math.min(5, q.body.input?.max_entries || 3) : 1);

export type FileKind = 'image' | 'pdf' | 'text' | 'word' | 'media' | 'other';
/** How an uploaded answer goes on paper. */
export function fileKind(f: { name: string; content_type: string }): FileKind {
	const ct = f.content_type.toLowerCase();
	if (/^image\/(png|jpe?g|gif|webp|bmp)/.test(ct)) return 'image';
	if (ct.startsWith('application/pdf') || /\.pdf$/i.test(f.name)) return 'pdf';
	if (ct.startsWith('audio/') || ct.startsWith('video/')) return 'media';
	if (/\.docx$/i.test(f.name)) return 'word';
	if (ct.startsWith('text/')) return 'text';
	return 'other';
}
