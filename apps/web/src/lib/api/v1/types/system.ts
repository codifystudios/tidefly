import type * as gen from "@/lib/api/generated/types.gen.ts";

export type SystemInfo = gen.InfoOutputBody;
export type SystemInfoSnapshot = gen.SystemInfoSnapshot;
export type HealthResponse = gen.HealthOutputBody;
export type UsedPortEntry = NonNullable<gen.UsedPortsOutputBody["ports"]>[number];
export type UsedPortsResponse = gen.UsedPortsOutputBody;
export type ComponentVersion = gen.ComponentVersion;
export type VersionInfo = gen.VersionInfo;
