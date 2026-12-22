"use client";
import { DatePicker } from "@/components/ui/date-picker";
import { SelectField } from "@/components/ui/select";
import Link from "next/link";
import { Popover } from "radix-ui";
import { CalendarDays } from "lucide-react";
import { Button } from "@/components/ui/button";
import { useId, useState } from "react";
import { formatPrice, useMarket, type Analytics } from "@/lib/market-store";
import { salesSeries, type SalesMetric } from "@/lib/sales-series";
import { useSalesAnalytics } from "@/lib/use-sales-analytics";
import { MetricSparkline } from "./metric-sparkline";
import { PageHeader, Panel, ProductThumbnail } from "./seller-ui";
export function SalesChart({
  data,
  days = 7,
  from,
  to,
}: {
  data: Analytics["by_day"];
  days?: number;
  from?: string;
  to?: string;
}) {
  const gradient = useId();
  const [today] = useState(() =>
    new Date().toISOString().slice(0, 10),
  );
  const end = to ?? today;
  const start = new Date(end + "T00:00:00Z");
  start.setUTCDate(start.getUTCDate() - days + 1);
  const series = salesSeries(data, from ?? start.toISOString().slice(0, 10), end);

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
          <linearGradient id={gradient} x1="0" y1="0" x2="0" y2="1">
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
              fill={`url(#${gradient})`}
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
                r={days > 30 ? "2" : "4"}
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
      {!series.some((day) => day.orders > 0 || day.revenue > 0) && (
        <p className="seller-muted">За выбранный период продаж пока нет.</p>
      )}
    </div>
  );
}

export function SellerAnalytics() {
  const { products } = useMarket();
  const [days, setDays] = useState(7);
  const [sort, setSort] = useState("revenue");
  const [range, setRange] = useState<{ from: string; to: string } | null>(null);
  const [open, setOpen] = useState(false);
  const [rangeError, setRangeError] = useState("");
  const { data, error, loading, refresh } = useSalesAnalytics(days, sort, range);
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
          {[7, 30, 90, 180].map((value) => (
            <button
              type="button"
              key={value}
              aria-pressed={!range && days === value}
              onClick={() => {
                setRange(null);
                setDays(value);
              }}
            >
              {value} дней
            </button>
          ))}
        </div>
        <Popover.Root open={open} onOpenChange={(value) => { setOpen(value); setRangeError(""); }}>
          <Popover.Trigger asChild>
            <Button variant="outline" className="analytics-calendar">
              <CalendarDays size={14} />
              {data?.from && data.to
                ? shortDate(data.from) + " — " + shortDate(data.to)
                : "Выбрать даты"}
            </Button>
          </Popover.Trigger>
          <Popover.Portal>
            <Popover.Content
              className="seller-theme seller-menu seller-analytics-range"
              aria-label="Произвольный период аналитики"
              align="end"
              sideOffset={8}
              collisionPadding={12}
            >
              <form
                className="seller-analytics-range-form"
                onSubmit={(e) => {
                  e.preventDefault();
                  const form = new FormData(e.currentTarget);
                  const from = String(form.get("from") ?? "");
                  const to = String(form.get("to") ?? "");
                  const length = (Date.parse(to) - Date.parse(from)) / 86400000 + 1;
                  if (!Number.isFinite(length) || length < 1 || length > 366) {
                    setRangeError("Выберите период от 1 до 366 дней.");
                    return;
                  }
                  setRange({ from, to });
                  setOpen(false);
                }}
              >
                <h2>Период аналитики</h2>
                <label className="seller-field">
                  Дата начала
                  <DatePicker
                    type="date"
                    name="from"
                    aria-label="Дата начала периода"
                    defaultValue={range?.from ?? data?.from}
                    required
                  />
                </label>
                <label className="seller-field">
                  Дата окончания
                  <DatePicker
                    type="date"
                    name="to"
                    aria-label="Дата окончания периода"
                    defaultValue={range?.to ?? data?.to}
                    required
                  />
                </label>
                {rangeError && <p className="text-destructive" role="alert">{rangeError}</p>}
                <div className="seller-analytics-range-actions">
                  <Button type="button" variant="outline" onClick={() => setOpen(false)}>Отмена</Button>
                  <Button type="submit">Применить</Button>
                </div>
              </form>
            </Popover.Content>
          </Popover.Portal>
        </Popover.Root>
      </PageHeader>
      {error && (
        <p role="alert" className="text-destructive mb-4">
          {error}
          <Button variant="ghost" onClick={refresh}>Повторить</Button>
        </p>
      )}
      {loading && <p className="seller-muted mb-4" role="status">Загрузка статистики...</p>}
      <div className="analytics-stats">
        {[
          {
            label: "Выручка",
            value: data ? formatPrice(data.revenue) : "—",
            metric: "revenue" as SalesMetric,
          },
          {
            label: "Прибыль",
            value: data?.profit == null ? "−" : formatPrice(data.profit),
            note:
              data?.profit == null
                ? "Укажите себестоимость в карточках проданных товаров"
                : data.profit_missing_units
                  ? "Без учёта " +
                    data.profit_missing_units +
                    " шт. без себестоимости"
                  : "Выручка минус себестоимость",
          },
          {
            label: "Средний чек",
            value: data ? formatPrice(data.avg_check) : "—",
            metric: "average" as SalesMetric,
          },
          {
            label: "Заказы",
            value: data ? String(data.orders_count) : "—",
            metric: "orders" as SalesMetric,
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
              {item.metric && <MetricSparkline data={data} metric={item.metric} label={item.label} />}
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
            </aside>
          </div>
        </Panel>
        <Panel
          title="Топ товаров"
          tools={
            <SelectField
              className="seller-select"
              value={sort}
              aria-label="Сортировка топа товаров"
              onChange={(e) => setSort(e.target.value)}
            >
              <option value="revenue">По выручке</option>
              <option value="sold">По продажам</option>
            </SelectField>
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
