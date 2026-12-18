<script lang="ts" module>
	// Files are read a few at a time: a class can hand in hundreds.
	let running = 0;
	const waiting: (() => void)[] = [];
	async function turn<T>(work: () => Promise<T>): Promise<T> {
		if (running >= 3) await new Promise<void>((go) => waiting.push(go));
		running++;
		try {
			return await work();
		} finally {
			running--;
			waiting.shift()?.();
		}
	}
	const MAX_PAGES = 30;
	const MAX_TEXT = 40_000;
</script>

<script lang="ts">
	import { tr } from '$lib/i18n/i18n.svelte';
	// An uploaded answer on paper (D-183): the picture, each page of a PDF, the
	// words of a text or Word file; anything else by its name.
	import { onMount } from 'svelte';
	import { fmtSize } from '../poll/meta';
	import type { FileRef } from '../poll/types';
	import { fileKind } from './paper';

	let { file, files, onready }: { file: FileRef; files: string; /** Whether this is ready to print; false again when it goes. */ onready: (id: string, ok: boolean) => void } = $props();
	const kind = $derived(fileKind(file));
	const url = $derived(files + '/' + file.id);
	let images = $state<string[]>([]);
	let words = $state<string[]>([]);
	let note = $state('');

	onMount(() => {
		let gone = false;
		const id = file.id;
		const made: string[] = [];
		const add = (b: Blob) => {
			const u = URL.createObjectURL(b);
			made.push(u);
			if (!gone) images = [...images, u];
		};
		async function read() {
			if (!files || file.removed) {
				note = tr("The file is no longer kept.");
				return;
			}
			if (kind === 'media' || kind === 'other') return;
			const res = await fetch(url, { credentials: 'same-origin' });
			if (!res.ok) throw new Error(String(res.status));
			if (kind === 'image') add(await res.blob());
			else if (kind === 'pdf') {
				const { renderPdfPages } = await import('../presentation/presentation');
				const n = await renderPdfPages(await res.arrayBuffer(), MAX_PAGES, add);
				if (n > MAX_PAGES) note = tr("The first {0} of {1} pages.", [MAX_PAGES, n]);
			} else {
				const all = kind === 'word' ? await (await import('./docx')).docxParagraphs(await res.arrayBuffer()) : (await res.text()).split(/\r?\n/);
				const text = all.join('\n');
				words = text.slice(0, MAX_TEXT).split('\n');
				note = [kind === 'word' ? tr("The words of the Word document, without its pictures and layout.") : '', text.length > MAX_TEXT ? tr("Cut short: open the file for the rest.") : ''].filter(Boolean).join(' ');
			}
		}
		turn(read)
			.catch(() => (note = tr("The file couldn’t be read here. Open it from the results.")))
			.finally(() => !gone && onready(id, true));
		return () => {
			gone = true;
			onready(id, false);
			made.forEach((u) => URL.revokeObjectURL(u));
		};
	});
</script>

<figure class="file">
	<figcaption><strong>{file.name}</strong> ({fmtSize(file.size)}){#if kind === 'media'} {tr("A recording: listen or watch in the results.")}{/if} {note}</figcaption>
	{#each images as src, i (src)}<img class:page={kind === 'pdf'} {src} alt={kind === 'pdf' ? tr("{0}, page {1}", [file.name, i + 1]) : file.name} />{/each}
	{#if words.length}<div class="words">{#each words as w, i (i)}<p>{w}</p>{/each}</div>{/if}
</figure>

<style>
	.file { margin: 0.4rem 0; }
	figcaption { font-size: 0.85em; color: #444; }
	img { display: block; max-width: 100%; max-height: 24cm; margin: 0.4rem 0; border: 1px solid #ccc; break-inside: avoid; }
	.page { width: 100%; object-fit: contain; }
	.words { margin-top: 0.4rem; padding: 0.5rem 0.75rem; border-left: 3px solid #bbb; }
	.words p { margin: 0 0 0.35em; min-height: 1em; white-space: pre-wrap; overflow-wrap: anywhere; }
</style>
