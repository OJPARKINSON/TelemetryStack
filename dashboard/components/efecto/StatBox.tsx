import { Bar } from "./Skeleton";

interface StatBoxProps {
	title: string;
	stat: string;
	unit?: string;
	delta?: string;
	/** Render a placeholder in place of the value, keeping the same box size. */
	loading?: boolean;
}

export const StatBox = ({
	title,
	stat,
	unit,
	delta,
	loading,
}: StatBoxProps) => {
	return (
		<div className="flex flex-1 flex-col justify-center border-border border-r px-8 py-2 last:border-r-0">
			<p className="mb-1 font-medium text-muted-foreground text-xs">{title}</p>
			<div className="flex items-baseline gap-2">
				<p className="font-mono font-semibold text-foreground text-xl tracking-tight">
					{loading ? <Bar className="w-[6ch]" /> : stat}
				</p>
				{!loading && unit && (
					<p className="font-mono text-muted-foreground text-xs">{unit}</p>
				)}
				{!loading && delta && (
					<p className="font-mono text-emerald-500 text-xs">{delta}</p>
				)}
			</div>
		</div>
	);
};
