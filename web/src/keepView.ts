// Another language keeps what the address holds beyond its path: a map's
// filters, its open station and its position, which the map writes there as
// the visitor moves it. Each link marked `data-keep-view` is brought up to
// date before it is followed, opened in a new tab, or copied.
export function keepView(): void {
  for (const link of document.querySelectorAll<HTMLAnchorElement>(
    "a[data-keep-view]",
  )) {
    beforeUse(link, () => {
      link.href = link.pathname + window.location.search + window.location.hash;
    });
  }
}

// Runs `update` before a link is followed, opened in a new tab, or copied.
export function beforeUse(link: HTMLAnchorElement, update: () => void): void {
  for (const event of ["click", "auxclick", "contextmenu"]) {
    link.addEventListener(event, update);
  }
}
