<script lang="ts">
	import { tr } from '$lib/i18n/i18n.svelte';
	// A student's answer as a teacher or the student reads it: words, code, or
	// the file itself (D-181).
	import { describeResponse } from '../answerText';
	import { fmtSize } from '../poll/meta';
	import MathText from '../richtext/MathText.svelte';
	import type { Body, QType, Response } from '../types';

	let { type, body, response, files }: { type: QType; body: Body; response: Response | null | undefined; /** Where the attempt's files are. */ files: string } = $props();
	const file = $derived(response?.input?.file);
	const url = $derived(file ? files + '/' + file.id : '');
</script>

{#if file}
	{#if file.content_type.startsWith('image/')}
		<a href={url} target="_blank" rel="noopener" class="block w-fit"><img class="pic" src={url} alt={file.name} loading="lazy" /></a>
	{:else if type === 'AUDIO'}<audio controls preload="none" src={url}></audio>
	{:else if type === 'VIDEO'}<!-- svelte-ignore a11y_media_has_caption --><video class="pic" controls preload="none" src={url}></video>{/if}
	<a class="link small" href={url} download={file.name}>{file.name}</a> <span class="small muted">{fmtSize(file.size)}</span>
{:else if type === 'CODE' && response?.input?.text}
	<pre class="code"><code>{response.input.text}</code></pre>
{:else}
	<span class="words"><MathText text={describeResponse(type, body, response)} /></span>
{/if}
{#if file?.removed}<span class="small muted">{tr("(the file was cleaned up)")}</span>{/if}

<style>
	.pic { max-width: min(100%, 30rem); max-height: 20rem; border-radius: var(--radius-field); }
	.words { white-space: pre-wrap; overflow-wrap: anywhere; }
	.code { margin: 0.25rem 0; padding: 0.6rem 0.8rem; overflow: auto; max-height: 24rem; background: var(--color-base-200); border-radius: var(--radius-field); font-size: 0.85rem; tab-size: 4; }
</style>
