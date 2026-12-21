// A search box in every drop-down (D-196). The app's <select>s stay as they
// are; opening one shows our list instead of the browser's, with a search box
// that narrows it here in the page. Choosing sets the <select> and sends the
// events it would have sent, so forms and bindings notice no difference.
import { mount, unmount } from 'svelte';
import SelectPanel from './SelectPanel.svelte';
import type { SearchOption } from './searchselect';

export type PanelOption = SearchOption & { disabled: boolean };

/** Lists we don't replace: several at once, or always open. */
export const searchable = (s: HTMLSelectElement) => !s.multiple && s.size <= 1 && !s.matches(':disabled') && !s.dataset.native;

/** What the <select> offers, in order; `value` is the option's place, since two may share a value. */
export function optionsOf(s: HTMLSelectElement): PanelOption[] {
	return [...s.options].flatMap((o, i) => {
		const g = o.parentElement instanceof HTMLOptGroupElement ? o.parentElement : null;
		return o.hidden || g?.hidden ? [] : [{ value: String(i), label: o.label || o.text, group: g?.label ?? '', disabled: o.disabled || !!g?.disabled }];
	});
}

/** Chooses as the browser would: nothing happens when it's what was chosen already. */
export function choose(s: HTMLSelectElement, option: HTMLOptionElement | undefined) {
	if (!option || !s.contains(option) || option.disabled || option.selected) return;
	option.selected = true;
	s.dispatchEvent(new Event('input', { bubbles: true }));
	s.dispatchEvent(new Event('change', { bubbles: true }));
}

/** The name people know the field by. */
export function nameOf(s: HTMLSelectElement): string {
	const label = s.labels?.[0];
	if (s.getAttribute('aria-label') || !label) return s.getAttribute('aria-label') ?? '';
	const copy = label.cloneNode(true) as HTMLElement;
	copy.querySelectorAll('select, button, input').forEach((x) => x.remove());
	return (copy.textContent ?? '').replace(/\s+/g, ' ').trim();
}

let open: { select: HTMLSelectElement; close: (back?: boolean) => void } | null = null;

export function openSelect(select: HTMLSelectElement, { typed = '', touch = false } = {}) {
	open?.close(false);
	const elements = [...select.options];
	// A modal dialog makes everything outside it inert, so its lists open inside it.
	const target = select.closest('dialog') ?? document.body;
	const close = (back = true) => {
		if (open?.select !== select) return;
		open = null;
		gone.disconnect();
		unmount(panel);
		if (back && select.isConnected) select.focus();
	};
	const panel = mount(SelectPanel, {
		target,
		props: {
			select, options: optionsOf(select), value: String(select.selectedIndex), label: nameOf(select), typed, touch, onclose: close,
			onchoose: (i: number) => {
				close();
				choose(select, elements[i]);
			}
		}
	});
	const gone = new MutationObserver(() => !select.isConnected && close(false));
	gone.observe(document.body, { childList: true, subtree: true });
	open = { select, close };
}

const selectAt = (e: Event) => {
	const s = (e.target as Element | null)?.closest?.('select');
	return s && searchable(s) ? s : null;
};

/** Starts listening; returns how to stop. */
export function searchSelects(doc: Document = document): () => void {
	const toggle = (s: HTMLSelectElement, o?: { typed?: string; touch?: boolean }) => (open?.select === s ? open.close() : openSelect(s, o));
	const mouse = (e: MouseEvent) => {
		const s = selectAt(e);
		if (!s || e.button !== 0) return;
		e.preventDefault(); // the browser's own list
		toggle(s);
	};
	// A finger may be scrolling: only a tap that stayed put opens the list.
	let from: { x: number; y: number } | null = null;
	const down = (e: TouchEvent) => (from = e.touches.length === 1 ? { x: e.touches[0].clientX, y: e.touches[0].clientY } : null);
	const up = (e: TouchEvent) => {
		const s = selectAt(e);
		const t = e.changedTouches[0];
		if (!s || !from || !t || Math.hypot(t.clientX - from.x, t.clientY - from.y) > 10) return;
		e.preventDefault();
		toggle(s, { touch: true });
	};
	const key = (e: KeyboardEvent) => {
		const s = selectAt(e);
		if (!s || e.ctrlKey || e.metaKey || e.isComposing) return;
		const letter = e.key.length === 1 && e.key !== ' ' && !e.altKey;
		if (!letter && ![' ', 'ArrowDown', 'ArrowUp', 'F4'].includes(e.key)) return;
		e.preventDefault();
		openSelect(s, { typed: letter ? e.key : '' });
	};
	doc.addEventListener('mousedown', mouse, true);
	doc.addEventListener('touchstart', down, { capture: true, passive: true });
	doc.addEventListener('touchend', up, { capture: true, passive: false });
	doc.addEventListener('keydown', key, true);
	return () => {
		open?.close(false);
		doc.removeEventListener('mousedown', mouse, true);
		doc.removeEventListener('touchstart', down, true);
		doc.removeEventListener('touchend', up, true);
		doc.removeEventListener('keydown', key, true);
	};
}
