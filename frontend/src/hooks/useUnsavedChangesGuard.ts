import { useCallback, useEffect, useRef } from "react";
import { useBlocker } from "react-router";

// Warns before unsaved changes are lost, whether by closing the tab or by an
// in-app navigation. Render UnsavedChangesModal with the returned blocker.
// Call allowLeave() just before navigating away after a successful save, since
// the form is still dirty at that point.
export function useUnsavedChangesGuard(dirty: boolean) {
  const leaveAllowed = useRef(false);

  useEffect(() => {
    if (!dirty) return;
    const handler = (e: BeforeUnloadEvent) => {
      if (leaveAllowed.current) return;
      e.preventDefault();
      e.returnValue = "";
    };
    window.addEventListener("beforeunload", handler);
    return () => window.removeEventListener("beforeunload", handler);
  }, [dirty]);

  const blocker = useBlocker(
    ({ currentLocation, nextLocation }) =>
      dirty && !leaveAllowed.current && currentLocation.pathname !== nextLocation.pathname,
  );

  const allowLeave = useCallback(() => {
    leaveAllowed.current = true;
  }, []);

  return { blocker, allowLeave };
}
