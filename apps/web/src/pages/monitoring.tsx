import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs.tsx";
import { AppLogsTab } from "@/features/monitoring/app-logs-tab.tsx";
import { AuditLogsTab } from "@/features/monitoring/audit-logs-tab.tsx";
import { ProxyLogsTab } from "@/features/monitoring/proxy-logs-tab.tsx";
import { SystemTab } from "@/features/monitoring/system-tab.tsx";
import { useDashboard } from "@/providers/dashboard.ts";

export default function Monitoring() {
	const { isAdmin } = useDashboard();
	return (
		<div className="space-y-4">
			<h1 className="text-lg font-semibold">Monitoring</h1>
			{/* The logs are for administrators. */}
			{isAdmin ? (
				<Tabs defaultValue="system">
					<TabsList>
						<TabsTrigger value="system">System</TabsTrigger>
						<TabsTrigger value="proxy">Proxy Logs</TabsTrigger>
						<TabsTrigger value="app">App Logs</TabsTrigger>
						<TabsTrigger value="audit">Audit Log</TabsTrigger>
					</TabsList>
					<TabsContent value="system">
						<SystemTab />
					</TabsContent>
					<TabsContent value="proxy">
						<ProxyLogsTab />
					</TabsContent>
					<TabsContent value="app">
						<AppLogsTab />
					</TabsContent>
					<TabsContent value="audit">
						<AuditLogsTab />
					</TabsContent>
				</Tabs>
			) : (
				<SystemTab />
			)}
		</div>
	);
}
