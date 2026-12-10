<script lang="ts">
	import { tr } from '$lib/i18n/i18n.svelte';
	// Putting a person in a department and, a student, a batch (D-171).
	import { api, ApiError } from '../api';
	import { batchLabel, departmentsOf, type Placement, type University } from '../org/org';
	import { toast } from '../ui/toast.svelte';

	let { user = $bindable(null) }: { user: { id: string; name: string; role: string } | null } = $props();
	let tree = $state<University[]>([]);
	let dept = $state('');
	let batch = $state('');
	let busy = $state(false);
	const depts = $derived(departmentsOf(tree));
	const batches = $derived(depts.find((d) => d.id === dept)?.batches ?? []);

	$effect(() => {
		const u = user;
		if (!u) return;
		Promise.all([api.get<{ universities: University[] }>('/api/admin/org'), api.get<Placement>(`/api/admin/org/users/${u.id}`)]).then(([t, p]) => {
			tree = t.universities;
			dept = p.department_id ?? '';
			batch = p.batch_id ?? '';
		}, () => {});
	});
	async function save(e: SubmitEvent) {
		e.preventDefault();
		if (!user) return;
		busy = true;
		try {
			await api.put(`/api/admin/org/users/${user.id}`, { department_id: dept || null, batch_id: user.role === 'student' && batch ? batch : null });
			toast(tr("Saved"));
			user = null;
		} catch (err) {
			toast(err instanceof ApiError ? (Object.values(err.fields ?? {})[0] ?? err.message) : tr("That didn’t work. Try again."), 'error');
		} finally {
			busy = false;
		}
	}
</script>

<dialog class="modal" open={!!user} aria-labelledby="place-h">
	{#if user}
		<form class="modal-box vstack gap-3" onsubmit={save}>
			<h2 id="place-h" class="m-0 text-lg">{tr("Where {0} is", [user.name])}</h2>
			{#if !depts.length}<p class="m-0 small muted">{tr("Add your university, faculties and departments under Institution first.")}</p>{/if}
			<label class="vstack gap-1 small">{tr("Department")}
				<select class="select w-full" bind:value={dept} onchange={() => (batch = '')}><option value="">{tr("None")}</option>{#each depts as d (d.id)}<option value={d.id}>{tr(d.label)}</option>{/each}</select>
			</label>
			{#if user.role === 'student'}
				<label class="vstack gap-1 small">{tr("Batch")}
					<select class="select w-full" bind:value={batch} disabled={!dept}><option value="">{tr("None")}</option>{#each batches as b (b.id)}<option value={b.id}>{batchLabel(b)}</option>{/each}</select>
				</label>
				<p class="m-0 text-xs muted">{tr("Joining a batch enrols the student in the courses it is taught.")}</p>
			{/if}
			<div class="modal-action"><button type="button" class="btn" onclick={() => (user = null)}>{tr("Cancel")}</button><button class="btn btn-primary" disabled={busy}>{tr("Save")}</button></div>
		</form>
	{/if}
</dialog>
