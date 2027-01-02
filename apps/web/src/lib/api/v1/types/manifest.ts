import type * as gen from "@/lib/api/generated/types.gen.ts";

export type ServiceStatus = "deploying" | "running" | "stopped" | "failed";

export type Service = gen.Service;
export type ServiceView = gen.ServiceView;
export type ServiceRuntimeState = gen.RuntimeView;
export type ServiceDriftState = gen.DriftView;
export type ServiceCreateRequest = gen.DeployInput;
export type ServiceUpdateRequest = gen.ServiceUpdateInputBody;
