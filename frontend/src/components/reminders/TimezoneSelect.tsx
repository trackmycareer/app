import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { Select } from "@/components/Select";

// Used when the browser has no Intl.supportedValuesOf (Safari before 15.4,
// older Chromium). Covers the zones most users of the app are in.
const FALLBACK_ZONES = [
  "UTC",
  "Europe/London",
  "Europe/Dublin",
  "Europe/Lisbon",
  "Europe/Paris",
  "Europe/Berlin",
  "Europe/Amsterdam",
  "Europe/Madrid",
  "Europe/Stockholm",
  "Europe/Warsaw",
  "Europe/Athens",
  "Europe/Helsinki",
  "Africa/Johannesburg",
  "Asia/Dubai",
  "Asia/Kolkata",
  "Asia/Singapore",
  "Asia/Tokyo",
  "Australia/Sydney",
  "Pacific/Auckland",
  "America/St_Johns",
  "America/Halifax",
  "America/New_York",
  "America/Chicago",
  "America/Denver",
  "America/Los_Angeles",
  "America/Sao_Paulo",
];

function availableZones(): string[] {
  const intl = Intl as typeof Intl & { supportedValuesOf?: (key: "timeZone") => string[] };
  try {
    if (typeof intl.supportedValuesOf === "function") {
      const zones = intl.supportedValuesOf("timeZone");
      if (zones.length > 0) return zones.includes("UTC") ? zones : ["UTC", ...zones];
    }
  } catch {
    // Fall through to the static list.
  }
  return FALLBACK_ZONES;
}

interface TimezoneSelectProps {
  value: string;
  onChange: (zone: string) => void;
  /** Detected browser zone, offered near the top when it differs from value. */
  detected?: string | null;
  hint?: string;
  disabled?: boolean;
}

// On Windows a focused native select fires change for every arrow key and
// type-ahead step, so saving on each change would announce "Saved" repeatedly
// and let a late reply overwrite a newer choice. The choice is held locally
// and saved once it settles, or straight away when focus leaves the field.
const SETTLE_MS = 800;

export function TimezoneSelect({ value, onChange, detected, hint, disabled }: TimezoneSelectProps) {
  const [pending, setPending] = useState<string | null>(null);
  const pendingRef = useRef<string | null>(null);
  const timerRef = useRef<number | undefined>(undefined);
  const onChangeRef = useRef(onChange);

  useEffect(() => {
    onChangeRef.current = onChange;
  }, [onChange]);

  const flush = useCallback(() => {
    window.clearTimeout(timerRef.current);
    timerRef.current = undefined;
    const zone = pendingRef.current;
    pendingRef.current = null;
    setPending(null);
    if (zone !== null) onChangeRef.current(zone);
  }, []);

  // Save a choice still waiting when the card unmounts.
  useEffect(() => flush, [flush]);

  const shown = pending ?? value;

  const zones = useMemo(() => {
    const all = availableZones();
    const first = [shown, detected].filter((z, i, arr): z is string => !!z && arr.indexOf(z) === i);
    return [...first, ...all.filter((z) => !first.includes(z))];
  }, [shown, detected]);

  return (
    <Select
      label="Time zone"
      value={shown}
      hint={hint}
      disabled={disabled}
      onChange={(e) => {
        const zone = e.target.value;
        window.clearTimeout(timerRef.current);
        if (zone === value) {
          pendingRef.current = null;
          setPending(null);
          return;
        }
        pendingRef.current = zone;
        setPending(zone);
        timerRef.current = window.setTimeout(flush, SETTLE_MS);
      }}
      onBlur={flush}
    >
      {zones.map((zone) => (
        <option key={zone} value={zone}>
          {zone.replace(/_/g, " ")}
        </option>
      ))}
    </Select>
  );
}
