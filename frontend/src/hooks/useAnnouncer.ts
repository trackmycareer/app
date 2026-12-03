import { useCallback, useEffect, useRef, useState } from "react";

// Drives a single polite live region. Clearing first and setting the text on
// the next frame means an identical message repeated is still read out.
// Messages sent within the same frame are joined, so a later one never
// silences an earlier one.
export function useAnnouncer() {
  const [message, setMessage] = useState("");
  const frame = useRef<number | null>(null);
  const pending = useRef("");

  const announce = useCallback((text: string) => {
    if (frame.current !== null) cancelAnimationFrame(frame.current);
    pending.current = pending.current ? `${pending.current} ${text}` : text;
    setMessage("");
    frame.current = requestAnimationFrame(() => {
      frame.current = null;
      setMessage(pending.current);
      pending.current = "";
    });
  }, []);

  useEffect(
    () => () => {
      if (frame.current !== null) cancelAnimationFrame(frame.current);
    },
    [],
  );

  return { message, announce };
}

export type Announce = (text: string) => void;
