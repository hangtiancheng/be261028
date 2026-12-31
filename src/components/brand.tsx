import { customElement } from "@yukino.js/lit-jsx";
import { icon } from "@yukino.js/lit-jsx/community";
import { unsafeHTML } from "lit/directives/unsafe-html.js";
import { ICONS } from "../lib/icons";
import { UiElement } from "./base";

@customElement("x-brand")
export class Brand extends UiElement {
  render() {
    return (
      <span className="flex items-center gap-2.5 text-[1.4rem] font-extrabold tracking-tight">
        <span className="grid size-10 place-items-center rounded-[14px] bg-brand-500 text-white shadow-brand">
          {unsafeHTML(icon(ICONS.rabbit, "size-6"))}
        </span>
        <span>
          Group<span className="text-brand-600">Buy</span>
        </span>
      </span>
    );
  }
}

@customElement("x-theme-toggle")
export class ThemeToggle extends UiElement {
  private toggle() {
    const root = document.documentElement;
    const theme = root.dataset.theme === "dark" ? "light" : "dark";
    root.dataset.theme = theme;
    try {
      localStorage.setItem("theme", theme);
    } catch {
      /* Browsing without storage */
    }
  }
  render() {
    return (
      <button
        type="button"
        className="btn btn-circle size-10 border-zinc-200 bg-panel text-zinc-700 shadow-xs hover:bg-brand-50"
        aria-label="Toggle color theme"
        onClick={() => this.toggle()}
      >
        {unsafeHTML(icon(ICONS.moon, "size-5 dark:hidden"))}
        {unsafeHTML(icon(ICONS.sun, "hidden size-5 dark:block"))}
      </button>
    );
  }
}
