<script lang="ts">
	import { onDestroy } from 'svelte';
	import { tr } from '$lib/i18n/i18n.svelte';
	// A slide's presenter note (D-200), saved as it's typed. Mount it anew for
	// another slide ({#key}): leaving one saves what's still waiting.
	import { api, ApiError } from '$lib/api';

	let { presentationId, n, text, rows = 2, focus = false, onsaved }: { presentationId: string; n: number; text: string; rows?: number; focus?: boolean; onsaved: (n: number, text: string) => void } = $props();
	// svelte-ignore state_referenced_locally
	let value = $state(text);
	// svelte-ignore state_referenced_locally
	let saved = text;
	let status = $state<'' | 'waiting' | 'saved' | 'failed'>('');
	let problem = $state('');
	let timer: ReturnType<typeof setTimeout> | undefined;
	let going: Promise<void> = Promise.resolve();

	function typed() {
		status = 'waiting';
		clearTimeout(timer);
		timer = setTimeout(save, 800);
	}
	// One after another, so an older text never lands on a newer one.
	function save() {
		clearTimeout(timer);
		going = going.then(async () => {
			const now = value;
			if (now === saved) return;
			try {
				await api.put(`/api/teacher/presentations/${presentationId}/notes/${n}`, { text: now });
				saved = now;
				onsaved(n, now.trim());
				if (value === now) status = 'saved';
			} catch (e) {
				status = 'failed';
				problem = e instanceof ApiError ? (Object.values(e.fields)[0] ?? e.message) : tr("Not saved: check your connection");
			}
		});
	}
	onDestroy(save);
	const init = (el: HTMLTextAreaElement) => {
		if (focus) el.focus();
	};
</script>

<svelte:window onbeforeunload={(e) => { if (value !== saved) { save(); e.preventDefault(); } }} />

<div class="note">
	<textarea class="textarea textarea-sm w-full" {rows} maxlength="5000" bind:value oninput={typed} onblur={save} {@attach init}
		placeholder={tr("Presenter notes…")} aria-label={tr("Presenter notes for slide {0}", [n])}></textarea>
	<span class="small muted" role="status">
		{#if status === 'waiting'}{tr("Saving…")}{:else if status === 'saved'}{tr("Saved")}{:else if status === 'failed'}<span class="text-error">{problem}</span> <button type="button" class="link" onclick={save}>{tr("Try again")}</button>{/if}
	</span>
</div>

<style>
	.note { display: grid; grid-template-columns: minmax(0, 1fr); gap: 0.15rem; }
	textarea { field-sizing: content; min-height: 3.5rem; max-height: 40vh; }
	[role='status']:empty { display: none; }
</style>
