"use client";
import { orderPaymentLabel, refundDescription } from "@/lib/order-payment";

import Image from "next/image";
import Link from "next/link";
import {
  CalendarDays,
  ChevronRight,
  MapPin,
  Package,
  UserRound,
} from "lucide-react";
import { useRouter } from "next/navigation";
import { useEffect, useRef, useState, type FormEvent } from "react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { api, ApiError } from "@/lib/api";
import { OrderPayment } from "./payment";
import {
  formatPrice,
  productFromApi,
  useMarket,
  type ApiProduct,
} from "@/lib/market-store";
import {
  deliveryNames,
  rememberOrder,
  storeLink,
  trackOrder,
  useShopping,
  type BuyerOrder,
} from "@/lib/shopping";
import { EmptyState } from "./storefront-ui";

const statusNames: Record<BuyerOrder["status"], string> = {
  new: "Заказ оформлен",
  assembling: "В сборке",
  shipped: "В пути",
  delivered: "Получен",
  cancelled: "Отменён",
};
function useOrderRefresh(
  refresh: React.Dispatch<React.SetStateAction<number>>,
  active: boolean,
) {
  useEffect(() => {
    const update = () => {
      if (!document.hidden) refresh((value) => value + 1);
    };
    window.addEventListener("focus", update);
    window.addEventListener("online", update);
    document.addEventListener("visibilitychange", update);
    const timer = active ? window.setInterval(update, 30000) : undefined;
    return () => {
      window.removeEventListener("focus", update);
      window.removeEventListener("online", update);
      document.removeEventListener("visibilitychange", update);
      if (timer !== undefined) window.clearInterval(timer);
    };
  }, [refresh, active]);
}
function date(value: string, time = false) {
  return new Intl.DateTimeFormat("ru-RU", {
    day: "numeric",
    month: "long",
    ...(time ? { hour: "2-digit", minute: "2-digit" } : {}),
    timeZone: "Asia/Yekaterinburg",
  }).format(new Date(value));
}

function OrderLookup({
  number,
  onFound,
}: {
  number?: string;
  onFound: (order: BuyerOrder) => void;
}) {
  const { user } = useMarket();
  const [error, setError] = useState("");
  const [pending, setPending] = useState(false);
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    setPending(true);
    setError("");
    try {
      const order = await trackOrder(
        number ??
          String(data.get("number") ?? "")
            .trim()
            .toUpperCase(),
        String(data.get("email") ?? "").trim(),
      );
      rememberOrder(order, user?.id);
      onFound(order);
    } catch (error) {
      setError(error instanceof Error ? error.message : "Заказ не найден.");
    } finally {
      setPending(false);
    }
  }
  return (
    <form className="shop-order-lookup" onSubmit={submit}>
      <h2>{number ? "Данные получателя" : "Найти заказ"}</h2>
      {!number && (
        <label className="shop-form-field">
          <span>Номер заказа</span>
          <Input name="number" required maxLength={40} placeholder="ORD-..." />
        </label>
      )}
      <label className="shop-form-field">
        <span>Email, указанный при оформлении</span>
        <Input
          name="email"
          type="email"
          autoComplete="email"
          required
          maxLength={254}
        />
      </label>
      <Button type="submit" disabled={pending}>
        {pending ? "Поиск..." : "Открыть заказ"}
      </Button>
      {error && (
        <p role="alert" className="shop-field-error">
          {error}
        </p>
      )}
    </form>
  );
}

export function BuyerOrders() {
  const { references, ready } = useShopping();
  const { profile, user } = useMarket();
  const userId = user?.id;
  const [orders, setOrders] = useState<BuyerOrder[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [tab, setTab] = useState("all");
  const [revision, setRevision] = useState(0);
  const loaded = useRef(false);
  useOrderRefresh(setRevision, ready);
  useEffect(() => {
    const controller = new AbortController();
    async function load() {
      if (!ready) return;
      // Фоновая проверка не скрывает уже загруженный список заказов.
      if (!loaded.current) setLoading(true);
      setError("");
      try {
        const owned = userId
          ? (
              await api<{ items: BuyerOrder[] }>("/buyer/orders?limit=100", {
                signal: controller.signal,
              })
            ).items
          : [];
        const guests = await Promise.all(
          references
            .filter(
              (ref) => !owned.some((order) => order.number === ref.number),
            )
            .map(async (ref) => {
              try {
                return await trackOrder(
                  ref.number,
                  ref.email,
                  controller.signal,
                );
              } catch (e) {
                if (e instanceof ApiError && e.status === 404) return null;
                throw e;
              }
            }),
        );
        const results = [
          ...owned,
          ...guests.filter((item): item is BuyerOrder => item !== null),
        ];
        if (!controller.signal.aborted)
          setOrders(
            results.sort((a, b) => b.created_at.localeCompare(a.created_at)),
          );
      } catch (error) {
        if (!controller.signal.aborted)
          setError(
            error instanceof Error
              ? error.message
              : "Не удалось загрузить заказы.",
          );
      } finally {
        if (!controller.signal.aborted) {
          loaded.current = true;
          setLoading(false);
        }
      }
    }
    void load();
    return () => controller.abort();
  }, [references, ready, revision, userId]);
  const visible = orders.filter(
    (order) =>
      tab === "all" ||
      (tab === "completed"
        ? ["delivered", "cancelled"].includes(order.status)
        : !["delivered", "cancelled"].includes(order.status)),
  );
  return (
    <div className="shop-orders-page">
      <div className="shop-section-heading">
        <h1 className="shop-page-title">Заказы</h1>
      </div>
      <p className="shop-muted shop-orders-note sr-only">
        Заказы, оформленные в этом браузере
      </p>
      <div className="shop-order-tabs" role="group" aria-label="Фильтр заказов">
        {[
          ["all", "Все"],
          ["active", "Активные"],
          ["completed", "Завершённые"],
        ].map(([value, label]) => (
          <Button
            variant={tab === value ? "secondary" : "ghost"}
            aria-pressed={tab === value}
            key={value}
            onClick={() => setTab(value)}
          >
            {label}
          </Button>
        ))}
      </div>
      {loading ? (
        <p role="status" className="shop-loading">
          Загрузка заказов...
        </p>
      ) : error ? (
        <div className="shop-message" role="alert">
          <p>{error}</p>
          <Button
            variant="outline"
            onClick={() => setRevision((value) => value + 1)}
          >
            Повторить
          </Button>
        </div>
      ) : visible.length ? (
        <div className="shop-order-sections">
          {[
            { title: "Активные", completed: false },
            { title: "Завершённые", completed: true },
          ].map((group) => {
            const groupItems = visible.filter(
              (order) =>
                ["delivered", "cancelled"].includes(order.status) ===
                group.completed,
            );
            if (!groupItems.length) return null;
            return (
              <section key={group.title}>
                <h2 className="shop-order-separator">
                  <Package size={16} aria-hidden="true" />
                  {group.title}
                </h2>
                <div className="shop-order-grid">
                  {groupItems.map((order) => (
                    <Link
                      className={
                        "shop-order-card " +
                        (!["delivered", "cancelled"].includes(order.status)
                          ? "is-active"
                          : "")
                      }
                      key={order.number}
                      href={storeLink(
                        "/catalog/orders/" + order.number,
                        String(order.shop_id),
                      )}
                    >
                      <div>
                        <h2>{statusNames[order.status]}</h2>
                        <p>{order.number}</p>
                        <p>
                          {date(order.created_at)} ·{" "}
                          {formatPrice(order.total_amount)}
                        </p>
                        <p>
                          {deliveryNames[order.delivery_method] ?? "Доставка"} ·{" "}
                          {order.delivery_address}
                        </p>
                      </div>
                      <div className="shop-order-thumbnails">
                        {order.items
                          .slice(0, 3)
                          .map((item) =>
                            item.photo_url ? (
                              <Image
                                key={
                                  item.product_id +
                                  ":" +
                                  (item.variant_id ?? "")
                                }
                                src={item.photo_url}
                                alt={item.product_name}
                                width={52}
                                height={60}
                                unoptimized
                              />
                            ) : (
                              <Package
                                key={
                                  item.product_id +
                                  ":" +
                                  (item.variant_id ?? "")
                                }
                                size={24}
                              />
                            ),
                          )}
                        <ChevronRight size={16} />
                      </div>
                    </Link>
                  ))}
                </div>
              </section>
            );
          })}
        </div>
      ) : (
        <EmptyState title="Заказов пока нет">
          <Button asChild>
            <Link href={storeLink("/catalog", profile.id)}>
              Перейти в каталог
            </Link>
          </Button>
        </EmptyState>
      )}
    </div>
  );
}

export function BuyerOrderDetails({ number }: { number: string }) {
  const { references, ready, add } = useShopping();
  const { profile, categoryOptions, user } = useMarket();
  const router = useRouter();
  const reference = references.find((item) => item.number === number);
  const referenceEmail = reference?.email;
  const [order, setOrder] = useState<BuyerOrder | null>(null);
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(true);
  const [revision, setRevision] = useState(0);
  const [notice, setNotice] = useState("");
  const [repeating, setRepeating] = useState(false);
  useOrderRefresh(
    setRevision,
    Boolean(order && (order.payment_status === "refund_pending" || !["delivered", "cancelled"].includes(order.status))),
  );
  useEffect(() => {
    if (!referenceEmail) return;
    const email = referenceEmail;
    const controller = new AbortController();
    async function load() {
      setError("");
      try {
        const data = await trackOrder(number, email, controller.signal);
        if (!controller.signal.aborted) setOrder(data);
      } catch (error) {
        if (!controller.signal.aborted)
          setError(
            error instanceof Error
              ? error.message
              : "Не удалось открыть заказ.",
          );
      } finally {
        if (!controller.signal.aborted) setLoading(false);
      }
    }
    void load();
    return () => controller.abort();
  }, [number, referenceEmail, revision]);
  async function cancel() {
    if (!order) return;
    setRepeating(true);
    setError("");
    try {
      await api(
        "/buyer/orders/" + encodeURIComponent(order.number) + "/cancel",
        { method: "POST" },
      );
      setRevision((v) => v + 1);
    } catch (e) {
      setNotice(e instanceof Error ? e.message : "Не удалось отменить заказ.");
    } finally {
      setRepeating(false);
    }
  }
  async function repeat() {
    if (!order) return;
    setRepeating(true);
    setNotice("");
    let added = 0;
    try {
      for (const item of order.items) {
        try {
          const product = productFromApi(
            await api<ApiProduct>("/catalog/products/" + item.product_id),
            categoryOptions,
          );
          if (add(product, item.quantity, item.variant_id)) added++;
        } catch {
          continue;
        }
      }
      if (added) router.push(storeLink("/catalog/cart", profile.id));
      else
        setNotice(
          "Товары из этого заказа сейчас недоступны в нужном количестве.",
        );
    } finally {
      setRepeating(false);
    }
  }
  if (!ready)
    return (
      <p role="status" className="shop-loading">
        Загрузка заказа...
      </p>
    );
  if (!reference)
    return (
      <>
        <h1 className="shop-page-title">Заказ {number}</h1>
        <OrderLookup number={number} onFound={setOrder} />
      </>
    );
  if (loading || (!error && order?.number !== number))
    return (
      <p role="status" className="shop-loading">
        Загрузка заказа...
      </p>
    );
  if (error || !order)
    return (
      <div className="shop-message" role="alert">
        <p>{error || "Заказ не найден."}</p>
        <Button
          variant="outline"
          onClick={() => setRevision((value) => value + 1)}
        >
          Повторить
        </Button>
      </div>
    );
  const subtotal = order.items.reduce(
    (sum, item) => sum + item.quantity * item.unit_price,
    0,
  );
  return (
    <>
      <Link
        className="shop-back"
        href={storeLink("/catalog/orders", profile.id)}
      >
        ‹ Назад к заказам
      </Link>
      <div className="shop-section-heading">
        <h1 className="shop-page-title">{statusNames[order.status]}</h1>
      </div>
      <div className="shop-order-detail-layout">
        <div className="shop-order-detail-main">
          <section className="shop-order-info">
            <div>
              <MapPin size={18} />
              <span>
                <small>{deliveryNames[order.delivery_method]}</small>
                <strong>{order.delivery_address}</strong>
              </span>
            </div>
            <div>
              <CalendarDays size={18} />
              <span>
                <small>Заказ оформлен</small>
                <strong>{date(order.created_at, true)}</strong>
              </span>
            </div>
            <div>
              <UserRound size={18} />
              <span>
                <small>Получатель</small>
                <strong>{order.customer_name}</strong>
                <p>
                  {order.customer_phone} · {order.customer_email}
                </p>
              </span>
            </div>
          </section>
          <section className="shop-order-products">
            <div className="shop-order-vendor">
              <Package size={32} aria-hidden="true" />
              <span>
                {(profile.id === String(order.shop_id) && profile.name) || "Магазин"}
                <small>Товары заказа</small>
              </span>
            </div>
            {order.items.map((item) => (
              <div key={item.product_id + ":" + (item.variant_id ?? "")}>
                {item.photo_url ? (
                  <Image
                    src={item.photo_url}
                    alt=""
                    width={88}
                    height={100}
                    unoptimized
                  />
                ) : (
                  <Package size={35} />
                )}
                <span>
                  <Link href={"/catalog/" + item.product_id}>
                    {item.product_name}
                  </Link>
                  <p>
                    {item.variant_label && <span>{item.variant_label} · </span>}
                    {item.quantity} шт. × {formatPrice(item.unit_price)}
                  </p>
                  <strong>
                    {formatPrice(item.quantity * item.unit_price)}
                  </strong>
                </span>
              </div>
            ))}
          </section>
          <section className="shop-order-history">
            <h2>История статусов</h2>
            <ol>
              {order.history.map((entry, index) => (
                <li key={index}>
                  <span>{statusNames[entry.status]}</span>
                  <time dateTime={entry.changed_at}>
                    {date(entry.changed_at, true)}
                  </time>
                </li>
              ))}
            </ol>
          </section>
        </div>
        <aside className="shop-order-sidebar">
          <div className="shop-order-summary">
            <h2>Ваш заказ</h2>
            <p className="shop-muted">{order.number}</p>
            <p>
              Товары<strong>{formatPrice(subtotal)}</strong>
            </p>
            {subtotal - order.total_amount >= 0.01 && (
              <p>
                Скидка{order.promo_code ? " по промокоду " + order.promo_code : ""}
                <strong>−{formatPrice(subtotal - order.total_amount)}</strong>
              </p>
            )}
            <p className="shop-grand-total">
              Итого<strong>{formatPrice(order.total_amount)}</strong>
            </p>
            <p
              className={
                order.payment_status === "paid" ? "shop-paid" : "shop-muted"
              }
            >
              {orderPaymentLabel(order.payment_status, order.total_amount, order.status)}
            </p>
          </div>
          {refundDescription(order.payment_status) && (
            <p className="shop-muted" role="status">{refundDescription(order.payment_status)}</p>
          )}
          <div className="shop-order-actions">
            <OrderPayment
              key={order.number}
              order={order}
              onUpdated={setOrder}
            />
            <Button variant="outline" onClick={repeat} disabled={repeating}>
              {repeating ? "Добавление..." : "Повторить заказ"}
            </Button>
            {user &&
              order.buyer_id === user.id &&
              ["new", "assembling"].includes(order.status) &&
              ["unpaid", "failed"].includes(order.payment_status) && (
                <Button variant="ghost" onClick={cancel} disabled={repeating}>
                  Отменить заказ
                </Button>
              )}
            {notice && <p role="status">{notice}</p>}
          </div>
        </aside>
      </div>
    </>
  );
}
