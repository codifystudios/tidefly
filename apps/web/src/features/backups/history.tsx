import { useMutation, useQuery } from "@tanstack/react-query";
import { Download } from "lucide-react";
import { toast } from "sonner";

import { Panel } from "@/components/panel.tsx";
import { Button } from "@/components/ui/button.tsx";
import { backupApi } from "@/lib/api/v1/backup/index.ts";
import { formatDateTime } from "@/lib/format.ts";

function size(bytes: number) {
	if (bytes <= 0) return "";
	const unit = Math.min(Math.floor(Math.log(bytes) / Math.log(1024)), 3);
	return `${Number((bytes / 1024 ** unit).toFixed(1))} ${["B", "KB", "MB", "GB"][unit]}`;
}

const color: Record<string, string> = { completed: "text-success", failed: "text-destructive" };

export function BackupHistory() {
	const backups = useQuery({ queryKey: ["backups"], queryFn: () => backupApi.listBackups() });
	const download = useMutation({
		mutationFn: (id: number) => backupApi.getDownloadUrl(id),
		onSuccess: (data) => window.open(data.url, "_blank", "noopener"),
		onError: (error) => toast.error(error.message),
	});
	const list = backups.data ?? [];

	return (
		<Panel title="Backup History">
			{list.length === 0 && (
				<p className="text-muted-foreground">
					{backups.error?.message ?? (backups.isPending ? "Loading…" : "No backups yet")}
				</p>
			)}
			{list.map((backup) => (
				<div key={backup.id} className="flex items-center gap-3 border-b pb-3 last:border-0">
					<div className="min-w-0 flex-1">
						<p className="flex gap-2">
							<span className="truncate font-mono">{backup.s3_key?.split("/").pop() || "—"}</span>
							<span className={color[backup.status] ?? "text-warning"}>{backup.status}</span>
						</p>
						<p className="flex gap-3 text-muted-foreground">
							<span>{backup.type}</span>
							<span>{size(backup.size_bytes)}</span>
							<span>{formatDateTime(backup.created_at)}</span>
						</p>
						{backup.error && <p className="truncate text-destructive">{backup.error}</p>}
					</div>
					{backup.status === "completed" && (
						<Button
							variant="outline"
							size="sm"
							disabled={download.isPending && download.variables === backup.id}
							onClick={() => download.mutate(backup.id)}
						>
							<Download /> Download
						</Button>
					)}
				</div>
			))}
		</Panel>
	);
}
