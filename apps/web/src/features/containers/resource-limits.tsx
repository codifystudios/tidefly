import { useQuery } from "@tanstack/react-query";
import { useState, type ReactNode } from "react";

import { Button } from "@/components/ui/button.tsx";
import { Input } from "@/components/ui/input.tsx";
import { LimitsNotice, Warning } from "@/components/warning.tsx";
import { containersApi } from "@/lib/api/v1/containers/index.ts";
import { systemApi } from "@/lib/api/v1/system/index.ts";
import type { ResourceLimits } from "@/lib/api/v1/types/index.ts";
import {
	cpuPresets,
	deployStrategies,
	formatMemory,
	memoryPresets,
	restartPolicies,
} from "@/lib/features/containers/resource-options.ts";

export const defaultLimits: ResourceLimits = {
	cpu_cores: 0,
	memory_mb: 0,
	memory_swap_mb: 0,
	restart_policy: "unless-stopped",
	max_retries: 0,
	replicas: 1,
	deploy_strategy: "rolling",
	autoscaling: undefined,
};

function Choices<T extends string | number | boolean>({
	label,
	hint,
	options,
	value,
	onChange,
	children,
}: {
	label: string;
	hint?: ReactNode;
	options: { label: string; value: T; disabled?: boolean }[];
	value: T | undefined;
	onChange: (value: T) => void;
	children?: ReactNode;
}) {
	return (
		<fieldset className="space-y-2">
			<legend className="mb-2 font-medium">{label}</legend>
			<div className="flex flex-wrap gap-1.5">
				{options.map((o) => (
					<Button
						key={o.label}
						type="button"
						variant={o.value === value ? "default" : "outline"}
						aria-pressed={o.value === value}
						disabled={o.disabled}
						onClick={() => onChange(o.value)}
					>
						{o.label}
					</Button>
				))}
				{children}
			</div>
			{hint && <p className="text-muted-foreground">{hint}</p>}
		</fieldset>
	);
}

// A number that no preset stands for.
const custom = (value: number, presets: { value: number }[]) =>
	value > 0 && !presets.some((p) => p.value === value) ? value : "";

type FieldsProps = {
	value: ResourceLimits;
	onChange: (value: ResourceLimits) => void;
	// The wizard offers less than the page of a container.
	compact?: boolean;
};

export function LimitFields({ value, onChange, compact = false }: FieldsProps) {
	const system = useQuery({ queryKey: ["system-info"], queryFn: () => systemApi.info() });
	const set = (next: Partial<ResourceLimits>) => onChange({ ...value, ...next });
	const memory = value.memory_mb ?? 0;

	return (
		<div className="space-y-5">
			<LimitsNotice missing={system.data?.missing_limits} subject="This server" />
			<Choices
				label="CPU Limit"
				options={cpuPresets}
				value={value.cpu_cores ?? 0}
				onChange={(cpu_cores) => set({ cpu_cores })}
			>
				<Input
					type="number"
					min="0"
					max="64"
					step="0.25"
					placeholder="Custom"
					aria-label="CPU cores"
					className="w-24"
					value={custom(value.cpu_cores ?? 0, cpuPresets)}
					onChange={(e) => {
						const cores = Number(e.target.value);
						if (cores >= 0) set({ cpu_cores: cores });
					}}
				/>
			</Choices>
			<Choices
				label="Memory Limit"
				hint={`${formatMemory(memory)}. A container that takes more is stopped.`}
				options={memoryPresets}
				value={memory}
				onChange={(memory_mb) => set({ memory_mb })}
			>
				<Input
					type="number"
					min="0"
					step="64"
					placeholder="MB"
					aria-label="Memory in MB"
					className="w-24"
					value={custom(memory, memoryPresets)}
					onChange={(e) => {
						const mb = Math.floor(Number(e.target.value));
						if (mb >= 0) set({ memory_mb: mb });
					}}
				/>
			</Choices>
			{!compact && (
				<>
					<Choices
						label="Memory Swap"
						hint="Lets the container spill onto disk when memory runs out."
						options={[
							{ label: "No swap", value: 0 },
							{ label: "Unlimited", value: -1 },
							{ label: "2× RAM", value: memory * 2 || -2, disabled: memory === 0 },
						]}
						value={value.memory_swap_mb ?? 0}
						onChange={(memory_swap_mb) => set({ memory_swap_mb })}
					/>
					<Choices
						label="Autoscaling"
						hint="Tidefly adds and removes replicas by CPU and memory load."
						options={[
							{ label: "Off", value: false },
							{ label: "On", value: true },
						]}
						value={!!value.autoscaling?.enabled}
						onChange={(on) =>
							set({
								autoscaling: on
									? { enabled: true, min: 1, max: 5, metric: "cpu", target: 70 }
									: undefined,
							})
						}
					/>
					<Choices
						label="Deploy Strategy"
						hint={deployStrategies.find((s) => s.value === value.deploy_strategy)?.detail}
						options={deployStrategies}
						value={value.deploy_strategy}
						onChange={(deploy_strategy) => set({ deploy_strategy })}
					/>
				</>
			)}
			<Choices
				label="Restart Policy"
				hint={restartPolicies.find((p) => p.value === value.restart_policy)?.detail}
				options={restartPolicies}
				value={value.restart_policy}
				onChange={(restart_policy) => set({ restart_policy })}
			/>
			{!compact && value.restart_policy === "on-failure" && (
				<div className="flex items-center gap-2">
					Max retries
					<Input
						aria-label="Max retries"
						type="number"
						min="0"
						max="100"
						className="w-20"
						value={value.max_retries ?? 0}
						onChange={(e) => set({ max_retries: Number(e.target.value) })}
					/>
					<span className="text-muted-foreground">(0 = unlimited)</span>
				</div>
			)}
		</div>
	);
}

export function ContainerLimits({ containerId, worker }: { containerId: string; worker?: string }) {
	// Never from the cache: saving old limits would undo a later change.
	const current = useQuery({
		queryKey: ["container-resources", containerId, worker],
		queryFn: () => containersApi.getResources(containerId, worker),
		staleTime: 0,
		gcTime: 0,
	});
	const [value, setValue] = useState<ResourceLimits | null>(null);
	const [savedMemory, setSavedMemory] = useState(0);
	const [saving, setSaving] = useState(false);
	const [result, setResult] = useState<{ ok: boolean; message: string } | null>(null);

	const cfg = current.data;
	if (cfg && !value) {
		setValue({
			cpu_cores: cfg.cpu_cores ?? 0,
			memory_mb: cfg.memory_mb ?? 0,
			memory_swap_mb: cfg.memory_swap_mb ?? 0,
			restart_policy: cfg.restart_policy || "unless-stopped",
			max_retries: cfg.max_retries ?? 0,
			replicas: cfg.replicas ?? 1,
			deploy_strategy: cfg.deploy_strategy ?? "rolling",
			autoscaling: cfg.autoscaling,
		});
		setSavedMemory(cfg.memory_mb ?? 0);
	}

	if (current.error) return <p className="text-destructive">{current.error.message}</p>;
	if (!value) return <p className="text-muted-foreground">Loading…</p>;

	const memory = value.memory_mb ?? 0;
	const restarts = savedMemory > 0 && memory > 0 && memory < savedMemory;

	async function save() {
		if (!value) return;
		setSaving(true);
		setResult(null);
		try {
			const done = await containersApi.updateResources(containerId, value, worker);
			setResult({
				ok: true,
				message: done.restart_required ? `${done.message} · Container restarted` : done.message,
			});
			setSavedMemory(memory);
		} catch (error) {
			setResult({
				ok: false,
				message: error instanceof Error ? error.message : "Failed to update",
			});
		} finally {
			setSaving(false);
		}
	}

	return (
		<div className="space-y-5">
			<LimitFields value={value} onChange={setValue} />
			{restarts && (
				<Warning>Reducing memory restarts the container to apply the new limit.</Warning>
			)}
			<div className="flex items-center gap-3">
				<Button disabled={saving} onClick={() => void save()}>
					{saving ? "Applying…" : restarts ? "Apply & Restart" : "Apply Changes"}
				</Button>
				{result && (
					<output className={result.ok ? "text-success" : "text-destructive"}>
						{result.message}
					</output>
				)}
			</div>
		</div>
	);
}
