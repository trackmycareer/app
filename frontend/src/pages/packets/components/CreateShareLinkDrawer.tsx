import { useEffect, useRef, useState } from "react";
import type { FormEvent } from "react";
import { Button } from "@/components/Button";
import { Drawer } from "@/components/Drawer";
import { Notice } from "@/components/Notice";
import { TextInput } from "@/components/TextInput";
import { CheckIcon, CopyIcon } from "@/components/icons";
import type { Announce } from "@/hooks/useAnnouncer";
import { useCreateShareLinkMutation } from "@/hooks/queries/useShareLinksQuery";
import { copyText } from "@/lib/clipboard";
import type { CreatedShareLink, ShareLinkExpiryDays } from "@/types";
import { validationReason } from "../copy";
import { RADIO_CLASS, TEXTAREA_CLASS } from "../styles";
import { EXPIRY_OPTIONS, expiryFromNow, longDate } from "./linkDates";

interface CreateShareLinkDrawerProps {
  open: boolean;
  onClose: () => void;
  packetId: string;
  /** "1 April to 30 September 2026" */
  periodLabel: string;
  announce: Announce;
  /** Active links on this packet, from the links list (0 while it loads). */
  activeCount: number;
}

const FORM_ID = "create-share-link-form";
/** The server refuses to create more active links than this per packet. */
const MAX_ACTIVE_LINKS = 20;

export function CreateShareLinkDrawer(props: CreateShareLinkDrawerProps) {
  const { open, packetId, periodLabel, announce } = props;
  const [label, setLabel] = useState("");
  const [days, setDays] = useState<ShareLinkExpiryDays>(30);
  const [labelError, setLabelError] = useState("");
  const [failure, setFailure] = useState("");
  const [created, setCreated] = useState<CreatedShareLink | null>(null);
  const [copied, setCopied] = useState<"link" | "message" | null>(null);
  const [copyFailed, setCopyFailed] = useState(false);
  const mutation = useCreateShareLinkMutation(packetId);

  const labelRef = useRef<HTMLInputElement>(null);
  const limitRef = useRef<HTMLDivElement>(null);
  const successHeadingRef = useRef<HTMLHeadingElement>(null);

  useEffect(() => {
    if (created) successHeadingRef.current?.focus();
  }, [created]);

  const close = () => {
    props.onClose();
    setLabel("");
    setDays(30);
    setLabelError("");
    setFailure("");
    setCreated(null);
    setCopied(null);
    setCopyFailed(false);
  };

  const atLimit = props.activeCount >= MAX_ACTIVE_LINKS;

  const submit = (e: FormEvent) => {
    e.preventDefault();
    const trimmed = label.trim();
    if (!trimmed) {
      setLabelError("Add a label so you can tell this link apart from others.");
      labelRef.current?.focus();
      return;
    }
    setFailure("");
    mutation.mutate(
      { label: trimmed, expires_in_days: days },
      {
        onSuccess: setCreated,
        onError: (err) => {
          const reason = validationReason(err);
          setFailure(
            reason
              ? `Could not create the link. ${reason}`
              : "Could not create the link. Please try again.",
          );
        },
      },
    );
  };

  const message = created
    ? `Hi, here is my review packet for ${periodLabel}: ${created.url}\nThe link works until ${longDate(created.link.expires_at)}.`
    : "";

  const copy = (kind: "link" | "message") => {
    copyText(kind === "link" ? created!.url : message)
      .then(() => {
        setCopyFailed(false);
        setCopied(kind);
        announce(kind === "link" ? "Link copied." : "Message copied.");
        setTimeout(() => setCopied((c) => (c === kind ? null : c)), 2000);
      })
      // The visible role="alert" message announces the failure; no second announcement.
      .catch(() => setCopyFailed(true));
  };

  const copyIcon = (kind: "link" | "message") =>
    copied === kind ? (
      <CheckIcon width={14} height={14} aria-hidden="true" />
    ) : (
      <CopyIcon width={14} height={14} aria-hidden="true" />
    );

  const footer = created ? (
    <div className="flex justify-end">
      <Button onClick={close}>Done</Button>
    </div>
  ) : atLimit ? (
    <div className="flex justify-end">
      <Button variant="secondary" onClick={close}>
        Close
      </Button>
    </div>
  ) : (
    <div className="flex justify-end gap-3">
      <Button variant="secondary" onClick={close} disabled={mutation.isPending}>
        Cancel
      </Button>
      <Button type="submit" form={FORM_ID} loading={mutation.isPending}>
        Create link
      </Button>
    </div>
  );

  return (
    <Drawer
      open={open}
      onClose={close}
      title="Create share link"
      footer={footer}
      initialFocusRef={atLimit ? limitRef : labelRef}
    >
      {created ? (
        <div className="space-y-5">
          <h3
            ref={successHeadingRef}
            tabIndex={-1}
            className="text-base font-semibold text-[var(--text-primary)] focus:outline-none"
          >
            Link created for {created.link.label}
          </h3>
          <p className="text-sm font-medium text-[var(--text-primary)]">
            Copy this link now. For your security we only show it once. If you lose it, revoke it
            and create a new one.
          </p>
          <div className="space-y-2">
            <TextInput
              label="Link"
              readOnly
              value={created.url}
              onFocus={(e) => e.currentTarget.select()}
              className="font-mono text-xs"
            />
            <Button
              size="sm"
              className="touch:min-h-11"
              icon={copyIcon("link")}
              onClick={() => copy("link")}
            >
              {copied === "link" ? "Copied" : "Copy link"}
            </Button>
          </div>
          <div className="space-y-2">
            <label
              htmlFor="share-link-message"
              className="text-sm font-medium text-[var(--text-secondary)]"
            >
              Message you can send (optional)
            </label>
            <textarea
              id="share-link-message"
              readOnly
              rows={4}
              value={message}
              className={TEXTAREA_CLASS}
            />
            <Button
              variant="secondary"
              size="sm"
              className="touch:min-h-11"
              icon={copyIcon("message")}
              onClick={() => copy("message")}
            >
              {copied === "message" ? "Copied" : "Copy message"}
            </Button>
          </div>
          {copyFailed && (
            <p role="alert" className="text-sm text-[var(--text-primary)]">
              Your browser blocked copying. Select the link and copy it yourself.
            </p>
          )}
        </div>
      ) : atLimit ? (
        <Notice ref={limitRef} tone="warning" focusable>
          A packet can have up to {MAX_ACTIVE_LINKS} active links. Close this panel and revoke a
          link you no longer need.
        </Notice>
      ) : (
        <form id={FORM_ID} onSubmit={submit} noValidate className="space-y-5">
          <div className="space-y-1.5">
            <TextInput
              ref={labelRef}
              label="Who is this link for?"
              required
              maxLength={60}
              placeholder="For example, Sam, manager"
              value={label}
              error={labelError}
              {...(labelError ? {} : { "aria-describedby": "share-label-help" })}
              onChange={(e) => {
                setLabel(e.target.value);
                if (labelError) setLabelError("");
              }}
            />
            {!labelError && (
              <p id="share-label-help" className="text-xs text-[var(--text-secondary)]">
                Only you see this label. It helps you tell links apart.
              </p>
            )}
          </div>
          <fieldset className="space-y-1">
            <legend className="mb-1 text-sm font-medium text-[var(--text-secondary)]">
              Link expires after
            </legend>
            {EXPIRY_OPTIONS.map((d) => (
              <label
                key={d}
                className="flex min-h-11 cursor-pointer items-center gap-3 text-sm text-[var(--text-primary)]"
              >
                <input
                  type="radio"
                  name="share-link-expiry"
                  checked={days === d}
                  onChange={() => setDays(d)}
                  className={RADIO_CLASS}
                />
                {d} days, on {longDate(expiryFromNow(d))}
              </label>
            ))}
          </fieldset>
          <Notice tone="warning">
            Anyone with this link can read the packet, including the descriptions and notes in it.
            Some employers do not allow details of internal work on outside websites, so check
            before you share.
          </Notice>
          {failure && (
            <p role="alert" className="text-sm text-[var(--text-primary)]">
              {failure}
            </p>
          )}
        </form>
      )}
    </Drawer>
  );
}
