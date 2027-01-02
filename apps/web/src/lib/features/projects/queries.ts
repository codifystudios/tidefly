import { projectsApi } from "@/lib/api/index.ts";

export const projectKeys = {
	all: () => ["projects"] as const,
	detail: (id: string) => ["projects", id] as const,
	containers: (id: string) => ["projects", id, "containers"] as const,
	secrets: (id: string) => ["projects", id, "secrets"] as const,
};

export const projectQueries = {
	detail: (id: string) => ({
		queryKey: projectKeys.detail(id),
		queryFn: () => projectsApi.get(id),
		staleTime: 30_000,
		enabled: !!id,
	}),
	secrets: (id: string) => ({
		queryKey: projectKeys.secrets(id),
		queryFn: () => projectsApi.listSecrets(id),
		enabled: !!id,
	}),
	containers: (id: string) => ({
		queryKey: projectKeys.containers(id),
		queryFn: () => projectsApi.listContainers(id),
		staleTime: 15_000,
		enabled: !!id,
	}),
};
