// A course's topics by module, for choosing among them (D-147, D-192).
import { api } from '../api';
import type { Module, Topic } from '../types';

export type TopicGroup = { module: Module; topics: Topic[] };

/** The modules that have topics, in order, with them. */
export async function courseTopics(classroomId: string): Promise<TopicGroup[]> {
	const { modules } = await api.get<{ modules: Module[] }>(`/api/teacher/classrooms/${classroomId}/modules?size=100&sort=position`);
	const found = await Promise.all(
		modules.map(async (module) => ({ module, topics: (await api.get<{ topics: Topic[] }>(`/api/teacher/modules/${module.id}/topics?size=100&sort=position`)).topics }))
	);
	return found.filter((g) => g.topics.length);
}
