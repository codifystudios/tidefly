import { api } from "@/lib/api/typed.ts";

const acknowledge = (id: string) =>
	api.post("/api/v1/notifications/{id}/acknowledge", { path: { id } });

export const notificationsApi = {
	list: () => api.get("/api/v1/notifications"),
	listAll: () => api.get("/api/v1/notifications/all"),
	count: () => api.get("/api/v1/notifications/count"),
	acknowledge,
	acknowledgeAll: (ids: string[]) => Promise.all(ids.map(acknowledge)),
	delete: (id: string) => api.delete("/api/v1/notifications/{id}", { path: { id } }),
	clearAcknowledged: () => api.delete("/api/v1/notifications/acknowledged"),
};
