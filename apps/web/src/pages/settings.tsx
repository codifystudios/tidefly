import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs.tsx";
import { About } from "@/features/settings/about.tsx";
import { General } from "@/features/settings/general.tsx";
import { Notifications } from "@/features/settings/notifications.tsx";
import { Smtp } from "@/features/settings/smtp.tsx";
import { useSettings } from "@/features/settings/use-settings.ts";

export default function SettingsPage() {
	const { data, error } = useSettings();
	const loading = <p className="text-muted-foreground">{error?.message ?? "Loading…"}</p>;

	return (
		<div className="mx-auto w-full max-w-2xl space-y-4">
			<h1 className="text-lg font-semibold">Settings</h1>
			<Tabs defaultValue="general">
				<TabsList>
					<TabsTrigger value="general">General</TabsTrigger>
					<TabsTrigger value="smtp">SMTP</TabsTrigger>
					<TabsTrigger value="notifications">Notifications</TabsTrigger>
					<TabsTrigger value="about">About</TabsTrigger>
				</TabsList>
				<TabsContent value="general">{data ? <General settings={data} /> : loading}</TabsContent>
				<TabsContent value="smtp">{data ? <Smtp settings={data} /> : loading}</TabsContent>
				<TabsContent value="notifications">
					{data ? <Notifications settings={data} /> : loading}
				</TabsContent>
				<TabsContent value="about">
					<About />
				</TabsContent>
			</Tabs>
		</div>
	);
}
