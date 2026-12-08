// Classroom icons (D-167).
export const MAX_ICON_BYTES = 256 * 1024;
const TYPES = ['image/png', 'image/jpeg', 'image/webp', 'image/gif'];

/** Why a file can't be a classroom icon, or '' when it can. */
export function iconProblem(f: Pick<File, 'size' | 'type'>): string {
	if (f.type && !TYPES.includes(f.type)) return 'Use a PNG, JPEG, WebP or GIF picture';
	if (f.size > MAX_ICON_BYTES) return 'Icons must be 256 KB or smaller';
	return '';
}
