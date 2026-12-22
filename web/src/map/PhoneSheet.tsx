import {
  type PointerEvent,
  type ReactNode,
  useEffect,
  useRef,
  useState,
} from "react";
import type { Locale } from "../i18n/locales";
import { translate } from "../i18n/translate";
import {
  expandedAfter,
  isPhone,
  phoneFullShare,
  phoneRestShare,
} from "./phone";

interface Props {
  locale: Locale;
  // The search results cover the sheet, which stays mounted.
  hidden: boolean;
  // The sheet stands pulled up at that height, in pixels. Returns what
  // cancels its effect, once the sheet no longer stands so.
  onExpand: (height: number) => (() => void) | undefined;
  children: ReactNode;
}

// The room under what the sheet shows at rest, in pixels: the bottom padding
// of `Sheet` on a phone, so that a sheet with nothing more does not pull up.
const restMargin = 14;

// A station's sheet, or the stations at one place, on a phone: at rest at the
// bottom of the screen, it shows only what `Sheet` marks `data-rest`; a drag
// or a tap on its handle pulls it up. It sets its height on the page's root,
// as `--sheet-height`, and its height at rest, above which the map's controls
// stand, as `--sheet-rest`. On a larger screen it changes nothing: the
// stylesheets read both on a phone only.
export function PhoneSheet({ locale, hidden, onExpand, children }: Props) {
  const box = useRef<HTMLDivElement>(null);
  const [expanded, setExpanded] = useState(false);
  const [{ rest, full }, setHeights] = useState({ rest: 0, full: 0 });
  const [dragged, setDragged] = useState<number | undefined>(undefined);
  const drag = useRef<{ y: number; from: number; moved: boolean } | undefined>(
    undefined,
  );
  const expandable = full > rest;
  const height = dragged ?? (expanded ? full : rest);

  // Measured again when the station or its cells arrive, and when the window
  // changes.
  useEffect(() => {
    const element = box.current;
    const shown = element?.querySelector("[data-rest]");
    if (!element || !shown) {
      return;
    }
    const measure = () => {
      const { top, height } = element.getBoundingClientRect();
      if (height === 0) {
        // Under the search results: not drawn.
        return;
      }
      const end = shown.getBoundingClientRect().bottom - top + restMargin;
      const full = Math.min(height, window.innerHeight * phoneFullShare);
      setHeights({
        rest: Math.round(
          Math.min(end, full, window.innerHeight * phoneRestShare),
        ),
        full: Math.round(full),
      });
    };
    const observer = new ResizeObserver(measure);
    observer.observe(element);
    observer.observe(shown);
    window.addEventListener("resize", measure);
    return () => {
      observer.disconnect();
      window.removeEventListener("resize", measure);
    };
  }, []);

  useEffect(() => {
    const { style } = document.documentElement;
    if (rest > 0) {
      style.setProperty("--sheet-rest", `${rest}px`);
      style.setProperty("--sheet-height", `${height}px`);
    }
  }, [rest, height]);
  useEffect(
    () => () => {
      const { style } = document.documentElement;
      style.removeProperty("--sheet-rest");
      style.removeProperty("--sheet-height");
    },
    [],
  );

  // At rest, the sheet shows its top.
  useEffect(() => {
    if (!expanded && isPhone()) {
      box.current?.parentElement?.scrollTo({ top: 0 });
    }
  }, [expanded]);

  // Again when the cells arrive and it grows.
  useEffect(() => {
    return expanded ? onExpand(full) : undefined;
  }, [expanded, full, onExpand]);

  function onPointerDown(event: PointerEvent<HTMLDivElement>) {
    if (!expandable || !event.isPrimary || event.button !== 0 || !isPhone()) {
      return;
    }
    // Pulled up, the sheet scrolls: only its top moves it.
    if (
      expanded &&
      !(event.target as Element).closest("[data-sheet-handle], header")
    ) {
      return;
    }
    drag.current = { y: event.clientY, from: height, moved: false };
  }

  function onPointerMove(event: PointerEvent<HTMLDivElement>) {
    const current = drag.current;
    if (!current) {
      return;
    }
    const up = current.y - event.clientY;
    if (!current.moved) {
      if (Math.abs(up) < 8) {
        return;
      }
      current.moved = true;
      // The buttons under the finger take no click from a drag.
      event.currentTarget.setPointerCapture(event.pointerId);
    }
    setDragged(Math.max(rest, Math.min(full, current.from + up)));
  }

  function endDrag(event: PointerEvent<HTMLDivElement>) {
    const current = drag.current;
    drag.current = undefined;
    setDragged(undefined);
    if (current?.moved && event.type === "pointerup") {
      setExpanded(expandedAfter(expanded, current.y - event.clientY));
    }
  }

  return (
    // biome-ignore lint/a11y/noStaticElementInteractions: the button of the handle does the same for the keyboard and screen readers
    <div
      ref={box}
      hidden={hidden}
      data-dragging={dragged === undefined ? undefined : ""}
      className={expanded ? "" : "phone:touch-none"}
      onPointerDown={onPointerDown}
      onPointerMove={onPointerMove}
      onPointerUp={endDrag}
      onPointerCancel={endDrag}
      // What the keyboard reaches below the part at rest must be seen.
      onFocus={(event) => {
        if (!event.target.closest("[data-rest], [data-sheet-handle]")) {
          setExpanded(true);
        }
      }}
    >
      <div
        data-sheet-handle
        className="sticky top-0 z-[1] hidden h-6 touch-none bg-surface phone:block"
      >
        {expandable && (
          <button
            type="button"
            aria-expanded={expanded}
            aria-label={translate(locale, "sheet.details")}
            className="grid size-full cursor-pointer place-items-center"
            onClick={() => setExpanded(!expanded)}
          >
            <span className="h-[5px] w-10 rounded-full bg-muted opacity-50" />
          </button>
        )}
      </div>
      {children}
    </div>
  );
}
