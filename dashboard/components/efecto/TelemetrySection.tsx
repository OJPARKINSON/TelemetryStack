import type { FeatureCollection } from "geojson";
import React, { useMemo, useState } from "react";

import { breakAtJumps, compareLaps } from "../../lib/compareLaps";
import { formatLapTime } from "../../lib/format";
import type { TelemetryDataPoint } from "../../lib/types";
import { SectorBar } from "./SectorBar";
import { TelemetryChartsSkeleton } from "./Skeleton";
import { TrackMap } from "./TrackMap";

const loadCharts = () => import("../ChartSection");
// Start the chunk download now, in parallel with the lap data request.
loadCharts();
const ChartSection = React.lazy(loadCharts);

// Equal thirds for laps whose track has no sector data (ingested before the Tracks table).
const DEFAULT_SECTOR_STARTS = [0, 1 / 3, 2 / 3];

interface TelemetrySectionProps {
	dataWithGPSCoordinates: TelemetryDataPoint[];
	racingLineData: FeatureCollection | undefined;
	sectorStartPct?: number[];
	lapId: number;
	hoverCoordinates: { lon: number; lat: number } | null;
	hoveredIndex: number | null;
	onHover: (index: number | null) => void;
	onMouseLeave: () => void;
	lapLabel: string;
	/** The lap to overlay; undefined while it loads or when not comparing. */
	compareData?: TelemetryDataPoint[];
	compareLabel?: string;
	/** First load: keep the full layout and show placeholders inside it. */
	loading?: boolean;
}

export default function TelemetrySection({
	dataWithGPSCoordinates,
	racingLineData,
	sectorStartPct: trackSectorStarts,
	lapId,
	hoverCoordinates,
	hoveredIndex,
	onHover,
	onMouseLeave,
	loading = false,
	lapLabel,
	compareData,
	compareLabel,
}: TelemetrySectionProps) {
	const chartData = useMemo(
		() =>
			breakAtJumps(
				compareData
					? compareLaps(dataWithGPSCoordinates, compareData)
					: dataWithGPSCoordinates,
			),
		[dataWithGPSCoordinates, compareData],
	);
	const sectorStartPct = trackSectorStarts ?? DEFAULT_SECTOR_STARTS;
	const [activeSector, setActiveSector] = useState<number | null>(null);

	// New lap starts on the full lap. Reset during render so there's no frame zoomed to the old sector.
	const [prevLapId, setPrevLapId] = useState(lapId);
	if (prevLapId !== lapId) {
		setPrevLapId(lapId);
		setActiveSector(null);
	}

	// LapDistPct is 0-100, sector_start_pct is 0-1; the last sector ends at 100.
	const sectorRange = useMemo((): [number, number] | null => {
		const start =
			activeSector === null ? undefined : sectorStartPct[activeSector];
		if (activeSector === null || start === undefined) return null;
		return [start * 100, (sectorStartPct[activeSector + 1] ?? 1) * 100];
	}, [activeSector, sectorStartPct]);

	const hasData = dataWithGPSCoordinates.length > 0;

	return (
		<div className="grid grid-cols-2 h-full w-full bg-background">
			{/* Left: Track Map */}
			<div className="flex flex-col border-r border-border flex-1 min-w-0">
				<TrackMap
					dataWithGPSCoordinates={dataWithGPSCoordinates}
					racingLineData={racingLineData}
					sectorStartPct={sectorStartPct}
					sectorRange={sectorRange}
					hoverCoordinates={hoverCoordinates}
					loading={loading}
				/>
				<SectorBar
					data={dataWithGPSCoordinates}
					sectorStartPct={sectorStartPct}
					activeSector={activeSector}
					onSectorChange={setActiveSector}
					loading={loading}
				/>
			</div>

			{/* Right: Telemetry Channels */}
			<div className="flex flex-col min-w-[400px]">
				<ChannelsHeader
					lapLabel={lapLabel}
					compareData={compareData}
					compareLabel={compareLabel}
					hoveredPoint={
						hoveredIndex === null
							? undefined
							: dataWithGPSCoordinates[hoveredIndex]
					}
				/>
				<div className="h-full overflow-y-auto px-2 py-2">
					{loading ? (
						<TelemetryChartsSkeleton />
					) : hasData ? (
						<React.Suspense fallback={<TelemetryChartsSkeleton />}>
							<ChartSection
								telemetryData={chartData}
								comparing={!!compareLabel && !!compareData?.length}
								hoveredIndex={hoveredIndex}
								onMouseLeave={onMouseLeave}
								onHover={onHover}
								xDomain={sectorRange ?? undefined}
								sectorStartPct={sectorStartPct}
							/>
						</React.Suspense>
					) : (
						<div className="flex items-center justify-center h-64">
							<p className="text-muted-foreground text-sm">
								No telemetry data available
							</p>
						</div>
					)}
				</div>
				<div className="flex items-center justify-between px-5 py-2 border-t border-border">
					<p className="text-muted-foreground text-xs font-mono">
						{(sectorRange?.[0] ?? 0).toFixed(0)}%
					</p>
					<p className="text-muted-foreground text-xs">Lap Distance</p>
					<p className="text-muted-foreground text-xs font-mono">
						{(sectorRange?.[1] ?? 100).toFixed(0)}%
					</p>
				</div>
			</div>
		</div>
	);
}

interface ChannelsHeaderProps {
	lapLabel: string;
	compareData?: TelemetryDataPoint[];
	compareLabel?: string;
	hoveredPoint?: TelemetryDataPoint;
}

function ChannelsHeader({
	lapLabel,
	compareData,
	compareLabel,
	hoveredPoint,
}: ChannelsHeaderProps) {
	return (
		<div className="flex items-center justify-between px-5 py-3 border-b border-border">
			<p className="text-foreground text-xs font-medium">Channels</p>
			{compareLabel && (
				<div className="flex items-center gap-4 text-muted-foreground text-xs">
					<span className="flex items-center gap-1.5">
						<span className="w-4 border-foreground border-t-2" />
						{lapLabel}
					</span>
					<span className="flex items-center gap-1.5">
						<span className="w-4 border-muted-foreground border-t-2 border-dashed" />
						{compareLabel}
						{!compareData
							? " (loading)"
							: compareData.length === 0 && " (no data)"}
					</span>
				</div>
			)}
			{hoveredPoint && (
				<p className="text-muted-foreground text-xs font-mono">
					{hoveredPoint.LapDistPct?.toFixed(1)}% dist ·{" "}
					{formatLapTime(hoveredPoint.LapCurrentLapTime)}
				</p>
			)}
		</div>
	);
}
