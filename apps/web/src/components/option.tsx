import { Check } from "lucide-react";
import type { ComponentProps, ReactNode } from "react";

type Props = Omit<ComponentProps<"button">, "title"> & {
	selected?: boolean;
	icon?: ReactNode;
	title: ReactNode;
	description?: ReactNode;
};

// A row or a tile to pick from.
export function Option({ selected, icon, title, description, className = "", ...props }: Props) {
	return (
		<button
			type="button"
			aria-pressed={selected}
			className={`hover:border-primary/60 flex w-full items-center gap-3 rounded-md border px-4 py-3 text-left transition-colors disabled:opacity-50 ${selected ? "border-primary bg-primary/10" : "bg-card"} ${className}`}
			{...props}
		>
			{icon}
			<span className="min-w-0 flex-1">
				<span className="block truncate font-medium">{title}</span>
				{description && <span className="text-muted-foreground block">{description}</span>}
			</span>
			{selected && <Check className="text-primary size-4 shrink-0" />}
		</button>
	);
}

export function Dot({ color }: { color: string }) {
	return <span className="size-2 shrink-0 rounded-full" style={{ background: color }} />;
}
