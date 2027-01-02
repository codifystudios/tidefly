import type { ComponentProps } from "react";

// A plain select: it works with the keyboard and on phones as it is.
export function NativeSelect({ className = "", ...props }: ComponentProps<"select">) {
	return (
		<select
			className={`h-8 rounded-md border border-input bg-background px-2 text-xs outline-none focus-visible:ring-1 focus-visible:ring-ring/50 disabled:opacity-50 ${className}`}
			{...props}
		/>
	);
}
