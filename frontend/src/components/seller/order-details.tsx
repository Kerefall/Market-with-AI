"use client";

import Link from "next/link";
import Image from "next/image";
import { useEffect, useState } from "react";
import {
  ChevronLeft,
  MapPin,
  Package,
  UserRound,
} from "lucide-react";
import { api } from "@/lib/api";
import { formatPrice, useMarket } from "@/lib/market-store";
import { orderStatuses, type SellerOrder } from "@/lib/seller-types";
import { deliveryNames, type BuyerOrder } from "@/lib/shopping";
import { Button } from "@/components/ui/button";
import { canFulfill, orderPaymentLabel, refundDescription } from "@/lib/order-payment";
import { CancelOrderDialog } from "./cancel-order-dialog";
import { Badge, PageHeader, Panel } from "./seller-ui";

const nextAction: Partial<
  Record<
    SellerOrder["status"],
    { status: SellerOrder["status"]; label: string }
  >
> = {
  new: { status: "assembling", label: "Начать сборку" },
  assembling: { status: "shipped", label: "Отправить заказ" },
  shipped: { status: "delivered", label: "Подтвердить доставку" },
};
function date(value: string) {
  return new Intl.DateTimeFormat("ru-RU", {
    day: "numeric",
    month: "long",
    year: "numeric",
    hour: "2-digit",
    minute: "2-digit",
    timeZone: "Asia/Yekaterinburg",
  }).format(new Date(value));
}
export function SellerOrderDetails({ id }: { id: string }) {
  const { profile } = useMarket();
  return <OrderView key={id + ":" + profile.id} id={id} />;
}
function OrderView({ id }: { id: string }) {
  const { hasShop, refresh } = useMarket();
  const [order, setOrder] = useState<BuyerOrder | null>(null);
  const [error, setError] = useState("");
  const [loadError, setLoadError] = useState("");
  const [revision, setRevision] = useState(0);
  const [pending, setPending] = useState(false);
  const [cancelOpen, setCancelOpen] = useState(false);
  useEffect(() => {
    if (!hasShop) return;
    const controller = new AbortController();
    api<BuyerOrder>("/seller/orders/" + encodeURIComponent(id), {
      signal: controller.signal,
    })
      .then((result) => {
        if (!controller.signal.aborted) {
          setOrder(result);
          setLoadError("");
        }
      })
      .catch((error) => {
        if (!controller.signal.aborted) setLoadError(error.message);
      });
    return () => controller.abort();
  }, [hasShop, id, revision]);
  useEffect(() => {
    const update = () => {
      if (!document.hidden && !pending) setRevision((value) => value + 1);
    };
    window.addEventListener("focus", update);
    window.addEventListener("online", update);
    document.addEventListener("visibilitychange", update);
    const timer = window.setInterval(update, 30000);
    return () => {
      window.removeEventListener("focus", update);
      window.removeEventListener("online", update);
      document.removeEventListener("visibilitychange", update);
      window.clearInterval(timer);
    };
  }, [pending]);
  async function change(status: SellerOrder["status"]) {
    setPending(true);
    setError("");
    try {
      const result = await api<BuyerOrder>("/seller/orders/" + id + "/status", {
        method: "PATCH",
        body: JSON.stringify({ status }),
      });
      setOrder(result);
      setCancelOpen(false);
      refresh();
    } catch (error) {
      setError(
        error instanceof Error ? error.message : "Не удалось изменить статус.",
      );
      setRevision((value) => value + 1);
    } finally {
      setPending(false);
    }
  }
  const back = (
    <Link href="/seller/orders" className="seller-back-link">
      <ChevronLeft size={16} />К заказам
    </Link>
  );
  if (!order)
    return (
      <>
        {back}
        <Panel>
          <div className="p-6" role={loadError ? "alert" : "status"}>
            <p>{loadError || "Загрузка заказа..."}</p>
            {loadError && (
              <Button
                className="mt-3"
                onClick={() => setRevision((value) => value + 1)}
              >
                Повторить
              </Button>
            )}
          </div>
        </Panel>
      </>
    );
  const action = nextAction[order.status];
  const subtotal = (order.items ?? []).reduce(
    (sum, item) => sum + item.unit_price * item.quantity,
    0,
  );
  return (
    <>
      {back}
      <PageHeader
        eyebrow="Информация о заказе"
        title={order.number}
        description={"Оформлен " + date(order.created_at)}
      />
      {(error || loadError) && (
        <p className="text-destructive mb-4" role="alert">
          {error || loadError}
        </p>
      )}
      <div className="seller-order-detail-grid">
        <div className="seller-order-detail-main">
          <Panel title="Товары заказа">
            <div className="seller-order-items">
              {(order.items ?? []).map((item) => (
                <article key={item.product_id + ":" + (item.variant_id ?? "")}>
                  {item.photo_url ? (
                    <Image
                      src={item.photo_url}
                      alt={item.product_name}
                      width={64}
                      height={72}
                      unoptimized
                    />
                  ) : (
                    <div className="seller-order-photo">
                      <Package size={24} />
                    </div>
                  )}
                  <div>
                    <Link
                      href={"/seller/products/" + item.product_id + "/edit"}
                    >
                      {item.product_name}
                    </Link>
                    {item.variant_label && (
                      <p className="seller-muted">{item.variant_label}</p>
                    )}
                    <p className="seller-muted">
                      {item.quantity} шт. × {formatPrice(item.unit_price)}
                    </p>
                  </div>
                  <strong>
                    {formatPrice(item.quantity * item.unit_price)}
                  </strong>
                </article>
              ))}
            </div>
          </Panel>
          <Panel title="Получатель и доставка">
            <div className="seller-order-contact">
              <section>
                <UserRound size={20} />
                <div>
                  <h3>{order.customer_name}</h3>
                  <a
                    href={"tel:" + order.customer_phone.replace(/[^\d+]/g, "")}
                  >
                    {order.customer_phone}
                  </a>
                  <a href={"mailto:" + order.customer_email}>
                    {order.customer_email}
                  </a>
                </div>
              </section>
              <section>
                <MapPin size={20} />
                <div>
                  <h3>{deliveryNames[order.delivery_method] ?? "Доставка"}</h3>
                  <p>{order.delivery_address || "Адрес не указан"}</p>
                </div>
              </section>
            </div>
          </Panel>
          <Panel title="История статусов">
            <ol className="seller-order-history">
              {(order.history ?? []).map((entry, index) => (
                <li key={entry.changed_at + ":" + index}>
                  <span />
                  <div>
                    <strong>{orderStatuses[entry.status]}</strong>
                    <time dateTime={entry.changed_at}>
                      {date(entry.changed_at)}
                    </time>
                  </div>
                </li>
              ))}
            </ol>
          </Panel>
        </div>
        <aside className="seller-order-summary">
          <Panel title="Заказ">
            <div className="seller-order-summary-body">
              <div className="flex flex-wrap gap-2">
                <Badge
                  tone={
                    order.status === "cancelled"
                      ? "gray"
                      : order.status === "delivered"
                        ? "green"
                        : "orange"
                  }
                >
                  {orderStatuses[order.status]}
                </Badge>
                <Badge
                  tone={order.payment_status === "paid" ? "green" : "orange"}
                >
                  {orderPaymentLabel(order.payment_status, order.total_amount, order.status)}
                </Badge>
              </div>
              <dl>
                <div>
                  <dt>Товары</dt>
                  <dd>{formatPrice(subtotal)}</dd>
                </div>
                {Boolean(order.discount_amount) && (
                  <div>
                    <dt>
                      Скидка{" "}
                      {order.promo_code && <small>{order.promo_code}</small>}
                    </dt>
                    <dd>−{formatPrice(order.discount_amount!)}</dd>
                  </div>
                )}
                <div className="is-total">
                  <dt>Итого</dt>
                  <dd>{formatPrice(order.total_amount)}</dd>
                </div>
              </dl>
              {refundDescription(order.payment_status) && (
                <p className="seller-muted text-xs" role="status">{order.payment_status === "refund_failed" ? "Возврат не подтверждён. Проверьте транзакцию в личном кабинете CloudPayments." : refundDescription(order.payment_status)}</p>
              )}
              {order.status === "cancelled" && order.payment_status === "paid" && order.total_amount > 0 && (
                <Button disabled={pending} onClick={() => setCancelOpen(true)}>Оформить возврат</Button>
              )}
              {action && !canFulfill(order.payment_status, order.total_amount) && (
                <p className="seller-muted text-xs">Сборка и отправка доступны после оплаты заказа.</p>
              )}
              {action && (
                <Button
                  disabled={pending || !canFulfill(order.payment_status, order.total_amount)}
                  onClick={() => void change(action.status)}
                >
                  {pending ? "Сохранение..." : action.label}
                </Button>
              )}
              {["new", "assembling"].includes(order.status) && (
                <Button
                  variant="outline"
                  disabled={pending}
                  onClick={() => setCancelOpen(true)}
                >
                  Отменить заказ
                </Button>
              )}
            </div>
          </Panel>
        </aside>
      </div>
      <CancelOrderDialog
        order={{ id: order.id, amount: order.total_amount, paymentStatus: order.payment_status, status: order.status }}
        open={cancelOpen}
        onOpenChange={setCancelOpen}
        onCancelled={() => { setRevision((value) => value + 1); refresh(); }}
      />
    </>
  );
}
