import {
	SiLocust,
	SiMariadb,
	SiMongodb,
	SiMysql,
	SiPostgresql,
	SiRedis,
} from "@icons-pack/react-simple-icons";
import { Box } from "lucide-react";

// Keyed by the icon a template names.
const icons: Record<string, typeof SiRedis | typeof Box> = {
	locust: SiLocust,
	mariadb: SiMariadb,
	mongodb: SiMongodb,
	mysql: SiMysql,
	postgres: SiPostgresql,
	redis: SiRedis,
};

export function TemplateIcon({ name }: { name: string }) {
	const Icon = icons[name] ?? Box;
	return (
		<span className="flex size-10 shrink-0 items-center justify-center rounded-md border bg-muted">
			<Icon className="size-5" aria-hidden />
		</span>
	);
}
