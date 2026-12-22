import { useEffect, useId, useState } from "react";
import type { Locale } from "../i18n/locales";
import { translator } from "../i18n/translate";
import type { LegendView } from "./legendView";
import { isPhone } from "./phone";
import { mutedText, operatorColors } from "./stations";

interface Props {
  locale: Locale;
  view: LegendView;
  // The station open, or the stations of the open list.
  detailKey: string | undefined;
}

// A direction, as the map draws it from zoom 12: a sector, in an operator's
// colour, translucent, or hollow: filled with the theme's `--hollow`.
function Sector({ hollow }: { hollow?: boolean }) {
  const color = operatorColors.swisscom;
  return (
    <svg
      viewBox="0 0 20 20"
      width="20"
      height="20"
      aria-hidden="true"
      className="flex-none"
    >
      <path
        d="M10 18 L3.2 3.4 A16 16 0 0 1 16.8 3.4 Z"
        fill={hollow ? undefined : color}
        style={hollow ? { fill: "var(--hollow)" } : undefined}
        fillOpacity={hollow ? 0.7 : 0.3}
        stroke={color}
        strokeWidth="1.5"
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
        fill={hollow ? undefined : "#2563eb"}
        style={hollow ? { fill: "var(--hollow)" } : undefined}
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
// operators without one. It starts folded, read once: a button the size of
// the map's controls, which still names whose file is missing. Unfolded, on
// a large screen it stops above the count of the stations and the credits,
// and scrolls when longer. On a phone it stands at the bottom right, above
// the control and the sheet at rest, and unfolds over the control.
export function CellsLegend({ locale, view, detailKey }: Props) {
  const t = translator(locale);
  const [open, setOpen] = useState(false);
  const bodyId = useId();
  // On a phone, the legend stands above the sheet: unfolded, it would rise
  // over the station just opened.
  useEffect(() => {
    if (detailKey && isPhone()) {
      setOpen(false);
    }
  }, [detailKey]);
  const line = "flex items-center gap-2";

  // Folded, a button the size of the map's controls: a sector, and the
  // operators without a file, named, so that the rule for the cells holds
  // even folded. Unfolded, a panel.
  const folded = [view.summary.error, view.summary.files, view.summary.missing]
    .filter(Boolean)
    .join(" · ");
  return (
    <section
      aria-label={t("mapCells.title")}
      className={`absolute top-[15rem] right-3.5 z-[4] flex flex-col text-[0.8125rem] phone:top-auto phone:right-3 phone:z-[2] ${
        open
          ? "max-h-[calc(100%-20rem-var(--attribution-height,0px))] w-72 max-w-[calc(100%-27rem)] overflow-hidden rounded-3xl bg-surface shadow-card phone:bottom-[calc(var(--sheet-rest,0px)+0.75rem)] phone:left-3 phone:max-h-[calc(100%-var(--sheet-rest,0px)-9rem)] phone:w-auto phone:max-w-none"
          : "phone:bottom-[calc(var(--sheet-rest,0px)+4.25rem)]"
      }`}
    >
      {open ? (
        <button
          type="button"
          aria-expanded={true}
          aria-controls={bodyId}
          className="flex min-h-11 w-full flex-none cursor-pointer items-center gap-2 px-4 text-left"
          onClick={() => setOpen(false)}
        >
          <span className="flex-1 font-bold">{t("mapCells.title")}</span>
          <svg
            viewBox="0 0 24 24"
            width="14"
            height="14"
            aria-hidden="true"
            className="flex-none rotate-180"
          >
            <path
              d="M6 9l6 6 6-6"
              fill="none"
              stroke="currentColor"
              strokeWidth="2.4"
            />
          </svg>
        </button>
      ) : (
        <button
          type="button"
          aria-expanded={false}
          aria-controls={bodyId}
          title={
            folded ? `${t("mapCells.title")}: ${folded}` : t("mapCells.title")
          }
          className="flex h-12 min-w-12 cursor-pointer items-center justify-center gap-1.5 rounded-[14px] bg-surface px-3 shadow-[0_2px_10px_rgb(22_24_28/0.14)]"
          onClick={() => setOpen(true)}
        >
          <Sector />
          {view.summary.error && (
            <span
              aria-hidden="true"
              className="grid size-4 place-items-center rounded-full bg-danger text-[0.6875rem] font-extrabold text-white"
            >
              !
            </span>
          )}
          {view.summary.missing && (
            <span
              aria-hidden="true"
              className="text-[0.75rem] font-bold whitespace-nowrap text-notice-foreground"
            >
              {view.summary.missing}
            </span>
          )}
          <span className="sr-only">
            {folded ? `${t("mapCells.title")}: ${folded}` : t("mapCells.title")}
          </span>
        </button>
      )}
      {/* Folded, the body is hidden: what it would announce is said here. */}
      {!open && (
        <p role="status" className="sr-only">
          {view.status?.text}
        </p>
      )}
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
        {view.drawn && view.scale === "directions" && (
          <ul className="space-y-1.5">
            <li className={line}>
              <Sector />
              {t("mapCells.sectors")}
            </li>
            <li className={line}>
              <Sector hollow />
              {t("mapCells.noStation")}
            </li>
            <li className={line}>
              <Dot color={operatorColors.swisscom} />
              {t("mapCells.noAzimuth")}
            </li>
          </ul>
        )}
        {view.drawn && view.hint && (
          <p className={`mt-2 ${mutedText}`}>{view.hint}</p>
        )}
      </div>
    </section>
  );
}
