import type { ResourceLimits } from "@/lib/api/v1/types/containers.ts";
import type { DeployStrategy } from "@/lib/api/v1/types/index.ts";

export const restartPolicies: {
	value: NonNullable<ResourceLimits["restart_policy"]>;
	label: string;
	desc: string;
	detail: string;
}[] = [
	{
		value: "no",
		label: "No",
		desc: "Never restart",
		detail: "Container stays stopped after it exits — you restart it manually.",
	},
	{
		value: "always",
		label: "Always",
		desc: "Always restart",
		detail: "Restarts automatically every time it stops, even if you stopped it on purpose.",
	},
	{
		value: "on-failure",
		label: "On Failure",
		desc: "Only on crash",
		detail: "Only restarts when the container crashes (non-zero exit code). Ignores manual stops.",
	},
	{
		value: "unless-stopped",
		label: "Unless Stopped",
		desc: "Recommended default",
		detail: "Restarts automatically unless you explicitly stopped it. Best for most services.",
	},
];

export const deployStrategies: {
	value: DeployStrategy;
	label: string;
	desc: string;
	detail: string;
}[] = [
	{
		value: "rolling",
		label: "Rolling",
		desc: "Zero-downtime",
		detail: "Updates one replica at a time. Your service stays online throughout the deploy.",
	},
	{
		value: "recreate",
		label: "Recreate",
		desc: "Brief downtime",
		detail:
			"Stops all running instances first, then starts the new version. Simpler but causes a short outage.",
	},
	{
		value: "blue-green",
		label: "Blue / Green",
		desc: "Instant switch",
		detail:
			"Starts the new version alongside the old one, then switches all traffic at once. Easy rollback.",
	},
];

export const memoryPresets = [
	{ label: "∞", value: 0 },
	{ label: "128 MB", value: 128 },
	{ label: "256 MB", value: 256 },
	{ label: "512 MB", value: 512 },
	{ label: "1 GB", value: 1024 },
	{ label: "2 GB", value: 2048 },
	{ label: "4 GB", value: 4096 },
];

export const cpuPresets = [
	{ label: "∞", value: 0 },
	{ label: "0.25", value: 0.25 },
	{ label: "0.5", value: 0.5 },
	{ label: "1", value: 1 },
	{ label: "2", value: 2 },
	{ label: "4", value: 4 },
];

export function formatMemory(mb: number) {
	if (mb === 0) return "Unlimited";
	if (mb >= 1024) return `${(mb / 1024).toFixed(1)} GB`;
	return `${mb} MB`;
}

export const btnBase =
	"px-3 py-1.5 rounded-md text-xs border transition-colors cursor-pointer disabled:cursor-not-allowed disabled:opacity-50 whitespace-nowrap";
export const btnActive = "bg-primary text-primary-foreground border-primary";
export const btnInactive =
	"bg-muted/50 border-border hover:border-primary/50 hover:bg-muted text-muted-foreground";
