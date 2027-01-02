import { useQuery } from "@tanstack/react-query";

import { Detail, Panel } from "@/components/panel.tsx";
import { systemApi } from "@/lib/api/v1/system/index.ts";

const repo = "https://github.com/codifystudios/tidefly";

export function About() {
	const { data } = useQuery({ queryKey: ["system-info"], queryFn: () => systemApi.info() });
	const rows = [
		["Tidefly Version", data?.tidefly_version],
		["Runtime", data?.runtime_type],
		["Runtime Version", data?.version],
		["API Version", data?.api_version],
		["OS", data?.os],
		["Architecture", data?.architecture],
		["Memory", data && `${data.mem_used_mb} MB / ${data.mem_total_mb} MB`],
		["Containers", data && `${data.running_count} running / ${data.container_count} total`],
	] as const;

	return (
		<Panel title="About">
			{rows.map(([label, value]) => (
				<Detail key={label} label={label}>
					{value || "—"}
				</Detail>
			))}
			<div className="flex gap-4">
				<a className="underline" href={repo} target="_blank" rel="noreferrer">
					GitHub
				</a>
				<a className="underline" href={`${repo}/releases`} target="_blank" rel="noreferrer">
					Changelog
				</a>
			</div>
		</Panel>
	);
}
