import { formatNumber, type Locale } from "../i18n/locales";
import { translator } from "../i18n/translate";
import { type ChangeGroup, changeGroups, changeSymbols } from "./changes";

// The symbol of a group of changes, as the map draws it.
export function ChangeSymbol({
  group,
  className = "size-6",
}: {
  group: ChangeGroup;
  className?: string;
}) {
  const { color, path } = changeSymbols[group];
  return (
    <svg
      viewBox="0 0 24 24"
      aria-hidden="true"
      className={`flex-none ${className}`}
    >
      <circle cx="12" cy="12" r="11" fill={color} />
      <path
        d={path}
        fill="none"
        stroke="#ffffff"
        strokeWidth="2.6"
        strokeLinecap="round"
        strokeLinejoin="round"
      />
    </svg>
  );
}

interface Props {
  locale: Locale;
  counts: Record<ChangeGroup, number>;
  // The groups shown, and what shows or hides one. Without it, as the server
  // renders the totals before the page's scripts run, they are only read.
  choice?: {
    shown: Set<ChangeGroup>;
    onToggle: (group: ChangeGroup) => void;
  };
}

// How many sites are in each group: the page's figures, the legend of its map
// and, once its scripts run, what the map and the list show.
export function ChangeTotals({ locale, counts, choice }: Props) {
  const t = translator(locale);
  return (
    <ul className="grid grid-cols-2 gap-2">
      {changeGroups.map((group) => {
        const kept = choice?.shown.has(group);
        const content = (
          <>
            <span className="flex items-center gap-2">
              <ChangeSymbol group={group} />
              <span className="text-[1.375rem] leading-none font-extrabold tracking-[-0.02em]">
                {formatNumber(locale, counts[group])}
              </span>
            </span>
            <span className="text-[0.8125rem] leading-tight font-semibold text-muted">
              {t(`changes.${group}`)}
            </span>
          </>
        );
        const tile =
          "flex h-full w-full flex-col gap-1.5 rounded-2xl border-2 p-3 text-left";
        return (
          <li key={group}>
            {choice ? (
              <button
                type="button"
                aria-pressed={kept}
                className={`${tile} cursor-pointer ${kept ? "border-foreground bg-surface" : "border-border opacity-70 hover:opacity-100"}`}
                onClick={() => choice.onToggle(group)}
              >
                {content}
              </button>
            ) : (
              <div className={`${tile} border-border bg-surface`}>
                {content}
              </div>
            )}
          </li>
        );
      })}
    </ul>
  );
}
