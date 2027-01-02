import type * as gen from "@/lib/api/generated/types.gen.ts";

export type WebhookTriggerType = "redeploy" | "deploy";
export type WebhookStatus = gen.WebhookDelivery["status"];
export type WebhookProvider = "github" | "gitlab" | "gitea" | "bitbucket" | "generic";

export type Webhook = gen.WebhookResponse;
export type WebhookDelivery = gen.WebhookDelivery;
export type CreateWebhookRequest = gen.WebhookCreateInputBody;
export type UpdateWebhookRequest = gen.WebhookUpdateInputBody;
