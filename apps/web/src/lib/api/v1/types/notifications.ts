import type { Schemas } from "@/lib/api/typed.ts";

export type Notification = Schemas["Notification"];
export type NotificationCount = Schemas["CountOutputBody"];
export type NotificationSeverity = Notification["severity"];
