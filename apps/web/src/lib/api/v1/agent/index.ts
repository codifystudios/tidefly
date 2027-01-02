import { tokenStore } from "@/lib/api/client.ts";
import {
	agentCreateToken,
	agentDeleteWorker,
	agentListTokens,
	agentListWorkerContainers,
	agentListWorkers,
	agentRevokeWorker,
	agentUpdateWorker,
} from "@/lib/api/generated/sdk.gen.ts";
import type * as gen from "@/lib/api/generated/types.gen.ts";

function withToken(url: string): string {
	const token = tokenStore.get();
	return token ? `${url}?token=${encodeURIComponent(token)}` : url;
}

export type WorkerNode = gen.WorkerNode;
export type WorkerContainer = gen.ContainerInfo;
export type RegistrationToken = gen.WorkerRegistrationToken;

export const agentApi = {
	listWorkers: () => agentListWorkers(),
	listContainers: (id: string) => agentListWorkerContainers({ path: { id } }),
	revokeWorker: (id: string) => agentRevokeWorker({ path: { id } }),
	deleteWorker: (id: string) => agentDeleteWorker({ path: { id } }),
	updateWorker: (id: string) => agentUpdateWorker({ path: { id } }),
	createToken: (body: gen.CreateTokenInputBody) => agentCreateToken({ body }),
	listTokens: () => agentListTokens(),

	// Not part of the OpenAPI document.
	workerLogsUrl: (workerId: string, containerID: string): string =>
		withToken(`/api/v1/agent/workers/${workerId}/containers/${containerID}/logs`),
};
