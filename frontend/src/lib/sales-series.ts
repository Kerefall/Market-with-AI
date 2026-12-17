export type SalesDay = { date: string; revenue: number; orders: number };
export type SalesMetric = "revenue" | "orders" | "average";

export function salesSeries(data: SalesDay[], from?: string, to?: string): SalesDay[] {
  if (!from || !to) return [];
  const start = Date.parse(from + "T00:00:00Z");
  const end = Date.parse(to + "T00:00:00Z");
  const days = Math.round((end - start) / 86400000) + 1;
  if (!Number.isFinite(days) || days < 1 || days > 366) return [];
  const byDate = new Map(data.map((day) => [day.date, day]));
  // Дни без продаж остаются в ряду: иначе линия скрывала бы провалы до нуля.
  return Array.from({ length: days }, (_, index) => {
    const date = new Date(start + index * 86400000).toISOString().slice(0, 10);
    return byDate.get(date) ?? { date, revenue: 0, orders: 0 };
  });
}

export function metricValues(series: SalesDay[], metric: SalesMetric): number[] {
  return series.map((day) => metric === "average"
    ? (day.orders > 0 ? day.revenue / day.orders : 0)
    : day[metric]);
}

export function metricTrend(values: number[]): "up" | "down" | "flat" {
  const half = Math.floor(values.length / 2);
  if (!half) return "flat";
  const average = (items: number[]) => items.reduce((sum, value) => sum + value, 0) / items.length;
  const change = average(values.slice(-half)) - average(values.slice(0, half));
  return Math.abs(change) < 0.000001 ? "flat" : change > 0 ? "up" : "down";
}
