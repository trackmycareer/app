import { useEffect, useId, useRef, useState } from "react";
import { Button } from "@/components/Button";
import { StatusPill } from "@/components/StatusPill";
import type { Announce } from "@/hooks/useAnnouncer";
import {
  useExtendShareLinkMutation,
  useRevokeShareLinkMutation,
} from "@/hooks/queries/useShareLinksQuery";
import type { ShareLink, ShareLinkExpiryDays } from "@/types";
import { RADIO_CLASS } from "../styles";
import { daysUntil, expiryFromNow, extendOptions, longDate, openedLine } from "./linkDates";

type Mode = "idle" | "extend" | "revoke";

interface ShareLinkRowProps {
  link: ShareLink;
  packetId: string;
  announce: Announce;
  onRevoked: () => void;
}

const LINE = "text-xs text-[var(--text-secondary)]";

export function ShareLinkRow({ link, packetId, announce, onRevoked }: ShareLinkRowProps) {
  const [mode, setMode] = useState<Mode>("idle");
  const [error, setError] = useState("");
  const options = extendOptions(link);
  const [days, setDays] = useState<ShareLinkExpiryDays>(options[0] ?? 30);
  const extend = useExtendShareLinkMutation(packetId);
  const revoke = useRevokeShareLinkMutation(packetId);

  const headingRef = useRef<HTMLHeadingElement>(null);
  const extendRef = useRef<HTMLButtonElement>(null);
  const revokeRef = useRef<HTMLButtonElement>(null);
  const keepRef = useRef<HTMLButtonElement>(null);
  const confirmRef = useRef<HTMLButtonElement>(null);
  const extendFormRef = useRef<HTMLFieldSetElement>(null);
  const restoreFocus = useRef<"extend" | "revoke" | "heading" | null>(null);
  const questionId = useId();

  useEffect(() => {
    if (mode === "revoke") keepRef.current?.focus();
    if (mode === "extend") {
      extendFormRef.current?.querySelector<HTMLInputElement>("input:checked")?.focus();
    }
    if (mode === "idle" && restoreFocus.current) {
      const target = restoreFocus.current;
      restoreFocus.current = null;
      ({ extend: extendRef, revoke: revokeRef, heading: headingRef })[target].current?.focus();
    }
  }, [mode]);

  const close = (focus: "extend" | "revoke" | "heading") => {
    restoreFocus.current = focus;
    setError("");
    setMode("idle");
  };

  // Escape closes the inline extend form or revoke confirmation when focus is inside this row.
  const rowRef = useRef<HTMLLIElement>(null);
  useEffect(() => {
    if (mode === "idle") return;
    const onKey = (e: globalThis.KeyboardEvent) => {
      if (e.key !== "Escape" || !rowRef.current?.contains(document.activeElement)) return;
      restoreFocus.current = mode === "extend" ? "extend" : "revoke";
      setError("");
      setMode("idle");
    };
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, [mode]);

  const remaining = daysUntil(link.expires_at);
  const soon = remaining <= 3;

  return (
    <li
      ref={rowRef}
      className="rounded-[var(--radius-lg)] border border-[var(--border-subtle)] p-3"
    >
      <div className="flex items-start justify-between gap-2">
        <h4
          ref={headingRef}
          tabIndex={-1}
          className="min-w-0 break-words text-sm font-medium text-[var(--text-primary)] focus:outline-none
            focus-visible:ring-2 focus-visible:ring-[var(--accent-default)]"
        >
          {link.label}
        </h4>
        {soon ? (
          <StatusPill tone="attention">Expires soon</StatusPill>
        ) : (
          <StatusPill tone="active">Active</StatusPill>
        )}
      </div>
      <p className={`mt-1 ${LINE}`}>
        {soon
          ? `Expires in ${remaining <= 1 ? "1 day" : `${remaining} days`}, on ${longDate(link.expires_at)}`
          : `Expires ${longDate(link.expires_at)}`}
      </p>
      <p className={LINE}>{openedLine(link)}</p>
      <p className={LINE}>Created {longDate(link.created_at)}</p>

      {mode === "idle" && (
        <div className="mt-2 flex gap-1">
          {options.length > 0 && (
            <Button
              ref={extendRef}
              variant="ghost"
              size="sm"
              className="-ml-3 touch:min-h-11"
              aria-label={`Extend link for ${link.label}`}
              onClick={() => {
                setDays(options[0]);
                setMode("extend");
              }}
            >
              Extend
            </Button>
          )}
          <Button
            ref={revokeRef}
            variant="ghost"
            size="sm"
            className={`touch:min-h-11 ${options.length === 0 ? "-ml-3" : ""}`}
            aria-label={`Revoke link for ${link.label}`}
            onClick={() => setMode("revoke")}
          >
            Revoke
          </Button>
        </div>
      )}

      {mode === "extend" && (
        <fieldset ref={extendFormRef} className="animate-fade-in mt-3 space-y-1">
          <legend className="mb-1 text-sm font-medium text-[var(--text-primary)]">
            New expiry for {link.label}
          </legend>
          {options.map((d) => (
            <label key={d} className="flex min-h-11 cursor-pointer items-center gap-3 text-sm">
              <input
                type="radio"
                name={`extend-${link.id}`}
                checked={days === d}
                onChange={() => setDays(d)}
                className={RADIO_CLASS}
              />
              {d} days from today, {longDate(expiryFromNow(d))}
            </label>
          ))}
          {error && (
            <p role="alert" className="text-sm text-[var(--text-primary)]">
              {error}
            </p>
          )}
          <div className="flex gap-2 pt-1">
            <Button
              size="sm"
              className="touch:min-h-11"
              loading={extend.isPending}
              onClick={() =>
                extend.mutate(
                  { linkId: link.id, days },
                  {
                    onSuccess: (updated) => {
                      announce(
                        `Link for ${link.label} now expires on ${longDate(updated.expires_at)}.`,
                      );
                      close("heading");
                    },
                    onError: () => setError("Could not change the expiry. Please try again."),
                  },
                )
              }
            >
              Save expiry
            </Button>
            <Button
              variant="secondary"
              size="sm"
              className="touch:min-h-11"
              onClick={() => close("extend")}
            >
              Cancel
            </Button>
          </div>
        </fieldset>
      )}

      {mode === "revoke" && (
        <div
          role="group"
          aria-labelledby={questionId}
          className="animate-fade-in mt-3 rounded-[var(--radius-md)] border border-[var(--color-error)]/40
            bg-[var(--color-error)]/5 p-3 text-sm text-[var(--text-primary)]"
        >
          <p id={questionId}>
            Revoke this link? {link.label} will see a &ldquo;no longer available&rdquo; page
            straight away. This cannot be undone.
          </p>
          {error && (
            <p role="alert" className="mt-2">
              {error}
            </p>
          )}
          <div className="mt-3 flex gap-2">
            <Button
              ref={confirmRef}
              variant="danger"
              size="sm"
              className="touch:min-h-11"
              loading={revoke.isPending}
              onClick={() =>
                revoke.mutate(link.id, {
                  onSuccess: () => {
                    announce(`Link for ${link.label} revoked. It no longer works.`);
                    onRevoked();
                  },
                  onError: () => {
                    setError("Could not revoke the link. Please try again.");
                    requestAnimationFrame(() => confirmRef.current?.focus());
                  },
                })
              }
            >
              Revoke link
            </Button>
            <Button
              ref={keepRef}
              variant="secondary"
              size="sm"
              className="touch:min-h-11"
              onClick={() => close("revoke")}
            >
              Keep link
            </Button>
          </div>
        </div>
      )}
    </li>
  );
}

export function PastLinkRow({ link }: { link: ShareLink }) {
  const revoked = link.status === "revoked";
  return (
    <li className="rounded-[var(--radius-lg)] border border-[var(--border-subtle)] p-3">
      <div className="flex items-start justify-between gap-2">
        <h4 className="min-w-0 break-words text-sm font-medium text-[var(--text-primary)]">
          {link.label}
        </h4>
        <StatusPill tone={revoked ? "stopped" : "neutral"}>
          {revoked ? "Revoked" : "Expired"}
        </StatusPill>
      </div>
      <p className={`mt-1 ${LINE}`}>
        {revoked && link.revoked_at
          ? `Revoked on ${longDate(link.revoked_at)}`
          : `Expired on ${longDate(link.expires_at)}`}
      </p>
      <p className={LINE}>{openedLine(link)}</p>
    </li>
  );
}
