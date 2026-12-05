import { Select } from "@/components/Select";
import { TextInput } from "@/components/TextInput";
import { CATEGORY_OPTIONS } from "@/components/CategoryBadge";
import { DATE_PRESETS, SEARCH_TYPE_LABELS, SEARCH_TYPE_ORDER } from "@/lib/search";
import type { SearchDatePreset } from "@/lib/search";
import type { SearchSort, SearchType, Tag } from "@/types";

interface SearchFiltersProps {
  activeType: SearchType;
  /** Counts from the latest response for this query, or null before the first. */
  counts: Record<SearchType, number> | null;
  date: SearchDatePreset;
  from: string;
  to: string;
  rangeError: string | null;
  category: string;
  tag: string;
  sort: SearchSort;
  tags: Tag[] | undefined;
  onTypeChange: (type: SearchType) => void;
  onDateChange: (date: SearchDatePreset) => void;
  onFromChange: (value: string) => void;
  onToChange: (value: string) => void;
  onCategoryChange: (value: string) => void;
  onTagChange: (value: string) => void;
  onSortChange: (value: SearchSort) => void;
}

export function SearchFilters({
  activeType,
  counts,
  date,
  from,
  to,
  rangeError,
  category,
  tag,
  sort,
  tags,
  onTypeChange,
  onDateChange,
  onFromChange,
  onToChange,
  onCategoryChange,
  onTagChange,
  onSortChange,
}: SearchFiltersProps) {
  // Types with no matches are hidden rather than disabled; the active one stays
  // so the control never loses the button that holds focus.
  const visibleTypes = counts
    ? SEARCH_TYPE_ORDER.filter((t) => counts[t] > 0 || t === activeType)
    : [];

  return (
    <div className="space-y-4">
      {visibleTypes.length > 0 && counts && (
        <div
          role="group"
          aria-label="Result type"
          className="flex flex-wrap gap-1 rounded-[var(--radius-md)] bg-[var(--bg-elevated)] p-1"
        >
          {visibleTypes.map((type) => {
            const pressed = type === activeType;
            return (
              <button
                key={type}
                type="button"
                aria-pressed={pressed}
                onClick={() => onTypeChange(type)}
                className={`inline-flex h-9 items-center gap-1.5 rounded-[var(--radius-sm)] border px-3 text-sm
                  focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--accent-default)]
                  touch:min-h-11 ${
                    pressed
                      ? "border-[var(--text-tertiary)] bg-[var(--bg-base)] font-semibold text-[var(--text-primary)]"
                      : "border-transparent font-medium text-[var(--text-secondary)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]"
                  }`}
              >
                {SEARCH_TYPE_LABELS[type].heading}{" "}
                <span className="tabular-nums">{counts[type]}</span>
              </button>
            );
          })}
        </div>
      )}

      <div className="flex flex-wrap items-start gap-3">
        <div className="w-full sm:w-44">
          <Select
            label="Date"
            value={date}
            onChange={(e) => onDateChange(e.target.value as SearchDatePreset)}
            hint={
              date !== "any"
                ? "Skills and tags have no date, so they are hidden while a date filter is on."
                : undefined
            }
          >
            {DATE_PRESETS.map((p) => (
              <option key={p.value} value={p.value}>
                {p.label}
              </option>
            ))}
          </Select>
        </div>

        {date === "custom" && (
          <>
            <div className="w-full sm:w-40">
              <TextInput
                label="From"
                type="date"
                value={from}
                max={to || undefined}
                onChange={(e) => onFromChange(e.target.value)}
                error={rangeError ?? undefined}
              />
            </div>
            <div className="w-full sm:w-40">
              <TextInput
                label="To"
                type="date"
                value={to}
                min={from || undefined}
                onChange={(e) => onToChange(e.target.value)}
              />
            </div>
          </>
        )}

        {activeType === "win" && (
          <div className="w-full sm:w-48">
            <Select
              label="Category"
              value={category}
              onChange={(e) => onCategoryChange(e.target.value)}
            >
              <option value="">All categories</option>
              {CATEGORY_OPTIONS.map((opt) => (
                <option key={opt.value} value={opt.value}>
                  {opt.label}
                </option>
              ))}
            </Select>
          </div>
        )}

        {activeType === "win" && tags && tags.length > 0 && (
          <div className="w-full sm:w-44">
            <Select label="Tag" value={tag} onChange={(e) => onTagChange(e.target.value)}>
              <option value="">All tags</option>
              {tags.map((t) => (
                <option key={t.id} value={t.id}>
                  {t.name}
                </option>
              ))}
            </Select>
          </div>
        )}

        <div className="w-full sm:ml-auto sm:w-40">
          <Select
            label="Sort"
            value={sort}
            onChange={(e) => onSortChange(e.target.value as SearchSort)}
          >
            <option value="relevance">Best match</option>
            <option value="newest">Newest first</option>
          </Select>
        </div>
      </div>
    </div>
  );
}
