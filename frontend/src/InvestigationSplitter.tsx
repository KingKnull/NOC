import { useRef, useState, type KeyboardEvent, type PointerEvent } from "react";
import { investigationWidth } from "./consoleLocation";
import type { DirectionMode } from "./consolePreferences";

const MIN_WIDTH = 300;
const MAX_WIDTH = 760;
const STEP = 20;

export function InvestigationSplitter({
  width,
  direction,
  onChange,
}: {
  width: number;
  direction: DirectionMode;
  onChange: (next: number) => void;
}) {
  const drag = useRef<{ pointerId: number; startX: number; startWidth: number } | null>(null);
  const [dragging, setDragging] = useState(false);
  const sign = direction === "rtl" ? 1 : -1;

  function onPointerDown(event: PointerEvent<HTMLDivElement>) {
    if (event.button !== 0) return;
    event.preventDefault();
    drag.current = { pointerId: event.pointerId, startX: event.clientX, startWidth: width };
    setDragging(true);
    try {
      event.currentTarget.setPointerCapture(event.pointerId);
    } catch {
      // Synthetic event environments may omit pointer capture.
    }
  }

  function onPointerMove(event: PointerEvent<HTMLDivElement>) {
    const current = drag.current;
    if (!current || current.pointerId !== event.pointerId) return;
    const delta = (event.clientX - current.startX) * sign;
    const next = investigationWidth(current.startWidth + delta);
    if (next !== width) onChange(next);
  }

  function onPointerEnd() {
    drag.current = null;
    setDragging(false);
  }

  function onKeyDown(event: KeyboardEvent<HTMLDivElement>) {
    if (event.key === "ArrowLeft") {
      event.preventDefault();
      onChange(investigationWidth(width - STEP * sign));
    } else if (event.key === "ArrowRight") {
      event.preventDefault();
      onChange(investigationWidth(width + STEP * sign));
    } else if (event.key === "Home") {
      event.preventDefault();
      onChange(MIN_WIDTH);
    } else if (event.key === "End") {
      event.preventDefault();
      onChange(MAX_WIDTH);
    }
  }

  return (
    <div
      role="separator"
      tabIndex={0}
      aria-orientation="vertical"
      aria-label="Resize investigation panel"
      aria-valuemin={MIN_WIDTH}
      aria-valuemax={MAX_WIDTH}
      aria-valuenow={width}
      aria-valuetext={`${width} pixels`}
      className={`investigation-splitter${dragging ? " is-dragging" : ""}`}
      onPointerDown={onPointerDown}
      onPointerMove={onPointerMove}
      onPointerUp={onPointerEnd}
      onPointerCancel={onPointerEnd}
      onKeyDown={onKeyDown}
    />
  );
}
