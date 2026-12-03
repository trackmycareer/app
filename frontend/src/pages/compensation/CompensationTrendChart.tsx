import { useMemo, useSyncExternalStore } from "react";
import {
  CartesianGrid,
  ComposedChart,
  Line,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from "recharts";
import type { TooltipContentProps } from "recharts";
import { formatMoney } from "@/lib/money";
import { formatDayMonthYear, formatTick, niceYTicks, timeDomain, timeTicks } from "@/lib/annualise";
import type { OneOff, PaySeries } from "@/lib/annualise";

interface CompensationTrendChartProps {
  series: PaySeries;
  currency: string;
  today: number;
}

interface Row {
  t: number;
  value: number | null;
  annualMinor: number | null;
  oneOffY: number | null;
  isChange: boolean;
  oneOffs: OneOff[];
}

const SM_QUERY = "(min-width: 640px)";

function subscribeSm(callback: () => void) {
  const mq = window.matchMedia(SM_QUERY);
  mq.addEventListener("change", callback);
  return () => mq.removeEventListener("change", callback);
}

function useIsSm(): boolean {
  return useSyncExternalStore(
    subscribeSm,
    () => window.matchMedia(SM_QUERY).matches,
    () => true,
  );
}

function compactCurrency(value: number, currency: string): string {
  try {
    return new Intl.NumberFormat("en-GB", {
      style: "currency",
      currency,
      notation: "compact",
      maximumFractionDigits: 1,
    }).format(value);
  } catch {
    return String(value);
  }
}

interface DotProps {
  cx?: number;
  cy?: number;
  index?: number;
  payload?: Row;
}

// Filled dots mark where pay changed. Recharts needs an element back, not null.
function changeDot({ cx, cy, index, payload }: DotProps) {
  if (!payload?.isChange || cx === undefined || cy === undefined) return <g key={index} />;
  return <circle key={index} cx={cx} cy={cy} r={3} fill="var(--accent-default)" />;
}

// One-off payments are hollow rings in a second colour so they never read as
// a change in the line.
function oneOffDot({ cx, cy, index, payload }: DotProps) {
  if (!payload?.oneOffs.length || cx === undefined || cy === undefined) {
    return <g key={index} />;
  }
  return (
    <circle
      key={index}
      cx={cx}
      cy={cy}
      r={5}
      fill="var(--bg-surface)"
      stroke="var(--accent-warm-text)"
      strokeWidth={2}
    />
  );
}

function ChartTooltip({ active, payload, currency }: TooltipContentProps & { currency: string }) {
  const row = payload?.[0]?.payload as Row | undefined;
  if (!active || !row) return null;
  return (
    <div
      className="max-w-64 rounded-[var(--radius-lg)] border border-[var(--border-default)]
        bg-[var(--bg-elevated)] p-3 text-xs text-[var(--text-secondary)] tabular-nums"
    >
      <p>{formatDayMonthYear(row.t)}</p>
      <p className="text-sm font-semibold text-[var(--text-primary)]">
        {row.annualMinor === null
          ? "No recurring pay"
          : `${formatMoney(row.annualMinor, currency)} a year`}
      </p>
      {row.oneOffs.map((o) => (
        <p key={o.id} className="mt-1">
          One-off {formatMoney(o.totalMinor, currency)}, {o.label}
        </p>
      ))}
    </div>
  );
}

export function CompensationTrendChart({ series, currency, today }: CompensationTrendChartProps) {
  const isSm = useIsSm();

  const rows = useMemo<Row[]>(
    () =>
      series.points.map((p) => {
        const value = p.annualMinor === null ? null : p.annualMinor / 100;
        return {
          t: p.t,
          value,
          annualMinor: p.annualMinor,
          oneOffY: p.oneOffs.length > 0 ? (value ?? 0) : null,
          isChange: p.isChange,
          oneOffs: p.oneOffs,
        };
      }),
    [series],
  );

  const domain = useMemo(
    () => timeDomain(series, today) ?? ([today - 1, today + 1] as [number, number]),
    [series, today],
  );
  const { ticks, format } = useMemo(() => timeTicks(domain, isSm ? 10 : 5), [domain, isSm]);
  const yTicks = useMemo(
    () => niceYTicks(Math.max(0, ...series.runs.map((r) => r.annualMinor)) / 100),
    [series],
  );

  const tick = { fill: "var(--text-secondary)", fontSize: 12 };

  return (
    <ResponsiveContainer width="100%" height={isSm ? 260 : 220}>
      {/* The chart is aria-hidden; without this Recharts makes the svg a tab stop. */}
      <ComposedChart
        data={rows}
        margin={{ top: 8, right: isSm ? 16 : 8, bottom: 4, left: 0 }}
        accessibilityLayer={false}
      >
        <CartesianGrid strokeDasharray="3 3" stroke="var(--border-subtle)" vertical={false} />
        <XAxis
          type="number"
          dataKey="t"
          scale="time"
          domain={domain}
          ticks={ticks}
          allowDataOverflow
          tickFormatter={(t: number) => formatTick(t, format)}
          tick={tick}
          stroke="var(--border-default)"
        />
        <YAxis
          type="number"
          width={isSm ? 64 : 48}
          domain={[0, yTicks[yTicks.length - 1]]}
          ticks={yTicks}
          allowDataOverflow
          tick={series.runs.length > 0 ? tick : false}
          tickFormatter={(value: number) => compactCurrency(value, currency)}
          stroke="var(--border-default)"
        />
        <Tooltip
          content={(props) => <ChartTooltip {...props} currency={currency} />}
          cursor={{ stroke: "var(--text-tertiary)" }}
          isAnimationActive={false}
        />
        <Line
          dataKey="value"
          name="Yearly pay"
          type="stepAfter"
          connectNulls={false}
          stroke="var(--accent-default)"
          strokeWidth={2}
          dot={changeDot}
          activeDot={false}
          isAnimationActive={false}
        />
        <Line
          dataKey="oneOffY"
          name="One-off payments"
          stroke="none"
          dot={oneOffDot}
          activeDot={false}
          isAnimationActive={false}
        />
      </ComposedChart>
    </ResponsiveContainer>
  );
}
