import { useQuery } from "@tanstack/react-query";

import { Button } from "@/components/ui/button.tsx";
import { Input } from "@/components/ui/input.tsx";
import { Warning } from "@/components/warning.tsx";
import { systemApi } from "@/lib/api/v1/system/index.ts";

type Props = { id: string; value: string; onChange: (value: string) => void };

export function PortInput({ id, value, onChange }: Props) {
	const ports = useQuery({
		queryKey: ["system-ports"],
		queryFn: () => systemApi.usedPorts(),
		staleTime: 10_000,
		refetchInterval: 30_000,
	});
	const used = new Map((ports.data?.ports ?? []).map((p) => [p.port, p]));
	const port = Number(value);
	const conflict = used.get(port);

	let free = port + 1;
	while (used.has(free) && free < 65535) free++;

	return (
		<>
			<Input
				id={id}
				type="number"
				min="1"
				max="65535"
				aria-invalid={!!conflict}
				value={value}
				onChange={(e) => onChange(e.target.value)}
			/>
			{conflict && (
				<Warning>
					Port {conflict.port} is allocated by <strong>{conflict.container_name}</strong>{" "}
					<Button type="button" variant="link" size="xs" onClick={() => onChange(String(free))}>
						Use {free} instead
					</Button>
				</Warning>
			)}
		</>
	);
}
