import { test } from "node:test";
import assert from "node:assert/strict";
import {
  backendToDatetimeLocal,
  datetimeLocalToBackend,
  fmtCountdown,
  fmtPrice,
  fromSeconds,
  newOutTradeNo,
  parseCountdown,
  parseTime,
} from "../src/lib/utils.ts";

test("Shanghai timestamps are independent of the browser timezone", () => {
  const stamp = "2026-01-02T03:04:59";
  assert.equal(parseTime(stamp)?.toISOString(), "2026-01-01T19:04:59.000Z");
  assert.equal(parseTime(stamp + "Z")?.toISOString(), stamp + ".000Z");
  assert.equal(parseTime("invalid"), null);
  assert.equal(backendToDatetimeLocal(stamp), stamp);
  assert.equal(
    datetimeLocalToBackend(stamp.slice(0, 16)),
    "2026-01-02T03:04:00",
  );
});
test("countdowns preserve days and partial final seconds", () => {
  const countdown = parseCountdown("2d 01:02:03");
  assert.ok(countdown);
  assert.equal(fmtCountdown(countdown), "49:02:03");
  assert.equal(parseCountdown("Ended"), null);
  assert.equal(fromSeconds(-1).ended, true);
  assert.equal(fromSeconds(0.01).total, 1);
});
test("trade identifiers and display precision", () => {
  assert.match(newOutTradeNo(), /^\d{12}$/);
  assert.equal(fmtPrice(0.01), "0.01");
  assert.equal(fmtPrice("100"), "100.00");
});
