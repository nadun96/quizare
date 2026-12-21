// A quiz session's progress and results while it runs (D-198), as the server
// sends them: each question in a poll's shape, nobody named.
import type { PollKey, PollQuestion, PollResult } from '../poll/types';

export type QuestionProgress = {
	question: PollQuestion;
	code: string;
	key: PollKey | null;
	/** Students whose quiz has it, who are on it now, and who have answered it. */
	given: number;
	here: number;
	answered: number;
	/** Of those who answered; null without an answer key. */
	right_pct: number | null;
	result: PollResult;
};
export type SessionProgress = { title: string; status: string; states: Record<string, number>; questions: QuestionProgress[]; refresh_ms: number; updated_at: number };

export const share = (n: number, of: number) => (of > 0 ? Math.min(100, Math.round((n / of) * 100)) : 0);

/** How far everyone is, all questions together. */
export function overall(p: SessionProgress) {
	const joined = Object.values(p.states).reduce((a, b) => a + b, 0);
	const finished = (p.states.submitted ?? 0) + (p.states.invalidated ?? 0);
	const given = p.questions.reduce((a, q) => a + q.given, 0);
	const answered = p.questions.reduce((a, q) => a + q.answered, 0);
	return { joined, finished, pct: share(answered, given) };
}

/** Someone could still change or give an answer: showing results may help them. */
export const stillAnswering = (p: SessionProgress) => p.status !== 'ended' && overall(p).finished < overall(p).joined;
