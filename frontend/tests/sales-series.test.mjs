import test from "node:test";
import assert from "node:assert/strict";
import { salesSeries, metricValues, metricTrend } from "../src/lib/sales-series.ts";

test("ряд использует период API и сохраняет дни без продаж", () => {
  const series = salesSeries([{ date: "2026-11-02", revenue: 600, orders: 2 }], "2026-11-01", "2026-11-03");
  assert.deepEqual(series.map(day => day.date), ["2026-11-01", "2026-11-02", "2026-11-03"]);
  assert.deepEqual(metricValues(series, "revenue"), [0, 600, 0]);
  assert.deepEqual(metricValues(series, "orders"), [0, 2, 0]);
  assert.deepEqual(metricValues(series, "average"), [0, 300, 0]);
});

test("полугодовой ряд не обрывается на семи днях", () => {
  const series = salesSeries([], "2026-06-14", "2026-12-10");
  assert.equal(series.length, 180);
  assert.equal(series.at(-1).date, "2026-12-10");
  assert.ok(series.every(day => day.revenue === 0));
});

test("пустой и постоянный показатель не изображает рост", () => {
  assert.equal(metricTrend([]), "flat");
  assert.equal(metricTrend([0, 0, 0, 0]), "flat");
  assert.equal(metricTrend([400, 400, 400, 400]), "flat");
  assert.equal(metricTrend([0, 100, 0]), "flat");
});

test("направление соответствует дневным значениям", () => {
  assert.equal(metricTrend([1, 2, 3, 4]), "up");
  assert.equal(metricTrend([4, 3, 2, 1]), "down");
  assert.deepEqual(salesSeries([], "2026-12-10", "2026-12-01"), []);
});
