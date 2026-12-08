import { formatList, formatNumber, type Locale } from "../i18n/locales";
import { translator } from "../i18n/translate";
import {
  type CellsView,
  type CellText,
  cellCount,
  cellDirections,
  cellsByTechnology,
  type DirectionChoice,
  sourceText,
} from "./cells";
import { sectorHalfAngle } from "./directions";
import { mutedText, type Operator, operatorColors } from "./stations";

interface Props {
  locale: Locale;
  operator: Operator;
  // undefined while the cells load.
  view: CellsView | undefined;
  // The station's page, where each cell shows every value.
  pagePath: string;
  // The direction chosen, here or on the map, as `directionKey` writes it.
  direction: string | undefined;
  onDirection: (key: string | undefined) => void;
}

// A station's cells on its sheet: a rose of the directions they point in,
// the file they come from, and the list of the cells by technology, which a
// direction chosen on the rose narrows.
export function StationCells({
  locale,
  operator,
  view,
  pagePath,
  direction: chosen,
  onDirection,
}: Props) {
  const t = translator(locale);
  const color = operatorColors[operator];

  if (view === undefined) {
    return (
      <p role="status" className={`mt-4 ${mutedText}`}>
        {t("sheet.cellsLoading")}
      </p>
    );
  }

  return (
    <section className="mt-5" aria-labelledby="sheet-cells">
      <div className="flex items-baseline justify-between gap-3">
        <h3 id="sheet-cells" className="text-[1.0625rem] font-extrabold">
          {t("station.cells")}
        </h3>
        {view.type === "cells" && (
          <p className="text-[0.8125rem] font-bold text-muted">
            {cellCount(locale, view.total)}
          </p>
        )}
      </div>

      {view.type === "error" ? (
        <p className="mt-2 rounded-2xl bg-notice px-4 py-3 text-[0.875rem] font-semibold text-notice-foreground">
          {t("cells.unavailable")}
        </p>
      ) : view.type !== "cells" ? (
        <p className="mt-2 rounded-2xl bg-field px-4 py-3 text-[0.875rem] font-semibold">
          {view.type === "noFile"
            ? t("cells.noFile", { operator: t(`operator.${operator}`) })
            : view.type === "notRequested"
              ? t("cells.notRequested")
              : view.type === "notPublished"
                ? t("cells.notPublished")
                : t("cells.none", { operator: t(`operator.${operator}`) })}
        </p>
      ) : (
        <Cells
          locale={locale}
          color={color}
          view={view}
          chosen={chosen}
          onChoose={(key) => onDirection(key === chosen ? undefined : key)}
        />
      )}

      {/* Where the cells shown come from, and whose are missing: the rule
          for the cells (docs/roadmap.md). A sheet without cells says only
          why. */}
      {(view.type === "cells" || view.type === "none") && (
        <div className={`mt-3 flex flex-col gap-1 ${mutedText}`}>
          {view.type === "cells" &&
            view.sources.map((source) => (
              <p key={source.name} className="font-semibold text-foreground">
                {sourceText(locale, source)}
              </p>
            ))}
          {view.type === "none" && <p>{sourceText(locale, view.file)}</p>}
          {view.files.missing && (
            <p className="font-semibold text-notice-foreground">
              {t("cells.filesMissing", { operators: view.files.missing })}
            </p>
          )}
          <p>{t("cells.source")}</p>
        </div>
      )}
      {view.type === "cells" && (
        <a
          className="mt-3 flex min-h-11 items-center justify-center rounded-2xl bg-field px-4 text-center text-[0.875rem] font-bold text-accent no-underline"
          href={`${pagePath}#cells`}
        >
          {t("sheet.cellsPage")}
        </a>
      )}
    </section>
  );
}

function Cells({
  locale,
  color,
  view,
  chosen: asked,
  onChoose,
}: {
  locale: Locale;
  color: string;
  view: Extract<CellsView, { type: "cells" }>;
  chosen: string | undefined;
  onChoose: (key: string) => void;
}) {
  const t = translator(locale);
  const directions = cellDirections(locale, view.groups);
  // The map's tiles and this list are read apart: a direction chosen there
  // that this station's cells no longer have chooses nothing here.
  const chosen = directions.some((one) => one.key === asked)
    ? asked
    : undefined;
  const groups = cellsByTechnology(view.groups, chosen);
  const chip =
    "flex min-h-9 cursor-pointer items-center gap-1.5 rounded-full border-[1.5px] px-3 text-[0.8125rem] font-bold";

  // A station whose cells state no azimuth, such as one indoors, has
  // nothing to draw or choose.
  const pointing = directions.some((one) => one.azimuth !== undefined);

  return (
    <>
      {pointing && (
        <>
          <Rose
            locale={locale}
            color={color}
            directions={directions}
            chosen={chosen}
            onChoose={onChoose}
          />
          <p className={`mt-1 text-center ${mutedText}`}>
            {t("sheet.directionsHint")}
          </p>
        </>
      )}
      <ul
        hidden={!pointing}
        className="mt-3 flex flex-wrap justify-center gap-1.5"
        aria-label={t("sheet.directions")}
      >
        <li>
          <button
            type="button"
            aria-pressed={chosen === undefined}
            className={`${chip} ${chosen === undefined ? "border-foreground bg-foreground text-surface" : "border-border bg-surface"}`}
            // Choosing the direction asked again lets it go, on the map too,
            // even one these cells do not have.
            onClick={() => asked !== undefined && onChoose(asked)}
          >
            {t("sheet.allDirections")}
          </button>
        </li>
        {directions.map((direction) => {
          const pressed = chosen === direction.key;
          return (
            <li key={direction.key}>
              <button
                type="button"
                aria-pressed={pressed}
                className={`${chip} ${pressed ? "text-white" : "bg-surface"}`}
                style={{
                  borderColor: color,
                  background: pressed ? color : undefined,
                }}
                onClick={() => onChoose(direction.key)}
              >
                {direction.label}
                <span
                  className={`rounded-full px-1.5 text-[0.75rem] ${pressed ? "bg-white/25" : "bg-field text-muted"}`}
                >
                  {formatNumber(locale, direction.count)}
                </span>
              </button>
            </li>
          );
        })}
      </ul>

      {groups.map((group) => (
        <div key={group.technology} className="mt-4">
          <h4 className="flex items-center gap-2 font-extrabold">
            {group.technology}
            <span className="rounded-full bg-field px-2 text-[0.75rem] text-muted">
              {formatNumber(locale, group.cells.length)}
            </span>
          </h4>
          <ul className="mt-2 flex flex-col gap-1.5">
            {group.cells.map((cell) => (
              <Cell key={cell.key} locale={locale} color={color} cell={cell} />
            ))}
          </ul>
        </div>
      ))}

      {view.total > view.shown && (
        <p className="mt-3 text-[0.875rem] font-semibold">
          {t("cells.truncated", {
            shown: formatNumber(locale, view.shown),
            total: formatNumber(locale, view.total),
          })}
        </p>
      )}

      {(view.common.length > 0 || view.blank.length > 0) && (
        <details className="mt-3 rounded-2xl bg-field px-4 py-1 text-[0.8125rem]">
          <summary className="cursor-pointer py-2 font-bold text-accent">
            {t("cells.common")}
          </summary>
          <dl className="flex flex-col gap-1.5 pb-2">
            {view.common.map(({ label, value }) => (
              <div key={label} className="min-w-0">
                <dt className="text-muted">{t(label)}</dt>
                <dd className="font-semibold wrap-anywhere">{value}</dd>
              </div>
            ))}
          </dl>
          {view.blank.length > 0 && (
            <p className="pb-2 text-muted">
              {t("cells.blank", {
                fields: formatList(
                  locale,
                  view.blank.map((label) => t(label)),
                ),
              })}
            </p>
          )}
        </details>
      )}
    </>
  );
}

// One cell, in two lines: its frequency and band first, then where it
// points, how high, and since when. A click unfolds every value, labelled.
function Cell({
  locale,
  color,
  cell,
}: {
  locale: Locale;
  color: string;
  cell: CellText;
}) {
  const t = translator(locale);
  const unknown = t("sheet.unknown");
  const line = [
    cell.direction,
    cell.height === unknown
      ? undefined
      : t("cells.heightShort", { height: cell.height }),
    cell.since === undefined
      ? undefined
      : t("cells.sinceShort", { date: cell.since }),
  ].filter((part) => part !== undefined);
  const fields: { label: string; value: string }[] = [
    { label: t("cells.direction"), value: cell.direction },
    { label: t("cells.height"), value: cell.height },
    { label: t("cells.commissioned"), value: cell.commissioned },
    ...(cell.distance
      ? [{ label: t("cells.distance"), value: cell.distance }]
      : []),
    { label: t("cells.code"), value: cell.code },
    ...cell.others.map(({ label, value }) => ({ label: t(label), value })),
  ];
  return (
    <li className="rounded-xl bg-field">
      <details className="group">
        <summary className="flex cursor-pointer list-none items-center gap-2.5 px-3 py-2 [&::-webkit-details-marker]:hidden">
          <svg
            viewBox="-10 -10 20 20"
            width="18"
            height="18"
            aria-hidden="true"
            className="flex-none"
          >
            {cell.azimuth === undefined ? (
              <circle r="3" fill={color} />
            ) : (
              <path
                d="M0 -8 L4.5 1 L1.5 1 L1.5 8 L-1.5 8 L-1.5 1 L-4.5 1 Z"
                fill={color}
                transform={`rotate(${cell.azimuth})`}
              />
            )}
          </svg>
          <span className="min-w-0 flex-1">
            <span className="flex items-baseline justify-between gap-2">
              <span className="font-extrabold">{cell.frequency}</span>
              <span className="text-[0.75rem] font-bold">{cell.band}</span>
            </span>
            <span className="block text-[0.75rem] text-muted">
              {line.join(" · ")}
            </span>
          </span>
          <span className="flex flex-none text-muted transition-transform group-open:rotate-180">
            <svg viewBox="0 0 24 24" width="14" height="14" aria-hidden="true">
              <path
                d="M6 9l6 6 6-6"
                fill="none"
                stroke="currentColor"
                strokeWidth="2.4"
              />
            </svg>
          </span>
        </summary>
        <dl className="flex flex-col gap-1.5 border-t border-border px-3 pt-2 pb-3 text-[0.8125rem]">
          {fields.map(({ label, value }) => (
            <div key={label} className="flex justify-between gap-3">
              <dt className="text-muted">{label}</dt>
              <dd className="text-right font-semibold wrap-anywhere">
                {value}
              </dd>
            </div>
          ))}
        </dl>
      </details>
    </li>
  );
}

// The rose of the directions: a sector per azimuth, of the width the map
// draws, in the operator's colour; the one chosen stands out. Its sectors are
// a shortcut for the mouse: the buttons below say the same to everyone.
function Rose({
  locale,
  color,
  directions,
  chosen,
  onChoose,
}: {
  locale: Locale;
  color: string;
  directions: DirectionChoice[];
  chosen: string | undefined;
  onChoose: (key: string) => void;
}) {
  const ring = 86;
  const radius = 80;
  const half = sectorHalfAngle;
  const point = (degrees: number, length: number) => {
    const angle = (degrees * Math.PI) / 180;
    return `${(length * Math.sin(angle)).toFixed(2)} ${(-length * Math.cos(angle)).toFixed(2)}`;
  };
  return (
    <svg
      viewBox="-112 -112 224 224"
      className="mx-auto mt-2 block w-full max-w-[15rem]"
      aria-hidden="true"
    >
      <circle r={ring} fill="var(--field)" stroke="var(--border)" />
      <circle
        r={ring / 2}
        fill="none"
        stroke="var(--border)"
        strokeDasharray="2 3"
      />
      {[0, 90, 180, 270].map((degrees) => (
        <path
          key={degrees}
          d={`M${point(degrees, ring - 6)} L${point(degrees, ring)}`}
          stroke="var(--muted)"
          strokeWidth="1.5"
        />
      ))}
      {(
        [
          ["direction.n", 0],
          ["direction.e", 90],
          ["direction.s", 180],
          ["direction.w", 270],
        ] as const
      ).map(([letter, degrees]) => {
        const [x, y] = point(degrees, ring + 13).split(" ");
        return (
          <text
            key={letter}
            x={x}
            y={y}
            textAnchor="middle"
            dominantBaseline="central"
            className="fill-muted text-[0.75rem] font-bold"
          >
            {translator(locale)(letter)}
          </text>
        );
      })}
      {directions.map((direction) => {
        const azimuth = direction.azimuth;
        if (azimuth === undefined) {
          return null;
        }
        const active = chosen === undefined || chosen === direction.key;
        const strong = chosen === direction.key;
        return (
          // biome-ignore lint/a11y/noStaticElementInteractions: the buttons below the rose do the same for the keyboard and screen readers.
          <path
            key={direction.key}
            d={`M0 0 L${point(azimuth - half, radius)} A${radius} ${radius} 0 0 1 ${point(azimuth + half, radius)} Z`}
            fill={color}
            fillOpacity={strong ? 0.55 : active ? 0.28 : 0.08}
            stroke={color}
            strokeOpacity={active ? 1 : 0.35}
            strokeWidth={strong ? 2.5 : 1.5}
            strokeLinejoin="round"
            className="cursor-pointer"
            onClick={() => onChoose(direction.key)}
          />
        );
      })}
      <circle r="4.5" fill={color} stroke="#ffffff" strokeWidth="2" />
    </svg>
  );
}
