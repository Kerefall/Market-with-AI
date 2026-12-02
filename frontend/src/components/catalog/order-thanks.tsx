"use client";

import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { useEffect, useState } from "react";
import { Button } from "@/components/ui/button";
import { formatPrice, useMarket } from "@/lib/market-store";
import {
  storeLink,
  trackOrder,
  useShopping,
  type BuyerOrder,
} from "@/lib/shopping";
import { EmptyState, ProductCard } from "./storefront-ui";

export function OrderThanks() {
  const params = useSearchParams();
  const router = useRouter();
  const { references, ready } = useShopping();
  const { profile, products } = useMarket();
  const requested = params.get("orders") ?? "";
  const [result, setResult] = useState<{
    requested: string;
    orders: BuyerOrder[];
  } | null>(null);
  const [error, setError] = useState("");
  const [revision, setRevision] = useState(0);

  useEffect(() => {
    if (!ready) return;
    const controller = new AbortController();
    async function load() {
      try {
        const numbers = [...new Set(requested.split(",").filter(Boolean))];
        if (!numbers.length) throw new Error("Заказ не найден.");
        const orders = await Promise.all(
          numbers.map((number) => {
            const reference = references.find((item) => item.number === number);
            if (!reference)
              throw new Error("Откройте заказ в разделе «Заказы».");
            return trackOrder(number, reference.email, controller.signal);
          }),
        );
        if (controller.signal.aborted) return;
        // Благодарим только после подтверждения оплаты сервером.
        const unpaid = orders.find(
          (order) =>
            order.status === "cancelled" ||
            (order.total_amount > 0 && order.payment_status !== "paid"),
        );
        if (unpaid) {
          router.replace(
            storeLink(
              "/catalog/orders/" + encodeURIComponent(unpaid.number),
              String(unpaid.shop_id),
            ),
          );
          return;
        }
        setError("");
        setResult({ requested, orders });
      } catch (e) {
        if (!controller.signal.aborted)
          setError(
            e instanceof Error ? e.message : "Не удалось загрузить заказ.",
          );
      }
    }
    void load();
    return () => controller.abort();
  }, [ready, references, requested, revision, router]);

  if (error)
    return (
      <EmptyState title={error}>
        <Button
          variant="outline"
          onClick={() => setRevision((value) => value + 1)}
        >
          Повторить
        </Button>
        <Button asChild>
          <Link href={storeLink("/catalog/orders", profile.id)}>
            Перейти в заказы
          </Link>
        </Button>
      </EmptyState>
    );
  if (result?.requested !== requested)
    return (
      <p role="status" className="shop-loading">
        Загрузка заказа...
      </p>
    );
  const { orders } = result;
  const shop = profile.id || String(orders[0].shop_id);
  const orderPath =
    orders.length === 1
      ? "/catalog/orders/" + encodeURIComponent(orders[0].number)
      : "/catalog/orders";
  return (
    <>
      <section className="shop-order-thanks">
        <p>
          Сумма заказа:{" "}
          {formatPrice(
            orders.reduce((sum, order) => sum + order.total_amount, 0),
          )}
        </p>
        <h1>Спасибо за заказ</h1>
        <div>
          <Button asChild>
            <Link href={storeLink(orderPath, shop)}>Перейти в заказы</Link>
          </Button>
          <Button asChild variant="secondary">
            <Link href={storeLink("/catalog/home", shop)}>
              Продолжить покупки
            </Link>
          </Button>
        </div>
        <small>
          Информация о заказе и код для получения товаров появится в разделе
          «Заказы»
        </small>
      </section>
      {products.length > 0 && (
        <section>
          <h2 className="shop-section-title">Вам может понравиться</h2>
          <div className="shop-product-rail">
            {products.slice(0, 8).map((product) => (
              <ProductCard key={product.id} product={product} />
            ))}
          </div>
        </section>
      )}
    </>
  );
}
