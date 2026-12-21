<script lang="ts">
	import { tr } from '$lib/i18n/i18n.svelte';
	// The current slide's note beside it while presenting (D-200): to read from
	// a distance, larger or smaller, or to change on the spot.
	import Icon from '$lib/ui/Icon.svelte';
	import NoteField from './NoteField.svelte';
	import { noteSize, setNoteSize, SIZES } from './notes.svelte';

	let { presentationId, n, text, onsaved }: { presentationId: string; n: number; text: string; onsaved: (n: number, text: string) => void } = $props();
	let editing = $state(false);
</script>

<section class="card card-border bg-base-100 p-3 vstack gap-2" aria-labelledby="pn-h">
	<div class="flex items-center gap-1">
		<h2 id="pn-h" class="m-0 text-base grow">{tr("Your notes")}</h2>
		{#if !editing && text}
			<button class="btn btn-xs btn-ghost" disabled={noteSize() === 0} onclick={() => setNoteSize(noteSize() - 1)} aria-label={tr("Smaller text")} title={tr("Smaller text")}>A−</button>
			<button class="btn btn-xs btn-ghost" disabled={noteSize() === SIZES.length - 1} onclick={() => setNoteSize(noteSize() + 1)} aria-label={tr("Larger text")} title={tr("Larger text")}>A+</button>
		{/if}
		<button class="btn btn-xs" aria-pressed={editing} onclick={() => (editing = !editing)}>{#if !editing}<Icon name="pencil" size={12} />{/if}{editing ? tr("Done") : text ? tr("Edit") : tr("Add")}</button>
	</div>
	{#if editing}
		<NoteField {presentationId} {n} {text} {onsaved} rows={6} focus />
	{:else if text}
		<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
		<div class="text" style:font-size={SIZES[noteSize()]} tabindex="0" role="region" aria-label={tr("Notes for slide {0}", [n])}>{text}</div>
	{:else}
		<p class="small muted m-0">{tr("No notes for this slide.")}</p>
	{/if}
	<p class="small muted m-0">{tr("Only you see these. On a projector or shared screen, show the Screen view, not this page.")}</p>
</section>

<style>
	.text { white-space: pre-wrap; overflow-wrap: anywhere; max-height: 40vh; overflow-y: auto; line-height: 1.5; }
</style>
