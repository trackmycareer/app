import { ToggleSwitch } from "@/components/ToggleSwitch";
import {
  useReminderPreferencesQuery,
  useUpdateReminderPreferencesMutation,
} from "@/hooks/queries/useNotificationsQuery";
import type { NotificationPreferences } from "@/types";

const DEFAULTS: NotificationPreferences = {
  enabled: true,
  remind_90: true,
  remind_30: true,
  remind_7: true,
  channel_email: true,
  channel_in_app: true,
  review_lead_weeks: 4,
};

interface ReminderPreferencesProps {
  /** h3 inside the Reminders group on the profile page. */
  headingLevel?: "h2" | "h3";
  title?: string;
}

export function ReminderPreferences({
  headingLevel = "h2",
  title = "Renewal reminders",
}: ReminderPreferencesProps) {
  const { data, isLoading } = useReminderPreferencesQuery();
  const updateMutation = useUpdateReminderPreferencesMutation();
  const Heading = headingLevel;

  const prefs = data ?? DEFAULTS;
  const update = (patch: Partial<NotificationPreferences>) => updateMutation.mutate(patch);

  return (
    <section
      className="rounded-[var(--radius-xl)] border border-[var(--border-default)]
        bg-[var(--bg-surface)] p-5"
      aria-label={title}
    >
      <Heading className="mb-2 text-base font-semibold text-[var(--text-primary)]">{title}</Heading>
      <p className="mb-4 text-xs text-[var(--text-secondary)]">
        Get reminded before your certifications expire so a credential never lapses unnoticed.
      </p>

      <div className="divide-y divide-[var(--border-subtle)]">
        <ToggleSwitch
          label="Enable renewal reminders"
          checked={prefs.enabled}
          onChange={(v) => update({ enabled: v })}
        />

        {prefs.enabled && (
          <>
            <ToggleSwitch
              label="90 days before expiry"
              checked={prefs.remind_90}
              onChange={(v) => update({ remind_90: v })}
            />
            <ToggleSwitch
              label="30 days before expiry"
              checked={prefs.remind_30}
              onChange={(v) => update({ remind_30: v })}
            />
            <ToggleSwitch
              label="7 days before expiry"
              checked={prefs.remind_7}
              onChange={(v) => update({ remind_7: v })}
            />
          </>
        )}
      </div>

      {/* The channels stay visible when renewals are off, because performance
          review reminders use them too. */}
      <fieldset className="mt-4 border-t border-[var(--border-subtle)] pt-3">
        <legend className="sr-only">How we remind you</legend>
        <p className="text-xs text-[var(--text-secondary)]">
          How we remind you. These apply to certificate renewals and performance reviews.
        </p>
        <div className="divide-y divide-[var(--border-subtle)]">
          <ToggleSwitch
            label="Email reminders"
            checked={prefs.channel_email}
            onChange={(v) => update({ channel_email: v })}
          />
          <ToggleSwitch
            label="In-app reminders"
            checked={prefs.channel_in_app}
            onChange={(v) => update({ channel_in_app: v })}
          />
        </div>
      </fieldset>

      {isLoading && (
        <p className="mt-3 text-xs text-[var(--text-secondary)]" role="status">
          Loading your preferences…
        </p>
      )}
    </section>
  );
}
