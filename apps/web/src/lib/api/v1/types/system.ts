import type { Schemas } from "@/lib/api/typed.ts";

export type SystemInfo = Schemas["InfoOutputBody"];
export type SystemInfoSnapshot = Schemas["SystemInfoSnapshot"];
export type HealthResponse = Schemas["HealthOutputBody"];
export type UsedPortEntry = NonNullable<Schemas["UsedPortsOutputBody"]["ports"]>[number];
export type UsedPortsResponse = Schemas["UsedPortsOutputBody"];
export type ComponentVersion = Schemas["ComponentVersion"];
export type VersionInfo = Schemas["VersionInfo"];
