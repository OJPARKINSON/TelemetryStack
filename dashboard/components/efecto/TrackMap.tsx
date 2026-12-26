import type { FeatureCollection } from "geojson";
import { useMemo } from "react";

import { sectorTicks } from "../../lib/sectorTicks";
import type { TelemetryDataPoint } from "../../lib/types";
import { HoverMarker } from "../telemetry/HoverMarker";
import { MemoizedRacingLine } from "../telemetry/RacingLine";
import { SectorZoom } from "../telemetry/SectorZoom";
import type { MapStyleOption } from "../ui/map/Map";
import { NewMap as MapUI } from "../ui/map/Map";
import { MapControls } from "../ui/map/MapControls";
import { MapRoute } from "../ui/map/MapRoute";
import { Bar } from "./Skeleton";

const darkTileStyle: MapStyleOption = {
	version: 8,
	sources: {
		satellite: {
			type: "raster",
			tiles: [
				"https://cartodb-basemaps-a.global.ssl.fastly.net/dark_all/{z}/{x}/{y}.png",
			],
			tileSize: 256,
		},
	},
	layers: [
		{
			id: "satellite",
			type: "raster",
			source: "satellite",
		},
	],
};

const mapStyles = { light: darkTileStyle };

interface TrackMapProps {
	dataWithGPSCoordinates: TelemetryDataPoint[];
	racingLineData: FeatureCollection | undefined;
	sectorStartPct: number[];
	/** LapDistPct range to zoom to; the whole lap when null. */
	sectorRange: [number, number] | null;
	hoverCoordinates: { lon: number; lat: number } | null;
	loading: boolean;
}

export function TrackMap({
	dataWithGPSCoordinates,
	racingLineData,
	sectorStartPct,
	sectorRange,
	hoverCoordinates,
	loading,
}: TrackMapProps) {
	const ticks = useMemo(
		() => sectorTicks(dataWithGPSCoordinates, sectorStartPct),
		[dataWithGPSCoordinates, sectorStartPct],
	);

	const routeCoordinates = useMemo(
		() =>
			dataWithGPSCoordinates.map(
				(point) => [point?.Lon, point?.Lat] as [number, number],
			),
		[dataWithGPSCoordinates],
	);

	const speeds = useMemo(() => {
		const result: number[] = [];
		for (const p of dataWithGPSCoordinates) {
			const speed = p.Speed || 0;
			if (speed > 0) result.push(speed);
		}
		return result;
	}, [dataWithGPSCoordinates]);
	const minSpeed = speeds.length > 0 ? Math.min(...speeds) : 0;
	const maxSpeed = speeds.length > 0 ? Math.max(...speeds) : 0;

	return (
		<>
			<div className="flex items-center justify-between px-6 py-3 border-b border-border">
				<div className="flex items-center gap-3">
					<p className="text-foreground text-xs font-medium">Track Map</p>
					<div className="h-3 w-px bg-border" />
					<p className="text-muted-foreground text-xs">Color by speed</p>
				</div>
				<div className="flex items-center gap-2">
					<div className="h-1.5 w-20 rounded-full bg-linear-to-r to-emerald-400 via-yellow-400 from-red-500" />
					<p className="text-muted-foreground text-xs font-mono">
						{loading ? <Bar className="w-[2ch]" /> : minSpeed.toFixed(0)}
					</p>
					<p className="text-muted-foreground text-xs">—</p>
					<p className="text-muted-foreground text-xs font-mono">
						{loading ? <Bar className="w-[3ch]" /> : maxSpeed.toFixed(0)}
					</p>
				</div>
			</div>
			<div className="flex-1 bg-card relative overflow-hidden min-h-[500px]">
				{loading ? (
					<div className="absolute inset-0 bg-secondary/40 animate-pulse" />
				) : dataWithGPSCoordinates[0]?.Lon !== undefined ? (
					<MapUI
						center={[
							dataWithGPSCoordinates[0].Lon,
							dataWithGPSCoordinates[0].Lat,
						]}
						styles={mapStyles}
						zoom={15}
					>
						<MapRoute
							coordinates={routeCoordinates}
							color="#3b82f6"
							width={0.5}
							opacity={0}
						/>
						{racingLineData && (
							<MemoizedRacingLine dataWithGPSCoordinates={racingLineData} />
						)}
						{ticks.map((coordinates, i) => (
							<MapRoute
								// biome-ignore lint/suspicious/noArrayIndexKey: ticks are positional, one per sector start
								key={i}
								id={`sector-tick-${i}`}
								coordinates={coordinates}
								color="#ffffff"
								width={2}
								opacity={0.9}
								interactive={false}
							/>
						))}
						<SectorZoom points={dataWithGPSCoordinates} range={sectorRange} />
						<MapControls showZoom showCompass />
						{hoverCoordinates && (
							<HoverMarker
								longitude={hoverCoordinates.lon}
								latitude={hoverCoordinates.lat}
							/>
						)}
					</MapUI>
				) : (
					<div className="flex items-center justify-center h-full">
						<p className="text-muted-foreground text-sm">
							No GPS data available
						</p>
					</div>
				)}
			</div>
		</>
	);
}
