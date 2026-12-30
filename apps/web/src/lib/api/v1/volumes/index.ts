import { api } from "#lib/api/index.ts";
import type { Volume } from "#lib/api/v1/types/volumes.js";

export const volumesApi = {
	list: (fetchFn?: typeof fetch) => api.get<Volume[]>("/api/v1/volumes", fetchFn),
	containers: (name: string) =>
		api.get<{ id: string; name: string }[]>(
			`/api/v1/volumes/${encodeURIComponent(name)}/containers`
		),
	delete: (name: string, fetchFn?: typeof fetch) =>
		api.delete<void>(`/api/v1/volumes/${name}`, fetchFn),
};
