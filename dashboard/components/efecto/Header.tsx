import { Link } from "@tanstack/react-router";
import type { ReactNode } from "react";
import { Bar } from "./Skeleton";

interface HeaderProps {
	/** Undefined while loading. */
	trackName?: string;
	sessionNum: string;
	currentLapId: number;
	/** Undefined while the lap list loads. */
	laps?: number[];
	/** Undefined while loading. */
	lapTime?: string;
	onLapChange: (lapId: number) => void;
	lapTableOpen: boolean;
	onToggleLapTable: () => void;
	/** Controls to the left and right of the lap picker. */
	before?: ReactNode;
	after?: ReactNode;
}

export const Header = ({
	trackName,
	sessionNum,
	currentLapId,
	laps,
	lapTime,
	onLapChange,
	lapTableOpen,
	onToggleLapTable,
	before,
	after,
}: HeaderProps) => {
	const prevLap = laps?.findLast((lap) => lap < currentLapId);
	const nextLap = laps?.find((lap) => lap > currentLapId);

	// Commit on Enter/blur, not per keystroke, so typing "20" doesn't load lap 2 first
	const commitLap = (input: HTMLInputElement) => {
		const lap = Math.round(Number(input.value));
		if (laps?.includes(lap) && lap !== currentLapId) {
			onLapChange(lap);
		} else {
			input.value = String(currentLapId);
		}
	};

	return (
		<div className="flex flex-wrap items-center justify-between gap-3 whitespace-nowrap px-8 py-4 border-b border-border w-full bg-background">
			<div className="flex items-center gap-6">
				<Link to="/">
					<div className="flex items-center gap-2.5">
						<div className="w-7 h-7 rounded-md bg-primary flex items-center justify-center">
							<p className="text-primary-foreground text-xs font-bold">iR</p>
						</div>
						<p className="text-foreground text-sm font-medium tracking-tight">
							Telemetry
						</p>
						<p className="text-muted-foreground text-sm">/</p>
						<p className="text-muted-foreground text-sm">
							{trackName ?? <Bar className="w-20" />}
						</p>
					</div>
				</Link>
			</div>
			<div className="flex items-center gap-4">
				{before}
				<div className="flex items-center gap-0 rounded-lg border border-border overflow-hidden bg-card">
					<button
						type="button"
						aria-label="Previous lap"
						onClick={() => prevLap !== undefined && onLapChange(prevLap)}
						disabled={prevLap === undefined}
						className="px-2 py-1.5 flex items-center justify-center border-r border-border hover:bg-secondary transition-colors disabled:opacity-30"
					>
						<p className="text-muted-foreground text-xs">←</p>
					</button>
					<div className="flex items-center gap-2.5 px-2.5 py-1">
						<div className="flex items-baseline gap-1">
							<p className="text-muted-foreground text-xs">Lap</p>
							<input
								key={currentLapId}
								type="number"
								inputMode="numeric"
								aria-label="Lap number"
								min={laps?.[0]}
								max={laps?.at(-1)}
								defaultValue={currentLapId}
								disabled={!laps?.length}
								onFocus={(e) => e.currentTarget.select()}
								onBlur={(e) => commitLap(e.currentTarget)}
								onKeyDown={(e) => {
									if (e.key === "Enter") commitLap(e.currentTarget);
									if (e.key === "Escape") {
										e.currentTarget.value = String(currentLapId);
										e.currentTarget.blur();
									}
								}}
								className="w-[4ch] bg-secondary rounded px-1 py-0.5 border border-border text-foreground text-xs font-mono font-semibold text-center outline-none focus:border-primary [appearance:textfield] [&::-webkit-inner-spin-button]:appearance-none [&::-webkit-outer-spin-button]:appearance-none"
							/>
							<p className="text-muted-foreground text-xs font-mono min-w-[4ch]">
								/ {laps ? (laps.at(-1) ?? 0) : <Bar className="w-[2ch]" />}
							</p>
						</div>
						<div className="h-3 w-px bg-border" />
						<button
							type="button"
							aria-expanded={lapTableOpen}
							aria-controls="lap-table"
							onClick={onToggleLapTable}
							className="flex items-center gap-1.5 rounded text-xs hover:text-foreground"
						>
							<span className="min-w-[7ch] font-mono font-semibold text-emerald-500">
								{lapTime ?? <Bar className="w-[7ch]" />}
							</span>
							<span className="text-muted-foreground">
								All laps {lapTableOpen ? "▴" : "▾"}
							</span>
						</button>
					</div>
					<button
						type="button"
						aria-label="Next lap"
						onClick={() => nextLap !== undefined && onLapChange(nextLap)}
						disabled={nextLap === undefined}
						className="px-2 py-1.5 flex items-center justify-center border-l border-border hover:bg-secondary transition-colors disabled:opacity-30"
					>
						<p className="text-muted-foreground text-xs">→</p>
					</button>
				</div>
				{after}
				<div className="flex items-center gap-2">
					<div className="w-1.5 h-1.5 rounded-full bg-emerald-500" />
					<p className="text-muted-foreground text-xs whitespace-nowrap">
						Session #{sessionNum}
					</p>
				</div>
			</div>
		</div>
	);
};
