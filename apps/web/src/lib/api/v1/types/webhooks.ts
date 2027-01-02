import type { Schemas } from "@/lib/api/typed.ts";

export type WebhookTriggerType = "redeploy" | "deploy";
export type WebhookStatus = Schemas["WebhookDelivery"]["status"];
export type WebhookProvider = "github" | "gitlab" | "gitea" | "bitbucket" | "generic";

export type Webhook = Schemas["WebhookResponse"];
export type WebhookDelivery = Schemas["WebhookDelivery"];
export type CreateWebhookRequest = Schemas["WebhookCreateInputBody"];
export type UpdateWebhookRequest = Schemas["WebhookUpdateInputBody"];
