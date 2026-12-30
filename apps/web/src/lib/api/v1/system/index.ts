import { api } from "#lib/api/index.ts";
import type { SystemSnapshot } from "#lib/api/v1/types/index.ts";
import type {
	HealthResponse,
	SystemInfo,
	UsedPortsResponse,
	VersionInfo,
} from "#lib/api/v1/types/system.js";

export const systemApi = {
	health: (fetchFn?: typeof fetch) => api.get<HealthResponse>("/api/v1/system/health", fetchFn),
	info: (fetchFn?: typeof fetch) => api.get<SystemInfo>("/api/v1/system/info", fetchFn),
	usedPorts: (fetchFn?: typeof fetch) =>
		api.get<UsedPortsResponse>("/api/v1/system/ports", fetchFn),
	metrics: () => api.get<SystemSnapshot>("/api/v1/system/metrics"),
	version: () => api.get<VersionInfo>("/api/v1/system/version"),
	triggerUpdate: () =>
		api.post<{ message: string; version: string }>("/api/v1/admin/system/update"),
};
