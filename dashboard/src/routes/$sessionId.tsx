import { createFileRoute, useNavigate } from "@tanstack/react-router";
import type { FeatureCollection } from "geojson";
import { ChevronDown } from "lucide-react";
import { useEffect, useState } from "react";
import useSWR from "swr";

import { DatabaseUnavailableError } from "../../components/efecto/ErrorStates";
import { Header } from "../../components/efecto/Header";
import { LapExport } from "../../components/efecto/LapExport";
import { LapTable } from "../../components/efecto/LapTable";
import { SessionStats } from "../../components/efecto/SessionStats";
import { SessionTypeSwitch } from "../../components/efecto/SessionTypeSwitch";
import TelemetrySection from "../../components/efecto/TelemetrySection";
import { TrackEdges } from "../../components/efecto/TrackEdges";
import { TrackStatsFooter } from "../../components/efecto/TrackStatsFooter";
import { useChartHover } from "../../hooks/useChartHover";
import { usePreloadLap } from "../../hooks/usePreloadLap";
import { useTelemetryData } from "../../hooks/useTelemetryData";
import {
	fetcher,
	fetcherBR,
	type TelemetryRes,
	telemetryFetcher,
} from "../../lib/Fetch";
import { formatLapTime } from "../../lib/format";
import {
	isSessionType,
	lapUrl,
	SESSION_TYPES,
	type SessionType,
	sessionTypeLabel,
} from "../../lib/sessions";
import type {
	LapSummary,
	TelemetryDataPoint,
	TrackInfo,
} from "../../lib/types";
import { cn } from "../../lib/utils";

export const Route = createFileRoute("/$sessionId")({
	component: SessionPage,
	validateSearch: (
		search: Record<string, unknown>,
	): {
		lapId: number;
		type: SessionType;
		compareLap?: number;
		compareType?: SessionType;
		beta?: boolean;
	} => {
		const type = isSessionType(search.type) ? search.type : "RACE";
		const compareLap = Number(search.compareLap) || undefined;
		return {
			lapId: Number(search.lapId) || 1,
			type,
			compareLap,
			compareType:
				compareLap === undefined
					? undefined
					: isSessionType(search.compareType)
						? search.compareType
						: type,
			beta: search.beta === true || undefined,
		};
	},
});

function SessionPage() {
	const nav = useNavigate();
	const { sessionId } = Route.useParams();
	const { lapId, type, compareLap, compareType, beta } = Route.useSearch();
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
		lapUrl(sessionId, currentLapId, type),
		telemetryFetcher,
		// A lap loaded early or opened before shows at once, without downloading it again.
		{ keepPreviousData: true, revalidateIfStale: false },
	);
	// The neighbours wait for this lap, so they never slow it down.
	const loadedLaps = isLoading || !telemetryData ? undefined : laps;
	usePreloadLap(
		sessionId,
		loadedLaps?.find((lap) => lap > currentLapId),
		type,
	);
	usePreloadLap(
		sessionId,
		loadedLaps?.findLast((lap) => lap < currentLapId),
		type,
	);

	// Stepping onto the compared lap pauses the comparison; there is nothing to compare it with.
	const compare =
		compareLap !== undefined &&
		compareType &&
		!(compareLap === currentLapId && compareType === type)
			? { lap: compareLap, type: compareType }
			: undefined;
	const { data: compareData } = useSWR<TelemetryRes, Error>(
		compare ? lapUrl(sessionId, compare.lap, compare.type) : null,
		telemetryFetcher,
	);

	const handleLapChange = (newLapId: number) => {
		nav({
			to: ".",
			search: (prev) => ({ ...prev, lapId: newLapId }),
			replace: true,
		});
	};

	const handleCompareChange = (value: string) => {
		const [newType, newLap] = value.split(":");
		nav({
			to: ".",
			search: (prev) => ({
				...prev,
				compareLap: newLap ? Number(newLap) : undefined,
				compareType: newLap ? (newType as SessionType) : undefined,
			}),
			replace: true,
		});
	};

	if (error) return <DatabaseUnavailableError />;

	// First load renders the same layout with placeholders, so nothing moves
	// when the data arrives.
	return (
		<SessionPageInner
			loading={!telemetryData}
			showingOldLap={isLoading && !!telemetryData}
			telemetryData={telemetryData}
			isValidating={isValidating}
			sessionId={sessionId}
			currentLapId={currentLapId}
			type={type}
			laps={lapsError ? [] : laps}
			lapsByType={lapsByType}
			onLapChange={handleLapChange}
			compare={compare}
			compareData={compareData?.dataWithGPSCoordinates ?? undefined}
			onCompareChange={handleCompareChange}
			beta={beta}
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

/** `showingOldLap` is true while telemetryData is still the previous lap's. */
interface SessionPageInnerProps {
	loading: boolean;
	showingOldLap: boolean;
	telemetryData: TelemetryRes | undefined;
	isValidating: boolean;
	sessionId: string;
	currentLapId: number;
	type: SessionType;
	laps: number[] | undefined;
	lapsByType: Partial<Record<SessionType, number[]>>;
	onLapChange: (lapId: number) => void;
	compare: { lap: number; type: SessionType } | undefined;
	compareData: TelemetryDataPoint[] | undefined;
	onCompareChange: (value: string) => void;
	beta: boolean | undefined;
}

function SessionPageInner({
	loading,
	showingOldLap,
	telemetryData,
	isValidating,
	sessionId,
	currentLapId,
	type,
	laps,
	lapsByType,
	onLapChange,
	compare,
	compareData,
	onCompareChange,
	beta,
}: SessionPageInnerProps) {
	const [lapTableOpen, setLapTableOpen] = useState(false);
	useEffect(() => {
		if (!lapTableOpen) return;
		const closeOnEscape = (e: KeyboardEvent) => {
			// The export dialog and the lap number input have their own Escape.
			if (e.key !== "Escape" || (e.target as Element).closest("dialog, input"))
				return;
			// Closing removes the focused lap button, so hand focus back to the toggle.
			if (document.activeElement?.closest("#lap-table")) {
				document
					.querySelector<HTMLElement>('[aria-controls="lap-table"]')
					?.focus();
			}
			setLapTableOpen(false);
		};
		document.addEventListener("keydown", closeOnEscape);
		return () => document.removeEventListener("keydown", closeOnEscape);
	}, [lapTableOpen]);
	const { data: lapSummaries, error: lapSummariesError } = useSWR<
		LapSummary[],
		Error
	>(`/api/sessions/${sessionId}/laps/summary?type=${type}`, fetcher);
	// The ticks run from the start of the recording, so prefer iRacing's own time.
	const officialTime = lapSummaries?.find(
		(l) => l.lap_id === currentLapId,
	)?.lap_time;
	const lapTimeLoading =
		loading ||
		(!lapSummaries && !lapSummariesError) ||
		(showingOldLap && !officialTime);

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
		lapUrl(sessionId, currentLapId, type, "/geojson"),
		fetcherBR,
		{ keepPreviousData: true, revalidateIfStale: false },
	);

	// 404 for laps ingested before the Tracks table existed.
	const { data: track } = useSWR<TrackInfo, Error>(
		`/api/sessions/${sessionId}/laps/${currentLapId}/track`,
		fetcherBR,
		{ keepPreviousData: true, shouldRetryOnError: false },
	);

	const data = dataWithGPSCoordinates as TelemetryDataPoint[];
	const lapTime = officialTime ?? trackInfo?.lapTime;
	// The header already names the session type, so only spell it out across types.
	const lapName = (lapType: SessionType, lap: number) =>
		compare && compare.type !== type
			? `${sessionTypeLabel(lapType)} lap ${lap}`
			: `Lap ${lap}`;

	return (
		<div className="mx-auto flex min-h-screen w-full flex-col border border-border bg-background">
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
						<div className="relative">
							<select
								aria-label="Compare"
								value={compare ? `${compare.type}:${compare.lap}` : ""}
								onChange={(e) => onCompareChange(e.currentTarget.value)}
								className="appearance-none rounded-md border border-border bg-card py-1.5 pr-7 pl-2 text-foreground text-xs"
							>
								<option value="">Compare</option>
								{SESSION_TYPES.map(({ type: optionType, label }) => (
									<optgroup key={optionType} label={label}>
										{lapsByType[optionType]
											?.filter(
												(lap) => optionType !== type || lap !== currentLapId,
											)
											.map((lap) => (
												<option key={lap} value={`${optionType}:${lap}`}>
													Lap {lap}
												</option>
											))}
									</optgroup>
								))}
							</select>
							<ChevronDown className="pointer-events-none absolute top-1/2 right-2 h-3 w-3 -translate-y-1/2 text-muted-foreground" />
						</div>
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
			{/* Greys the old lap with CSS, so the charts and map don't redraw for it */}
			<div
				aria-busy={showingOldLap}
				className={cn(
					"flex flex-1 flex-col transition duration-150",
					showingOldLap && "opacity-50 grayscale",
				)}
			>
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
						<div className="absolute inset-x-0 top-0 z-10 h-0.5 overflow-hidden bg-border">
							<div className="h-full w-1/3 animate-slide bg-primary" />
						</div>
					)}
				</div>
				<div className="flex flex-1 flex-col">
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
						lapLabel={lapName(type, currentLapId)}
						compareData={compareData}
						compareLabel={compare && lapName(compare.type, compare.lap)}
						mapOverlay={beta && <TrackEdges trackName={trackInfo?.trackName} />}
					/>
				</div>
				<TrackStatsFooter data={data} loading={loading} />
			</div>
		</div>
	);
}
