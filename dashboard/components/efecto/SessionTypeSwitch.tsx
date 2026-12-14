import { Link } from "@tanstack/react-router";
import { SESSION_TYPES, type SessionType } from "../../lib/sessions";
import { cn } from "../../lib/utils";

/**
 * `laps` holds how many laps of each type the session has; the others are greyed out.
 * `active` is the type being viewed, on the session page.
 */
interface SessionTypeSwitchProps {
	sessionId: string;
	laps: Partial<Record<SessionType, number>>;
	active?: SessionType;
}

const SEGMENT_CLASS =
	"w-24 py-1.5 text-center text-xs font-medium whitespace-nowrap border-r border-border last:border-r-0";

/** Practice / Quali / Race links that open a session at that type. */
export function SessionTypeSwitch({
	sessionId,
	laps,
	active,
}: SessionTypeSwitchProps) {
	return (
		<div className="flex items-stretch overflow-hidden rounded-md border border-border bg-card">
			{SESSION_TYPES.map(({ type, label }) =>
				laps[type] ? (
					<Link
						key={type}
						to="/$sessionId"
						params={{ sessionId }}
						search={(prev) => ({ lapId: 1, type, beta: prev.beta })}
						aria-label={`${label}, ${laps[type]} laps`}
						aria-current={active === type ? "page" : undefined}
						className={cn(
							SEGMENT_CLASS,
							"transition-colors",
							active === type
								? "bg-primary text-primary-foreground"
								: "text-foreground hover:bg-secondary",
						)}
					>
						{label} <span className="font-mono">{laps[type]}L</span>
					</Link>
				) : (
					<span
						key={type}
						title={`No ${label.toLowerCase()} laps in this session`}
						className={cn(SEGMENT_CLASS, "text-muted-foreground opacity-40")}
					>
						{label}
					</span>
				),
			)}
		</div>
	);
}
