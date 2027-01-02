import { useQuery } from "@tanstack/react-query";

import { BackupHistory } from "@/features/backups/history.tsx";
import { PostgresDump } from "@/features/backups/postgres.tsx";
import { S3Settings } from "@/features/backups/s3-config.tsx";
import { backupApi } from "@/lib/api/v1/backup/index.ts";

export default function Backups() {
	const config = useQuery({ queryKey: ["backups-config"], queryFn: () => backupApi.getConfig() });

	return (
		<div className="mx-auto w-full max-w-2xl space-y-4">
			<h1 className="text-lg font-semibold">Backups</h1>
			{config.data ? (
				<S3Settings config={config.data} />
			) : (
				<p className="text-muted-foreground">{config.error?.message ?? "Loading…"}</p>
			)}
			<PostgresDump />
			<BackupHistory />
		</div>
	);
}
