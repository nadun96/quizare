<script lang="ts">
	import { tr } from '$lib/i18n/i18n.svelte';
	// Setting a classroom's icon (D-167), for its owner: a small picture, at
	// most 256 KB, shown beside the classroom's name.
	import { api, ApiError } from '../api';
	import Icon from '../ui/Icon.svelte';
	import { toast } from '../ui/toast.svelte';
	import ClassIcon from './ClassIcon.svelte';
	import { MAX_ICON_BYTES, iconProblem } from './icon';

	let { classroomId, icon = '', onchange }: { classroomId: string; icon?: string; onchange: (icon: string) => void } = $props();
	let busy = $state(false);
	let input = $state<HTMLInputElement | null>(null);

	async function upload(e: Event) {
		const f = (e.currentTarget as HTMLInputElement).files?.[0];
		if (input) input.value = '';
		if (!f) return;
		const problem = iconProblem(f);
		if (problem) return toast(tr(problem), 'error');
		busy = true;
		try {
			const res = await fetch(`/api/teacher/classrooms/${classroomId}/icon`, { method: 'PUT', headers: { 'X-Requested-With': 'fetch', 'Content-Type': f.type || 'application/octet-stream' }, body: f, credentials: 'same-origin' });
			const data = await res.json().catch(() => ({}));
			if (!res.ok) throw new ApiError(res.status, data.code ?? 'error', data.fields?.icon ?? data.message ?? 'Upload failed', data.fields ?? {});
			onchange(data.icon);
			toast(tr("Icon saved"));
		} catch (err) {
			toast(err instanceof ApiError ? err.message : tr("Upload failed"), 'error');
		} finally {
			busy = false;
		}
	}
	async function remove() {
		busy = true;
		try {
			await api.del(`/api/teacher/classrooms/${classroomId}/icon`);
			onchange('');
			toast(tr("Icon removed"));
		} catch (err) {
			toast(err instanceof ApiError ? err.message : tr("That didn’t work. Try again."), 'error');
		} finally {
			busy = false;
		}
	}
</script>

<div class="card card-border bg-base-100 shadow-sm p-4 sm:p-6 flex flex-wrap items-center gap-4">
	<ClassIcon id={classroomId} {icon} size={64} />
	<div class="vstack gap-2 grow">
		<h3 class="m-0 text-base">{tr("Icon")}</h3>
		<p class="m-0 small muted">{tr("A small square picture shown beside the classroom’s name, for you and your students. PNG, JPEG, WebP or GIF, at most {0} KB.", [MAX_ICON_BYTES / 1024])}</p>
		<div class="flex flex-wrap gap-2">
			<label class="btn btn-sm" class:btn-disabled={busy}>
				<Icon name="upload" size={15} />{icon ? tr("Change icon") : tr("Upload an icon")}
				<input bind:this={input} type="file" class="sr-only" accept="image/png,image/jpeg,image/webp,image/gif" onchange={upload} disabled={busy} />
			</label>
			{#if icon}<button type="button" class="btn btn-sm btn-ghost" onclick={remove} disabled={busy}><Icon name="x" size={15} />{tr("Remove")}</button>{/if}
		</div>
	</div>
</div>
