import { describe, expect, it } from 'vitest';
import { meetingState } from './classMeetings';

describe('a classroom’s meetings (D-168)', () => {
	it('says how each stands', () => {
		expect(meetingState({ status: 'open', archived_at: null, online: 3 }).label).toBe('Live');
		expect(meetingState({ status: 'open', archived_at: null, online: 0 }).label).toBe('Open');
		expect(meetingState({ status: 'ended', archived_at: null, online: 0 }).label).toBe('Ended');
		expect(meetingState({ status: 'ended', archived_at: '2026-12-01T10:00:00Z', online: 0 }).label).toBe('Archived');
	});
});
