"use client";

import { useState } from "react";
import { formatPrice, useMarket } from "@/lib/market-store";
import { useSalesAnalytics } from "@/lib/use-sales-analytics";
import type { SalesMetric } from "@/lib/sales-series";
import { SelectField } from "@/components/ui/select";
import { Button } from "@/components/ui/button";
import { SalesChart } from "./analytics";
import { MetricSparkline } from "./metric-sparkline";
import { AssistantChat } from "./assistant-chat";
import { Panel } from "./seller-ui";

export function Overview() {
  const { ready, user, profile } = useMarket();
  // Имя из профиля, а если его нет — название магазина: часть email в приветствии выглядит случайной.
  const name = user?.display_name || profile.name;
  const [days, setDays] = useState(7);
  const { data: analytics, error, loading, refresh } = useSalesAnalytics(days);
  const stats = [
    {
      title: "Выручка",
      value: analytics ? formatPrice(analytics.revenue) : "—",
      metric: "revenue" as SalesMetric,
    },
    {
      title: "Оплаченные заказы",
      value: analytics ? String(analytics.orders_count) : "—",
      metric: "orders" as SalesMetric,
    },
    {
      title: "Средний чек",
      value: analytics ? formatPrice(analytics.avg_check) : "—",
      metric: "average" as SalesMetric,
    },
  ];
  const date = ready
    ? new Intl.DateTimeFormat("ru-RU", {
        weekday: "long",
        day: "numeric",
        month: "long",
        year: "numeric",
        timeZone: "Asia/Yekaterinburg",
      })
        .format(new Date())
        .replace(/\s*г\.$/, "")
    : "";

  return (
    <>
      <header className="mb-5">
        <p className="seller-muted text-xs first-letter:uppercase">
          {date || "Обзор магазина"}
        </p>
        <h1 className="mt-1 text-lg font-semibold text-primary">
          Добрый день{name ? ", " + name : ""}
        </h1>
        <p className="seller-description">
          Краткая сводка по вашему магазину за последние {days} дней
        </p>
      </header>
      <div className="seller-stat-grid">
        {stats.map((stat) => (
          <section className="seller-panel seller-stat" key={stat.title}>
            <div>
              <h2 className="text-xs">{stat.title}</h2>
              <strong>{stat.value}</strong>
            </div>
            <MetricSparkline data={analytics} metric={stat.metric} label={stat.title} />
          </section>
        ))}
      </div>
      <div className="seller-overview-grid">
        <Panel
          tools={
            <div className="seller-sales-heading">
              <div className="seller-sales-title">
                <h2 className="seller-panel-title">Динамика продаж</h2>
                <SelectField
                  className="seller-select seller-sales-period"
                  aria-label="Период динамики продаж"
                  value={String(days)}
                  onChange={(event) => setDays(Number(event.target.value))}
                >
                  <option value="7">7 дней</option>
                  <option value="30">Месяц</option>
                  <option value="90">3 месяца</option>
                  <option value="180">Полгода</option>
                </SelectField>
              </div>
              <strong className="whitespace-nowrap text-sm">
                {analytics ? formatPrice(analytics.revenue) : "—"}
              </strong>
            </div>
          }
        >
          {error ? (
            <p role="alert" className="text-destructive">{error} <Button variant="ghost" onClick={refresh}>Повторить</Button></p>
          ) : loading ? (
            <p className="seller-muted" role="status">Загрузка статистики...</p>
          ) : <SalesChart data={analytics?.by_day ?? []} days={days} from={analytics?.from} to={analytics?.to} />}
        </Panel>
        <AssistantChat compact />
      </div>
    </>
  );
}
