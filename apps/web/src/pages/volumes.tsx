import { useQuery } from "@tanstack/react-query";

import { ResourceTable } from "@/features/resources/resource-table.tsx";
import { volumesApi } from "@/lib/api/v1/volumes/index.ts";
import { formatDate } from "@/lib/format.ts";

export default function Volumes() {
	const query = useQuery({ queryKey: ["volumes"], queryFn: () => volumesApi.list() });
	return (
		<ResourceTable
			kind="volumes"
			title="Volumes"
			items={query.data ?? undefined}
			error={query.error}
			id={(v) => v.name}
			text={(v) => [v.name, v.driver, v.mountpath ?? ""]}
			columns={[
				{ title: "Name", cell: (v) => <span className="font-mono font-medium">{v.name}</span> },
				{ title: "Driver", cell: (v) => v.driver },
				{
					title: "Mountpath",
					cell: (v) => <span className="block max-w-60 truncate font-mono">{v.mountpath}</span>,
				},
				{ title: "Created", cell: (v) => formatDate(v.created_at) },
			]}
			usedBy={volumesApi.containers}
			remove={volumesApi.delete}
			warning={(v) => ({
				title: `Delete volume "${v.name}"?`,
				description: "All data stored in this volume is permanently lost.",
			})}
		/>
	);
}
