"use client";

export type LucyState = { pending?: boolean; text: string; error?: boolean };

export function LucyDots() {
  return (
    <span className="lucy-typing" aria-hidden="true">
      <span />
      <span />
      <span />
    </span>
  );
}

// Показывает рядом с кнопкой, что Люся думает, а потом — чем закончилось.
export function LucyStatus({ state }: { state?: LucyState }) {
  return (
    <div role="status" className="lucy-status-area">
      {state && (
        <p
          className={
            "lucy-status" +
            (state.pending ? " is-pending" : state.error ? " is-error" : "")
          }
        >
          {state.pending && <LucyDots />}
          {state.text}
        </p>
      )}
    </div>
  );
}
