import type { Session } from "../lib/sessions";
import { cn } from "../lib/utils";
import { SessionTypeSwitch } from "./efecto/SessionTypeSwitch";
import { Bar } from "./efecto/Skeleton";

// Shared by the real rows and the skeleton rows so their height always matches.
const ROW_CLASS = "flex items-center px-8 py-3.5 border-b border-border";

interface SessionSelectorProps {
	sessions: Session[];
}

function getTrackAbbrev(trackName: string): string {
	if (!trackName) return "??";
	const words = trackName.split(/[\s-]+/);
	if (words.length === 1) return words[0].slice(0, 2).toUpperCase();
	return (words[0][0] + words[1][0]).toUpperCase();
}

const dateFormatter = new Intl.DateTimeFormat("en-US", {
	month: "short",
	day: "numeric",
	year: "numeric",
});

function formatDate(dateStr: string): string {
	return dateFormatter.format(new Date(dateStr));
}

function formatRelativeTime(dateStr: string): string {
	const now = new Date();
	const diffMs = now.getTime() - new Date(dateStr).getTime();
	const diffDays = Math.floor(diffMs / (1000 * 60 * 60 * 24));
	const diffHours = Math.floor(diffMs / (1000 * 60 * 60));
	const diffMinutes = Math.floor(diffMs / (1000 * 60));

	if (diffDays > 0) return `${diffDays} days ago`;
	if (diffHours > 0) return `${diffHours}h ago`;
	if (diffMinutes > 0) return `${diffMinutes}m ago`;
	return "Just now";
}

const UPLOAD_STATES = {
	complete: { label: "Complete", className: "text-emerald-500" },
	processing: { label: "Processing", className: "text-muted-foreground" },
	gaps: { label: "Gaps", className: "text-amber-500" },
};

/** Empty for sessions ingested before uploads were tracked. */
function UploadState({ state }: { state: Session["upload_state"] }) {
	const known = state && UPLOAD_STATES[state];
	return (
		<span className={cn("w-[10ch] text-xs", known?.className)}>
			{known?.label}
		</span>
	);
}

export default function SessionSelector({ sessions }: SessionSelectorProps) {
	return (
		<div className="flex flex-col">
			{sessions.map((session) => (
				<div key={session.session_id} className={ROW_CLASS}>
					<div className="flex flex-1 items-center gap-3">
						<div className="flex h-8 w-8 items-center justify-center rounded-md border border-border bg-secondary">
							<span className="font-semibold text-foreground text-xs">
								{getTrackAbbrev(session.track_name)}
							</span>
						</div>
						<div className="flex flex-col">
							<span className="font-medium text-foreground text-sm tracking-tight">
								{session.track_name || "Unknown Track"}
							</span>
							<span className="text-muted-foreground text-xs">
								Session #{session.session_id}
							</span>
						</div>
					</div>
					<div className="flex items-center gap-8">
						<UploadState state={session.upload_state} />
						<div className="flex items-center gap-2">
							<span className="w-20 text-right text-muted-foreground text-xs">
								{formatDate(session.last_updated)}
							</span>
							<div className="h-3 w-px bg-border" />
							<span className="w-20 text-muted-foreground text-xs">
								{formatRelativeTime(session.last_updated)}
							</span>
						</div>
						<SessionTypeSwitch
							sessionId={session.session_id}
							laps={session.laps}
						/>
					</div>
				</div>
			))}
		</div>
	);
}

/** Placeholder rows with the same markup and size as the session rows above. */
export function SessionSelectorSkeleton({ rows = 12 }: { rows?: number }) {
	return (
		<div className="flex flex-col" aria-busy>
			{Array.from({ length: rows }, (_, i) => (
				<div
					// biome-ignore lint/suspicious/noArrayIndexKey: static placeholders
					key={i}
					className={ROW_CLASS}
				>
					<div className="flex flex-1 items-center gap-3">
						<div className="h-8 w-8 animate-pulse rounded-md border border-border bg-secondary" />
						<div className="flex flex-col">
							<span className="text-sm">
								<Bar className="w-24" />
							</span>
							<span className="text-xs">
								<Bar className="w-32" />
							</span>
						</div>
					</div>
					<div className="flex items-center gap-8">
						<span className="text-sm">
							<Bar className="w-14" />
						</span>
						<span className="text-xs">
							<Bar className="w-40" />
						</span>
						<div className="h-[30px] w-72 rounded-md border border-border bg-secondary/50 text-xs" />
					</div>
				</div>
			))}
		</div>
	);
}
