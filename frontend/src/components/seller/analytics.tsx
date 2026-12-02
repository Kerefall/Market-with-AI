"use client";
import Image from "next/image";
import Link from "next/link";
import { Popover } from "radix-ui";
import { CalendarDays, ChevronRight } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { useEffect, useState } from "react";
import { api } from "@/lib/api";
import { formatPrice, useMarket, type Analytics } from "@/lib/market-store";
import { PageHeader, Panel, ProductThumbnail } from "./seller-ui";
export function SalesChart({
  data,
  days = 7,
}: {
  data: Analytics["by_day"];
  days?: number;
}) {
  const [today] = useState(() =>
    new Date().toLocaleDateString("en-CA", { timeZone: "Asia/Yekaterinburg" }),
  );
  const byDate = new Map(data.map((day) => [day.date, day]));
  const series = Array.from({ length: days }, (_, index) => {
    const date = new Date(today + "T12:00:00Z");
    date.setUTCDate(date.getUTCDate() - days + 1 + index);
    const key = date.toISOString().slice(0, 10);
    return byDate.get(key) ?? { date: key, revenue: 0, orders: 0 };
  });

  const max = Math.max(1, ...series.map((day) => day.revenue));
  const width = 900,
    height = 260,
    pad = 55;
  const points = series.map((day, i) => ({
    x: pad + (i * (width - pad * 2)) / Math.max(1, series.length - 1),
    y: height - pad - (day.revenue / max) * (height - pad * 2),
    ...day,
  }));
  const line = points.map((point) => `${point.x},${point.y}`).join(" ");
  return (
    <div className="sales-chart">
      <svg
        viewBox={`0 0 ${width} ${height}`}
        role="img"
        aria-label="Выручка по дням"
      >
        <defs>
          <linearGradient id="revenue-fill" x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stopColor="#0c8462" stopOpacity=".25" />
            <stop offset="100%" stopColor="#0c8462" stopOpacity="0" />
          </linearGradient>
        </defs>
        {[0, 0.25, 0.5, 0.75, 1].map((f) => (
          <line
            key={f}
            x1={pad}
            x2={width - pad}
            y1={height - pad - f * (height - pad * 2)}
            y2={height - pad - f * (height - pad * 2)}
            stroke="#e8eeed"
          />
        ))}
        {points.length > 0 && (
          <>
            <polygon
              points={`${pad},${height - pad} ${line} ${points.at(-1)?.x},${height - pad}`}
              fill="url(#revenue-fill)"
            />
            <polyline
              points={line}
              fill="none"
              stroke="#0c8462"
              strokeWidth="3"
              strokeLinejoin="round"
            />
            {points.map((point) => (
              <circle
                key={point.date}
                cx={point.x}
                cy={point.y}
                r="4"
                fill="#0c8462"
              >
                <title>
                  {new Date(point.date + "T12:00:00").toLocaleDateString(
                    "ru-RU",
                  ) +
                    ": " +
                    formatPrice(point.revenue)}
                </title>
              </circle>
            ))}
          </>
        )}
      </svg>
      <div className="sales-chart-labels">
        {points
          .filter(
            (_, i) =>
              i === 0 ||
              i === points.length - 1 ||
              i % Math.max(1, Math.ceil(points.length / 7)) === 0,
          )
          .map((point) => (
            <span key={point.date}>
              {new Date(point.date + "T12:00:00").toLocaleDateString("ru-RU", {
                day: "numeric",
                month: "short",
              })}
            </span>
          ))}
      </div>
      {!points.length && (
        <p className="seller-muted">За выбранный период продаж пока нет.</p>
      )}
    </div>
  );
}

export function SellerAnalytics() {
  const { profile, hasShop, products } = useMarket();
  const [days, setDays] = useState(7);
  const [sort, setSort] = useState("revenue");
  const [range, setRange] = useState<{ from: string; to: string } | null>(null);
  const [open, setOpen] = useState(false);
  const [data, setData] = useState<Analytics | null>(null);
  const [error, setError] = useState("");
  useEffect(() => {
    if (!hasShop) return;
    const controller = new AbortController();
    const params = new URLSearchParams({ days: String(days), sort });
    if (range) {
      params.set("from", range.from);
      params.set("to", range.to);
    }
    api<Analytics>("/seller/analytics?" + params, { signal: controller.signal })
      .then(setData)
      .catch((e) => {
        if (!controller.signal.aborted) setError(e.message);
      });
    return () => controller.abort();
  }, [hasShop, profile.id, days, sort, range]);
  const statuses = [
    { key: "new", name: "Новые", color: "#80cda9" },
    { key: "assembling", name: "Собираются", color: "#a1e9d8" },
    { key: "shipped", name: "Отправлены", color: "#55b6a5" },
    { key: "delivered", name: "Доставлены", color: "#0c8462" },
    { key: "cancelled", name: "Отменены", color: "#dceae6" },
  ];
  const total = statuses.reduce(
    (sum, item) => sum + (data?.orders_by_status?.[item.key] ?? 0),
    0,
  );
  let angle = 0;
  const segments = statuses
    .map((item) => {
      const start = angle;
      angle +=
        ((data?.orders_by_status?.[item.key] ?? 0) / Math.max(1, total)) * 360;
      return `${item.color} ${start}deg ${angle}deg`;
    })
    .join(",");
  function shortDate(value?: string) {
    return value
      ? new Date(value + "T12:00:00").toLocaleDateString("ru-RU")
      : "";
  }
  return (
    <>
      <PageHeader
        eyebrow="Показатели магазина"
        title="Аналитика"
        description="Подробная статистика продаж, заказов и эффективности магазина"
      >
        <div className="analytics-period" role="group" aria-label="Период">
          {[7, 30, 90].map((value) => (
            <button
              type="button"
              key={value}
              aria-pressed={!range && days === value}
              onClick={() => {
                setRange(null);
                setDays(value);
                setError("");
              }}
            >
              {value} дней
            </button>
          ))}
        </div>
        <Popover.Root open={open} onOpenChange={setOpen}>
          <Popover.Trigger asChild>
            <Button variant="outline" className="analytics-calendar">
              <CalendarDays size={14} />
              {shortDate(data?.from)} - {shortDate(data?.to)}
            </Button>
          </Popover.Trigger>
          <Popover.Portal>
            <Popover.Content
              className="seller-app seller-menu p-4"
              align="end"
              sideOffset={6}
            >
              <form
                className="grid gap-3"
                onSubmit={(e) => {
                  e.preventDefault();
                  const form = new FormData(e.currentTarget);
                  setRange({
                    from: String(form.get("from")),
                    to: String(form.get("to")),
                  });
                  setError("");
                  setOpen(false);
                }}
              >
                <label className="seller-field">
                  С
                  <Input
                    type="date"
                    name="from"
                    defaultValue={range?.from ?? data?.from}
                    required
                  />
                </label>
                <label className="seller-field">
                  По
                  <Input
                    type="date"
                    name="to"
                    defaultValue={range?.to ?? data?.to}
                    required
                  />
                </label>
                <Button>Применить</Button>
              </form>
            </Popover.Content>
          </Popover.Portal>
        </Popover.Root>
      </PageHeader>
      {error && (
        <p role="alert" className="text-destructive mb-4">
          {error}
        </p>
      )}
      <div className="analytics-stats">
        {[
          {
            label: "Выручка",
            value: formatPrice(data?.revenue ?? 0),
            image: "revenue.png",
          },
          {
            label: "Прибыль",
            value: data?.profit == null ? "−" : formatPrice(data.profit),
            image: "",
            note: "Нет данных о себестоимости",
          },
          {
            label: "Средний чек",
            value: formatPrice(data?.avg_check ?? 0),
            image: "average-order.png",
          },
          {
            label: "Заказы",
            value: String(data?.orders_count ?? 0),
            image: "orders.png",
          },
        ].map((item) => (
          <Panel key={item.label}>
            <div className="analytics-stat">
              <div>
                <p>{item.label}</p>
                <strong>{item.value}</strong>
                {item.note && (
                  <small className="seller-muted">{item.note}</small>
                )}
              </div>
              {item.image && (
                <Image
                  src={"/images/overview/" + item.image}
                  width={66}
                  height={66}
                  alt=""
                  unoptimized
                />
              )}
            </div>
          </Panel>
        ))}
      </div>
      <div className="analytics-row analytics-row-wide">
        <Panel title="Воронка продаж">
          <div className="analytics-funnel">
            <div>
              {[
                "Просмотрели товары",
                "Добавили в корзину",
                "Перешли к оформлению",
                "Оформили заказ",
              ].map((title, index) => (
                <div
                  key={title}
                  className={"analytics-funnel-stage stage-" + index}
                >
                  <strong>
                    {data?.funnel?.[
                      ["view", "cart", "checkout", "created"][index]
                    ] ?? 0}
                  </strong>
                  <span>{title}</span>
                </div>
              ))}
            </div>
            <aside>
              <small className="seller-muted">Конверсия в заказ</small>
              <strong>
                {data?.funnel?.checkout
                  ? (
                      ((data.funnel.created ?? 0) / data.funnel.checkout) *
                      100
                    ).toLocaleString("ru-RU", { maximumFractionDigits: 1 }) +
                    "%"
                  : "−"}
              </strong>
              <small className="seller-muted">
                По сессиям покупателей за период
              </small>
            </aside>
          </div>
        </Panel>
        <Panel
          title="Топ товаров"
          tools={
            <select
              className="seller-select"
              value={sort}
              aria-label="Сортировка топа товаров"
              onChange={(e) => setSort(e.target.value)}
            >
              <option value="revenue">По выручке</option>
              <option value="sold">По продажам</option>
            </select>
          }
        >
          <div className="analytics-product-list">
            {data?.top_products?.map((item, index) => (
              <Link
                href={"/seller/products/" + item.product_id + "/edit"}
                key={item.product_id}
              >
                <b>{index + 1}</b>
                <ProductThumbnail
                  photo={
                    products.find(
                      (product) => product.id === String(item.product_id),
                    )?.photo ?? ""
                  }
                  name=""
                />
                <span>
                  {item.name}
                  <small>
                    {item.sold} шт. · {formatPrice(item.revenue)}
                  </small>
                </span>
              </Link>
            ))}
            {!data?.top_products?.length && (
              <p className="seller-muted">Продаж пока нет</p>
            )}
          </div>
          <div className="analytics-all">
            <Button asChild size="sm" variant="outline">
              <Link href="/seller/products">
                Все товары
                <ChevronRight size={14} />
              </Link>
            </Button>
          </div>
        </Panel>
      </div>
      <div className="analytics-row analytics-row-bottom">
        <Panel
          title="Товары без продаж"
          tools={
            <span className="seller-muted text-xs">
              {data?.no_sales_products?.length ?? 0} товаров
            </span>
          }
        >
          <div className="analytics-product-list">
            {data?.no_sales_products?.map((item) => (
              <Link
                key={item.id}
                href={"/seller/products/" + item.id + "/edit"}
              >
                <ProductThumbnail
                  photo={
                    products.find((product) => product.id === String(item.id))
                      ?.photo ?? ""
                  }
                  name=""
                />
                <span>
                  {item.name}
                  <small>{item.category}</small>
                </span>
              </Link>
            ))}
            {!data?.no_sales_products?.length && (
              <p className="seller-muted">Товаров без продаж нет</p>
            )}
          </div>
        </Panel>
        <Panel title="Заказы по статусам">
          <div className="analytics-statuses">
            <div
              className="analytics-donut"
              style={{
                background: total ? `conic-gradient(${segments})` : "#e6f2ef",
              }}
              role="img"
              aria-label={"Заказов за период: " + total}
            >
              <span>
                <strong>{total}</strong>
                <small>Заказов</small>
              </span>
            </div>
            <ul>
              {statuses.map((item) => (
                <li key={item.key}>
                  <i style={{ background: item.color }} />
                  <span>{item.name}</span>
                  <b>{data?.orders_by_status?.[item.key] ?? 0}</b>
                  <small>
                    {total
                      ? Math.round(
                          ((data?.orders_by_status?.[item.key] ?? 0) / total) *
                            100,
                        )
                      : 0}
                    %
                  </small>
                </li>
              ))}
            </ul>
          </div>
        </Panel>
      </div>
    </>
  );
}
