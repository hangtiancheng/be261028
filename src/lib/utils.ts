/** Shared helpers: trade-number generation, money/time formatting, countdown parsing. */

/** Generates an n-digit random numeric string (crypto-seeded). */
export function randomNumeric(n = 12): string {
  let s = "";
  const buf = new Uint32Array(n);
  crypto.getRandomValues(buf);
  for (let i = 0; i < n; i++) s += String(buf[i] % 10);
  return s;
}

/** External trade number per attempt: 12 random digits. */
export function newOutTradeNo(): string {
  return randomNumeric(12);
}

/** Money formatting: always two decimal places. */
export function fmtPrice(v: number | string | null | undefined): string {
  const n = typeof v === "string" ? Number(v) : (v ?? 0);
  return Number.isFinite(n) ? n.toFixed(2) : "0.00";
}

/** "2026-10-28T19:02:00" / ISO → Date (naive API values represent Shanghai time). */
export function parseTime(v: string | null | undefined): Date | null {
  if (!v) return null;
  const d = new Date(
    /^\d{4}-\d\d-\d\dT\d\d:\d\d(:\d\d(\.\d+)?)?$/.test(v) ? v + "+08:00" : v,
  );
  return Number.isNaN(d.getTime()) ? null : d;
}

export interface Countdown {
  hours: number;
  minutes: number;
  seconds: number;
  total: number;
  ended: boolean;
}

/** Builds a countdown from a remaining-seconds value. */
export function fromSeconds(total: number): Countdown {
  const t = Math.max(0, Math.ceil(total));
  return {
    hours: Math.floor(t / 3600),
    minutes: Math.floor((t % 3600) / 60),
    seconds: t % 60,
    total: t,
    ended: t <= 0,
  };
}

/**
 * Parses the backend countdown string ("HH:MM:SS", optionally prefixed with
 * "Nd " for windows of a day or more). Returns null for "Ended"/"Invalid time".
 */
export function parseCountdown(
  hhmmss: string | null | undefined,
): Countdown | null {
  if (!hhmmss) return null;
  const m = /^(?:(\d+)d\s+)?(\d+):(\d{2}):(\d{2})$/.exec(hhmmss.trim());
  if (!m) return null;
  const days = m[1] ? Number(m[1]) : 0;
  return fromSeconds(
    days * 86400 + Number(m[2]) * 3600 + Number(m[3]) * 60 + Number(m[4]),
  );
}

export function fmtCountdown(c: Countdown): string {
  const p = (n: number) => String(n).padStart(2, "0");
  return `${p(c.hours)}:${p(c.minutes)}:${p(c.seconds)}`;
}

/** datetime-local value ("YYYY-MM-DDTHH:mm") → backend format (seconds appended). */
export function datetimeLocalToBackend(v: string): string {
  if (!v) return v;
  return v.length === 16 ? `${v}:00` : v;
}

/** Backend time string → datetime-local input value. */
export function backendToDatetimeLocal(v: string | null | undefined): string {
  return v?.slice(0, 19) ?? "";
}

/** All admin timestamps use Shanghai wall time, independent of the device timezone. */
export function fmtDateTime(v: string | null | undefined): string {
  return v ? v.slice(0, 19).replace("T", " ") : "—";
}
