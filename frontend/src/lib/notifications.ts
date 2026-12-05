import { isSafeInAppPath } from "@/lib/safeNext";
import type { Notification } from "@/types";

// Where opening a notification goes. The server's link wins when it is a safe
// in-app path (the database also checks this); older certificate rows without
// a link fall back to the certificate form. Null means there is nowhere to go.
export function destinationFor(n: Notification): string | null {
  if (isSafeInAppPath(n.link)) return n.link;
  if (n.related_certification_id) {
    return `/certifications/${encodeURIComponent(n.related_certification_id)}/edit`;
  }
  return null;
}
