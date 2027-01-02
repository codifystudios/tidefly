import {
	webhooksCreate,
	webhooksDelete,
	webhooksDeliveries,
	webhooksGet,
	webhooksList,
	webhooksRotate,
	webhooksUpdate,
} from "@/lib/api/generated/sdk.gen.ts";
import type * as gen from "@/lib/api/generated/types.gen.ts";

export const webhooksApi = {
	list: (pid: string) => webhooksList({ path: { pid } }),
	get: (pid: string, id: string) => webhooksGet({ path: { pid, id } }),
	create: (pid: string, body: gen.WebhookCreateInputBody) =>
		webhooksCreate({ path: { pid }, body }),
	update: (pid: string, id: string, body: gen.WebhookUpdateInputBody) =>
		webhooksUpdate({ path: { pid, id }, body }),
	delete: (pid: string, id: string) => webhooksDelete({ path: { pid, id } }),
	rotate: (pid: string, id: string) => webhooksRotate({ path: { pid, id } }),
	deliveries: (pid: string, id: string) => webhooksDeliveries({ path: { pid, id } }),
};
