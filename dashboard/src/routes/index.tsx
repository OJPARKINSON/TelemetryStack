import { createFileRoute, Link } from "@tanstack/react-router";
import { useMemo, useState } from "react";
import useSWR from "swr";
import { DatabaseConnectionError } from "../../components/efecto/ErrorStates";
import { StatBox } from "../../components/efecto/StatBox";
import SessionSelector, {
	SessionSelectorSkeleton,
} from "../../components/SessionSelector";
import { fetcher } from "../../lib/Fetch";
import {
	groupSessions,
	type Session,
	type SessionRow,
} from "../../lib/sessions";

function RouteComponent() {
	const { data, error, isLoading } = useSWR<SessionRow[], Error>(
		"/api/sessions",
		fetcher,
	);
	const [activeTrack, setActiveTrack] = useState<string | null>(null);

	const sessions = useMemo(() => groupSessions(data ?? []), [data]);
	const sessionsByTrack = sessions.reduce(
		(acc, session) => {
			const track = session.track_name || "Unknown";
			if (!acc[track]) acc[track] = [];
			acc[track].push(session);
			return acc;
		},
		{} as Record<string, Session[]>,
	);

	const filteredSessions = activeTrack
		? sessions.filter((s) => (s.track_name || "Unknown") === activeTrack)
		: sessions;

	const totalLaps = (data ?? []).reduce((sum, row) => sum + row.lap_count, 0);

	const trackNames = Object.keys(sessionsByTrack);

	return (
		<div className="flex flex-col bg-background border border-border w-full mx-auto min-h-screen">
			{/* Header — matches session page Header component */}
			<div className="flex items-center justify-between px-8 py-4 border-b border-border w-full bg-background">
				<div className="flex items-center gap-6">
					<Link to="/">
						<div className="flex items-center gap-2.5">
							<div className="w-7 h-7 rounded-md bg-primary flex items-center justify-center">
								<span className="text-primary-foreground text-xs font-bold">
									iR
								</span>
							</div>
							<span className="text-foreground text-sm font-medium tracking-tight">
								Telemetry
							</span>
							<span className="text-muted-foreground text-sm">/</span>
							<span className="text-muted-foreground text-sm">Sessions</span>
						</div>
					</Link>
					{/* Track filter tabs */}
					{sessions.length > 0 && trackNames.length > 1 && (
						<div className="flex items-center gap-1 ml-4 max-w-xl overflow-x-auto">
							<button
								type="button"
								onClick={() => setActiveTrack(null)}
								className={`px-3 py-1.5 rounded-md text-xs font-medium transition-colors whitespace-nowrap ${
									activeTrack === null
										? "bg-secondary text-foreground"
										: "text-muted-foreground hover:text-foreground"
								}`}
							>
								All
							</button>
							{trackNames.map((trackName) => (
								<button
									type="button"
									key={trackName}
									onClick={() =>
										setActiveTrack(activeTrack === trackName ? null : trackName)
									}
									className={`px-3 py-1.5 rounded-md text-xs font-medium transition-colors whitespace-nowrap ${
										activeTrack === trackName
											? "bg-secondary text-foreground"
											: "text-muted-foreground hover:text-foreground"
									}`}
								>
									{trackName}
								</button>
							))}
						</div>
					)}
				</div>
				<ConnectionStatus isLoading={isLoading} failed={!!error} />
			</div>

			{/* Stats row — matches session page StatBox pattern */}
			{(isLoading || sessions.length > 0) && (
				<div className="flex items-stretch border-b border-border w-full bg-background">
					<StatBox
						title="Total Sessions"
						stat={String(sessions.length)}
						loading={isLoading}
					/>
					<StatBox
						title="Total Laps"
						stat={totalLaps.toLocaleString()}
						loading={isLoading}
					/>
					<StatBox
						title="Tracks"
						stat={String(trackNames.length)}
						loading={isLoading}
					/>
					<StatBox
						title="Database"
						stat={error ? "Offline" : "Online"}
						loading={isLoading}
					/>
				</div>
			)}

			{/* Content */}
			<div className="flex-1 overflow-y-auto">
				{isLoading ? (
					<SessionSelectorSkeleton />
				) : data === undefined ? (
					<DatabaseConnectionError message={error?.message} />
				) : sessions.length > 0 ? (
					<SessionSelector sessions={filteredSessions} />
				) : (
					<div className="flex-1 flex items-center justify-center p-12">
						<div className="text-center">
							<div className="mx-auto mb-4 flex h-16 w-16 items-center justify-center rounded-lg bg-secondary">
								<div className="h-8 w-8 rounded border-2 border-muted-foreground/30 border-dashed" />
							</div>
							<h3 className="mb-2 font-medium text-lg text-foreground">
								No sessions found
							</h3>
							<p className="text-muted-foreground text-sm">
								Import telemetry data to get started with session analysis.
							</p>
						</div>
					</div>
				)}
			</div>

			{/* Footer — matches session page TrackStatsFooter pattern */}
			{sessions.length > 0 && (
				<div className="flex items-stretch border-t border-border bg-background">
					{trackNames.map((trackName) => (
						<div
							key={trackName}
							className="flex-1 px-6 py-3 border-r border-border last:border-r-0"
						>
							<p className="text-muted-foreground text-xs mb-0.5">
								{trackName}
							</p>
							<p className="text-foreground text-sm font-mono font-semibold">
								{sessionsByTrack[trackName].length} session
								{sessionsByTrack[trackName].length !== 1 ? "s" : ""}
							</p>
						</div>
					))}
				</div>
			)}
		</div>
	);
}

function ConnectionStatus({
	isLoading,
	failed,
}: {
	isLoading: boolean;
	failed: boolean;
}) {
	return (
		<div className="flex items-center gap-2">
			<div
				className={`w-1.5 h-1.5 rounded-full ${isLoading ? "bg-muted-foreground/40 animate-pulse" : failed ? "bg-red-500" : "bg-emerald-500"}`}
			/>
			{/* Widest label reserves the space so the dot never moves */}
			<span className="grid text-muted-foreground text-xs">
				<span className="invisible col-start-1 row-start-1">Connecting</span>
				<span className="col-start-1 row-start-1">
					{isLoading ? "Connecting" : failed ? "Offline" : "Connected"}
				</span>
			</span>
		</div>
	);
}

export const Route = createFileRoute("/")({
	component: RouteComponent,
});
