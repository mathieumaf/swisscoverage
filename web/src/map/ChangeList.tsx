import { type ReactNode, useEffect, useRef, useState } from "react";
import { formatNumber, type Locale } from "../i18n/locales";
import { translator } from "../i18n/translate";
import { ChangeSymbol } from "./ChangeTotals";
import type { ChangedSite } from "./changes";
import { changes, describePeriod, periodFields } from "./describe";
import {
  lv95Of,
  mutedText,
  operatorColors,
  operatorDot,
  stationPath,
} from "./stations";

interface Props {
  locale: Locale;
  // The sites in view that the filters keep.
  sites: ChangedSite[];
  // The sites chosen, on the map or in the list, shown in place of the list
  // with all that changed.
  chosen: ChangedSite[];
  onChoose: (site: ChangedSite) => void;
  // Zooms the map in on a site.
  onLocate: (site: ChangedSite) => void;
  onBack: () => void;
}

// How many sites the list shows at first, and adds each time.
const step = 50;

// What the map shows, as text: the sites in view, or those chosen.
export function ChangeList({
  locale,
  sites,
  chosen,
  onChoose,
  onLocate,
  onBack,
}: Props) {
  const t = translator(locale);
  const [limit, setLimit] = useState(step);
  const back = useRef<HTMLButtonElement>(null);
  const heading = useRef<HTMLHeadingElement>(null);
  const first = useRef<HTMLLIElement>(null);
  const chosenKey = chosen.map((site) => site.id).join("\n");
  // Where the page stood when a site was chosen in the list, and whether the
  // visitor asked to go back to it: a filter may also hide the sites chosen,
  // and then the page stays where it is.
  const left = useRef<number | undefined>(undefined);
  const returning = useRef(false);
  const before = useRef<string[]>([]);

  // The sites chosen take the place of the list: focus follows, and the page
  // moves as little as needed to show the first. When a filter only hides some
  // of them, both stay where they are.
  useEffect(() => {
    const ids = chosenKey === "" ? [] : chosenKey.split("\n");
    const fewer =
      ids.length < before.current.length &&
      ids.every((id) => before.current.includes(id));
    before.current = ids;
    if (ids.length > 0) {
      if (fewer) {
        return;
      }
      back.current?.focus({ preventScroll: true });
      first.current?.scrollIntoView({ block: "nearest" });
      return;
    }
    if (returning.current) {
      heading.current?.focus({ preventScroll: true });
      if (left.current !== undefined) {
        window.scrollTo({ top: left.current });
      }
    }
    returning.current = false;
    left.current = undefined;
  }, [chosenKey]);

  if (chosen.length > 0) {
    return (
      <>
        <button
          ref={back}
          type="button"
          className="-ml-1 flex min-h-10 cursor-pointer items-center gap-1 rounded-full px-1 text-[0.875rem] font-bold text-accent"
          onClick={() => {
            returning.current = true;
            onBack();
          }}
        >
          <svg viewBox="0 0 24 24" width="18" height="18" aria-hidden="true">
            <path
              d="M15 6l-6 6 6 6"
              fill="none"
              stroke="currentColor"
              strokeWidth="2.4"
              strokeLinecap="round"
              strokeLinejoin="round"
            />
          </svg>
          {t("changes.back")}
        </button>
        {chosen.length > 1 && (
          <h2 className="mt-1 text-[1.0625rem] font-extrabold">
            {t("choice.title", { count: formatNumber(locale, chosen.length) })}
          </h2>
        )}
        <ul className="mt-2 flex flex-col gap-3">
          {chosen.map((site, index) => (
            <li
              key={site.id}
              ref={index === 0 ? first : undefined}
              // The way back shows above it.
              className="scroll-mt-24 scroll-mb-3"
            >
              <Detail locale={locale} site={site} onLocate={onLocate} />
            </li>
          ))}
        </ul>
      </>
    );
  }

  return (
    <>
      <h2
        ref={heading}
        tabIndex={-1}
        aria-live="polite"
        className="text-[1.0625rem] font-extrabold outline-none"
      >
        {sites.length === 1
          ? t("changes.inViewOne")
          : t("changes.inViewOther", {
              count: formatNumber(locale, sites.length),
            })}
      </h2>
      {sites.length === 0 && (
        <p className={`mt-1 ${mutedText}`}>{t("changes.none")}</p>
      )}
      <ul className="-mx-2 mt-2">
        {sites.slice(0, limit).map((site) => (
          <li key={site.id}>
            <button
              type="button"
              className="flex w-full cursor-pointer items-start gap-3 rounded-2xl px-2 py-2.5 text-left hover:bg-surface focus-visible:bg-surface"
              onClick={() => {
                left.current = window.scrollY;
                onChoose(site);
              }}
            >
              <ChangeSymbol group={site.group} className="mt-0.5 size-5" />
              <span className="min-w-0">
                <span className="sr-only">{t(`change.${site.group}`)}: </span>
                <span className="font-bold wrap-anywhere">{site.name}</span>{" "}
                {/* One label can stand at several positions. */}
                <span className={mutedText}>{lv95Of(site.id)}</span>
                <br />
                <span className={mutedText}>{summary(locale, site)}</span>
              </span>
            </button>
          </li>
        ))}
      </ul>
      {sites.length > limit && (
        <button
          type="button"
          className="mt-2 min-h-11 w-full cursor-pointer rounded-2xl bg-surface font-bold text-accent"
          onClick={() => setLimit(limit + step)}
        >
          {t("changes.more", {
            count: formatNumber(locale, Math.min(step, sites.length - limit)),
          })}
        </button>
      )}
    </>
  );
}

function movedText(locale: Locale, distance: number): string {
  return translator(locale)("changes.distance", {
    distance: formatNumber(locale, distance, { maximumFractionDigits: 1 }),
  });
}

// What a line of the list says of a site: what it is, when it appeared or
// disappeared, or what changed.
function summary(locale: Locale, site: ChangedSite): string {
  const t = translator(locale);
  const { before, after, movedFrom } = site;
  if (before && after) {
    return [
      ...changes(locale, before, after).map(({ label }) => t(label)),
      ...(movedFrom ? [movedText(locale, movedFrom.distance)] : []),
    ].join(" · ");
  }
  const state = after ?? before;
  if (!state) {
    return "";
  }
  return [t(`kind.${state.kind}`), state.technologies.join(", ")]
    .filter((part) => part !== "")
    .join(" · ");
}

// All that changed of a site: each value before and after, or what was
// published of a site found on one of the two days only.
function Detail({
  locale,
  site,
  onLocate,
}: {
  locale: Locale;
  site: ChangedSite;
  onLocate: (site: ChangedSite) => void;
}) {
  const t = translator(locale);
  const { before, after, movedFrom } = site;
  const only = before && after ? undefined : (after ?? before);
  const text = only && describePeriod(locale, only);
  return (
    <article className="rounded-2xl bg-surface p-4">
      <p className="flex flex-wrap items-center gap-x-1.5 gap-y-1 text-[0.8125rem] font-bold text-muted">
        <ChangeSymbol group={site.group} className="size-5" />
        {t(`change.${site.group}`)}
        <span aria-hidden="true">·</span>
        <span
          className={operatorDot}
          style={{
            background: operatorColors[site.operator] ?? operatorColors.other,
          }}
        />
        {t(`operator.${site.operator}`)}
      </p>
      <h3 className="mt-1.5 text-[1.25rem] leading-tight font-extrabold tracking-[-0.01em] wrap-anywhere">
        {site.name}
      </h3>
      <p className={mutedText}>{lv95Of(site.id)}</p>
      <dl className="mt-3 flex flex-col gap-2 text-[0.875rem]">
        {before &&
          after &&
          changes(locale, before, after).map((change) => (
            <Value key={change.label} label={t(change.label)}>
              <del className="text-muted">{change.before}</del>
              {" → "}
              <ins className="font-bold no-underline">{change.after}</ins>
            </Value>
          ))}
        {text &&
          periodFields.map(({ key, label }) => (
            <Value key={key} label={t(label)}>
              <span className="font-semibold">{text[key]}</span>
            </Value>
          ))}
        {movedFrom && (
          <Value label={t("sheet.position")}>
            <span className="font-semibold">
              {movedText(locale, movedFrom.distance)}
            </span>
          </Value>
        )}
      </dl>
      <p className="mt-3 flex flex-wrap gap-x-4 gap-y-2 text-[0.875rem] font-bold">
        <button
          type="button"
          className="cursor-pointer text-accent underline"
          onClick={() => onLocate(site)}
        >
          {t("station.onMap")}
        </button>
        <a href={stationPath(locale, site.id)}>{t("changes.page")}</a>
        {/* A site is its label and its position: the page of the one it left
            holds its history until then. */}
        {movedFrom && (
          <a href={stationPath(locale, movedFrom.id)}>
            {t("changes.pageBefore")}
          </a>
        )}
      </p>
    </article>
  );
}

function Value({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div>
      <dt className="text-muted">{label}</dt>
      <dd className="wrap-anywhere">{children}</dd>
    </div>
  );
}
