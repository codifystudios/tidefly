import { skipToken, useQuery } from "@tanstack/react-query";
import { Fragment } from "react";
import { Link, useLocation, useSearchParams } from "react-router";

import {
	Breadcrumb,
	BreadcrumbItem,
	BreadcrumbLink,
	BreadcrumbList,
	BreadcrumbPage,
	BreadcrumbSeparator,
} from "@/components/ui/breadcrumb.tsx";
import { agentApi } from "@/lib/api/v1/agent/index.ts";
import { containersApi } from "@/lib/api/v1/containers/index.ts";
import { projectsApi } from "@/lib/api/v1/projects/index.ts";

const words = (segment: string) =>
	segment
		.split("-")
		.map((w) => w.charAt(0).toUpperCase() + w.slice(1))
		.join(" ");

// The name behind an ID in the path, asked the way the page itself asks.
function useNames(segments: string[]) {
	const [search] = useSearchParams();
	const worker = search.get("worker") ?? undefined;
	const [, section, id] = segments;
	const named = id && id !== "new" && id !== "templates" ? id : undefined;

	const project = useQuery({
		queryKey: ["projects", named],
		queryFn: section === "projects" && named ? () => projectsApi.get(named) : skipToken,
	});
	const container = useQuery({
		queryKey: ["container", named, worker],
		queryFn: section === "containers" && named ? () => containersApi.get(named, worker) : skipToken,
	});
	const workers = useQuery({
		queryKey: ["workers"],
		queryFn: section === "servers" && named ? agentApi.listWorkers : skipToken,
	});

	if (!named) return {};
	const name = {
		projects: project.data?.name,
		containers: container.data?.name,
		servers: workers.data?.find((w) => w.id === named)?.name,
	}[section ?? ""];
	return { [named]: name };
}

export function Crumbs() {
	const segments = useLocation().pathname.split("/").filter(Boolean);
	const names = useNames(segments);
	return (
		<Breadcrumb>
			<BreadcrumbList>
				{segments.map((segment, i) => {
					const label = segment in names ? (names[segment] ?? "…") : words(segment);
					const href = `/${segments.slice(0, i + 1).join("/")}`;
					return (
						<Fragment key={href}>
							{i > 0 && <BreadcrumbSeparator />}
							<BreadcrumbItem>
								{i === segments.length - 1 ? (
									<BreadcrumbPage>{label}</BreadcrumbPage>
								) : (
									<BreadcrumbLink render={<Link to={href} />}>{label}</BreadcrumbLink>
								)}
							</BreadcrumbItem>
						</Fragment>
					);
				})}
			</BreadcrumbList>
		</Breadcrumb>
	);
}
