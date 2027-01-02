import { tokenStore } from "@/lib/api/client.ts";
import { api, type Schemas } from "@/lib/api/typed.ts";

function withToken(url: string): string {
	const token = tokenStore.get();
	return token ? `${url}?token=${encodeURIComponent(token)}` : url;
}

export type WorkerNode = Schemas["WorkerNode"];
export type WorkerContainer = Schemas["ContainerInfo"];
export type RegistrationToken = Schemas["WorkerRegistrationToken"];

export const agentApi = {
	listWorkers: () => api.get("/api/v1/agent/workers"),
	listContainers: (id: string) =>
		api.get("/api/v1/agent/workers/{id}/containers", { path: { id } }),
	revokeWorker: (id: string) => api.delete("/api/v1/agent/workers/{id}", { path: { id } }),
	deleteWorker: (id: string) =>
		api.delete("/api/v1/agent/workers/{id}/permanent", { path: { id } }),
	createToken: (body: Schemas["CreateTokenInputBody"]) =>
		api.post("/api/v1/agent/tokens", { body }),
	listTokens: () => api.get("/api/v1/agent/tokens"),

	// Not part of the OpenAPI document.
	workerLogsUrl: (workerId: string, containerID: string): string =>
		withToken(`/api/v1/agent/workers/${workerId}/containers/${containerID}/logs`),
};
