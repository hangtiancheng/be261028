// @ts-check
(() => {
  "use strict";

  const root = document.documentElement;
  const lightLinks = /** @type {NodeListOf<HTMLLinkElement>} */ (
    document.querySelectorAll('link[rel~="icon"][href*="h-mark"]')
  );
  const darkLinks = /** @type {NodeListOf<HTMLLinkElement>} */ (
    document.querySelectorAll('link[rel~="icon"][href*="h-icon"]')
  );

  const script =
    document.currentScript ||
    document.querySelector('script[src*="theme-icon.js"]');
  const storageKey = script?.getAttribute("data-theme-key");
  const media = window.matchMedia("(prefers-color-scheme: dark)");

  /** @returns {"dark" | "light" | null} */
  function storedTheme() {
    if (!storageKey) return null;
    let raw;
    try {
      raw = window.localStorage.getItem(storageKey);
    } catch {
      return null;
    }
    if (!raw) return null;
    if (raw === "dark" || raw === "light") return raw;
    try {
      const value = JSON.parse(raw);
      const theme = value?.state?.theme ?? value?.theme;
      return theme === "dark" || theme === "light" ? theme : null;
    } catch {
      return null;
    }
  }

  /** @returns {void} */
  function apply() {
    const theme =
      root.dataset.theme ?? storedTheme() ?? (media.matches ? "dark" : "light");
    if (root.dataset.theme !== theme) root.dataset.theme = theme;
    const dark = theme === "dark";
    document
      .querySelector('meta[name="theme-color"]')
      ?.setAttribute("content", dark ? "#101b1b" : "#f1f8f6");
    for (const link of lightLinks) link.media = dark ? "not all" : "all";
    for (const link of darkLinks) link.media = dark ? "all" : "not all";
  }

  apply();
  new MutationObserver(apply).observe(root, {
    attributes: true,
    attributeFilter: ["data-theme"],
  });
  function syncTheme() {
    root.dataset.theme = storedTheme() ?? (media.matches ? "dark" : "light");
  }
  media.addEventListener("change", syncTheme);
  window.addEventListener("storage", (event) => {
    if (event.key === storageKey || event.key === null) syncTheme();
  });
})();
