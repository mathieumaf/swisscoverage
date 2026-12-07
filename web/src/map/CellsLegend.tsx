import { useId, useState } from "react";
import type { Locale } from "../i18n/locales";
import { translator } from "../i18n/translate";
import type { LegendView } from "./legendView";
import { mutedText } from "./stations";

interface Props {
  locale: Locale;
  view: LegendView;
  // Unfolded at first: on a large screen, not on a phone, where it would
  // cover the map.
  open: boolean;
}

// A beam, as the map draws it, for the legend.
function Beam({ color, hollow }: { color: string; hollow?: boolean }) {
  return (
    <svg
      viewBox="0 0 20 20"
      width="20"
      height="20"
      aria-hidden="true"
      className="flex-none"
    >
      <path
        d="M10 18 L5 3 A15.5 15.5 0 0 1 15 3 Z"
        fill={hollow ? "#ffffff" : color}
        stroke={hollow ? color : "#ffffff"}
        strokeWidth={hollow ? 1.75 : 1}
        strokeLinejoin="round"
      />
    </svg>
  );
}

// A place below zoom 12, as the map draws it.
function Place({ hollow }: { hollow?: boolean }) {
  return (
    <svg
      viewBox="0 0 20 20"
      width="20"
      height="20"
      aria-hidden="true"
      className="flex-none"
    >
      <circle
        cx="10"
        cy="10"
        r="7"
        fill={hollow ? "#ffffff" : "#2563eb"}
        fillOpacity={hollow ? 1 : 0.25}
        stroke="#2563eb"
        strokeWidth={hollow ? 2 : 1.25}
      />
    </svg>
  );
}

function Dot({ color }: { color: string }) {
  return (
    <svg
      viewBox="0 0 20 20"
      width="20"
      height="20"
      aria-hidden="true"
      className="flex-none"
    >
      <circle
        cx="10"
        cy="10"
        r="4"
        fill={color}
        stroke="#ffffff"
        strokeWidth="1"
      />
    </svg>
  );
}

// The legend of the cells, over the map at its right, under the controls:
// what the marks mean at this zoom, the files the cells come from, and the
// operators without one. Folded, it still says whose file is missing. On a
// large screen it stops above the count of the stations and the credits, and
// scrolls when longer; on a phone it stands under that count.
export function CellsLegend({ locale, view, open: initiallyOpen }: Props) {
  const t = translator(locale);
  const [open, setOpen] = useState(initiallyOpen);
  const bodyId = useId();
  const line = "flex items-center gap-2";

  return (
    <section
      aria-label={t("mapCells.title")}
      className="absolute top-[15rem] right-2.5 z-[4] flex max-h-[calc(100%-20rem-var(--attribution-height,0px))] min-h-11 w-72 max-w-[calc(100%-27rem)] flex-col overflow-hidden rounded-3xl bg-surface text-[0.8125rem] shadow-card phone:static phone:max-h-[calc(100dvh-16rem)] phone:w-auto phone:max-w-full"
    >
      <button
        type="button"
        aria-expanded={open}
        aria-controls={bodyId}
        className="flex min-h-11 w-full flex-none cursor-pointer items-center gap-2 px-4 text-left"
        onClick={() => setOpen(!open)}
      >
        <span className="flex min-w-0 flex-1 flex-col py-1.5">
          <span className="font-bold">{t("mapCells.title")}</span>
          {!open && view.summary !== undefined && (
            <span
              className={`font-semibold ${view.status?.error ? "text-danger" : "text-notice-foreground"}`}
            >
              {view.summary}
            </span>
          )}
        </span>
        <svg
          viewBox="0 0 24 24"
          width="14"
          height="14"
          aria-hidden="true"
          className={`flex-none transition-transform ${open ? "rotate-180" : ""}`}
        >
          <path
            d="M6 9l6 6 6-6"
            fill="none"
            stroke="currentColor"
            strokeWidth="2.4"
          />
        </svg>
      </button>
      <div
        id={bodyId}
        hidden={!open}
        className="min-h-0 overflow-y-auto px-4 pb-3.5"
      >
        {view.status && (
          <p
            role="status"
            className={`mb-2 font-semibold ${view.status.error ? "text-danger" : ""}`}
          >
            {view.status.text}
          </p>
        )}
        {/* Whose files are in, and whose are missing, first: the rule for
            the cells (docs/roadmap.md). */}
        {view.missing && (
          <p className="mb-2 rounded-xl bg-notice px-3 py-2 font-semibold text-notice-foreground">
            {view.missing}
          </p>
        )}
        {view.loaded && <p className={`mb-3 ${mutedText}`}>{view.loaded}</p>}
        {view.approximate && (
          <p className="mb-3 rounded-xl bg-notice px-3 py-2 text-notice-foreground">
            {view.approximate}
          </p>
        )}
        {view.drawn && view.scale === "positions" && (
          <ul className="space-y-1.5">
            <li className={line}>
              <Place />
              {t("mapCells.positions")}
            </li>
            <li className={line}>
              <Place hollow />
              {t("mapCells.noStation")}
            </li>
          </ul>
        )}
        {view.drawn && view.scale === "beams" && (
          <>
            <p>{t("mapCells.beams")}</p>
            <ul className="mt-2 grid grid-cols-2 gap-x-3 gap-y-1 font-semibold">
              {view.bands.map((band) => (
                <li key={band.label} className={line}>
                  <Beam color={band.color} />
                  {band.label}
                </li>
              ))}
            </ul>
            <ul className="mt-2 space-y-1.5">
              <li className={line}>
                <Beam color="#64748b" hollow />
                {t("mapCells.noStation")}
              </li>
              <li className={line}>
                <Dot color="#64748b" />
                {t("mapCells.noAzimuth")}
              </li>
            </ul>
          </>
        )}
        {view.drawn && view.hint && (
          <p className={`mt-2 ${mutedText}`}>{view.hint}</p>
        )}
      </div>
    </section>
  );
}
