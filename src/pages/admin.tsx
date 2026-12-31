import { ThemeToggle } from "../components/brand";
import { customElement, state } from "@yukino.js/lit-jsx";
import { unsafeHTML } from "lit/directives/unsafe-html.js";
import { animate, stagger } from "motion";
import {
  api,
  type ActivityUpsertBody,
  type AdminActivity,
  type DiscountMethod,
} from "../lib/api";
import { ICONS } from "../lib/icons";
import { icon } from "@yukino.js/lit-jsx/community";
import { navigate } from "@yukino.js/lit-jsx/community";
import { toast } from "../lib/toast";
import {
  backendToDatetimeLocal,
  datetimeLocalToBackend,
  fmtDateTime,
} from "../lib/utils";
import { UiElement } from "../components/base";

type Tab = "activity" | "dcc";

type DccKey = "downgradeSwitch" | "cacheSwitch" | "cutRange" | "scBlacklist";

interface ActivityForm {
  activityId: string;
  activityName: string;
  discountId: string;
  groupType: string;
  takeLimitCount: string;
  target: string;
  validTime: string;
  status: string;
  startTime: string;
  endTime: string;
  discountName: string;
  discountDesc: string;
  discountType: string;
  discountMethod: DiscountMethod;
  discountExpression: string;
  tagId: string;
  goodsId: string;
  goodsName: string;
  skuSource: string;
  skuChannel: string;
  originalPrice: string;
}

const emptyForm = (): ActivityForm => ({
  activityId: "",
  activityName: "",
  discountId: "",
  groupType: "0",
  takeLimitCount: "1",
  target: "1",
  validTime: "15",
  status: "1",
  startTime: "",
  endTime: "",
  discountName: "",
  discountDesc: "",
  discountType: "0",
  discountMethod: "FIXED_AMOUNT_OFF",
  discountExpression: "",
  tagId: "",
  goodsId: "",
  goodsName: "",
  skuSource: "s01",
  skuChannel: "c01",
  originalPrice: "",
});

const STATUS_META: Record<number, { label: string; cls: string }> = {
  0: { label: "Created", cls: "bg-zinc-100 text-zinc-500" },
  1: { label: "Effective", cls: "bg-emerald-50 text-emerald-600" },
  2: { label: "Expired", cls: "bg-amber-50 text-amber-600" },
  3: { label: "Discarded", cls: "bg-rose-50 text-rose-500" },
};

const GROUP_TYPE_LABELS: Record<number, string> = {
  0: "Auto-complete",
  1: "Target-based",
};

const DISCOUNT_METHODS: Record<
  DiscountMethod,
  { label: string; hint: string }
> = {
  FIXED_AMOUNT_OFF: { label: "Fixed amount off", hint: "Amount off, e.g. 20" },
  THRESHOLD_AMOUNT_OFF: {
    label: "Threshold amount off",
    hint: "Minimum price, amount off, e.g. 100,20",
  },
  FIXED_PRICE: { label: "Fixed price", hint: "Final price, e.g. 80" },
  PERCENTAGE_DISCOUNT: {
    label: "Percentage discount",
    hint: "Payable fraction, e.g. 0.8 for 20% off",
  },
};

@customElement("x-admin-page")
export class AdminPage extends UiElement {
  @state() private tab: Tab = "activity";
  @state() private activities: AdminActivity[] = [];
  @state() private loading = true;
  @state() private formOpen = false;
  @state() private editing = false;
  @state() private form: ActivityForm = emptyForm();
  @state() private confirmDeleteId: number | null = null;
  @state() private saving = false;
  @state() private detail: AdminActivity | null = null;
  @state() private dccSaving: DccKey | null = null;

  private listVersion = 0;
  private listAnimated = false;
  private animatedPanels = new WeakSet<Element>();

  @state() private dcc: Record<DccKey, string> = {
    downgradeSwitch: "0",
    cacheSwitch: "0",
    cutRange: "100",
    scBlacklist: "s02c02",
  };

  override connectedCallback(): void {
    super.connectedCallback();
    void this.loadActivities();
    void this.loadConfig();
    requestAnimationFrame(() => {
      animate(
        this,
        { opacity: [0, 1], transform: ["translateY(10px)", "translateY(0)"] },
        { duration: 0.4, ease: [0.22, 1, 0.36, 1] },
      );
    });
  }

  private async loadActivities(): Promise<void> {
    const version = ++this.listVersion;
    this.loading = true;
    try {
      const res = await api.adminList();
      if (version !== this.listVersion) return;
      if (res.code === "SUCCESS" && Array.isArray(res.data)) {
        this.activities = res.data;
        this.listAnimated = false;
      } else {
        toast.error(res.info || "Failed to load the activity list");
      }
    } catch {
      toast.error("Network error — failed to load the activity list");
    }
    if (version === this.listVersion) this.loading = false;
  }

  private async loadDetail(id: number): Promise<void> {
    try {
      const res = await api.adminDetail(id);
      if (res.code === "SUCCESS" && res.data) {
        this.detail = res.data;
      } else {
        toast.error(res.info || "Failed to load the activity details");
      }
    } catch {
      toast.error("Network error — failed to load the activity details");
    }
  }

  protected override updated(): void {
    if (!this.listAnimated && !this.loading && this.activities.length) {
      this.listAnimated = true;
      const cards = this.querySelectorAll<HTMLElement>(
        ".admin-card, .admin-row",
      );
      if (cards.length) {
        animate(
          cards,
          { opacity: [0, 1], transform: ["translateY(16px)", "translateY(0)"] },
          { duration: 0.4, delay: stagger(0.06), ease: [0.22, 1, 0.36, 1] },
        );
      }
    }
    this.querySelectorAll<HTMLElement>("[data-modal-panel]").forEach((el) => {
      if (this.animatedPanels.has(el)) return;
      this.animatedPanels.add(el);
      animate(
        el,
        {
          opacity: [0, 1],
          transform: ["translateY(36px) scale(.97)", "translateY(0) scale(1)"],
        },
        { type: "spring", stiffness: 260, damping: 26 },
      );
    });
  }

  private setField<K extends keyof ActivityForm>(
    key: K,
    value: ActivityForm[K],
  ): void {
    this.form = { ...this.form, [key]: value };
  }

  private openCreate(): void {
    this.form = emptyForm();
    this.editing = false;
    this.formOpen = true;
  }

  private openEdit(a: AdminActivity): void {
    this.form = {
      ...emptyForm(),
      activityId: String(a.activityId),
      activityName: a.activityName,
      discountId: a.discountId,
      groupType: String(a.groupType),
      takeLimitCount: String(a.takeLimitCount),
      target: String(a.target),
      validTime: String(a.validTime),
      status: String(a.status),
      startTime: backendToDatetimeLocal(a.startTime),
      endTime: backendToDatetimeLocal(a.endTime),
      discountName: a.discountInfo.discountName,
      discountDesc: a.discountInfo.discountDesc,
      discountType: String(a.discountInfo.discountType),
      discountMethod: a.discountInfo.discountMethod,
      discountExpression: a.discountInfo.discountExpression,
      tagId: a.discountInfo.tagId ?? "",
      goodsId: a.skuInfo.goodsId,
      goodsName: a.skuInfo.goodsName,
      skuSource: a.skuInfo.source,
      skuChannel: a.skuInfo.channel,
      originalPrice: String(a.skuInfo.originalPrice),
    };
    this.editing = true;
    this.formOpen = true;
  }

  private async submitForm(): Promise<void> {
    if (this.saving) return;
    const f = this.form;
    const num = (s: string, label: string): number | null => {
      const n = Number(s);
      if (s.trim() === "" || !Number.isFinite(n)) {
        toast.error(`${label} must be a number`);
        return null;
      }
      return n;
    };
    const activityId = num(f.activityId, "Activity ID");
    const takeLimitCount = num(f.takeLimitCount, "Participation limit");
    const target = num(f.target, "Target size");
    const validTime = num(f.validTime, "Team window");
    if (
      activityId === null ||
      takeLimitCount === null ||
      target === null ||
      validTime === null
    )
      return;
    if (!f.activityName.trim())
      return void toast.error("Please enter an activity name");
    if (!f.discountId.trim())
      return void toast.error("Please enter the discount ID");
    if (!f.startTime || !f.endTime)
      return void toast.error("Please set the start and end times");
    if (
      datetimeLocalToBackend(f.startTime) >= datetimeLocalToBackend(f.endTime)
    ) {
      return void toast.error("Start time must precede end time");
    }

    if (
      ![activityId, takeLimitCount, target, validTime].every(
        (n) => Number.isSafeInteger(n) && n > 0,
      ) ||
      target > 1000
    )
      return void toast.error("Use positive integers and a target up to 1000");
    if (f.discountType === "1" && !f.tagId.trim())
      return void toast.error("Enter a crowd tag ID");
    const originalPrice = num(f.originalPrice, "Goods price");
    if (originalPrice === null) return;
    if (originalPrice <= 0)
      return void toast.error("Goods price must be greater than 0");
    if (!f.discountName.trim() || !f.discountExpression.trim()) {
      return void toast.error(
        "Please fill in the discount name and expression",
      );
    }
    if (!f.goodsId.trim() || !f.goodsName.trim()) {
      return void toast.error("Please fill in the goods ID and name");
    }
    const body: ActivityUpsertBody = {
      activityId,
      activityName: f.activityName.trim(),
      discountId: f.discountId.trim(),
      groupType: Number(f.groupType),
      takeLimitCount,
      target,
      validTime,
      status: Number(f.status),
      startTime: datetimeLocalToBackend(f.startTime),
      endTime: datetimeLocalToBackend(f.endTime),
      discountInfo: {
        discountId: f.discountId.trim(),
        discountName: f.discountName.trim(),
        discountDesc: f.discountDesc.trim(),
        discountType: Number(f.discountType),
        discountMethod: f.discountMethod,
        discountExpression: f.discountExpression.trim(),
        tagId: f.tagId.trim() || undefined,
      },
      skuInfo: {
        goodsId: f.goodsId.trim(),
        goodsName: f.goodsName.trim(),
        source: f.skuSource.trim() || "s01",
        channel: f.skuChannel.trim() || "c01",
        originalPrice,
      },
    };

    this.saving = true;
    try {
      const res = this.editing
        ? await api.adminUpdate(body)
        : await api.adminCreate(body);
      if (res.code === "SUCCESS") {
        toast.success(this.editing ? "Activity updated" : "Activity created");
        this.formOpen = false;
        void this.loadActivities();
      } else {
        toast.error(res.data?.errorMessage || res.info || "Operation failed");
      }
    } catch {
      toast.error("Network error — operation failed");
    }
    this.saving = false;
  }

  private async toggleStatus(a: AdminActivity): Promise<void> {
    try {
      const res =
        a.status === 1
          ? await api.adminDisable(a.activityId)
          : await api.adminEnable(a.activityId);
      if (res.code === "SUCCESS") {
        toast.success(
          a.status === 1 ? "Activity disabled" : "Activity enabled",
        );
        void this.loadActivities();
      } else {
        toast.error(res.data?.errorMessage || res.info || "Operation failed");
      }
    } catch {
      toast.error("Network error — operation failed");
    }
  }

  private requestDelete(a: AdminActivity): void {
    this.confirmDeleteId = a.activityId;
    window.setTimeout(() => {
      if (this.confirmDeleteId === a.activityId) this.confirmDeleteId = null;
    }, 3000);
  }

  private async doDelete(id: number): Promise<void> {
    this.confirmDeleteId = null;
    try {
      const res = await api.adminDelete(id);
      if (res.code === "SUCCESS") {
        toast.success("Activity deleted");
        void this.loadActivities();
      } else {
        toast.error(res.data?.errorMessage || res.info || "Delete failed");
      }
    } catch {
      toast.error("Network error — delete failed");
    }
  }

  private async loadConfig() {
    try {
      const res = await api.dccGet();
      if (res.code !== "0000" || !res.data) throw Error();
      this.dcc = { ...this.dcc, ...res.data };
      this.configReady = true;
    } catch {
      toast.error("Unable to read configuration");
    }
  }
  @state() private configReady = false;
  private async setDcc(key: DccKey): Promise<void> {
    if (this.dccSaving || !this.configReady) return;
    const value = this.dcc[key].trim();
    if (
      (key === "downgradeSwitch" || key === "cacheSwitch") &&
      value !== "0" &&
      value !== "1"
    ) {
      toast.error(`"${key}" must be "0" or "1"`);
      return;
    }
    if (key === "cutRange") {
      const n = Number(value);
      if (String(n) !== value || !Number.isInteger(n) || n < 0 || n > 100) {
        toast.error('"cutRange" must be an integer between 0 and 100');
        return;
      }
    }
    this.dccSaving = key;
    try {
      const res = await api.dccUpdate(key, value);
      if (res.code === "0000") {
        toast.success(`${key} → ${value}`);
      } else {
        toast.error(res.info || "Failed to update the configuration");
      }
    } catch {
      toast.error("Network error — failed to update the configuration");
    }
    this.dccSaving = null;
  }

  render() {
    return (
      <div className="min-h-dvh app-shell">
        <div className="mx-auto min-h-dvh w-full max-w-3xl px-4 pb-16 sm:px-6 lg:max-w-6xl lg:px-8 xl:max-w-7xl">
          <header className="sticky top-0 z-20 -mx-4 border-b border-zinc-200/70 bg-canvas/90 px-4 py-3 backdrop-blur-xl sm:-mx-6 sm:px-6 lg:-mx-8 lg:px-8">
            <div className="flex flex-wrap items-center gap-3">
              <button
                onClick={() => navigate("/")}
                aria-label="Back to the storefront"
                className="grid h-9 w-9 pressable place-items-center rounded-xl border border-zinc-200 bg-panel text-zinc-500 shadow-sm hover:border-brand-300 hover:text-brand-600"
              >
                {unsafeHTML(icon(ICONS.arrowLeft, "h-4 w-4"))}
              </button>
              <div className="flex items-center gap-2">
                <span className="grid h-8 w-8 place-items-center rounded-lg bg-brand-500 text-white shadow-brand">
                  {unsafeHTML(icon(ICONS.sliders, "h-4 w-4"))}
                </span>
                <h1 className="text-lg font-extrabold tracking-tight text-zinc-900">
                  Admin console
                </h1>
              </div>
              <div className="ml-auto">
                <ThemeToggle />
              </div>
              <div className="flex w-full justify-around rounded-full border border-zinc-200 bg-panel p-0.5 shadow-sm sm:mr-0 sm:w-auto">
                {(
                  [
                    ["activity", "Activities"],
                    ["dcc", "Dynamic config"],
                  ] as [Tab, string][]
                ).map(([key, label]) => (
                  <button
                    key={key}
                    onClick={() => {
                      this.tab = key;
                    }}
                    className={`pill-button flex-1 px-3.5 py-2 text-xs whitespace-nowrap ${
                      this.tab === key
                        ? "bg-brand-500 text-white shadow-sm"
                        : "text-zinc-500 hover:text-zinc-800"
                    }`}
                  >
                    {label}
                  </button>
                ))}
              </div>
            </div>
          </header>

          {this.tab === "activity" ? this.renderActivities() : this.renderDcc()}
        </div>

        {this.formOpen && this.renderFormModal()}
        {this.detail && this.renderDetailModal()}
      </div>
    );
  }

  private renderDetailModal() {
    const a = this.detail!;
    const st = STATUS_META[a.status] ?? STATUS_META[0];
    const rows: [string, string][] = [
      ["Activity ID", String(a.activityId)],
      ["Activity name", a.activityName],
      ["Discount ID", a.discountId],
      ["Discount", a.discountInfo.discountName],
      [
        "Rule",
        DISCOUNT_METHODS[a.discountInfo.discountMethod].label +
          " · " +
          a.discountInfo.discountExpression,
      ],
      ["Goods", a.skuInfo.goodsName],
      ["SKU", a.skuInfo.goodsId],
      ["Price", "¥" + a.skuInfo.originalPrice.toFixed(2)],
      ["Source / channel", a.skuInfo.source + " / " + a.skuInfo.channel],
      ["Group type", GROUP_TYPE_LABELS[a.groupType] ?? String(a.groupType)],
      ["Participation limit", `${a.takeLimitCount}×`],
      ["Target size", `${a.target} members`],
      ["Team window", `${a.validTime} minutes`],
      ["Starts", fmtDateTime(a.startTime)],
      ["Ends", fmtDateTime(a.endTime)],
      ["Created", fmtDateTime(a.createTime)],
      ["Updated", fmtDateTime(a.updateTime)],
    ];
    return (
      <div
        className="fixed inset-0 z-50 flex items-end justify-center bg-zinc-950/25 backdrop-blur-sm lg:items-center lg:p-6 dark:bg-black/50"
        onClick={() => {
          this.detail = null;
        }}
      >
        <div
          data-modal-panel
          className="max-h-[92dvh] w-full max-w-lg overflow-y-auto overscroll-contain rounded-t-[1.75rem] bg-panel p-5 pb-[max(1.25rem,env(safe-area-inset-bottom))] shadow-2xl lg:rounded-[1.75rem] lg:p-7"
          onClick={(e) => e.stopPropagation()}
        >
          <div className="mx-auto h-1 w-10 rounded-full bg-zinc-200 lg:hidden" />
          <div className="mt-4 flex items-center gap-2 lg:mt-0">
            <h3 className="truncate text-base font-extrabold text-zinc-900">
              Activity details
            </h3>
            <span
              className={`shrink-0 rounded-full px-2 py-0.5 text-xs font-bold ${st.cls}`}
            >
              {st.label}
            </span>
            <button
              onClick={() => {
                this.detail = null;
              }}
              className="ml-auto grid h-8 w-8 shrink-0 pressable place-items-center rounded-full text-zinc-400 hover:bg-zinc-100 hover:text-zinc-600"
              aria-label="Close"
            >
              {unsafeHTML(icon(ICONS.close, "h-4 w-4"))}
            </button>
          </div>
          <dl className="mt-4 grid grid-cols-1 gap-x-6 sm:grid-cols-2">
            {rows.map(([label, value]) => (
              <div
                key={label}
                className="flex items-baseline justify-between gap-3 border-b border-zinc-100 py-2.5"
              >
                <dt className="shrink-0 text-xs text-zinc-400">{label}</dt>
                <dd className="min-w-0 text-right text-xs font-semibold wrap-anywhere text-zinc-700">
                  {value}
                </dd>
              </div>
            ))}
          </dl>
          {a.errorMessage && (
            <p className="mt-3 rounded-xl bg-rose-50 px-3 py-2 text-xs text-rose-500">
              {a.errorMessage}
            </p>
          )}
          <button
            onClick={() => {
              this.detail = null;
            }}
            className="mt-5 w-full pressable rounded-xl border border-zinc-200 py-2.5 text-sm font-semibold text-zinc-500 hover:bg-zinc-50"
          >
            Close
          </button>
        </div>
      </div>
    );
  }

  private renderActivities() {
    return (
      <main className="mt-6">
        <div className="mb-5 flex items-center justify-between">
          <p className="text-xs font-semibold text-zinc-400 tabular-nums">
            {this.activities.length}{" "}
            {this.activities.length === 1 ? "activity" : "activities"}
          </p>
          <button
            onClick={() => this.openCreate()}
            className="btn h-10 rounded-xl border-none bg-brand-500 px-4 py-2 text-xs text-white shadow-brand btn-sm hover:brightness-105"
          >
            {unsafeHTML(icon(ICONS.plus, "h-3.5 w-3.5 [stroke-width:2.6]"))}
            Create activity
          </button>
        </div>

        {this.loading ? (
          <div className="flex flex-col gap-3">
            <div className="h-40 skeleton rounded-card bg-zinc-200" />
            <div className="h-40 skeleton rounded-card bg-zinc-200" />
          </div>
        ) : this.activities.length === 0 ? (
          <div className="flex flex-col items-center surface border-2 border-dashed border-zinc-200 bg-panel/60 px-6 py-12 text-center shadow-none">
            <div className="grid h-12 w-12 place-items-center rounded-2xl bg-zinc-100 text-zinc-400">
              {unsafeHTML(icon(ICONS.tag, "h-6 w-6"))}
            </div>
            <p className="mt-3 text-sm font-semibold text-zinc-600">
              No activities yet
            </p>
          </div>
        ) : (
          <>
            <div className="hidden overflow-hidden surface lg:block">
              <div className="overflow-x-auto">
                <table className="w-full min-w-260 text-left text-xs">
                  <thead>
                    <tr className="border-b border-zinc-100 bg-zinc-50/60 text-xs tracking-wider text-zinc-400 uppercase">
                      <th className="px-4 py-3 font-bold">ID</th>
                      <th className="px-4 py-3 font-bold">Activity</th>
                      <th className="px-4 py-3 font-bold">Discount</th>
                      <th className="px-4 py-3 font-bold">Type</th>
                      <th className="px-4 py-3 font-bold">Limit</th>
                      <th className="px-4 py-3 font-bold">Target</th>
                      <th className="px-4 py-3 font-bold">Window</th>
                      <th className="px-4 py-3 font-bold">Status</th>
                      <th className="px-4 py-3 font-bold">Validity</th>
                      <th className="px-4 py-3 font-bold">Updated</th>
                      <th className="px-4 py-3 text-right font-bold">
                        Actions
                      </th>
                    </tr>
                  </thead>
                  <tbody>
                    {this.activities.map((a) => {
                      const st = STATUS_META[a.status] ?? STATUS_META[0];
                      return (
                        <tr
                          key={String(a.activityId)}
                          className="admin-row border-b border-zinc-50 align-middle transition last:border-0 hover:bg-brand-50/40"
                        >
                          <td className="px-4 py-3 font-mono text-zinc-400">
                            #{a.activityId}
                          </td>
                          <td className="max-w-55 truncate px-4 py-3 font-bold text-zinc-800">
                            {a.activityName}
                          </td>
                          <td className="px-4 py-3 font-mono text-zinc-500">
                            {a.discountId}
                          </td>
                          <td className="px-4 py-3 text-zinc-500">
                            {GROUP_TYPE_LABELS[a.groupType] ?? a.groupType}
                          </td>
                          <td className="px-4 py-3 text-zinc-500 tabular-nums">
                            {a.takeLimitCount}×
                          </td>
                          <td className="px-4 py-3 text-zinc-500 tabular-nums">
                            {a.target}
                          </td>
                          <td className="px-4 py-3 text-zinc-500 tabular-nums">
                            {a.validTime} min
                          </td>
                          <td className="px-4 py-3">
                            <span
                              className={`rounded-full px-2 py-0.5 text-xs font-bold ${st.cls}`}
                            >
                              {st.label}
                            </span>
                          </td>
                          <td className="px-4 py-3 text-xs whitespace-nowrap text-zinc-500 tabular-nums">
                            <div>{fmtDateTime(a.startTime)}</div>
                            <div className="text-zinc-500">
                              → {fmtDateTime(a.endTime)}
                            </div>
                          </td>
                          <td className="px-4 py-3 text-xs whitespace-nowrap text-zinc-400 tabular-nums">
                            {fmtDateTime(a.updateTime)}
                          </td>
                          <td className="px-4 py-3">
                            <div className="flex items-center justify-end gap-1.5">
                              {this.renderTableActions(a)}
                            </div>
                          </td>
                        </tr>
                      );
                    })}
                  </tbody>
                </table>
              </div>
            </div>

            <div className="flex flex-col gap-3 lg:hidden">
              {this.activities.map((a) => {
                const st = STATUS_META[a.status] ?? STATUS_META[0];
                return (
                  <div
                    key={String(a.activityId)}
                    className="admin-card surface p-4"
                  >
                    <div className="flex flex-wrap items-center gap-2">
                      <h3 className="w-full text-base font-extrabold wrap-anywhere text-zinc-900 sm:w-auto">
                        {a.activityName}
                      </h3>
                      <span
                        className={`shrink-0 rounded-full px-2 py-0.5 text-xs font-bold ${st.cls}`}
                      >
                        {st.label}
                      </span>
                      <span className="ml-auto shrink-0 font-mono text-xs text-zinc-500">
                        #{a.activityId}
                      </span>
                    </div>
                    <div className="mt-2.5 grid grid-cols-2 gap-x-4 gap-y-1.5 text-xs text-zinc-500 sm:grid-cols-3">
                      <span>
                        Target <b className="text-zinc-700">{a.target}</b>{" "}
                        members
                      </span>
                      <span>
                        Limit{" "}
                        <b className="text-zinc-700">{a.takeLimitCount}</b>×
                      </span>
                      <span>
                        Window <b className="text-zinc-700">{a.validTime}</b>{" "}
                        min
                      </span>
                      <span>
                        Discount <b className="text-zinc-700">{a.discountId}</b>
                      </span>
                      <span>
                        Type{" "}
                        <b className="text-zinc-700">
                          {GROUP_TYPE_LABELS[a.groupType] ?? a.groupType}
                        </b>
                      </span>
                      <span className="col-span-2 sm:col-span-1">
                        {fmtDateTime(a.startTime)} ~ {fmtDateTime(a.endTime)}
                      </span>
                    </div>
                    <div className="mt-3 grid grid-cols-2 gap-2 border-t border-zinc-100 pt-3 sm:flex sm:flex-wrap">
                      {this.renderCardActions(a)}
                    </div>
                  </div>
                );
              })}
            </div>
          </>
        )}
      </main>
    );
  }

  private renderTableActions(a: AdminActivity) {
    const iconBtn =
      "pressable grid h-8 w-8 place-items-center rounded-full border border-zinc-200 bg-panel text-zinc-500 hover:border-brand-300 hover:text-brand-600";
    return (
      <>
        <button
          onClick={() => void this.toggleStatus(a)}
          title={a.status === 1 ? "Disable" : "Enable"}
          aria-label={a.status === 1 ? "Disable activity" : "Enable activity"}
          className={
            a.status === 1
              ? "grid h-8 w-8 pressable place-items-center rounded-full border border-amber-200 bg-amber-50 text-amber-600 hover:bg-amber-100"
              : "grid h-8 w-8 pressable place-items-center rounded-full border border-emerald-200 bg-emerald-50 text-emerald-600 hover:bg-emerald-100"
          }
        >
          {unsafeHTML(icon(ICONS.bolt, "h-3.5 w-3.5"))}
        </button>
        <button
          onClick={() => void this.loadDetail(a.activityId)}
          title="Details"
          aria-label="View details"
          className={iconBtn}
        >
          {unsafeHTML(icon(ICONS.info, "h-3.5 w-3.5"))}
        </button>
        <button
          onClick={() => this.openEdit(a)}
          title="Edit"
          aria-label="Edit activity"
          className={iconBtn}
        >
          {unsafeHTML(icon(ICONS.pencil, "h-3.5 w-3.5"))}
        </button>
        {this.confirmDeleteId === a.activityId ? (
          <button
            onClick={() => void this.doDelete(a.activityId)}
            title="Confirm delete?"
            aria-label="Confirm delete"
            className="pill-button bg-rose-600 px-3 py-1.5 text-xs text-white shadow-md shadow-rose-500/30 dark:bg-rose-900"
          >
            Confirm?
          </button>
        ) : (
          <button
            onClick={() => this.requestDelete(a)}
            title="Delete"
            aria-label="Delete activity"
            className="grid h-8 w-8 pressable place-items-center rounded-full border border-rose-100 bg-rose-50/60 text-rose-600 hover:bg-rose-50 hover:text-rose-500"
          >
            {unsafeHTML(icon(ICONS.trash, "h-3.5 w-3.5"))}
          </button>
        )}
      </>
    );
  }

  private renderCardActions(a: AdminActivity) {
    const btn =
      "btn h-10 shadow-none rounded-xl border border-zinc-200 bg-panel px-3 py-1.5 text-xs font-semibold text-zinc-600 hover:border-brand-300 hover:text-brand-600";
    return (
      <>
        <button
          onClick={() => void this.toggleStatus(a)}
          className={`btn h-10 rounded-xl px-3 py-1.5 text-xs font-semibold shadow-none ${
            a.status === 1
              ? "border border-amber-200 bg-amber-50 text-amber-600 hover:bg-amber-100"
              : "border border-emerald-200 bg-emerald-50 text-emerald-600 hover:bg-emerald-100"
          }`}
        >
          {a.status === 1 ? "Disable" : "Enable"}
        </button>
        <button
          onClick={() => void this.loadDetail(a.activityId)}
          className={btn}
        >
          Details
        </button>
        <button onClick={() => this.openEdit(a)} className={btn}>
          Edit
        </button>
        {this.confirmDeleteId === a.activityId ? (
          <button
            onClick={() => void this.doDelete(a.activityId)}
            className="btn h-10 rounded-xl border-none bg-rose-600 px-3 py-1.5 text-xs text-white shadow-md shadow-rose-500/30 dark:bg-rose-900"
          >
            Confirm delete?
          </button>
        ) : (
          <button
            onClick={() => this.requestDelete(a)}
            className="btn h-10 rounded-xl border border-rose-100 bg-rose-50/60 px-3 py-1.5 text-xs font-semibold text-rose-600 shadow-none hover:bg-rose-50 hover:text-rose-500"
          >
            Delete
          </button>
        )}
      </>
    );
  }

  private renderDcc() {
    if (!this.configReady)
      return (
        <button
          className="mt-6 pill-button bg-panel px-4 py-3"
          onClick={() => void this.loadConfig()}
        >
          Reload configuration
        </button>
      );
    const d = this.dcc;
    const rows: {
      key: DccKey;
      title: string;
      quick?: string[];
      mono?: boolean;
    }[] = [
      { key: "downgradeSwitch", title: "Downgrade switch", quick: ["0", "1"] },
      { key: "cacheSwitch", title: "Cache switch", quick: ["0", "1"] },
      {
        key: "cutRange",
        title: "Traffic cut range",
        quick: ["0", "50", "100"],
      },
      { key: "scBlacklist", title: "SC channel blacklist", mono: true },
    ];
    return (
      <main className="mt-4 flex flex-col gap-3">
        {rows.map((r) => (
          <div key={r.key} className="surface p-4 lg:p-5">
            <div className="flex flex-col gap-3 lg:flex-row lg:items-center">
              <div className="min-w-0 flex-1">
                <h3 className="text-sm font-bold text-zinc-800">
                  {r.title}
                  <span className="ml-2 font-mono text-xs font-medium text-zinc-500">
                    {r.key}
                  </span>
                </h3>
                {r.quick && (
                  <div className="mt-2 flex flex-wrap gap-1.5">
                    {r.quick.map((v) => (
                      <button
                        key={v}
                        onClick={() => {
                          this.dcc = { ...this.dcc, [r.key]: v };
                        }}
                        className={`pill-button px-3 py-2 font-mono text-xs ${
                          d[r.key] === v
                            ? "bg-brand-500 text-white shadow-brand"
                            : "bg-zinc-100 text-zinc-400 hover:bg-zinc-200"
                        }`}
                      >
                        {v}
                      </button>
                    ))}
                  </div>
                )}
              </div>
              <div className="flex shrink-0 items-center gap-2">
                <input
                  type="text"
                  value={d[r.key]}
                  onInput={(e) => {
                    this.dcc = {
                      ...this.dcc,
                      [r.key]: (e.target as HTMLInputElement).value,
                    };
                  }}
                  aria-label={`${r.key} value`}
                  className={`input min-w-0 flex-1 rounded-xl border border-zinc-200 bg-zinc-50 px-3 py-2 text-sm transition outline-none focus:border-brand-400 focus:bg-panel focus:ring-2 focus:ring-brand-100 lg:w-40 ${
                    r.mono ? "font-mono" : ""
                  }`}
                />
                <button
                  onClick={() => void this.setDcc(r.key)}
                  disabled={!!this.dccSaving || !this.configReady}
                  className="btn h-10 rounded-xl border-none bg-brand-500 px-4 py-2 text-xs text-white shadow-brand btn-sm hover:brightness-105 disabled:opacity-60"
                >
                  {unsafeHTML(icon(ICONS.refresh, "h-3.5 w-3.5"))}
                  {this.dccSaving === r.key ? "Saving…" : "Update"}
                </button>
              </div>
            </div>
          </div>
        ))}
      </main>
    );
  }

  private renderFormModal() {
    const f = this.form;
    const inputCls =
      "min-w-0 w-full rounded-xl border border-zinc-200 bg-zinc-50 px-3 py-2 text-base sm:text-sm outline-none transition focus:border-brand-400 focus:bg-panel focus:ring-2 focus:ring-brand-100";
    const labelCls =
      "flex min-w-0 flex-col gap-1 text-xs font-semibold text-zinc-500";
    return (
      <div
        className="fixed inset-0 z-40 flex items-end justify-center bg-zinc-950/25 backdrop-blur-sm lg:items-center lg:p-6 dark:bg-black/50"
        onClick={() => {
          if (!this.saving) this.formOpen = false;
        }}
      >
        <div
          data-modal-panel
          className="max-h-[92dvh] w-full max-w-lg overflow-y-auto overscroll-contain rounded-t-[1.75rem] bg-panel p-5 pb-[max(1.25rem,env(safe-area-inset-bottom))] shadow-2xl lg:rounded-[1.75rem] lg:p-7 xl:max-w-2xl"
          onClick={(e) => e.stopPropagation()}
        >
          <div className="mx-auto h-1 w-10 rounded-full bg-zinc-200 lg:hidden" />
          <h3 className="mt-4 text-base font-extrabold text-zinc-900 lg:mt-0">
            {this.editing
              ? `Edit activity #${f.activityId}`
              : "Create group-buy activity"}
          </h3>

          <div className="mt-4 grid grid-cols-1 gap-3 sm:grid-cols-2">
            <label className={labelCls}>
              Activity ID *
              <input
                type="number"
                className={`input ${inputCls}`}
                value={f.activityId}
                disabled={this.editing}
                onInput={(e) =>
                  this.setField(
                    "activityId",
                    (e.target as HTMLInputElement).value,
                  )
                }
              />
            </label>
            <label className={labelCls}>
              Activity name *
              <input
                type="text"
                className={`input ${inputCls}`}
                value={f.activityName}
                onInput={(e) =>
                  this.setField(
                    "activityName",
                    (e.target as HTMLInputElement).value,
                  )
                }
              />
            </label>
            <label className={labelCls}>
              Discount ID *
              <input
                type="text"
                className={`input ${inputCls}`}
                disabled={this.editing}
                value={f.discountId}
                onInput={(e) =>
                  this.setField(
                    "discountId",
                    (e.target as HTMLInputElement).value,
                  )
                }
              />
            </label>
            <label className={labelCls}>
              Group type
              <select
                className={`select ${inputCls}`}
                value={f.groupType}
                onChange={(e) =>
                  this.setField(
                    "groupType",
                    (e.target as HTMLSelectElement).value,
                  )
                }
              >
                <option value="0">Auto-complete</option>
                <option value="1">Target-based</option>
              </select>
            </label>
            <label className={labelCls}>
              Participation limit
              <input
                type="number"
                className={`input ${inputCls}`}
                value={f.takeLimitCount}
                onInput={(e) =>
                  this.setField(
                    "takeLimitCount",
                    (e.target as HTMLInputElement).value,
                  )
                }
              />
            </label>
            <label className={labelCls}>
              Target size (members)
              <input
                type="number"
                className={`input ${inputCls}`}
                value={f.target}
                onInput={(e) =>
                  this.setField("target", (e.target as HTMLInputElement).value)
                }
              />
            </label>
            <label className={labelCls}>
              Team window (minutes)
              <input
                type="number"
                className={`input ${inputCls}`}
                value={f.validTime}
                onInput={(e) =>
                  this.setField(
                    "validTime",
                    (e.target as HTMLInputElement).value,
                  )
                }
              />
            </label>
            <label className={labelCls}>
              Status
              <select
                className={`select ${inputCls}`}
                value={f.status}
                onChange={(e) =>
                  this.setField("status", (e.target as HTMLSelectElement).value)
                }
              >
                <option value="0">Created</option>
                <option value="1">Effective</option>
                <option value="2">Expired</option>
                <option value="3">Discarded</option>
              </select>
            </label>
            <label className={labelCls}>
              Start time (Shanghai) *
              <input
                type="datetime-local"
                step="1"
                className={`input ${inputCls} no-date-picker`}
                value={f.startTime}
                onInput={(e) =>
                  this.setField(
                    "startTime",
                    (e.target as HTMLInputElement).value,
                  )
                }
              />
            </label>
            <label className={labelCls}>
              End time (Shanghai) *
              <input
                type="datetime-local"
                step="1"
                className={`input ${inputCls} no-date-picker`}
                value={f.endTime}
                onInput={(e) =>
                  this.setField("endTime", (e.target as HTMLInputElement).value)
                }
              />
            </label>
          </div>

          <>
            <h4 className="mt-6 border-t border-zinc-100 pt-4 text-xs font-extrabold tracking-widest text-brand-600 uppercase">
              Discount
            </h4>
            <div className="mt-3 grid grid-cols-1 gap-3 sm:grid-cols-2">
              <label className={labelCls}>
                Discount name *
                <input
                  type="text"
                  className={`input ${inputCls}`}
                  value={f.discountName}
                  onInput={(e) =>
                    this.setField(
                      "discountName",
                      (e.target as HTMLInputElement).value,
                    )
                  }
                />
              </label>
              <label className={labelCls}>
                Discount type
                <select
                  className={`select ${inputCls}`}
                  value={f.discountType}
                  onChange={(e) =>
                    this.setField(
                      "discountType",
                      (e.target as HTMLSelectElement).value,
                    )
                  }
                >
                  <option value="0">Base discount</option>
                  <option value="1">Crowd tag</option>
                </select>
              </label>
              <label className={labelCls}>
                Discount method
                <select
                  className={`select ${inputCls}`}
                  value={f.discountMethod}
                  onChange={(e) =>
                    this.setField(
                      "discountMethod",
                      (e.target as HTMLSelectElement).value as DiscountMethod,
                    )
                  }
                >
                  {Object.entries(DISCOUNT_METHODS).map(
                    ([method, { label }]) => (
                      <option value={method}>{label}</option>
                    ),
                  )}
                </select>
              </label>
              <label className={labelCls}>
                Discount expression *
                <input
                  type="text"
                  className={`input ${inputCls}`}
                  value={f.discountExpression}
                  placeholder={DISCOUNT_METHODS[f.discountMethod].hint}
                  onInput={(e) =>
                    this.setField(
                      "discountExpression",
                      (e.target as HTMLInputElement).value,
                    )
                  }
                />
              </label>
              <label className={labelCls}>
                Description
                <input
                  type="text"
                  className={`input ${inputCls}`}
                  value={f.discountDesc}
                  onInput={(e) =>
                    this.setField(
                      "discountDesc",
                      (e.target as HTMLInputElement).value,
                    )
                  }
                />
              </label>
              <label className={labelCls}>
                Crowd tag ID
                <input
                  type="text"
                  className={`input ${inputCls}`}
                  value={f.tagId}
                  onInput={(e) =>
                    this.setField("tagId", (e.target as HTMLInputElement).value)
                  }
                />
              </label>
            </div>

            <h4 className="mt-6 border-t border-zinc-100 pt-4 text-xs font-extrabold tracking-widest text-brand-600 uppercase">
              Goods (SKU)
            </h4>
            <div className="mt-3 grid grid-cols-1 gap-3 sm:grid-cols-2">
              <label className={labelCls}>
                Goods ID *
                <input
                  type="text"
                  className={`input ${inputCls}`}
                  disabled={this.editing}
                  value={f.goodsId}
                  onInput={(e) =>
                    this.setField(
                      "goodsId",
                      (e.target as HTMLInputElement).value,
                    )
                  }
                />
              </label>
              <label className={labelCls}>
                Goods name *
                <input
                  type="text"
                  className={`input ${inputCls}`}
                  value={f.goodsName}
                  onInput={(e) =>
                    this.setField(
                      "goodsName",
                      (e.target as HTMLInputElement).value,
                    )
                  }
                />
              </label>
              <label className={labelCls}>
                Source
                <input
                  type="text"
                  className={`input ${inputCls}`}
                  value={f.skuSource}
                  onInput={(e) =>
                    this.setField(
                      "skuSource",
                      (e.target as HTMLInputElement).value,
                    )
                  }
                />
              </label>
              <label className={labelCls}>
                Channel
                <input
                  type="text"
                  className={`input ${inputCls}`}
                  value={f.skuChannel}
                  onInput={(e) =>
                    this.setField(
                      "skuChannel",
                      (e.target as HTMLInputElement).value,
                    )
                  }
                />
              </label>
              <label className={labelCls}>
                Price *
                <input
                  type="number"
                  step="0.01"
                  className={`input ${inputCls}`}
                  value={f.originalPrice}
                  onInput={(e) =>
                    this.setField(
                      "originalPrice",
                      (e.target as HTMLInputElement).value,
                    )
                  }
                />
              </label>
            </div>
          </>

          <div className="sticky bottom-0 -mx-5 mt-6 flex gap-3 border-t border-zinc-100 bg-panel/95 px-5 pt-3 pb-[max(.5rem,env(safe-area-inset-bottom))] backdrop-blur lg:-mx-7 lg:px-7">
            <button
              onClick={() => {
                if (!this.saving) this.formOpen = false;
              }}
              className="btn h-auto min-h-11 flex-1 rounded-xl border border-zinc-200 bg-panel px-1 py-2.5 text-sm font-semibold text-zinc-500 shadow-none hover:bg-zinc-50"
            >
              Cancel
            </button>
            <button
              onClick={() => void this.submitForm()}
              disabled={this.saving}
              className="btn h-auto min-h-11 flex-1 rounded-xl border-none bg-brand-500 px-1 py-2.5 text-sm font-extrabold text-white shadow-brand disabled:opacity-60"
            >
              {this.saving
                ? "Saving…"
                : this.editing
                  ? "Save changes"
                  : "Create activity"}
            </button>
          </div>
        </div>
      </div>
    );
  }
}
