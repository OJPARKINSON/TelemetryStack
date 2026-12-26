import { createFileRoute, useNavigate } from "@tanstack/react-router";
import type { FeatureCollection } from "geojson";
import { useEffect, useState } from "react";
import useSWR from "swr";

import { DatabaseUnavailableError } from "../../components/efecto/ErrorStates";
import { Header } from "../../components/efecto/Header";
import { SessionStats } from "../../components/efecto/SessionStats";
import TelemetrySection from "../../components/efecto/TelemetrySection";
import { TrackStatsFooter } from "../../components/efecto/TrackStatsFooter";
import { useChartHover } from "../../hooks/useChartHover";
import { useTelemetryData } from "../../hooks/useTelemetryData";
import {
	fetcher,
	fetcherBR,
	type TelemetryRes,
	telemetryFetcher,
} from "../../lib/Fetch";
import { formatLapTime } from "../../lib/format";
import type { TelemetryDataPoint, TrackInfo } from "../../lib/types";

export const Route = createFileRoute("/$sessionId")({
	component: SessionPage,
	validateSearch: (
		search: Record<string, unknown>,
	): {
		lapId: number;
	} => ({
		lapId: Number(search?.lapId) || 1,
	}),
});

function SessionPage() {
	const nav = useNavigate();
	const { sessionId } = Route.useParams();
	const { lapId } = Route.useSearch();
	const currentLapId = lapId || 1;

	const {
		data: telemetryData,
		error,
		isLoading,
		isValidating,
	} = useSWR<TelemetryRes, Error>(
		`/api/sessions/${sessionId}/laps/${currentLapId}`,
		telemetryFetcher,
		{ keepPreviousData: true },
	);

	const { data: availableLaps, error: lapsError } = useSWR<
		Array<number>,
		Error
	>(`/api/sessions/${sessionId}/laps`, fetcher);

	// Undefined while the lap list loads; 0 if it failed.
	const totalLaps = lapsError ? 0 : availableLaps?.length;

	const handleLapChange = (newLapId: number) => {
		nav({
			to: ".",
			search: (prev) => ({ ...prev, lapId: newLapId }),
			replace: true,
		});
	};

	if (error) return <DatabaseUnavailableError />;

	// First load renders the same layout with placeholders, so nothing moves
	// when the data arrives.
	return (
		<SessionPageInner
			loading={isLoading || !telemetryData}
			telemetryData={telemetryData}
			isValidating={isValidating}
			sessionId={sessionId}
			currentLapId={currentLapId}
			totalLaps={totalLaps}
			onLapChange={handleLapChange}
		/>
	);
}

interface SessionPageInnerProps {
	loading: boolean;
	telemetryData: TelemetryRes | undefined;
	isValidating: boolean;
	sessionId: string;
	currentLapId: number;
	totalLaps: number | undefined;
	onLapChange: (lapId: number) => void;
}

function SessionPageInner({
	loading,
	telemetryData,
	isValidating,
	sessionId,
	currentLapId,
	totalLaps,
	onLapChange,
}: SessionPageInnerProps) {
	const [showLoading, setShowLoading] = useState(false);
	useEffect(() => {
		if (!isValidating) {
			setShowLoading(false);
			return;
		}
		const id = setTimeout(() => setShowLoading(true), 150);
		return () => clearTimeout(id);
	}, [isValidating]);

	const { hoveredIndex, handleChartHover, handleChartMouseLeave } =
		useChartHover();
	const { dataWithGPSCoordinates, trackInfo, hoverCoordinates } =
		useTelemetryData(telemetryData, sessionId, hoveredIndex);

	const { data: racingLineData } = useSWR<FeatureCollection, Error>(
		`/api/sessions/${sessionId}/laps/${currentLapId}/geojson`,
		fetcherBR,
		{ keepPreviousData: true },
	);

	// 404 for laps ingested before the Tracks table existed.
	const { data: track } = useSWR<TrackInfo, Error>(
		`/api/sessions/${sessionId}/laps/${currentLapId}/track`,
		fetcherBR,
		{ keepPreviousData: true, shouldRetryOnError: false },
	);

	const data = dataWithGPSCoordinates as TelemetryDataPoint[];

	return (
		<div className="flex flex-col bg-background border border-border w-full mx-auto min-h-screen">
			<Header
				trackName={
					loading ? undefined : trackInfo?.trackName || "Unknown Track"
				}
				sessionNum={sessionId}
				currentLapId={currentLapId}
				totalLaps={totalLaps}
				onLapChange={onLapChange}
				lapTime={loading ? undefined : formatLapTime(trackInfo?.lapTime)}
				onPrevLap={() => {
					if (currentLapId > 1) onLapChange(currentLapId - 1);
				}}
				onNextLap={() => {
					if (totalLaps && currentLapId < totalLaps)
						onLapChange(currentLapId + 1);
				}}
			/>
			<SessionStats
				data={data}
				lapTime={trackInfo?.lapTime}
				maxSpeed={trackInfo?.maxSpeed}
				loading={loading}
			/>
			{/* Zero-height anchor: the progress bar overlays content instead of pushing it down */}
			<div className="relative h-0 w-full">
				{showLoading && (
					<div className="absolute inset-x-0 top-0 z-10 h-0.5 bg-border overflow-hidden">
						<div className="h-full w-1/3 bg-primary animate-slide" />
					</div>
				)}
			</div>
			<div className="flex flex-col flex-1">
				<TelemetrySection
					dataWithGPSCoordinates={data}
					racingLineData={racingLineData}
					sectorStartPct={track?.sector_start_pct}
					lapId={currentLapId}
					hoverCoordinates={hoverCoordinates}
					hoveredIndex={hoveredIndex}
					onHover={handleChartHover}
					onMouseLeave={handleChartMouseLeave}
					loading={loading}
				/>
			</div>
			<TrackStatsFooter data={data} loading={loading} />
		</div>
	);
}
