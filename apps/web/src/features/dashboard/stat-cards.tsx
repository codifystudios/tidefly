import { Box, Container as ContainerIcon, Image, Network } from "lucide-react";
import { Link } from "react-router";

import { Card, CardContent } from "@/components/ui/card.tsx";
import type { Container } from "@/lib/api/v1/types/index.ts";

type Props = { containers: Container[]; images: number; volumes: number; networks: number };

export function StatCards({ containers, images, volumes, networks }: Props) {
	const running = containers.filter((c) => c.status === "running").length;
	const stopped = containers.length - running;
	const cards = [
		{
			href: "/dashboard/containers",
			icon: ContainerIcon,
			label: "Containers",
			value: containers.length,
			sub: containers.length
				? `${running} running${stopped ? ` · ${stopped} stopped` : ""}`
				: "None yet",
		},
		{
			href: "/dashboard/images",
			icon: Image,
			label: "Images",
			value: images,
			sub: "Local registry",
		},
		{
			href: "/dashboard/volumes",
			icon: Box,
			label: "Volumes",
			value: volumes,
			sub: "Persistent storage",
		},
		{
			href: "/dashboard/networks",
			icon: Network,
			label: "Networks",
			value: networks,
			sub: "Project isolation",
		},
	];

	return (
		<div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
			{cards.map((card) => (
				<Link key={card.href} to={card.href}>
					<Card className="transition-shadow hover:ring-primary/50">
						<CardContent>
							<div className="flex items-center justify-between text-muted-foreground">
								<span>{card.label}</span>
								<card.icon className="size-4" />
							</div>
							<div className="mt-2 text-2xl font-semibold tabular-nums">{card.value}</div>
							<div className="mt-1 text-muted-foreground">{card.sub}</div>
						</CardContent>
					</Card>
				</Link>
			))}
		</div>
	);
}
