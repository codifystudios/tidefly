import { Database, FileCode } from "lucide-react";
import { Link } from "react-router";

import { Button } from "@/components/ui/button.tsx";
import { ContainersList } from "@/features/containers/containers-list.tsx";

export default function Containers() {
	return (
		<div className="space-y-4">
			<div className="flex flex-wrap items-center justify-between gap-3">
				<h1 className="text-lg font-semibold">Containers</h1>
				<div className="flex gap-2">
					<Button
						variant="outline"
						nativeButton={false}
						render={<Link to="/dashboard/containers/templates" />}
					>
						<Database /> From Template
					</Button>
					<Button nativeButton={false} render={<Link to="/dashboard/containers/new" />}>
						<FileCode /> Custom Deploy
					</Button>
				</div>
			</div>
			<ContainersList />
		</div>
	);
}
