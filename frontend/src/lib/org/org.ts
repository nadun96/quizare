// The institution (D-171): universities, faculties, departments and batches.
export type Batch = { id: string; department_id: string; name: string; intake_year: number | null; students: number; courses: number };
export type Department = { id: string; faculty_id: string; name: string; people: number; batches: Batch[] };
export type Faculty = { id: string; university_id: string; name: string; departments: Department[] };
export type University = { id: string; name: string; short_name: string; faculties: Faculty[] };
export type BatchRef = { id: string; name: string; intake_year: number | null; path: string; students: number };
export type Placement = { department_id: string | null; batch_id: string | null };
export type Mine = { university: string; faculty: string; department: string; batch: string };

/** A batch's name with its year when the name doesn't already say it. */
export const batchLabel = (b: Pick<Batch, 'name' | 'intake_year'>) => (b.intake_year && !b.name.includes(String(b.intake_year)) ? `${b.name} (${b.intake_year})` : b.name);

/** Every department, with its place, for choosing one. */
export function departmentsOf(tree: University[]): { id: string; label: string; batches: Batch[] }[] {
	return tree.flatMap((u) => u.faculties.flatMap((f) => f.departments.map((d) => ({ id: d.id, label: `${u.short_name || u.name} · ${f.name} · ${d.name}`, batches: d.batches }))));
}

/** "Rajarata University · Management Studies · Information Systems · 2023/24": where someone is. */
export const placeLine = (m: Mine) => [m.university, m.faculty, m.department, m.batch].filter(Boolean).join(' · ');

/** Emails pasted as lines, commas or semicolons: how many there are. */
export const countEmails = (text: string) => text.split(/[\s,;]+/).filter((x) => x.includes('@')).length;
