export const projectColors = [
	"#6366f1",
	"#8b5cf6",
	"#ec4899",
	"#ef4444",
	"#f97316",
	"#eab308",
	"#22c55e",
	"#14b8a6",
	"#3b82f6",
	"#06b6d4",
	"#64748b",
	"#78716c",
];

export function ColorPicker({
	value,
	onChange,
}: {
	value: string;
	onChange: (color: string) => void;
}) {
	return (
		<div role="group" aria-label="Color" className="flex flex-wrap gap-2">
			{projectColors.map((color) => (
				<button
					key={color}
					type="button"
					aria-label={`Select color ${color}`}
					aria-pressed={value === color}
					className="aria-pressed:ring-ring ring-offset-background size-6 rounded-md aria-pressed:ring-2 aria-pressed:ring-offset-2"
					style={{ background: color }}
					onClick={() => onChange(color)}
				/>
			))}
		</div>
	);
}
