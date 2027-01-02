import { Box, Container as ContainerIcon, Image, Network } from "lucide-react";
import { Link } from "react-router";

import { Hint } from "@/components/hint.tsx";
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
			hint: "What runs for your projects",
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
			hint: "Images Tidefly pulled or built",
		},
		{
			href: "/dashboard/volumes",
			icon: Box,
			label: "Volumes",
			value: volumes,
			sub: "Persistent storage",
			hint: "Data that stays when a container is replaced",
		},
		{
			href: "/dashboard/networks",
			icon: Network,
			label: "Networks",
			value: networks,
			sub: "Project isolation",
			hint: "Each project has its own; only its services reach each other",
		},
	];

	return (
		<div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
			{cards.map((card) => (
				<Hint key={card.href} text={card.hint}>
					<Link to={card.href} className="group">
						<Card className="h-full transition-all group-hover:-translate-y-0.5 group-hover:ring-primary/50">
							<CardContent>
								<div className="flex items-center justify-between text-muted-foreground">
									<span>{card.label}</span>
									<span className="rounded-md bg-primary/10 p-1.5 text-primary">
										<card.icon className="size-4" />
									</span>
								</div>
								<div className="mt-1 text-3xl font-semibold tabular-nums">{card.value}</div>
								<div className="mt-1 text-muted-foreground">{card.sub}</div>
							</CardContent>
						</Card>
					</Link>
				</Hint>
			))}
		</div>
	);
}
