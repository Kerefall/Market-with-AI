"use client";

import Image from "next/image";
import { formatPrice, useMarket } from "@/lib/market-store";
import { SalesChart } from "./analytics";
import { AssistantChat } from "./assistant-chat";
import { Panel } from "./seller-ui";

export function Overview() {
  const { ready, analytics, user } = useMarket();
  const stats = [
    {
      title: "Выручка",
      value: formatPrice(analytics?.revenue ?? 0),
      image: "/images/overview/revenue.png",
    },
    {
      title: "Заказы",
      value: String(analytics?.orders_count ?? 0),
      image: "/images/overview/orders.png",
    },
    {
      title: "Средний чек",
      value: formatPrice(analytics?.avg_check ?? 0),
      image: "/images/overview/average-order.png",
    },
  ];
  const date = ready
    ? new Intl.DateTimeFormat("ru-RU", {
        weekday: "long",
        day: "numeric",
        month: "long",
        year: "numeric",
        timeZone: "Asia/Yekaterinburg",
      }).format(new Date())
    : "";

  return (
    <>
      <header className="mb-5">
        <p className="seller-muted text-xs capitalize">
          {date || "Обзор магазина"}
        </p>
        <h1 className="mt-1 text-lg font-semibold text-primary">
          Добрый день{user ? ", " + user.email.split("@")[0] : ""}
        </h1>
        <p className="seller-description">
          Краткая сводка по вашему магазину за последние 7 дней
        </p>
      </header>
      <div className="seller-stat-grid">
        {stats.map((stat) => (
          <section className="seller-panel seller-stat" key={stat.title}>
            <div>
              <h2 className="text-xs">{stat.title}</h2>
              <strong>{stat.value}</strong>
            </div>
            <Image
              src={stat.image}
              alt=""
              width={192}
              height={192}
              className="size-16 shrink-0"
              unoptimized
            />
          </section>
        ))}
      </div>
      <div className="seller-overview-grid">
        <Panel
          tools={
            <div className="flex w-full items-start justify-between gap-4">
              <div>
                <h2 className="seller-panel-title">Динамика продаж</h2>
                <p className="seller-muted mt-1">Выручка за последние 7 дней</p>
              </div>
              <strong className="whitespace-nowrap text-sm">
                {formatPrice(analytics?.revenue ?? 0)}
              </strong>
            </div>
          }
        >
          <SalesChart data={analytics?.by_day ?? []} days={7} />
        </Panel>
        <AssistantChat compact />
      </div>
    </>
  );
}
