import { customElement, state } from "@yukino.js/lit-jsx";
import { unsafeHTML } from "lit/directives/unsafe-html.js";
import { Brand, ThemeToggle } from "../components/brand";
import { profiles } from "../lib/portraits";
import { setUsername } from "../lib/auth";
import { ICONS } from "../lib/icons";
import { icon, navigate, useSearchParams } from "@yukino.js/lit-jsx/community";
import { toast } from "../lib/toast";
import { UiElement } from "../components/base";

@customElement("x-login-page")
export class LoginPage extends UiElement {
  @state() private username = "";

  @state() private busy = false;

  @state() private slide = 0;

  private submit(e: Event): void {
    e.preventDefault();
    if (this.busy) return;
    const name = this.username.trim();
    if (!name || [...name].length > 64 || /[\s\p{Cc}]/u.test(name)) {
      toast.error("Use 1–64 characters without spaces or control characters");
      return;
    }
    this.busy = true;
    setUsername(name);
    window.setTimeout(() => {
      toast.success(`Welcome back, ${name}`);
      if (!this.isConnected) return;
      const [params] = useSearchParams();
      const id = params.get("goodsId");
      navigate(id ? "/?goodsId=" + encodeURIComponent(id) : "/", {
        replace: true,
      });
    }, 380);
  }

  private gallery() {
    const current = profiles[this.slide];
    return (
      <section
        aria-label="Rabbit photos"
        className="relative isolate h-44 overflow-hidden rounded-[22px] bg-zinc-100 sm:h-60 lg:h-auto lg:min-h-[530px]"
      >
        <img
          src={current.photo}
          alt="A brown rabbit"
          className={`absolute inset-0 size-full object-cover ${current.crop} lg:object-center dark:brightness-80`}
        />
        <div className="absolute inset-0 bg-linear-to-t from-stone-950/65 via-stone-950/5 to-transparent" />
        <div className="absolute inset-x-0 bottom-0 flex items-end justify-between gap-2 p-4 sm:p-7 lg:block lg:p-10">
          <h2 className="text-[28px] leading-[1.02] font-extrabold tracking-[-0.045em] text-white sm:text-4xl lg:text-[56px]">
            Team up.<span className="block text-[#abf7dc]">Pay less.</span>
          </h2>
          <div className="flex items-center justify-between lg:mt-5">
            <div className="hidden lg:flex">
              {profiles.map(({ name }, index) => (
                <button
                  key={name}
                  type="button"
                  aria-label={`Photo ${index + 1}`}
                  aria-current={index === this.slide ? "true" : "false"}
                  className="grid h-10 place-items-center px-1"
                  onClick={() => (this.slide = index)}
                >
                  <span
                    className={`h-2 rounded-full transition-all ${index === this.slide ? "w-7 bg-white" : "w-2 bg-white/55"}`}
                  />
                </button>
              ))}
            </div>
            <div className="flex gap-2">
              {[-1, 1].map((step) => (
                <button
                  key={String(step)}
                  type="button"
                  aria-label={step === 1 ? "Next photo" : "Previous photo"}
                  onClick={() =>
                    (this.slide =
                      (this.slide + step + profiles.length) % profiles.length)
                  }
                  className="btn btn-circle size-9 border-white/55 bg-white/15 text-white shadow-none backdrop-blur-md hover:bg-white/30 sm:size-10"
                >
                  {unsafeHTML(
                    icon(step === 1 ? ICONS.next : ICONS.previous, "size-5"),
                  )}
                </button>
              ))}
            </div>
          </div>
        </div>
      </section>
    );
  }

  render() {
    return (
      <div className="flex min-h-dvh flex-col app-shell px-3 pb-5 sm:px-8 lg:px-12">
        <header className="mx-auto flex w-full max-w-[1440px] items-center justify-between px-1 py-4 sm:py-7">
          <Brand />
          <ThemeToggle />
        </header>
        <main className="mx-auto flex w-full max-w-[510px] flex-1 items-center justify-center sm:py-5 lg:max-w-[1060px] lg:pb-20">
          <div className="card grid w-full gap-0 rounded-[30px] border border-zinc-200/70 bg-panel p-2.5 shadow-raised sm:p-4 lg:grid-cols-[1fr_1.03fr] lg:rounded-[36px]">
            {this.gallery()}
            <div className="mx-auto flex w-full max-w-[432px] flex-col justify-center px-2.5 py-6 sm:px-6 sm:py-10">
              <h1 className="text-3xl font-extrabold tracking-[-0.045em] sm:text-[38px] sm:leading-tight">
                Welcome back
              </h1>
              <p className="mt-1.5 text-sm text-zinc-500 sm:text-base">
                Sign in to start or join a group buy.
              </p>
              <form onSubmit={(e) => this.submit(e)} className="mt-6 sm:mt-8">
                <label className="block text-sm font-bold">
                  Username
                  <span className="input mt-2 flex h-12 w-full items-center gap-3 rounded-xl border-zinc-200 bg-panel px-4 text-base font-normal shadow-xs focus-within:border-brand-500 focus-within:ring-3 focus-within:ring-brand-100 focus-within:outline-none sm:h-13">
                    {unsafeHTML(
                      icon(ICONS.user, "size-5 shrink-0 text-zinc-400"),
                    )}
                    <input
                      type="text"
                      value={this.username}
                      onInput={(e) =>
                        (this.username = (e.target as HTMLInputElement).value)
                      }
                      placeholder="Username"
                      autoComplete="username"
                      className="min-w-0 grow placeholder:text-zinc-400 placeholder:opacity-100"
                    />
                  </span>
                </label>
                <button
                  type="submit"
                  disabled={this.busy}
                  className="btn mt-4 h-12 w-full gap-2 rounded-xl border-none bg-brand-500 text-base font-bold text-white shadow-brand hover:brightness-95 sm:h-13"
                >
                  {this.busy ? "Signing in…" : "Sign in"}
                  {this.busy ? (
                    <span className="loading loading-sm loading-spinner" />
                  ) : (
                    unsafeHTML(icon(ICONS.arrowRight, "size-5"))
                  )}
                </button>
              </form>
              <div className="divider my-5 text-[13px] font-medium text-zinc-500 before:h-px before:bg-zinc-200 after:h-px after:bg-zinc-200 sm:my-7">
                Or choose a demo account
              </div>
              <div className="grid grid-cols-3 gap-2 sm:gap-3">
                {profiles.map(({ name, photo }, index) => (
                  <button
                    key={name}
                    type="button"
                    aria-pressed={this.username === name ? "true" : "false"}
                    onClick={() => {
                      this.username = name;
                      this.slide = index;
                    }}
                    className="btn h-auto flex-col gap-2 rounded-2xl border-zinc-200 bg-panel px-0 py-3 text-xs font-semibold text-zinc-700 shadow-none hover:border-brand-300 hover:bg-brand-50 aria-pressed:border-brand-400 aria-pressed:bg-brand-50 sm:text-sm"
                  >
                    <span className="avatar">
                      <span className="size-10 overflow-hidden rounded-full sm:size-12">
                        <img
                          src={photo}
                          alt=""
                          className="size-full object-cover"
                        />
                      </span>
                    </span>
                    {name}
                  </button>
                ))}
              </div>
              <p className="mt-5 flex items-center justify-center gap-1.5 text-center text-xs text-zinc-500 sm:mt-7 sm:text-[13px]">
                {unsafeHTML(
                  icon(ICONS.shield, "size-4 shrink-0 text-brand-600"),
                )}
                Demo only. No real payments.
              </p>
            </div>
          </div>
        </main>
      </div>
    );
  }
}
