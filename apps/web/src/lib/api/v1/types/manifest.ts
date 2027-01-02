import type { Schemas } from "@/lib/api/typed.ts";

export type ServiceStatus = "deploying" | "running" | "stopped" | "failed";

export type Service = Schemas["Service"];
export type ServiceView = Schemas["ServiceView"];
export type ServiceRuntimeState = Schemas["RuntimeView"];
export type ServiceDriftState = Schemas["DriftView"];
export type ServiceCreateRequest = Schemas["DeployInput"];
export type ServiceUpdateRequest = Schemas["ServiceUpdateInputBody"];
