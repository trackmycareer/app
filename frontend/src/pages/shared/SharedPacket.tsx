import { useEffect } from "react";
import { useParams } from "react-router";
import { Button } from "@/components/Button";
import { FileTextIcon, LockIcon, SpinnerIcon } from "@/components/icons";
import { PacketDocument } from "@/components/packet/PacketDocument";
import {
  useMarkSharedPacketOpened,
  useSharedPacketQuery,
} from "@/hooks/queries/useSharedPacketQuery";
import { LEGAL_URLS } from "@/lib/constants";
import { formatDateRange } from "@/lib/dates";

const FOOTER_LINK =
  "inline-flex min-h-6 items-center underline underline-offset-2 hover:text-[var(--text-primary)] touch:min-h-11";

// The reader is usually not a user, so follow their system theme rather than
// any theme stored by the app.
function useSystemTheme() {
  useEffect(() => {
    const root = document.documentElement;
    const previous = root.getAttribute("data-theme");
    const mq = window.matchMedia("(prefers-color-scheme: dark)");
    const apply = () => root.setAttribute("data-theme", mq.matches ? "dark" : "light");
    apply();
    mq.addEventListener("change", apply);
    return () => {
      mq.removeEventListener("change", apply);
      if (previous) root.setAttribute("data-theme", previous);
    };
  }, []);
}

function Head() {
  return (
    <>
      <title>Shared document</title>
      <meta name="robots" content="noindex, nofollow" />
      <meta name="referrer" content="no-referrer" />
    </>
  );
}

function Footer() {
  return (
    <footer
      className="border-t border-[var(--border-subtle)] px-4 py-6 text-center text-xs
        text-[var(--text-secondary)] print:hidden"
    >
      <p>Shared privately using trackmy.career.</p>
      <p>This page is not listed in search engines.</p>
      <nav aria-label="Legal" className="mt-2 flex justify-center gap-3">
        <a
          href={LEGAL_URLS.privacy}
          target="_blank"
          rel="noopener noreferrer"
          className={FOOTER_LINK}
        >
          Privacy<span className="sr-only"> (opens in a new tab)</span>
        </a>
        <span aria-hidden="true">·</span>
        <a
          href={LEGAL_URLS.terms}
          target="_blank"
          rel="noopener noreferrer"
          className={FOOTER_LINK}
        >
          Terms<span className="sr-only"> (opens in a new tab)</span>
        </a>
      </nav>
    </footer>
  );
}

function CentredMessage({
  icon,
  heading,
  body,
  action,
}: {
  icon?: React.ReactNode;
  heading: string;
  body: string;
  action?: React.ReactNode;
}) {
  return (
    <div className="flex min-h-screen flex-col bg-[var(--bg-base)] text-[var(--text-primary)]">
      <main className="flex flex-1 flex-col items-center justify-center gap-3 px-4 text-center">
        {icon}
        <h1 className="text-xl font-semibold">{heading}</h1>
        <p className="max-w-sm text-sm text-[var(--text-secondary)]">{body}</p>
        {action}
      </main>
      <Footer />
    </div>
  );
}

export default function SharedPacket() {
  const { token = "" } = useParams<{ token: string }>();
  useSystemTheme();
  const { data, isLoading, errorKind, refetch, isFetching } = useSharedPacketQuery(token);
  useMarkSharedPacketOpened(token, !!data);

  if (isLoading) {
    return (
      <div
        className="flex min-h-screen items-center justify-center bg-[var(--bg-base)]"
        role="status"
      >
        <Head />
        <SpinnerIcon
          width={32}
          height={32}
          className="animate-spin text-[var(--accent-default)]"
          aria-hidden="true"
        />
        <span className="sr-only">Loading document...</span>
      </div>
    );
  }

  if (errorKind === "failed") {
    return (
      <>
        <Head />
        <CentredMessage
          heading="We could not load this document"
          body="Check your connection and try again."
          action={
            <Button
              variant="secondary"
              size="sm"
              className="touch:min-h-11"
              loading={isFetching}
              onClick={() => refetch()}
            >
              Try again
            </Button>
          }
        />
      </>
    );
  }

  if (!data) {
    return (
      <>
        <Head />
        <CentredMessage
          icon={
            <LockIcon
              width={32}
              height={32}
              className="text-[var(--text-secondary)]"
              aria-hidden="true"
            />
          }
          heading="This link is no longer available"
          body="It may have expired or been withdrawn. Ask the person who sent it for a new one."
        />
      </>
    );
  }

  const doc = data.document;
  const expires = new Date(data.expires_at).toLocaleDateString("en-GB", {
    day: "numeric",
    month: "long",
    year: "numeric",
  });
  const printed = new Date().toLocaleDateString("en-GB", {
    day: "numeric",
    month: "long",
    year: "numeric",
  });

  return (
    <div className="min-h-screen bg-[var(--bg-base)] text-[var(--text-primary)]">
      <Head />
      <aside
        aria-label="About this document"
        className="border-b border-[var(--border-default)] bg-[var(--bg-elevated)] print:hidden"
      >
        <div className="mx-auto flex max-w-2xl gap-2 px-4 py-3 text-sm text-[var(--text-secondary)] sm:px-6">
          <LockIcon width={16} height={16} className="mt-0.5 shrink-0" aria-hidden="true" />
          <p>
            <span className="font-semibold text-[var(--text-primary)]">Private.</span> Shared with
            you by {doc.sender_name}. This link expires on {expires}.
          </p>
        </div>
      </aside>
      <main className="mx-auto max-w-2xl px-4 pb-16 pt-8 sm:px-6 sm:pt-12 print:max-w-none print:p-0">
        <PacketDocument
          packet={doc}
          headingLevel={1}
          density="reading"
          collapseLongSections
          headerAction={
            <Button
              variant="secondary"
              size="sm"
              className="touch:min-h-11 print:hidden"
              icon={<FileTextIcon width={16} height={16} aria-hidden="true" />}
              onClick={() => window.print()}
            >
              Print
            </Button>
          }
          printFooter={`${doc.sender_name} · ${doc.title} · ${formatDateRange(doc.period_start, doc.period_end)} · Printed from a private link on ${printed}`}
        />
      </main>
      <Footer />
    </div>
  );
}
