// The icon is used as a mask, so it takes the colour of the text in both themes.
export function TemplateIcon({ svg }: { svg: string }) {
	const mask = `url("data:image/svg+xml,${encodeURIComponent(svg)}") center / contain no-repeat`;
	return (
		<span className="flex size-10 shrink-0 items-center justify-center rounded-md border bg-muted">
			<span className="size-5 bg-current" style={{ mask }} aria-hidden />
		</span>
	);
}
