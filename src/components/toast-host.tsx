import { customElement, state } from "@yukino.js/lit-jsx";
import { unsafeHTML } from "lit/directives/unsafe-html.js";
import { animate } from "motion";
import { ICONS } from "../lib/icons";
import { icon } from "@yukino.js/lit-jsx/community";
import { subscribeToasts, type ToastItem } from "../lib/toast";
import { UiElement } from "./base";

const KIND_ICON: Record<string, string> = {
  success: ICONS.check,
  error: ICONS.close,
  info: ICONS.info,
};

const KIND_STYLE: Record<string, string> = {
  success: "border-emerald-200/80 bg-emerald-50/95 text-emerald-700",
  error: "border-rose-200/80 bg-rose-50/95 text-rose-600",
  info: "border-zinc-200/80 bg-white/95 text-zinc-700",
};

/** Global toast host: subscribes to the lib/toast store; motion drives the enter/leave transitions. */
@customElement("x-toast-host")
export class ToastHost extends UiElement {
  @state() private items: ToastItem[] = [];
  private unsub?: () => void;
  private entered = new Set<number>();

  override connectedCallback(): void {
    super.connectedCallback();
    this.unsub = subscribeToasts((items) => {
      this.items = items;
    });
  }

  override disconnectedCallback(): void {
    super.disconnectedCallback();
    this.unsub?.();
  }

  protected override updated(): void {
    const live = new Set(this.items.map((t) => t.id));
    this.entered.forEach((id) => {
      if (!live.has(id)) this.entered.delete(id);
    });
    this.querySelectorAll<HTMLElement>("[data-toast-id]").forEach((el) => {
      const id = Number(el.dataset.toastId);
      const item = this.items.find((t) => t.id === id);
      if (!item) return;
      if (!this.entered.has(id)) {
        this.entered.add(id);
        animate(
          el,
          {
            opacity: [0, 1],
            transform: [
              "translateY(-16px) scale(.96)",
              "translateY(0) scale(1)",
            ],
          },
          { duration: 0.32, ease: [0.22, 1, 0.36, 1] },
        );
      } else if (item.leaving) {
        animate(
          el,
          {
            opacity: [1, 0],
            transform: [
              "translateY(0) scale(1)",
              "translateY(-12px) scale(.96)",
            ],
          },
          { duration: 0.26, ease: "easeIn" },
        );
      }
    });
  }

  render() {
    return (
      <div
        role="status"
        aria-live="polite"
        className="pointer-events-none fixed inset-x-0 top-16 z-100 flex flex-col items-center gap-2 px-4"
      >
        {this.items.map((t) => (
          <div
            key={String(t.id)}
            data-toast-id={String(t.id)}
            className={`pointer-events-auto flex max-w-full items-center gap-2 rounded-full border px-4 py-2.5 text-sm font-medium wrap-anywhere shadow-raised backdrop-blur sm:max-w-sm ${KIND_STYLE[t.kind]}`}
          >
            {unsafeHTML(
              icon(KIND_ICON[t.kind], "h-4 w-4 shrink-0 [stroke-width:2.4]"),
            )}
            <span>{t.message}</span>
          </div>
        ))}
      </div>
    );
  }
}
