import type { ComponentProps } from "react";

// A plain select: it works with the keyboard and on phones as it is.
export function NativeSelect({ className = "", ...props }: ComponentProps<"select">) {
	return (
		<select
			className={`border-input bg-background focus-visible:ring-ring/50 h-8 rounded-md border px-2 text-xs outline-none focus-visible:ring-1 disabled:opacity-50 ${className}`}
			{...props}
		/>
	);
}
