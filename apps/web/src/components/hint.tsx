import type { ReactElement, ReactNode } from "react";

import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip.tsx";

// Says on hover and focus what an element is for.
export function Hint({ text, children }: { text: ReactNode; children: ReactElement }) {
	return (
		<Tooltip>
			<TooltipTrigger render={children} />
			<TooltipContent>{text}</TooltipContent>
		</Tooltip>
	);
}
