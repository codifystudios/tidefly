import { Check, Copy } from "lucide-react";
import { useState } from "react";

import { Button } from "@/components/ui/button.tsx";

export function CopyField({ label, value }: { label: string; value: string }) {
	const [copied, setCopied] = useState(false);
	return (
		<div className="space-y-1">
			<p className="text-muted-foreground">{label}</p>
			<div className="bg-muted flex items-center gap-2 rounded-md px-3 py-1">
				<code className="flex-1 font-mono break-all">{value}</code>
				<Button
					variant="ghost"
					size="icon-sm"
					aria-label={`Copy ${label}`}
					onClick={() => {
						void navigator.clipboard.writeText(value).then(() => {
							setCopied(true);
							setTimeout(() => setCopied(false), 2000);
						});
					}}
				>
					{copied ? <Check /> : <Copy />}
				</Button>
			</div>
		</div>
	);
}
