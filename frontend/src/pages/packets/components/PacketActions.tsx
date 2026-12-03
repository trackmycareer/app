import { useEffect, useRef, useState } from "react";
import { Button } from "@/components/Button";
import { CheckIcon, CopyIcon, DownloadIcon, FileTextIcon } from "@/components/icons";
import type { Announce } from "@/hooks/useAnnouncer";
import { copyRichText, copyText } from "@/lib/clipboard";
import {
  packetFilename,
  packetToHtml,
  packetToMarkdown,
  packetToPlainText,
} from "@/lib/packetFormat";
import type { PacketDocument } from "@/types";
import { CARD_CLASS } from "../styles";

type CopyKind = "rich" | "markdown";

const BLOCKED = "Your browser blocked copying. Select the text in the packet and copy it yourself.";

function downloadText(text: string, filename: string) {
  const url = URL.createObjectURL(new Blob([text], { type: "text/markdown" }));
  const a = document.createElement("a");
  a.href = url;
  a.download = filename;
  document.body.appendChild(a);
  a.click();
  document.body.removeChild(a);
  URL.revokeObjectURL(url);
}

export function PacketActions({
  document: doc,
  announce,
  className = "",
}: {
  document: PacketDocument;
  announce: Announce;
  className?: string;
}) {
  const [copied, setCopied] = useState<CopyKind | null>(null);
  const [failed, setFailed] = useState<CopyKind | null>(null);
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);

  useEffect(
    () => () => {
      if (timer.current) clearTimeout(timer.current);
    },
    [],
  );

  // Payloads are built synchronously inside the click so Safari accepts the write.
  const copy = (kind: CopyKind) => {
    const write =
      kind === "rich"
        ? copyRichText(packetToHtml(doc), packetToPlainText(doc))
        : copyText(packetToMarkdown(doc));
    write
      .then(() => {
        setFailed(null);
        setCopied(kind);
        announce(
          kind === "rich"
            ? "Packet copied as rich text. You can now paste it."
            : "Packet copied as Markdown.",
        );
        if (timer.current) clearTimeout(timer.current);
        timer.current = setTimeout(() => setCopied(null), 2000);
      })
      // The visible role="alert" message announces the failure; no second announcement.
      .catch(() => {
        setCopied(null);
        setFailed(kind);
      });
  };

  const icon = (kind: CopyKind) =>
    copied === kind ? (
      <CheckIcon width={16} height={16} aria-hidden="true" />
    ) : (
      <CopyIcon width={16} height={16} aria-hidden="true" />
    );

  const failure = (kind: CopyKind) =>
    failed === kind && (
      <p role="alert" className="text-sm text-[var(--text-primary)]">
        {BLOCKED}
      </p>
    );

  return (
    <section aria-labelledby="packet-actions-heading" className={`${CARD_CLASS} p-4 ${className}`}>
      <h3 id="packet-actions-heading" className="text-sm font-semibold text-[var(--text-primary)]">
        Use this packet
      </h3>
      <div className="mt-3 space-y-2">
        <Button
          className="w-full justify-start touch:min-h-11"
          icon={icon("rich")}
          onClick={() => copy("rich")}
        >
          {copied === "rich" ? "Copied" : "Copy as rich text"}
        </Button>
        <p className="text-xs text-[var(--text-secondary)]">
          Paste into Lattice, Workday, a Google Doc or an email. Headings and lists come with it.
        </p>
        {failure("rich")}
        <Button
          variant="secondary"
          className="w-full justify-start touch:min-h-11"
          icon={icon("markdown")}
          onClick={() => copy("markdown")}
        >
          {copied === "markdown" ? "Copied" : "Copy Markdown"}
        </Button>
        {failure("markdown")}
        <Button
          variant="ghost"
          className="w-full justify-start touch:min-h-11"
          icon={<DownloadIcon width={16} height={16} aria-hidden="true" />}
          onClick={() => downloadText(packetToMarkdown(doc), packetFilename(doc.title))}
        >
          Download Markdown
        </Button>
        <Button
          variant="secondary"
          className="w-full justify-start touch:min-h-11"
          icon={<FileTextIcon width={16} height={16} aria-hidden="true" />}
          onClick={() => window.print()}
        >
          Print or save as PDF
        </Button>
        <p className="text-xs text-[var(--text-secondary)]">
          Choose Save as PDF in the print dialogue.
        </p>
      </div>
    </section>
  );
}
