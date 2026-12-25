import { type PointerEvent, useState } from "react";
import { formatDate, formatNumber, type Locale } from "../i18n/locales";
import { translator } from "../i18n/translate";
import { type Series, sinceFirst, stepPath, ticks } from "./series";

export interface ChartSeries extends Series {
  name: string;
  color: string;
}

interface Props {
  locale: Locale;
  // What the chart shows, for a screen reader.
  label: string;
  // When each snapshot was published, in milliseconds, the oldest first.
  moments: number[];
  series: ChartSeries[];
  // Without its control, as the server renders it before the scripts run.
  still?: boolean;
}

// The least distance between the ends of two lines, in percent of the height,
// for their names to fit beside them.
const nameHeight = 9;

// How numbers of sites moved away from the first snapshot's: a line each, and
// above them the numbers themselves, on the latest day or on the one the
// visitor points at. Everything but the lines is HTML placed in percent, so
// that the text keeps its size on any screen, without scripts.
export function CountsChart({
  locale,
  label,
  moments,
  series,
  still = false,
}: Props) {
  const t = translator(locale);
  const last = moments.length - 1;
  const [index, setIndex] = useState(last);
  const first = moments[0] ?? 0;
  const length = (moments[last] ?? 0) - first;
  const day = (moment = 0) => formatDate(locale, new Date(moment));
  const signed = (value: number) =>
    formatNumber(locale, value, { signDisplay: "exceptZero" });

  const lines = series.map((line) => ({
    ...line,
    changes: sinceFirst(line.values),
  }));
  const marks = ticks(lines.flatMap(({ changes }) => changes));
  const low = marks[0] ?? 0;
  const high = marks.at(-1) ?? 1;
  const xOf = (moment = 0) => ((moment - first) / length) * 100;
  const yOf = (change = 0) => ((high - change) / (high - low)) * 100;
  const xs = moments.map(xOf);
  const ends = lines
    .map(({ changes }) => yOf(changes[last]))
    .sort((a, b) => a - b);
  const named = ends.every(
    (end, place) => place === 0 || end - (ends[place - 1] ?? 0) >= nameHeight,
  );
  const nameLength = Math.max(...lines.map(({ name }) => name.length));

  function point(event: PointerEvent<HTMLDivElement>) {
    const box = event.currentTarget.getBoundingClientRect();
    const x = ((event.clientX - box.left) / box.width) * 100;
    const distances = xs.map((candidate) => Math.abs(candidate - x));
    setIndex(distances.indexOf(Math.min(...distances)));
  }

  return (
    <div>
      <p className="text-[0.9375rem] font-bold">
        {t("statistics.on", { date: day(moments[index]) })}
      </p>
      <ul className="mt-3 grid grid-cols-[repeat(auto-fit,minmax(7.5rem,1fr))] gap-x-4 gap-y-3">
        {lines.map((line) => (
          <li key={line.key}>
            <span className="flex items-center gap-2 text-[0.8125rem] font-semibold text-muted">
              <span
                className="h-1 w-4 flex-none rounded-full"
                style={{ background: line.color }}
              />
              {line.name}
            </span>
            <span className="mt-1 flex flex-wrap items-baseline gap-x-2">
              <span className="text-[1.375rem] leading-tight font-extrabold tracking-[-0.02em]">
                {formatNumber(locale, line.values[index] ?? 0)}
              </span>
              <span className="text-[0.8125rem] font-bold text-muted">
                {signed(line.changes[index] ?? 0)}
              </span>
            </span>
          </li>
        ))}
      </ul>
      {length > 0 && (
        <figure className="mt-6">
          <figcaption className="text-[0.8125rem] text-muted">
            {t("statistics.axis", { date: day(first) })}
          </figcaption>
          <div
            className="mt-4 mr-2 ml-11"
            style={named ? { marginRight: `${1 + nameLength / 2}rem` } : {}}
          >
            <div
              className="relative h-64 touch-pan-y phone:h-52"
              onPointerDown={point}
              onPointerMove={point}
              onPointerLeave={(event) => {
                // A finger leaves as it lifts: what it chose stays.
                if (event.pointerType === "mouse") {
                  setIndex(last);
                }
              }}
            >
              {marks.map((mark) => (
                <div
                  key={mark}
                  className={`absolute inset-x-0 border-t ${mark === 0 ? "border-muted" : "border-border"}`}
                  style={{ top: `${yOf(mark)}%` }}
                >
                  <span className="absolute right-full mr-2 -translate-y-1/2 text-[0.75rem] whitespace-nowrap text-muted">
                    {signed(mark)}
                  </span>
                </div>
              ))}
              {index !== last && (
                <div
                  className="absolute inset-y-0 w-px bg-foreground"
                  style={{ left: `${xs[index]}%` }}
                />
              )}
              <svg
                viewBox="0 0 100 100"
                preserveAspectRatio="none"
                aria-hidden="true"
                className="absolute inset-0 size-full overflow-visible"
              >
                {lines.map((line) => (
                  <path
                    key={line.key}
                    d={stepPath(xs, line.changes.map(yOf))}
                    fill="none"
                    style={{ stroke: line.color }}
                    strokeWidth="2"
                    strokeLinejoin="round"
                    strokeLinecap="round"
                    vectorEffect="non-scaling-stroke"
                  />
                ))}
              </svg>
              {lines.map((line) => (
                <span
                  key={line.key}
                  className="absolute size-2.5 -translate-1/2 rounded-full ring-2 ring-surface"
                  style={{
                    left: `${xs[index]}%`,
                    top: `${yOf(line.changes[index])}%`,
                    background: line.color,
                  }}
                />
              ))}
              {named &&
                lines.map((line) => (
                  <span
                    key={line.key}
                    aria-hidden="true"
                    className="absolute left-full ml-3 -translate-y-1/2 text-[0.75rem] font-bold whitespace-nowrap"
                    style={{ top: `${yOf(line.changes[last])}%` }}
                  >
                    {line.name}
                  </span>
                ))}
              {!still && (
                // The same choice from the keyboard and for a screen reader.
                <input
                  type="range"
                  min={0}
                  max={last}
                  value={index}
                  aria-label={label}
                  aria-valuetext={`${day(moments[index])}: ${lines
                    .map(
                      ({ name, values }) =>
                        `${name} ${formatNumber(locale, values[index] ?? 0)}`,
                    )
                    .join(", ")}`}
                  className="pointer-events-none absolute inset-0 size-full appearance-none rounded-lg bg-transparent outline-offset-4 [&::-moz-range-thumb]:opacity-0 [&::-webkit-slider-thumb]:opacity-0"
                  onChange={(event) => setIndex(Number(event.target.value))}
                />
              )}
            </div>
            <p className="mt-2 flex justify-between text-[0.75rem] text-muted">
              <span>{day(first)}</span>
              <span>{day(moments[last])}</span>
            </p>
          </div>
        </figure>
      )}
    </div>
  );
}
