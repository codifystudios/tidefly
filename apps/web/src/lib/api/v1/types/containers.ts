import type { Schemas } from "@/lib/api/typed.ts";

export type ContainerStatus = Schemas["Container"]["status"];

export type Port = Schemas["Port"];
export type Mount = Schemas["Mount"];
export type Container = Schemas["Container"];
export type ContainerDetails = Schemas["ContainerDetails"];
export type ResourceLimits = Schemas["UpdateResourcesInputBody"];
export type ResourceConfig = Schemas["ResourceConfig"];
export type AutoscalingConfig = Schemas["AutoscalingConfig"];
export type SystemSnapshot = Schemas["SystemSnapshot"];
export type EnvVar = Schemas["EnvVar"];
export type DeployStrategy = "rolling" | "recreate" | "blue-green";
export type ScalingMetric = "cpu" | "memory" | "requests";
