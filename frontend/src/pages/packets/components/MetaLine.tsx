import { Fragment } from "react";

/** Short meta text with middle dot separators that screen readers skip. */
export function MetaLine({ parts }: { parts: (string | null | undefined | false)[] }) {
  const items = parts.filter((p): p is string => !!p);
  return (
    <>
      {items.map((p, i) => (
        <Fragment key={i}>
          {i > 0 && (
            <>
              <span aria-hidden="true"> · </span>
              <span className="sr-only">, </span>
            </>
          )}
          {p}
        </Fragment>
      ))}
    </>
  );
}
