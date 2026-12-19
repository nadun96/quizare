// Cards or a list (D-189): each kind of list has a switch, and this device
// remembers the choice. Until someone chooses, a list looks as it always has,
// except that tables become cards on a phone, where columns don't fit.
export type View = 'cards' | 'list';
const KEY = 'qp:views';

function read(): Record<string, View> {
	try {
		const raw = JSON.parse(localStorage.getItem(KEY) ?? '{}') as Record<string, unknown>;
		return Object.fromEntries(Object.entries(raw ?? {}).filter((e): e is [string, View] => e[1] === 'cards' || e[1] === 'list'));
	} catch {
		return {};
	}
}

class Views {
	private chosen = $state<Record<string, View>>(read());
	private narrow = $state(false);

	constructor() {
		if (typeof matchMedia !== 'function') return;
		const m = matchMedia('(max-width: 639px)');
		this.narrow = m.matches;
		m.addEventListener?.('change', (e) => (this.narrow = e.matches));
	}
	/** How to show a list; `usual` is how it looks until someone chooses ('table': a list, cards on phones). */
	of(name: string, usual: View | 'table' = 'table'): View {
		return this.chosen[name] ?? (usual === 'table' ? (this.narrow ? 'cards' : 'list') : usual);
	}
	set(name: string, view: View) {
		this.chosen = { ...this.chosen, [name]: view };
		try {
			localStorage.setItem(KEY, JSON.stringify(this.chosen));
		} catch {
			/* private mode: the choice lasts until reload */
		}
	}
	/** Reads the choices again (tests). */
	load() {
		this.chosen = read();
	}
}

export const views = new Views();
