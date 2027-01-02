import { useQuery } from "@tanstack/react-query";

import { ResourceTable } from "@/features/resources/resource-table.tsx";
import { networksApi } from "@/lib/api/v1/networks/index.ts";

export default function Networks() {
	const query = useQuery({ queryKey: ["networks"], queryFn: () => networksApi.list() });
	return (
		<ResourceTable
			kind="networks"
			title="Networks"
			items={query.data ?? undefined}
			error={query.error}
			id={(n) => n.id}
			text={(n) => [n.name]}
			columns={[
				{ title: "Name", cell: (n) => <span className="font-mono font-medium">{n.name}</span> },
				{ title: "Driver", cell: (n) => n.driver },
				{
					title: "Subnet",
					cell: (n) => (
						<span className="font-mono">{n.ipam?.map((s) => s.subnet).join(", ") || "—"}</span>
					),
				},
			]}
			usedBy={networksApi.containers}
			remove={networksApi.delete}
			warning={(n) => ({
				title: `Delete network "${n.name}"?`,
				description: "This action cannot be undone.",
			})}
		/>
	);
}
