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
		<div className="mx-auto flex min-h-screen w-full flex-col border border-border bg-background">
			{/* Header — matches session page Header component */}
			<div className="flex w-full items-center justify-between border-border border-b bg-background px-8 py-4">
				<div className="flex items-center gap-6">
					<Link to="/">
						<div className="flex items-center gap-2.5">
							<div className="flex h-7 w-7 items-center justify-center rounded-md bg-primary">
								<span className="font-bold text-primary-foreground text-xs">
									iR
								</span>
							</div>
							<span className="font-medium text-foreground text-sm tracking-tight">
								Telemetry
							</span>
							<span className="text-muted-foreground text-sm">/</span>
							<span className="text-muted-foreground text-sm">Sessions</span>
						</div>
					</Link>
					{/* Track filter tabs */}
					{sessions.length > 0 && trackNames.length > 1 && (
						<div className="ml-4 flex max-w-xl items-center gap-1 overflow-x-auto">
							<button
								type="button"
								onClick={() => setActiveTrack(null)}
								className={`whitespace-nowrap rounded-md px-3 py-1.5 font-medium text-xs transition-colors ${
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
									className={`whitespace-nowrap rounded-md px-3 py-1.5 font-medium text-xs transition-colors ${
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
				<div className="flex w-full items-stretch border-border border-b bg-background">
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
					<div className="flex flex-1 items-center justify-center p-12">
						<div className="text-center">
							<div className="mx-auto mb-4 flex h-16 w-16 items-center justify-center rounded-lg bg-secondary">
								<div className="h-8 w-8 rounded border-2 border-muted-foreground/30 border-dashed" />
							</div>
							<h3 className="mb-2 font-medium text-foreground text-lg">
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
				<div className="flex items-stretch border-border border-t bg-background">
					{trackNames.map((trackName) => (
						<div
							key={trackName}
							className="flex-1 border-border border-r px-6 py-3 last:border-r-0"
						>
							<p className="mb-0.5 text-muted-foreground text-xs">
								{trackName}
							</p>
							<p className="font-mono font-semibold text-foreground text-sm">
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
				className={`h-1.5 w-1.5 rounded-full ${isLoading ? "animate-pulse bg-muted-foreground/40" : failed ? "bg-red-500" : "bg-emerald-500"}`}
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
