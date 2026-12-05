import { useParams, useSearchParams } from "react-router";
import { isAxiosError } from "axios";
import { Topbar } from "@/components/Topbar";
import { SectionError } from "@/components/SectionError";
import { SectionLoader } from "@/components/SectionLoader";
import { usePacketQuery } from "@/hooks/queries/usePacketsQuery";
import { useJobsQuery } from "@/hooks/queries/useJobsQuery";
import { useTagsQuery } from "@/hooks/queries/useTagsQuery";
import { useWinsQuery } from "@/hooks/queries/useWinsQuery";
import { addDays, addMonths, fromISO, isValidISODate, toISO, todayISO } from "@/lib/dates";
import { MONTHS } from "@/lib/reminders";
import type { ReviewPrefillBasis } from "@/types";
import { MAX_CUSTOM_MONTHS } from "./periods";
import type { ReviewPrefillInfo } from "./components/PrefillNotice";
import { BuilderWorkspace } from "./components/BuilderWorkspace";
import { NoWinsEmptyState } from "./components/NoWinsEmptyState";
import { PacketNotFound } from "./PacketNotFound";

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
const BASES: ReviewPrefillBasis[] = ["last_packet", "previous_review", "role_start"];

/** Moves `from` forward until the period fits the 24 month limit. */
function capFrom(from: string, to: string): string {
  if (to <= addMonths(from, MAX_CUSTOM_MONTHS)) return from;
  let capped = addMonths(to, -MAX_CUSTOM_MONTHS);
  while (to > addMonths(capped, MAX_CUSTOM_MONTHS)) capped = toISO(addDays(fromISO(capped), 1));
  return capped;
}

export default function PacketBuilder() {
  const { id = "" } = useParams<{ id: string }>();
  const isEdit = !!id;
  const [params] = useSearchParams();
  // The builder seeds its state from the packet once. Fresher drift and link
  // counts on focus are not worth the risk of a failed refetch costing edits.
  const packetQuery = usePacketQuery(id, { refetchOnWindowFocus: false });
  const jobsQuery = useJobsQuery();
  const tagsQuery = useTagsQuery();
  const winsQuery = useWinsQuery({ limit: 1 });

  // Review reminder links leave out `to` on purpose, so a link clicked two
  // weeks later still runs to today.
  const fromReview = !isEdit && params.get("source") === "review";
  const requestedFrom = params.get("from");
  const to = params.get("to") ?? (fromReview ? todayISO() : null);
  const validQuery =
    !!requestedFrom &&
    !!to &&
    isValidISODate(requestedFrom) &&
    isValidISODate(to);
  const from = validQuery && fromReview ? capFrom(requestedFrom, to) : requestedFrom;
  const winsTotal = winsQuery.data?.total;

  // The role must be a UUID among the user's own roles; the server checks
  // ownership again when the source is fetched.
  const roleParam = params.get("role");
  const initialRoleJobId =
    fromReview && roleParam && UUID.test(roleParam) && jobsQuery.data?.some((j) => j.id === roleParam)
      ? roleParam
      : null;

  let prefill: ReviewPrefillInfo | null = null;
  if (fromReview && validQuery && from) {
    const review = params.get("review");
    const basis = params.get("basis") as ReviewPrefillBasis | null;
    prefill = {
      label:
        review && isValidISODate(review) ? `${MONTHS[fromISO(review).getMonth()]} review` : null,
      basis: basis && BASES.includes(basis) ? basis : null,
      requestedFrom,
      from,
      capped: from !== requestedFrom,
    };
  }

  let content;
  // A failed background refetch keeps the old data; only a failed first load
  // replaces the workspace.
  if (isEdit && packetQuery.isError && !packetQuery.data) {
    const status = isAxiosError(packetQuery.error) ? packetQuery.error.response?.status : undefined;
    content =
      status === 404 ? (
        <PacketNotFound />
      ) : (
        <div className="p-4 lg:p-6">
          <SectionError message="Could not load this packet. Please try again later." />
        </div>
      );
  } else if (
    (isEdit && packetQuery.isLoading) ||
    jobsQuery.isLoading ||
    tagsQuery.isLoading ||
    (!isEdit && winsQuery.isLoading)
  ) {
    content = <SectionLoader label={isEdit ? "packet" : "packet builder"} />;
  } else if (!isEdit && winsTotal === 0) {
    content = (
      <div className="mx-auto max-w-3xl p-4 lg:p-6">
        <NoWinsEmptyState />
      </div>
    );
  } else {
    content = (
      <BuilderWorkspace
        key={id || "new"}
        packet={isEdit ? packetQuery.data : undefined}
        jobs={jobsQuery.data ?? []}
        tags={tagsQuery.data ?? []}
        initialFrom={validQuery ? from : null}
        initialTo={validQuery ? to : null}
        initialRoleJobId={initialRoleJobId}
        prefill={prefill}
        refreshOnLoad={params.get("refresh") === "1"}
      />
    );
  }

  return (
    <>
      <Topbar title={isEdit ? "Edit review packet" : "New review packet"} />
      {content}
    </>
  );
}
