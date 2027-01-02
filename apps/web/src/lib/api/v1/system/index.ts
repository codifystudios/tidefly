import { api } from "@/lib/api/typed.ts";

export const systemApi = {
	health: (fetchFn?: typeof fetch) => api.get("/api/v1/system/health", { fetch: fetchFn }),
	info: (fetchFn?: typeof fetch) => api.get("/api/v1/system/info", { fetch: fetchFn }),
	usedPorts: (fetchFn?: typeof fetch) => api.get("/api/v1/system/ports", { fetch: fetchFn }),
	version: () => api.get("/api/v1/system/version"),
	triggerUpdate: () => api.post("/api/v1/admin/system/update"),
};
