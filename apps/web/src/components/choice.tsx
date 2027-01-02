import {
	Select,
	SelectContent,
	SelectItem,
	SelectTrigger,
	SelectValue,
} from "@/components/ui/select.tsx";

export type Choosable = { value: string; label: string; disabled?: boolean };

type Props = {
	value: string;
	options: Choosable[];
	onChange: (value: string) => void;
	placeholder?: string;
	id?: string;
	"aria-label"?: string;
	className?: string;
};

// One of a few values, picked from a list.
export function Choice({ value, options, onChange, placeholder, className = "", ...props }: Props) {
	const known = options.some((o) => o.value === value);
	return (
		<Select
			items={options}
			value={known ? value : null}
			onValueChange={(next) => onChange(String(next ?? ""))}
		>
			<SelectTrigger className={className} {...props}>
				<SelectValue placeholder={placeholder} />
			</SelectTrigger>
			<SelectContent alignItemWithTrigger={false} align="start">
				{options.map((o) => (
					<SelectItem key={o.value} value={o.value} disabled={o.disabled}>
						{o.label}
					</SelectItem>
				))}
			</SelectContent>
		</Select>
	);
}
