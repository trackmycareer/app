import { useCallback, useEffect, useRef, useState } from "react";

// "Saved" message for save-on-change cards: shown after a successful mutation
// and cleared after four seconds, so the polite live region is not left stale.
export function useSavedStatus(timeoutMs = 4000) {
  const [message, setMessage] = useState("");
  const timer = useRef<number | null>(null);

  const clear = useCallback(() => {
    if (timer.current !== null) window.clearTimeout(timer.current);
    timer.current = null;
    setMessage("");
  }, []);

  const show = useCallback(
    (text = "Saved") => {
      if (timer.current !== null) window.clearTimeout(timer.current);
      setMessage(text);
      timer.current = window.setTimeout(() => {
        timer.current = null;
        setMessage("");
      }, timeoutMs);
    },
    [timeoutMs],
  );

  useEffect(
    () => () => {
      if (timer.current !== null) window.clearTimeout(timer.current);
    },
    [],
  );

  return { message, show, clear };
}
