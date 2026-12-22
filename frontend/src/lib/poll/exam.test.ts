import { describe, expect, it } from 'vitest';
import { describeKey, describeResponse } from '../answerText';
import { holdsAnswer } from '../dragAnswer';
import { examSettings, PRESETS, presetOf } from './exam';

describe('a poll as an exam (D-181)', () => {
	it('turns the rules into quiz settings', () => {
		expect(examSettings(PRESETS.strict)).toMatchObject({ quiz_time_limit_sec: 3600, one_way_navigation: true, violation_policy: 'invalidate', tries: 1, start_mode: 'teacher', results_release: 'manual' });
		expect(examSettings(PRESETS.strict)).not.toHaveProperty('allowed_warnings');
		expect(examSettings({ ...PRESETS.standard, warnings: 0, minutes: 1.5 })).toMatchObject({ allowed_warnings: 1, quiz_time_limit_sec: 90 });
	});
	it('allows unlimited tries (D-204)', () => {
		expect(examSettings({ ...PRESETS.relaxed, tries: 0 }).tries).toBe(0);
		expect(examSettings({ ...PRESETS.relaxed, tries: 80 }).tries).toBe(50);
		expect(examSettings({ ...PRESETS.relaxed, tries: Number.NaN }).tries).toBe(1);
	});
	it('knows when a preset was changed', () => {
		expect(presetOf({ ...PRESETS.relaxed })).toBe('relaxed');
		expect(presetOf({ ...PRESETS.relaxed, tries: 2 })).toBeNull();
	});
	it('puts answers of the shared types in words', () => {
		const rows = [{ id: 'row1', text: 'Fun' }, { id: 'row2', text: 'Clear' }];
		expect(describeResponse('LIKERT', { input: { rows, scale: ['No', 'Maybe', 'Yes'] } }, { input: { rows: { row1: '3' } } })).toBe('Fun: Yes');
		const cols = [{ id: 'col1', text: 'A' }, { id: 'col2', text: 'B' }];
		expect(describeResponse('MATRIX', { input: { rows, columns: cols, mode: 'multi' } }, { input: { multi: { row2: ['col1', 'col2'] } } })).toBe('Clear: A, B');
		expect(describeResponse('NUMBER', { input: { unit: 'kg' } }, { input: { number: 0 } })).toBe('0 kg');
		expect(describeResponse('FILE', { input: {} }, { input: {} })).toBe('—');
		expect(describeKey('NUMBER', { input: { unit: 'kg' } }, { input: { value: 5, tolerance: 1 } })).toBe('5 ± 1 kg');
		expect(describeKey('RATING', { input: {} }, { any: true })).toContain('Any answer');
	});
	it('sees whether a shared type is answered', () => {
		expect(holdsAnswer({ input: { number: 0 } })).toBe(true);
		expect(holdsAnswer({ input: { rows: {} } })).toBe(false);
		expect(holdsAnswer({ input: { text: ' ' } })).toBe(false);
	});
});
