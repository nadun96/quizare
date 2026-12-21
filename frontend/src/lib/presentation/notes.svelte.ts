/** How large presenter notes are shown (D-200), remembered on this device. */
export const SIZES = ['0.875rem', '1rem', '1.25rem', '1.5rem', '1.875rem'];
const KEY = 'presenter-note-size';

export function clampSize(v: unknown): number {
	const n = v === null || v === '' ? NaN : Number(v);
	return Number.isInteger(n) ? Math.max(0, Math.min(SIZES.length - 1, n)) : 1;
}
function read(): number {
	try {
		return clampSize(localStorage.getItem(KEY));
	} catch {
		return 1; // storage is off
	}
}
let size = $state(read());
export const noteSize = () => size;
export function setNoteSize(n: number) {
	size = clampSize(n);
	try {
		localStorage.setItem(KEY, String(size));
	} catch {
		/* storage is off: until the page closes */
	}
}
