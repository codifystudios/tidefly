import type { ReactNode } from "react";

import { Checkbox } from "@/components/ui/checkbox.tsx";

type Props = {
	label: string;
	checked: boolean;
	onChange: (checked: boolean) => void;
	children?: ReactNode;
};

// A setting that is on or off, with what it means below.
export function Check({ label, checked, onChange, children }: Props) {
	return (
		<div className="flex items-start gap-3">
			<Checkbox aria-label={label} checked={checked} onCheckedChange={onChange} />
			<div className="space-y-0.5">
				<p className="font-medium">{label}</p>
				{children && <p className="text-muted-foreground">{children}</p>}
			</div>
		</div>
	);
}
