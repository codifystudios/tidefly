import type * as gen from "@/lib/api/generated/types.gen.ts";

export type ContainerStatus = gen.Container["status"];

export type Port = gen.Port;
export type Mount = gen.Mount;
export type Container = gen.Container;
export type ContainerDetails = gen.ContainerDetails;
export type ResourceLimits = gen.UpdateResourcesInputBody;
export type ResourceConfig = gen.ResourceConfig;
export type AutoscalingConfig = gen.AutoscalingConfig;
export type SystemSnapshot = gen.SystemSnapshot;
export type EnvVar = gen.EnvVar;
export type DeployStrategy = "rolling" | "recreate" | "blue-green";
export type ScalingMetric = "cpu" | "memory" | "requests";
