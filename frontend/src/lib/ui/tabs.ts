/** The tab an address asks for, when it is one of the page's; else its first. */
export function tabFrom(asked: string | null | undefined, tabs: { v: string }[]): string {
	return tabs.find((t) => t.v === asked)?.v ?? tabs[0]?.v ?? '';
}

/** Where a key moves from tab i of n; null when it isn't a tab key. */
export function tabKey(key: string, i: number, n: number): number | null {
	if (key === 'ArrowRight') return (i + 1) % n;
	if (key === 'ArrowLeft') return (i + n - 1) % n;
	if (key === 'Home') return 0;
	if (key === 'End') return n - 1;
	return null;
}
