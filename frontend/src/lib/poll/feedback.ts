// AI feedback on poll answers (D-182).
export type PollAI = { guidance?: string; rubric?: string };
export type Feedback = { status: 'pending' | 'held' | 'done' | 'failed'; text?: string; ahead?: number };
export type FeedbackCount = { waiting: number; done: number; failed: number; none: number; error?: string };
export type FeedbackState = { has_key: boolean; questions: Record<string, FeedbackCount> };

/** Seconds until a waiting page asks again: soon when near the front, less often further back. Null: nothing to wait for. */
export function nextCheck(feedback: Record<string, Feedback>): number | null {
	const waiting = Object.values(feedback).filter((f) => f.status === 'pending');
	if (!waiting.length) return null;
	return Math.min(15, 3 + Math.min(...waiting.map((f) => f.ahead ?? 0)) / 2);
}
