import type { Webhook, WebhookDelivery } from "@/lib/api/v1/types/webhooks.ts";
import { webhooksApi } from "@/lib/api/v1/webhooks/index.ts";

export const webhookKeys = {
	all: (projectId: string) => ["webhooks", projectId] as const,
	deliveries: (projectId: string, webhookId: string) =>
		["webhooks", projectId, webhookId, "deliveries"] as const,
};

export const webhookQueries = {
	list: (projectId: string) => ({
		queryKey: webhookKeys.all(projectId),
		queryFn: async (): Promise<Webhook[]> => (await webhooksApi.list(projectId)) ?? [],
		staleTime: 30_000,
		enabled: !!projectId,
	}),
	deliveries: (projectId: string, webhookId: string) => ({
		queryKey: webhookKeys.deliveries(projectId, webhookId),
		queryFn: async (): Promise<WebhookDelivery[]> =>
			(await webhooksApi.deliveries(projectId, webhookId)) ?? [],
		staleTime: 10_000,
		enabled: !!projectId && !!webhookId,
	}),
};
