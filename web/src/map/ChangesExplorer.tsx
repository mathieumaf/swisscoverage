import { useCallback, useEffect, useMemo, useState } from "react";
import { browserTimeoutMs, createApiClient } from "../api/client";
import type { Locale } from "../i18n/locales";
import { translator } from "../i18n/translate";
import { ChangeList } from "./ChangeList";
import ChangesMap from "./ChangesMap";
import { ChangeTotals } from "./ChangeTotals";
import {
  type ChangedSite,
  type ChangeFilters,
  type ChangeSummary,
  countGroups,
  inView,
  matchesChange,
  readChangeFilters,
  toChangedSites,
  type View,
  writeChangeFilters,
} from "./changes";
import { operators } from "./filters";
import type { Period } from "./period";
import { mutedText, operatorColors, operatorDot } from "./stations";

interface Props {
  locale: Locale;
  // The origin of the public API, which the browser calls itself.
  apiUrl: string;
  period: Period;
  counts: ChangeSummary["operators"];
}

type State =
  | { status: "loading" }
  | { status: "error" }
  | { status: "ready"; sites: ChangedSite[] };

function toggled<T>(kept: Set<T>, value: T): Set<T> {
  const next = new Set(kept);
  if (!next.delete(value)) {
    next.add(value);
  }
  return next;
}

// What changed over the period, on a map and as a list beside it, from
// GET /v1/changes. The page around it has rendered the period and the totals.
// It gives the page's grid three children: the totals and the operators, the
// map, and the list.
export default function ChangesExplorer({
  locale,
  apiUrl,
  period: { from, to },
  counts,
}: Props) {
  const t = translator(locale);
  const [state, setState] = useState<State>({ status: "loading" });
  const [filters, setFilters] = useState(() =>
    readChangeFilters(new URLSearchParams(window.location.search)),
  );
  const [chosenIds, setChosenIds] = useState<string[]>([]);
  const [opened, setOpened] = useState<string[] | undefined>();
  const [target, setTarget] = useState<ChangedSite | undefined>();
  const [view, setView] = useState<View | undefined>();

  useEffect(() => {
    let cancelled = false;
    createApiClient(apiUrl, browserTimeoutMs)
      .GET("/v1/changes", { params: { query: { from, to } } })
      .then(({ data, response }) => {
        if (data === undefined) {
          throw new Error(`The API answered ${response.status}`);
        }
        if (!cancelled) {
          setState({ status: "ready", sites: toChangedSites(data) });
        }
      })
      .catch((cause: unknown) => {
        console.error("Loading the changes failed:", cause);
        if (!cancelled) {
          setState({ status: "error" });
        }
      });
    return () => {
      cancelled = true;
    };
  }, [apiUrl, from, to]);

  // Keep the filters in the address, without reloading it; the map keeps its
  // position there too, after `#map=`.
  useEffect(() => {
    const url = new URL(window.location.href);
    const search = new URLSearchParams(url.search);
    writeChangeFilters(filters, search);
    url.search = search.toString().replaceAll("%2C", ",");
    window.history.replaceState(window.history.state, "", url);
  }, [filters]);

  const shown = useMemo(
    () =>
      state.status === "ready"
        ? state.sites.filter((site) => matchesChange(site, filters))
        : [],
    [state, filters],
  );
  const chosen = useMemo(() => {
    const ids = new Set(chosenIds);
    return shown.filter((site) => ids.has(site.id));
  }, [shown, chosenIds]);
  const listed = useMemo(() => inView(shown, view), [shown, view]);

  // A new object each time: asked for again after the map was moved, the site
  // comes back into view.
  const locate = useCallback((site: ChangedSite) => setTarget({ ...site }), []);

  const open = useCallback((ids: string[]) => {
    setChosenIds(ids);
    setOpened(ids);
  }, []);

  // A site the filters hide is no longer chosen, even once shown again.
  function changeFilters(next: ChangeFilters) {
    setFilters(next);
    setChosenIds(
      chosen.filter((site) => matchesChange(site, next)).map(({ id }) => id),
    );
  }

  return (
    <>
      <section
        className="col-start-1 flex flex-col gap-3 px-5"
        aria-label={t("changes.kinds")}
      >
        <ChangeTotals
          locale={locale}
          counts={countGroups(counts, filters.operators)}
          choice={{
            shown: filters.groups,
            onToggle: (group) =>
              changeFilters({
                ...filters,
                groups: toggled(filters.groups, group),
              }),
          }}
        />
        <fieldset>
          <legend className="sr-only">{t("filters.operator")}</legend>
          <ul className="flex flex-wrap gap-1.5">
            {operators.map((operator) => {
              const kept = filters.operators.has(operator);
              return (
                <li key={operator}>
                  <button
                    type="button"
                    aria-pressed={kept}
                    className={`flex min-h-9 cursor-pointer items-center gap-1.5 rounded-full border-2 pr-3 pl-2.5 text-[0.8125rem] font-semibold ${kept ? "border-foreground bg-surface" : "border-border text-muted hover:text-foreground"}`}
                    onClick={() =>
                      changeFilters({
                        ...filters,
                        operators: toggled(filters.operators, operator),
                      })
                    }
                  >
                    <span
                      className={operatorDot}
                      style={{ background: operatorColors[operator] }}
                    />
                    {t(`operator.${operator}`)}
                  </button>
                </li>
              );
            })}
          </ul>
        </fieldset>
      </section>
      <div className="col-start-2 row-span-3 row-start-1 max-[56rem]:col-start-1 max-[56rem]:row-span-1 max-[56rem]:row-start-auto max-[56rem]:px-3">
        <div className="sticky top-3 h-[calc(100dvh-1.5rem)] overflow-hidden rounded-3xl bg-border max-[56rem]:relative max-[56rem]:top-0 max-[56rem]:h-[55dvh]">
          <ChangesMap
            locale={locale}
            sites={shown}
            chosen={chosen}
            target={target}
            onChoose={open}
            onView={setView}
          />
        </div>
      </div>
      <section className="col-start-1 px-5 pb-6">
        {state.status === "ready" ? (
          <ChangeList
            locale={locale}
            sites={listed}
            chosen={chosen}
            opened={opened}
            onChoose={(site) => open([site.id])}
            onLocate={locate}
            onBack={() => open([])}
          />
        ) : (
          <p
            role="status"
            className={state.status === "error" ? "text-danger" : mutedText}
          >
            {t(state.status === "error" ? "changes.error" : "changes.loading")}
          </p>
        )}
      </section>
    </>
  );
}
