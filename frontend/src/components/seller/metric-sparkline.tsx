import type { Analytics } from "@/lib/market-store";
import { metricTrend, metricValues, salesSeries, type SalesMetric } from "@/lib/sales-series";

export function MetricSparkline({ data, metric, label }: { data: Analytics | null; metric: SalesMetric; label: string }) {
  const series = salesSeries(data?.by_day ?? [], data?.from, data?.to);
  const values = metricValues(series, metric);
  const trend = metricTrend(values);
  const plotted = values.length > 1 ? values : [values[0] ?? 0, values[0] ?? 0];
  const max = Math.max(...plotted);
  const min = Math.min(...plotted);
  const points = plotted.map((value, index) => {
    const x = 4 + index * 68 / (plotted.length - 1);
    const y = max === min ? 24 : 44 - (value - min) * 40 / (max - min);
    return `${x.toFixed(2)},${y.toFixed(2)}`;
  }).join(" ");
  const color = { up: "#0c8462", down: "#dc5c65", flat: "#94a19b" }[trend];
  const title = `${label} по дням. ${trend === "flat" ? "Без изменения" : trend === "up" ? "Рост" : "Снижение"} среднего дневного показателя между половинами периода.`;
  return (
    <svg className="seller-metric-sparkline" viewBox="0 0 76 48" role="img" aria-label={title}>
      <title>{title}</title>
      <polyline points={points} fill="none" stroke={color} strokeWidth="2.5" strokeLinejoin="round" strokeLinecap="round" />
    </svg>
  );
}
