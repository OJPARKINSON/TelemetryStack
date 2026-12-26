export type SessionType = "PRACTICE" | "QUALIFY" | "RACE";

export const SESSION_TYPES: Array<{ type: SessionType; label: string }> = [
	{ type: "PRACTICE", label: "Practice" },
	{ type: "QUALIFY", label: "Quali" },
	{ type: "RACE", label: "Race" },
];

export function isSessionType(value: unknown): value is SessionType {
	return SESSION_TYPES.some((s) => s.type === value);
}

export function sessionTypeLabel(type: SessionType): string {
	return SESSION_TYPES.find((s) => s.type === type)?.label ?? type;
}

/** One row of /api/sessions: a session has one per type it holds. */
export interface SessionRow {
	last_updated: string;
	lap_count: number;
	session_id: string;
	session_name: SessionType;
	track_name: string;
	/** Absent for sessions ingested before uploads were tracked. */
	upload_state?: "processing" | "complete" | "gaps";
}

export interface Session {
	session_id: string;
	track_name: string;
	last_updated: string;
	upload_state: SessionRow["upload_state"];
	/** Number of laps of each type the session holds. */
	laps: Partial<Record<SessionType, number>>;
}

/** Rows arrive newest first, so a session keeps the date and place of its newest row. */
export function groupSessions(rows: SessionRow[]): Session[] {
	const sessions = new Map<string, Session>();
	for (const row of rows) {
		let session = sessions.get(row.session_id);
		if (!session) {
			session = {
				session_id: row.session_id,
				track_name: row.track_name,
				last_updated: row.last_updated,
				upload_state: row.upload_state,
				laps: {},
			};
			sessions.set(row.session_id, session);
		}
		session.laps[row.session_name] = row.lap_count;
	}
	return [...sessions.values()];
}

/** `path` is what follows the lap, such as "/geojson". */
export function lapUrl(
	sessionId: string,
	lap: number,
	type: SessionType,
	path = "",
): string {
	return `/api/sessions/${sessionId}/laps/${lap}${path}?type=${type}`;
}
