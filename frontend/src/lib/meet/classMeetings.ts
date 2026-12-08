// A classroom's meetings (D-168).
import type { Meeting } from './mesh';

export type ClassMeeting = Meeting & { topic: string; attended: number; archived_at: string | null; mine: boolean };

/** How a meeting stands, for its badge. */
export function meetingState(m: Pick<ClassMeeting, 'status' | 'archived_at' | 'online'>): { label: string; tone: string } {
	if (m.archived_at) return { label: 'Archived', tone: '' };
	if (m.status === 'open') return m.online ? { label: 'Live', tone: 'badge-error' } : { label: 'Open', tone: 'badge-info' };
	return { label: 'Ended', tone: 'badge-neutral' };
}
