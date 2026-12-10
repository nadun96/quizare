<script lang="ts">
	import { tr } from '$lib/i18n/i18n.svelte';
	// The institution, for admins (D-171): universities, their faculties,
	// departments and batches, and putting students in a batch by email.
	import { api, ApiError } from '../api';
	import { batchLabel, countEmails, type Batch, type University } from '../org/org';
	import { confirmDialog, promptDialog } from '../ui/dialog.svelte';
	import Icon from '../ui/Icon.svelte';
	import { toast } from '../ui/toast.svelte';

	type Member = { id: string; name: string; email: string; role: string };
	let tree = $state<University[] | null>(null);
	let busy = $state(false);
	let open = $state<Batch | null>(null);
	let members = $state<Member[]>([]);
	let emails = $state('');
	let missing = $state<string[]>([]);
	const base = '/api/admin/org';

	async function load() {
		tree = (await api.get<{ universities: University[] }>(base)).universities;
		if (open) {
			const id = open.id;
			open = tree.flatMap((u) => u.faculties.flatMap((f) => f.departments.flatMap((d) => d.batches))).find((b) => b.id === id) ?? null;
		}
	}
	$effect(() => {
		load().catch(() => (tree = []));
	});

	async function run(f: () => Promise<unknown>, done?: string) {
		busy = true;
		try {
			await f();
			if (done) toast(done);
			await load();
		} catch (e) {
			toast(e instanceof ApiError ? (Object.values(e.fields ?? {})[0] ?? e.message) : tr("That didn’t work. Try again."), 'error');
		} finally {
			busy = false;
		}
	}
	const KIND_LABEL = { universities: 'university', faculties: 'faculty', departments: 'department', batches: 'batch' } as const;
	type Kind = keyof typeof KIND_LABEL;

	async function add(kind: Kind, parent?: { kind: Kind; id: string }) {
		const name = await promptDialog({ title: tr("New {0}", [tr(KIND_LABEL[kind])]), label: tr("Name"), maxlength: kind === 'batches' ? 100 : 200 });
		if (!name) return;
		const body: Record<string, unknown> = { name };
		if (kind === 'batches') {
			const y = await promptDialog({ title: tr("Intake year"), body: tr("Optional, e.g. {0}", [new Date().getFullYear()]), label: tr("Year"), allowEmpty: true, maxlength: 4 });
			if (y === null) return;
			if (y.trim()) body.intake_year = Number(y);
		}
		const path = parent ? `${base}/${parent.kind}/${parent.id}/${kind}` : `${base}/universities`;
		run(() => api.post(path, body), tr("Added"));
	}
	async function rename(kind: Kind, id: string, current: string, extra: Record<string, unknown> = {}) {
		const name = await promptDialog({ title: tr("Rename"), label: tr("Name"), value: current, maxlength: 200 });
		if (name && name !== current) run(() => api.patch(`${base}/${kind}/${id}`, { ...extra, name }), tr("Saved"));
	}
	async function remove(kind: Kind, id: string, name: string) {
		if (await confirmDialog({ title: tr("Delete “{0}”?", [name]), body: tr("Everything under it goes too. People stay, without it, and students stay in the courses they were enrolled in."), confirm: tr("Delete"), danger: true }))
			run(async () => {
				await api.del(`${base}/${kind}/${id}`);
				if (open?.id === id) open = null;
			}, tr("Deleted"));
	}
	async function openBatch(b: Batch) {
		open = b;
		missing = [];
		emails = '';
		members = (await api.get<{ members: Member[] }>(`${base}/batches/${b.id}/members`)).members;
	}
	function addMembers(e: SubmitEvent) {
		e.preventDefault();
		const b = open;
		if (!b) return;
		run(async () => {
			const r = await api.post<{ added: number; missing: string[] }>(`${base}/batches/${b.id}/members`, { emails });
			missing = r.missing;
			emails = '';
			members = (await api.get<{ members: Member[] }>(`${base}/batches/${b.id}/members`)).members;
			toast(tr("{0} added to {1}", [r.added, b.name]));
		});
	}
</script>

<div class="vstack">
	<p class="m-0 small muted">{tr("Universities have faculties, faculties have departments, and departments have batches. Teachers and students belong to a department and each student to one batch; a teacher links batches to their courses, which enrols the batch’s students.")}</p>
	<div><button class="btn btn-primary btn-sm" disabled={busy} onclick={() => add('universities')}><Icon name="plus" size={15} />{tr("University")}</button></div>
	{#if tree === null}
		<p class="small muted">{tr("Loading…")}</p>
	{:else if !tree.length}
		<p class="small muted m-0">{tr("Nothing yet. Start with your university.")}</p>
	{/if}
	<div class="grid gap-3 lg:grid-cols-[1fr_minmax(18rem,26rem)]">
		<div class="vstack gap-3">
			{#each tree ?? [] as u (u.id)}
				<section class="card card-border bg-base-100 p-4 vstack gap-2" aria-label={u.name}>
					<div class="flex flex-wrap items-center gap-2">
						<Icon name="book" size={18} /><h3 class="m-0 grow text-base">{u.name}{#if u.short_name} <span class="muted font-normal">({u.short_name})</span>{/if}</h3>
						<button class="btn btn-xs" disabled={busy} onclick={() => add('faculties', { kind: 'universities', id: u.id })}><Icon name="plus" size={12} />{tr("Faculty")}</button>
						<button class="btn btn-ghost btn-xs" disabled={busy} onclick={() => rename('universities', u.id, u.name, { short_name: u.short_name })} aria-label={tr("Rename {0}", [u.name])}><Icon name="pencil" size={12} /></button>
						<button class="btn btn-ghost btn-xs" disabled={busy} onclick={() => remove('universities', u.id, u.name)} aria-label={tr("Delete {0}", [u.name])}><Icon name="trash" size={12} /></button>
					</div>
					{#each u.faculties as f (f.id)}
						<div class="ml-3 border-l-2 border-base-300 pl-3 vstack gap-1">
							<div class="flex flex-wrap items-center gap-2">
								<strong class="grow">{f.name}</strong>
								<button class="btn btn-xs" disabled={busy} onclick={() => add('departments', { kind: 'faculties', id: f.id })}><Icon name="plus" size={12} />{tr("Department")}</button>
								<button class="btn btn-ghost btn-xs" disabled={busy} onclick={() => rename('faculties', f.id, f.name)} aria-label={tr("Rename {0}", [f.name])}><Icon name="pencil" size={12} /></button>
								<button class="btn btn-ghost btn-xs" disabled={busy} onclick={() => remove('faculties', f.id, f.name)} aria-label={tr("Delete {0}", [f.name])}><Icon name="trash" size={12} /></button>
							</div>
							{#each f.departments as d (d.id)}
								<div class="ml-3 border-l-2 border-base-300 pl-3 vstack gap-1">
									<div class="flex flex-wrap items-center gap-2">
										<span class="grow">{d.name} <span class="small muted">· {d.people === 1 ? tr("1 person") : tr("{0} people", [d.people])}</span></span>
										<button class="btn btn-xs" disabled={busy} onclick={() => add('batches', { kind: 'departments', id: d.id })}><Icon name="plus" size={12} />{tr("Batch")}</button>
										<button class="btn btn-ghost btn-xs" disabled={busy} onclick={() => rename('departments', d.id, d.name)} aria-label={tr("Rename {0}", [d.name])}><Icon name="pencil" size={12} /></button>
										<button class="btn btn-ghost btn-xs" disabled={busy} onclick={() => remove('departments', d.id, d.name)} aria-label={tr("Delete {0}", [d.name])}><Icon name="trash" size={12} /></button>
									</div>
									{#if d.batches.length}
										<div class="flex flex-wrap gap-1 ml-3">
											{#each d.batches as b (b.id)}
												<button class="btn btn-xs" class:btn-primary={open?.id === b.id} onclick={() => openBatch(b)}>{batchLabel(b)} <span class="opacity-70">· {b.students}</span></button>
											{/each}
										</div>
									{/if}
								</div>
							{/each}
						</div>
					{/each}
				</section>
			{/each}
		</div>

		{#if open}
			{@const b = open}
			<aside class="card card-border bg-base-100 p-4 vstack gap-2 self-start" aria-label={tr("Batch {0}", [b.name])}>
				<div class="flex items-center gap-2">
					<h3 class="m-0 grow text-base">{batchLabel(b)}</h3>
					<button class="btn btn-ghost btn-xs" disabled={busy} onclick={() => rename('batches', b.id, b.name, { intake_year: b.intake_year })} aria-label={tr("Rename {0}", [b.name])}><Icon name="pencil" size={12} /></button>
					<button class="btn btn-ghost btn-xs" disabled={busy} onclick={() => remove('batches', b.id, b.name)} aria-label={tr("Delete {0}", [b.name])}><Icon name="trash" size={12} /></button>
					<button class="btn btn-ghost btn-xs" onclick={() => (open = null)} aria-label={tr("Close")}><Icon name="x" size={12} /></button>
				</div>
				<p class="m-0 small muted">{b.students === 1 ? tr("1 student") : tr("{0} students", [b.students])} · {b.courses === 1 ? tr("taught 1 course") : tr("taught {0} courses", [b.courses])}</p>
				<form class="vstack gap-2" onsubmit={addMembers}>
					<label class="vstack gap-1 small">{tr("Add students by email")}
						<textarea class="textarea textarea-sm w-full" rows="4" bind:value={emails} placeholder={tr("One per line, or separated by commas")}></textarea>
					</label>
					<div class="flex items-center gap-2"><button class="btn btn-primary btn-sm" disabled={busy || !countEmails(emails)}>{tr("Add {0}", [countEmails(emails)])}</button><span class="text-xs muted">{tr("A student is in one batch; adding moves them here and enrols them in its courses.")}</span></div>
				</form>
				{#if missing.length}<p class="m-0 small text-warning">{tr("Not found, or not students: {0}", [missing.join(', ')])}</p>{/if}
				<ul class="m-0 p-0 list-none vstack gap-1 small max-h-80 overflow-auto">
					{#each members as m (m.id)}<li><strong>{m.name}</strong> <span class="muted">{m.email}</span></li>{:else}<li class="muted">{tr("Nobody yet.")}</li>{/each}
				</ul>
			</aside>
		{/if}
	</div>
</div>
