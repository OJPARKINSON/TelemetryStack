import { createFileRoute, useNavigate } from "@tanstack/react-router";
import type { FeatureCollection } from "geojson";
import { useEffect, useState } from "react";
import useSWR from "swr";

import { DatabaseUnavailableError } from "../../components/efecto/ErrorStates";
import { Header } from "../../components/efecto/Header";
import { LapExport } from "../../components/efecto/LapExport";
import { LapTable } from "../../components/efecto/LapTable";
import { SessionStats } from "../../components/efecto/SessionStats";
import { SessionTypeSwitch } from "../../components/efecto/SessionTypeSwitch";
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
import { isSessionType, type SessionType } from "../../lib/sessions";
import type {
	LapSummary,
	TelemetryDataPoint,
	TrackInfo,
} from "../../lib/types";

export const Route = createFileRoute("/$sessionId")({
	component: SessionPage,
	validateSearch: (
		search: Record<string, unknown>,
	): {
		lapId: number;
		type: SessionType;
	} => ({
		lapId: Number(search.lapId) || 1,
		type: isSessionType(search.type) ? search.type : "RACE",
	}),
});

function SessionPage() {
	const nav = useNavigate();
	const { sessionId } = Route.useParams();
	const { lapId, type } = Route.useSearch();
	const { lapsByType, lapsError } = useSessionLaps(sessionId);
	const laps = lapsByType[type];
	// A lap this session type doesn't have opens its first lap instead.
	const currentLapId = laps?.length && !laps.includes(lapId) ? laps[0] : lapId;

	const {
		data: telemetryData,
		error,
		isLoading,
		isValidating,
	} = useSWR<TelemetryRes, Error>(
		`/api/sessions/${sessionId}/laps/${currentLapId}?type=${type}`,
		telemetryFetcher,
		{ keepPreviousData: true },
	);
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
			type={type}
			laps={lapsError ? [] : laps}
			lapsByType={lapsByType}
			onLapChange={handleLapChange}
		/>
	);
}

/** Lap numbers of every session type; a type stays undefined until its list has loaded. */
function useSessionLaps(sessionId: string) {
	const url = (type: SessionType) =>
		`/api/sessions/${sessionId}/laps?type=${type}`;
	const practice = useSWR<number[], Error>(url("PRACTICE"), fetcher);
	const quali = useSWR<number[], Error>(url("QUALIFY"), fetcher);
	const race = useSWR<number[], Error>(url("RACE"), fetcher);
	const lapsByType: Partial<Record<SessionType, number[]>> = {
		PRACTICE: practice.data,
		QUALIFY: quali.data,
		RACE: race.data,
	};
	return {
		lapsByType,
		lapsError: practice.error ?? quali.error ?? race.error,
	};
}

interface SessionPageInnerProps {
	loading: boolean;
	telemetryData: TelemetryRes | undefined;
	isValidating: boolean;
	sessionId: string;
	currentLapId: number;
	type: SessionType;
	laps: number[] | undefined;
	lapsByType: Partial<Record<SessionType, number[]>>;
	onLapChange: (lapId: number) => void;
}

function SessionPageInner({
	loading,
	telemetryData,
	isValidating,
	sessionId,
	currentLapId,
	type,
	laps,
	lapsByType,
	onLapChange,
}: SessionPageInnerProps) {
	const [lapTableOpen, setLapTableOpen] = useState(false);
	const { data: lapSummaries, error: lapSummariesError } = useSWR<
		LapSummary[],
		Error
	>(`/api/sessions/${sessionId}/laps/summary?type=${type}`, fetcher);
	// The ticks run from the start of the recording, so prefer iRacing's own time.
	const officialTime = lapSummaries?.find(
		(l) => l.lap_id === currentLapId,
	)?.lap_time;
	const lapTimeLoading = loading || (!lapSummaries && !lapSummariesError);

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
		`/api/sessions/${sessionId}/laps/${currentLapId}/geojson?type=${type}`,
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
	const lapTime = officialTime ?? trackInfo?.lapTime;
	return (
		<div className="flex flex-col bg-background border border-border w-full mx-auto min-h-screen">
			<Header
				trackName={
					loading ? undefined : trackInfo?.trackName || "Unknown Track"
				}
				sessionNum={sessionId}
				currentLapId={currentLapId}
				laps={laps}
				onLapChange={onLapChange}
				lapTime={lapTimeLoading ? undefined : formatLapTime(lapTime)}
				lapTableOpen={lapTableOpen}
				onToggleLapTable={() => setLapTableOpen((open) => !open)}
				before={
					<SessionTypeSwitch
						sessionId={sessionId}
						laps={{
							PRACTICE: lapsByType.PRACTICE?.length,
							QUALIFY: lapsByType.QUALIFY?.length,
							RACE: lapsByType.RACE?.length,
						}}
						active={type}
					/>
				}
				after={
					<>
						<LapExport sessionId={sessionId} lapId={currentLapId} type={type} />
					</>
				}
			/>
			{/* Zero-height anchor, like the progress bar below */}
			<div className="relative h-0 w-full">
				{lapTableOpen && (
					<LapTable
						laps={lapSummaries}
						failed={!!lapSummariesError}
						type={type}
						currentLapId={currentLapId}
						onLapChange={onLapChange}
					/>
				)}
			</div>
			<SessionStats
				data={data}
				lapTime={lapTime}
				maxSpeed={trackInfo?.maxSpeed}
				loading={loading}
				lapTimeLoading={lapTimeLoading}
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
