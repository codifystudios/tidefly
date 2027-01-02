import { useQuery } from "@tanstack/react-query";

import { Badge } from "@/components/ui/badge.tsx";
import { ResourceTable } from "@/features/resources/resource-table.tsx";
import { imagesApi } from "@/lib/api/v1/images/index.ts";
import { formatDate } from "@/lib/format.ts";

const short = (id: string) => id.slice(7, 19);

const size = (bytes: number) =>
	bytes > 1e9 ? `${(bytes / 1e9).toFixed(1)} GB` : `${(bytes / 1e6).toFixed(0)} MB`;

export default function Images() {
	const query = useQuery({ queryKey: ["images"], queryFn: () => imagesApi.list() });
	return (
		<ResourceTable
			kind="images"
			title="Images"
			items={query.data ?? undefined}
			error={query.error}
			id={(image) => image.id}
			text={(image) => image.tags ?? []}
			columns={[
				{
					title: "Tag",
					cell: (image) => (
						<div className="space-y-1">
							<div className="flex flex-wrap gap-1">
								{(image.tags ?? []).map((tag) => (
									<Badge key={tag} variant="secondary">
										{tag}
									</Badge>
								))}
							</div>
							<p className="font-mono text-muted-foreground">{short(image.id)}</p>
						</div>
					),
				},
				{ title: "Size", cell: (image) => size(image.size) },
				{ title: "Created", cell: (image) => formatDate(image.created) },
			]}
			usedBy={imagesApi.containers}
			// Never forced: the runtime then refuses images that a container uses.
			remove={(id) => imagesApi.delete(id)}
			warning={(image) => ({
				title: "Delete image?",
				description: `This permanently deletes ${image.tags?.[0] ?? short(image.id)}.`,
			})}
		/>
	);
}
