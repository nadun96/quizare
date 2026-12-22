// A poll conducted as an exam (D-181): the rules, as the quiz made of it has them.
export type ExamRules = {
	minutes: number; // 0: no limit
	one_way: boolean;
	leaving: 'invalidate' | 'warn_then_invalidate' | 'log_only';
	warnings: number;
	shuffle_questions: boolean;
	shuffle_options: boolean;
	tries: number;
	start: 'teacher' | 'countdown';
	release: 'manual' | 'on_session_end' | 'immediate';
	show_correct: boolean;
};

export const PRESETS: Record<'strict' | 'standard' | 'relaxed', ExamRules> = {
	strict: { minutes: 60, one_way: true, leaving: 'invalidate', warnings: 0, shuffle_questions: true, shuffle_options: true, tries: 1, start: 'teacher', release: 'manual', show_correct: false },
	standard: { minutes: 60, one_way: false, leaving: 'warn_then_invalidate', warnings: 2, shuffle_questions: true, shuffle_options: false, tries: 1, start: 'countdown', release: 'on_session_end', show_correct: true },
	relaxed: { minutes: 0, one_way: false, leaving: 'log_only', warnings: 0, shuffle_questions: false, shuffle_options: false, tries: 3, start: 'countdown', release: 'immediate', show_correct: true }
};

/** The preset these rules are, or null once something was changed. */
export function presetOf(r: ExamRules): keyof typeof PRESETS | null {
	for (const [k, p] of Object.entries(PRESETS)) if ((Object.keys(p) as (keyof ExamRules)[]).every((f) => p[f] === r[f])) return k as keyof typeof PRESETS;
	return null;
}

/** The quiz settings the rules stand for. */
export function examSettings(r: ExamRules): Record<string, string | number | boolean> {
	return {
		quiz_time_limit_sec: Math.max(0, Math.round((Number(r.minutes) || 0) * 60)),
		one_way_navigation: r.one_way,
		violation_policy: r.leaving,
		...(r.leaving === 'warn_then_invalidate' ? { allowed_warnings: Math.max(1, Math.round(Number(r.warnings) || 1)) } : {}),
		question_order: r.shuffle_questions ? 'shuffled' : 'fixed',
		option_order: r.shuffle_options ? 'shuffled' : 'fixed',
		tries: Number.isFinite(Number(r.tries)) ? Math.min(50, Math.max(0, Math.round(Number(r.tries)))) : 1, // 0: no limit (D-204)
		start_mode: r.start,
		results_release: r.release,
		results_show_correct: r.show_correct
	};
}
