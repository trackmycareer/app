import { useParams, useSearchParams } from "react-router";
import { isAxiosError } from "axios";
import { Topbar } from "@/components/Topbar";
import { SectionError } from "@/components/SectionError";
import { SectionLoader } from "@/components/SectionLoader";
import { usePacketQuery } from "@/hooks/queries/usePacketsQuery";
import { useJobsQuery } from "@/hooks/queries/useJobsQuery";
import { useTagsQuery } from "@/hooks/queries/useTagsQuery";
import { useWinsQuery } from "@/hooks/queries/useWinsQuery";
import { isValidISODate } from "@/lib/dates";
import { BuilderWorkspace } from "./components/BuilderWorkspace";
import { NoWinsEmptyState } from "./components/NoWinsEmptyState";
import { PacketNotFound } from "./PacketNotFound";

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

  const from = params.get("from");
  const to = params.get("to");
  const validQuery = !!from && !!to && isValidISODate(from) && isValidISODate(to);
  const winsTotal = (winsQuery.data as { total?: number } | undefined)?.total;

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
