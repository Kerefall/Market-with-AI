"use client";

import { useRouter } from "next/navigation";
import { useEffect, useRef, useState, type FormEvent } from "react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { shopSession, recordShopEvent } from "@/lib/shop-events";
import { api } from "@/lib/api";
import { paymentsEnabled } from "@/lib/catalog-features";
import {
  checkoutRequestId,
  clearCheckoutRequest,
} from "@/lib/checkout-request";
import { formatPrice, useMarket } from "@/lib/market-store";
import {
  deliveryNames,
  rememberOrder,
  useShopping,
  type BuyerOrder,
  type DeliveryMethod,
} from "@/lib/shopping";
import { OrderPayment } from "./payment";

const demoContact: Record<string, string> =
  process.env.NODE_ENV === "development"
    ? {
        delivery_address: "Екатеринбург, ул. Малышева, д. 51",
        customer_name: "Иван Иванов",
        customer_email: "buyer@example.com",
        customer_phone: "+7 (900) 000-00-00",
      }
    : {};

type CheckoutBatch = {
  orders: BuyerOrder[];
  lineIds: string[];
  selection: string;
};
type PromoQuote = {
  code: string;
  discount_amount: number;
  total: number;
  selection: string;
};
export type CheckoutDraft = {
  userId: number | undefined;
  contact: Record<string, string | undefined>;
  method: DeliveryMethod;
  promo: string;
  quote: PromoQuote | null;
  batch: CheckoutBatch | null;
};
type CheckoutProps = {
  draft?: CheckoutDraft | null;
  onDraftChange?: (draft: CheckoutDraft | null) => void;
  onWidgetOpenChange?: (open: boolean) => void;
};
export function CheckoutForm(props: CheckoutProps) {
  const { user, ready } = useMarket();
  return ready ? (
    <CheckoutFields key={user?.id ?? "guest"} {...props} />
  ) : (
    <p role="status">Загрузка оформления...</p>
  );
}
function CheckoutFields({
  draft,
  onDraftChange,
  onWidgetOpenChange,
}: CheckoutProps) {
  const {
    lines,
    ready,
    refreshing,
    error: cartError,
    removePurchased,
    refresh,
  } = useShopping();
  const { profile, user } = useMarket();
  const router = useRouter();
  const userId = user?.id;
  const saved = draft?.userId === userId ? draft : null;
  const [contact, setContact] = useState<Record<string, string | undefined>>(
    () =>
      saved?.contact ?? {
        ...demoContact,
        delivery_address: undefined as string | undefined,
        customer_name: user?.display_name || demoContact.customer_name || "",
        customer_email: user?.email || demoContact.customer_email || "",
        customer_phone: user?.phone || demoContact.customer_phone || "",
      },
  );
  const [addresses, setAddresses] = useState<
    { method: string; address: string; is_default: boolean }[]
  >([]);
  const [promo, setPromo] = useState(saved?.promo ?? "");
  const [savedQuote, setQuote] = useState<PromoQuote | null>(
    saved?.quote ?? null,
  );
  const [batch, setBatch] = useState<CheckoutBatch | null>(
    saved?.batch ?? null,
  );
  const [quoting, setQuoting] = useState(false);
  useEffect(() => {
    if (!userId) return;
    const controller = new AbortController();
    api<typeof addresses>("/buyer/addresses", { signal: controller.signal })
      .then(setAddresses)
      .catch(() => {});
    return () => controller.abort();
  }, [userId]);
  const [method, setMethod] = useState<DeliveryMethod>(
    saved?.method ?? "pickup",
  );
  const [pending, setPending] = useState(false);
  const [autoPay, setAutoPay] = useState(false);
  const submitting = useRef(false);
  const completed = useRef(false);
  const [error, setError] = useState("");
  const [errors, setErrors] = useState<Record<string, string>>({});
  const selected = lines.filter((item) => item.selected);
  const selectedShops = [
    ...new Set(selected.map((line) => line.product?.shopId).filter(Boolean)),
  ]
    .sort()
    .join(",");
  useEffect(() => {
    selectedShops
      .split(",")
      .filter(Boolean)
      .forEach((id) => recordShopEvent(id, "checkout"));
  }, [selectedShops]);
  const invalid = selected.some(
    (item) => !item.product || item.quantity > item.product.stock,
  );
  const total = selected.reduce(
    (sum, item) => sum + (item.product?.price ?? 0) * item.quantity,
    0,
  );
  const selection = selected
    .map((line) => line.id + ":" + line.quantity + ":" + line.product?.price)
    .join(",");
  const quote = savedQuote?.selection === selection ? savedQuote : null;
  const checkoutBatch = batch?.selection === selection ? batch : null;
  const paymentOrder = checkoutBatch?.orders.find(
    (order) =>
      paymentsEnabled &&
      order.total_amount > 0 &&
      order.payment_status !== "paid",
  );
  useEffect(() => {
    if (!completed.current)
      onDraftChange?.({
        userId,
        contact,
        method,
        promo,
        quote: savedQuote,
        batch,
      });
  }, [onDraftChange, userId, contact, method, promo, savedQuote, batch]);
  function completeCheckout(result: CheckoutBatch) {
    completed.current = true;
    onDraftChange?.(null);
    clearCheckoutRequest(userId);
    const query = new URLSearchParams({
      orders: result.orders.map((order) => order.number).join(","),
      shop: profile.id || String(result.orders[0].shop_id),
    });
    router.replace("/catalog/checkout/success?" + query);
    removePurchased(result.lineIds);
  }
  function updatePayment(order: BuyerOrder) {
    if (!checkoutBatch) return;
    if (order.status === "cancelled") {
      setBatch(null);
      setAutoPay(false);
      clearCheckoutRequest(userId);
      setError("Заказ отменён. Проверьте оформление перед повторной оплатой.");
      refresh();
      return;
    }
    const next = {
      ...checkoutBatch,
      orders: checkoutBatch.orders.map((item) =>
        item.number === order.number ? order : item,
      ),
    };
    setBatch(next);
    if (
      next.orders.every(
        (item) => item.payment_status === "paid" || item.total_amount === 0,
      )
    )
      completeCheckout(next);
  }
  async function applyPromo() {
    if (!selected.length) return;
    setQuoting(true);
    setError("");
    setQuote(null);
    try {
      const shops = new Set(selected.map((line) => line.product?.shopId));
      if (shops.size !== 1)
        throw new Error("Промокод применяется к товарам одного магазина.");
      setQuote({
        ...(await api<{ code: string; discount_amount: number; total: number }>(
          "/promotions/quote",
          {
            method: "POST",
            body: JSON.stringify({
              shop_id: Number(selected[0].product?.shopId),
              code: promo,
              items: selected.map((line) => ({
                product_id: Number(line.id.split(":")[0]),
                variant_id: line.id.split(":")[1],
                quantity: line.quantity,
              })),
            }),
          },
        )),
        selection,
      });
    } catch (e) {
      setError(e instanceof Error ? e.message : "Промокод не применён.");
    } finally {
      setQuoting(false);
    }
  }
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (submitting.current) return;
    const form = event.currentTarget;
    const data = new FormData(form);
    const contact = Object.fromEntries(
      [
        "customer_name",
        "customer_email",
        "customer_phone",
        "delivery_address",
      ].map((key) => [key, String(data.get(key) ?? "").trim()]),
    );
    const issues: Record<string, string> = {};
    if (!contact.customer_name) issues.customer_name = "Обязательное поле.";
    if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(contact.customer_email))
      issues.customer_email = "Некорректный email.";
    if (
      !/^\+?[\d\s()-]{10,25}$/.test(contact.customer_phone) ||
      contact.customer_phone.replace(/\D/g, "").length < 10
    )
      issues.customer_phone = "Некорректный номер телефона.";
    if (!contact.delivery_address)
      issues.delivery_address = "Обязательное поле.";
    setErrors(issues);
    setError("");
    if (Object.keys(issues).length) {
      (
        form.elements.namedItem(Object.keys(issues)[0]) as HTMLInputElement
      )?.focus();
      return;
    }
    if (!selected.length || invalid || cartError) {
      setError(
        "В корзине есть недоступные товары или количество превышает остаток.",
      );
      return;
    }
    submitting.current = true;
    setPending(true);
    try {
      const payload = {
        ...contact,
        analytics_session: shopSession(),
        delivery_method: method,
        promo_code: quote?.code ?? "",
        items: selected.map((item) => ({
          product_id: Number(item.id.split(":")[0]),
          variant_id: item.id.split(":")[1],
          quantity: item.quantity,
        })),
      };
      const request_id = await checkoutRequestId(JSON.stringify(payload), userId);
      const result = await api<{ orders: BuyerOrder[] }>("/orders", {
        method: "POST",
        body: JSON.stringify({ ...payload, request_id }),
      });
      if (!result.orders.length) throw new Error("Не удалось создать заказ.");
      if (result.orders.some((order) => order.status === "cancelled")) {
        clearCheckoutRequest(userId);
        throw new Error("Заказ отменён. Попробуйте оформить его ещё раз.");
      }
      result.orders.forEach((order) => rememberOrder(order, userId));
      const created = {
        orders: result.orders,
        lineIds: selected.map((item) => item.id),
        selection,
      };
      setAutoPay(true);
      setBatch(created);
      if (
        !paymentsEnabled ||
        created.orders.every(
          (order) =>
            order.payment_status === "paid" || order.total_amount === 0,
        )
      )
        completeCheckout(created);
    } catch (error) {
      setError(
        error instanceof Error ? error.message : "Не удалось оформить заказ.",
      );
      refresh();
    } finally {
      submitting.current = false;
      setPending(false);
    }
  }
  return (
    <form className="shop-checkout-form" onSubmit={submit} noValidate>
      {paymentsEnabled && (
        <div className="shop-checkout-payment">
          <h3>Способ оплаты</h3>
          <p>Банковской картой</p>
        </div>
      )}
      <fieldset disabled={pending || Boolean(checkoutBatch)}>
        <legend>Доставка</legend>
        <div className="shop-delivery-options">
          {Object.entries(deliveryNames).map(([value, label]) => (
            <label className={method === value ? "is-active" : ""} key={value}>
              <input
                type="radio"
                name="delivery_method"
                value={value}
                checked={method === value}
                onChange={() => {
                  setMethod(value as DeliveryMethod);
                  const saved =
                    addresses.find(
                      (item) => item.method === value && item.is_default,
                    ) ?? addresses.find((item) => item.method === value);
                  setContact((current) => ({
                    ...current,
                    delivery_address:
                      saved?.address ??
                      (value === "collection" ? profile.address : "") ??
                      "",
                  }));
                }}
              />
              {label}
            </label>
          ))}
        </div>
        <label className="shop-form-field">
          <span>
            {method === "pickup"
              ? "Адрес пункта выдачи"
              : method === "collection"
                ? "Адрес самовывоза"
                : "Адрес доставки"}
          </span>
          <Input
            name="delivery_address"
            value={
              contact.delivery_address ??
              (
                addresses.find(
                  (item) => item.method === method && item.is_default,
                ) ?? addresses.find((item) => item.method === method)
              )?.address ??
              demoContact.delivery_address ??
              ""
            }
            onChange={(event) =>
              setContact({ ...contact, delivery_address: event.target.value })
            }
            autoComplete="street-address"
            maxLength={500}
            required
            aria-invalid={Boolean(errors.delivery_address)}
            aria-describedby={
              errors.delivery_address ? "delivery_address-error" : undefined
            }
          />
          {errors.delivery_address && (
            <span id="delivery_address-error" className="shop-field-error">
              {errors.delivery_address}
            </span>
          )}
        </label>
      </fieldset>
      <fieldset disabled={pending || Boolean(checkoutBatch)}>
        <legend>Получатель</legend>
        {[
          {
            name: "customer_name",
            label: "Имя и фамилия",
            type: "text",
            autoComplete: "name",
            max: 100,
          },
          {
            name: "customer_email",
            label: "Электронная почта",
            type: "email",
            autoComplete: "email",
            max: 254,
          },
          {
            name: "customer_phone",
            label: "Телефон",
            type: "tel",
            autoComplete: "tel",
            max: 25,
          },
        ].map((field) => (
          <label className="shop-form-field" key={field.name}>
            <span>{field.label}</span>
            <Input
              name={field.name}
              value={contact[field.name] ?? ""}
              onChange={(event) =>
                setContact({ ...contact, [field.name]: event.target.value })
              }
              type={field.type}
              autoComplete={field.autoComplete}
              maxLength={field.max}
              required
              aria-invalid={Boolean(errors[field.name])}
              aria-describedby={
                errors[field.name] ? field.name + "-error" : undefined
              }
            />
            {errors[field.name] && (
              <span className="shop-field-error" id={field.name + "-error"}>
                {errors[field.name]}
              </span>
            )}
          </label>
        ))}
      </fieldset>
      <div className="shop-promo-field">
        <label className="shop-form-field">
          Промокод
          <Input
            value={promo}
            disabled={pending || Boolean(checkoutBatch)}
            maxLength={32}
            onChange={(e) => {
              setPromo(e.target.value.toUpperCase());
              setQuote(null);
            }}
          />
        </label>
        <Button
          type="button"
          variant="outline"
          disabled={
            !promo.trim() || quoting || pending || Boolean(checkoutBatch)
          }
          onClick={applyPromo}
        >
          {quoting ? "Проверка..." : "Применить"}
        </Button>
      </div>
      <div className="shop-checkout-total">
        <h3>
          Корзина
          <span>
            {selected.reduce((sum, item) => sum + item.quantity, 0)} шт.
          </span>
        </h3>
        <p>
          Товары<strong>{formatPrice(total)}</strong>
        </p>
        {quote && (
          <p className="shop-paid">
            Скидка {quote.code}
            <strong>−{formatPrice(quote.discount_amount)}</strong>
          </p>
        )}
        <p className="shop-grand-total">
          Итого
          <strong>
            {formatPrice(
              checkoutBatch
                ? checkoutBatch.orders.reduce(
                    (sum, order) => sum + order.total_amount,
                    0,
                  )
                : (quote?.total ?? total),
            )}
          </strong>
        </p>
      </div>
      {error && (
        <p className="shop-field-error" role="alert">
          {error}
        </p>
      )}
      {paymentOrder ? (
        <OrderPayment
          key={paymentOrder.number}
          order={paymentOrder}
          onUpdated={updatePayment}
          autoStart={autoPay}
          navigateToOrder={false}
          label="Оплатить заказ"
          onWidgetOpenChange={onWidgetOpenChange}
        />
      ) : (
        <Button
          type="submit"
          disabled={
            pending ||
            !ready ||
            refreshing ||
            invalid ||
            !selected.length ||
            Boolean(cartError)
          }
        >
          {pending ? "Подготовка оплаты..." : "Оплатить заказ"}
        </Button>
      )}
    </form>
  );
}
