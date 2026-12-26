import type {
  ActivityUpsertBody,
  AdminActivity,
  ApiResponse,
  LockOrderResult,
  MarketConfig,
  RefundResult,
  SettlementResult,
} from "../src/lib/api.ts";
import { test } from "node:test";
import assert from "node:assert/strict";
import { randomUUID } from "node:crypto";

const base = "http://127.0.0.1:8091/api/v1/";
const id = randomUUID().slice(0, 8);
const keys = (userId: string) => ({
  userId,
  source: "s01",
  channel: "c01",
  outTradeNo: userId,
});
async function call<T = unknown>(
  path: string,
  body?: object,
): Promise<ApiResponse<T>> {
  const res = await fetch(base + path, {
    method: body ? "POST" : "GET",
    headers: {
      "Content-Type": "application/json",
      ...(process.env.BE_ADMIN_PASSWORD && path.startsWith("admin/")
        ? {
            Authorization:
              "Basic " +
              Buffer.from("admin:" + process.env.BE_ADMIN_PASSWORD).toString(
                "base64",
              ),
          }
        : {}),
    },
    body: JSON.stringify(body),
    signal: AbortSignal.timeout(12000),
  });
  assert.equal(res.status, 200);
  return res.json();
}
type TradeResults = {
  lock: LockOrderResult;
  settlement: SettlementResult;
  refund: RefundResult;
};
const trade = <K extends keyof TradeResults>(
  op: K,
  body: ReturnType<typeof keys> & Record<string, unknown>,
) => call<TradeResults[K]>("gbm/trade/" + op + "_market_pay_order", body);
const lock = (user: string, teamId = "") =>
  trade("lock", {
    ...keys(user),
    teamId,
    activityId: 300001,
    goodsId: "9890002",
    notifyConfigVO: {
      notifyType: "HTTP",
      notifyUrl: base + "test/group_buy_notify",
    },
  });
const settle = (user: string) =>
  trade("settlement", {
    ...keys(user),
    outTradeTime: new Date().toISOString(),
  });
const refund = (user: string) => trade("refund", keys(user));
const quote = (userId: string) =>
  call<MarketConfig>("gbm/index/query_group_buy_market_config", {
    userId,
    source: "s01",
    channel: "c01",
    goodsId: "9890002",
  });
function ok<T>(reply: ApiResponse<T>, expected = "0000"): T {
  assert.equal(reply.code, expected, JSON.stringify(reply));
  assert.ok(reply.data, "Expected a response payload");
  return reply.data;
}

test("two-person team serializes duplicate locks, competing joins, payment and refund", async () => {
  const owner = id + "owner";
  const starts = await Promise.all(
    Array.from({ length: 4 }, () => lock(owner)),
  );
  const { teamId, orderId } = ok(starts[0]);
  for (const reply of starts) assert.equal(ok(reply).orderId, orderId);
  const preview = ok(await quote(id + "viewer")).teamList;
  assert.ok(preview?.length);
  for (const team of preview) {
    assert.equal(team.outTradeNo, "");
    assert.equal(team.lockedPrice, undefined);
  }
  assert.equal(ok(await lock(owner, teamId)).orderId, orderId);
  const users = Array.from({ length: 8 }, (_, i) => id + i);
  const joins = await Promise.all(users.map((u) => lock(u, teamId)));
  assert.equal(
    joins.filter((r) => r.code === "0000").length,
    1,
    JSON.stringify(joins),
  );
  const member = users[joins.findIndex((r) => r.code === "0000")];
  const own = ok(await quote(owner)).teamList?.find((t) => t.teamId === teamId);
  assert.ok(own);
  assert.equal(own.lockCount, 2);
  assert.equal(own.outTradeNo, owner);
  assert.equal(own.lockedPrice, ok(starts[0]).payPrice);
  assert.equal(
    (
      await trade("settlement", {
        ...keys(owner),
        outTradeTime: "2000-01-01T00:00:00Z",
      })
    ).code,
    "E0106",
  );
  for (const r of await Promise.all([
    settle(owner),
    settle(member),
    settle(owner),
  ]))
    assert.equal(ok(r).teamId, teamId);
  assert.equal(
    (await trade("refund", { ...keys(owner), channel: "bad" })).code,
    "E0104",
  );
  const results = await Promise.all([
    refund(owner),
    refund(owner),
    refund(member),
  ]);
  assert.deepEqual(results.map((r) => ok(r).code).sort(), [
    "repeat",
    "success",
    "success",
  ]);
  assert.equal((await settle(owner)).code, "E0104");
});
test("admin writes persist the full SKU and invalidate cached quotes", async () => {
  const root = "admin/activity/";
  const activityId = Number.parseInt(id, 16) + 1000000;
  const a: ActivityUpsertBody = {
    activityId,
    activityName: "Integration",
    discountId: id,
    groupType: 1,
    takeLimitCount: 2,
    target: 2,
    validTime: 20,
    status: 1,
    startTime: "2025-01-01T00:00:00",
    endTime: "2099-01-01T00:00:00",
    discountInfo: {
      discountId: id,
      discountName: "Discount",
      discountDesc: "Integration discount",
      discountType: 0,
      discountMethod: "FIXED_AMOUNT_OFF",
      discountExpression: "20",
    },
    skuInfo: {
      goodsId: id,
      goodsName: "Test",
      source: "s01",
      channel: "c01",
      originalPrice: 100,
    },
  };
  const read = (userId: string) =>
    call<MarketConfig>("gbm/index/query_group_buy_market_config", {
      userId,
      source: "s01",
      channel: "c01",
      goodsId: id,
    });
  assert.equal((await call(root + "create", a)).code, "SUCCESS");
  try {
    assert.equal(ok(await read(id + "1a")).goods.payPrice, 80);
    a.skuInfo.originalPrice = 200;
    a.discountInfo.discountExpression = "10";
    assert.equal((await call(root + "update", a)).code, "SUCCESS");
    assert.equal(ok(await read(id + "2a")).goods.payPrice, 190);
    assert.equal(
      ok(await call<AdminActivity>(root + "detail/" + activityId), "SUCCESS")
        .skuInfo.originalPrice,
      200,
    );
    assert.equal(
      (await call(root + "disable/" + activityId, {})).code,
      "SUCCESS",
    );
    assert.equal((await read(id + "3a")).code, "E0002");
    assert.equal(
      (await call(root + "enable/" + activityId, {})).code,
      "SUCCESS",
    );
  } finally {
    assert.equal(
      (await call(root + "delete/" + activityId, {})).code,
      "SUCCESS",
    );
  }
});

test("unpaid cancellation releases exactly one seat and closes empty teams", async () => {
  const owner = id + "first",
    member = id + "second",
    replacement = id + "third";
  const { teamId } = ok(await lock(owner));
  ok(await lock(member, teamId));
  assert.equal(ok(await refund(member)).code, "success");
  assert.equal(ok(await refund(member)).code, "repeat");
  ok(await lock(replacement, teamId));
  assert.equal((await lock(id + "fourth", teamId)).code, "E0005");
  ok(await refund(replacement));
  ok(await refund(owner));
  assert.equal((await lock(id + "last", teamId)).code, "E0005");
});

test("single-person team publishes via Kafka and enforces the participation limit", async () => {
  const user = id + "single";
  const body = {
    ...keys(user),
    goodsId: "9890001",
    activityId: 100123,
    notifyConfigVO: { notifyType: "KAFKA" },
  };
  const { teamId } = ok(await trade("lock", body));
  assert.equal(ok(await settle(user)).teamId, teamId);
  assert.equal(
    (await trade("lock", { ...body, outTradeNo: user + "retry" })).code,
    "E0103",
  );
  assert.equal(ok(await refund(user)).code, "success");
});
