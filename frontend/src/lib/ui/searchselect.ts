// What SearchSelect shows for a search (D-193).
export type SearchOption = { value: string; label: string; group?: string };

const low = (s: string) => s.toLowerCase().replace(/\s+/g, ' ').trim();

/** The options with every word of the search in their label or group, in order. */
export function matching<T extends SearchOption>(options: T[], q: string): T[] {
	const words = low(q).split(' ').filter(Boolean);
	return options.filter((o) => {
		const text = low(o.label + ' ' + (o.group ?? ''));
		return words.every((w) => text.includes(w));
	});
}
