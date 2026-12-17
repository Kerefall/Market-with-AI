"use client";

import Script from "next/script";
import { useRouter, useSearchParams } from "next/navigation";
import { useCallback, useEffect, useRef, useState } from "react";
import { Button } from "@/components/ui/button";
import { api } from "@/lib/api";
import { paymentsEnabled } from "@/lib/catalog-features";
import {
  clearPaymentReceipt,
  readPaymentReceipt,
  savePaymentReceipt,
  type PaymentReceipt,
  type WidgetResult,
} from "@/lib/cloudpayments";
import {
  storeLink,
  trackOrder,
  useShopping,
  type BuyerOrder,
} from "@/lib/shopping";

type PaymentConfig = {
  provider: "cloudpayments";
  enabled: boolean;
  demo?: boolean;
};
declare global {
  interface Window {
    cp?: {
      CloudPayments: new () => {
        oncomplete?: (result: WidgetResult) => void;
        start: (intent: Record<string, unknown>) => Promise<WidgetResult>;
      };
    };
  }
}
function isSuccess(result: WidgetResult) {
  return result.type === "payment" && result.status === "success";
}
function pause(signal: AbortSignal) {
  return new Promise<void>((resolve, reject) => {
    const abort = () => {
      clearTimeout(timer);
      reject(new DOMException("Aborted", "AbortError"));
    };
    const timer = setTimeout(() => {
      signal.removeEventListener("abort", abort);
      resolve();
    }, 1500);
    if (signal.aborted) abort();
    else signal.addEventListener("abort", abort, { once: true });
  });
}

export function OrderPayment({
  order,
  onUpdated,
  autoStart = false,
  label = "Оплатить",
  navigateToOrder = true,
  onWidgetOpenChange,
}: {
  order: BuyerOrder;
  onUpdated: (order: BuyerOrder) => void;
  autoStart?: boolean;
  label?: string;
  navigateToOrder?: boolean;
  onWidgetOpenChange?: (open: boolean) => void;
}) {
  const router = useRouter();
  const params = useSearchParams();
  const { refresh } = useShopping();
  const [config, setConfig] = useState<PaymentConfig | null>(null);
  const [widgetReady, setWidgetReady] = useState(false);
  const [pending, setPending] = useState(false);
  const [awaiting, setAwaiting] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [revision, setRevision] = useState(0);
  const active = useRef<AbortController | null>(null);
  const autoRequested = useRef(
    autoStart ||
      (navigateToOrder &&
        (params.get("pay") === "1" || params.get("created") === "1")),
  );
  const autoStarted = useRef(false);
  const resumed = useRef(false);
  const path = storeLink(
    "/catalog/orders/" + encodeURIComponent(order.number),
    String(order.shop_id),
  );
  const payable =
    paymentsEnabled &&
    order.total_amount > 0 &&
    ["unpaid", "failed"].includes(order.payment_status) &&
    order.status !== "cancelled";

  useEffect(() => {
    const controller = new AbortController();
    if (payable)
      api<PaymentConfig>("/payments/config", { signal: controller.signal })
        .then((settings) => {
          if (!controller.signal.aborted) {
            setConfig(settings);
            setError("");
          }
        })
        .catch((e) => {
          if (!controller.signal.aborted)
            setError(
              e instanceof Error ? e.message : "Не удалось загрузить оплату.",
            );
        });
    return () => controller.abort();
  }, [payable, order.number, revision]);
  useEffect(
    () => () => {
      active.current?.abort();
    },
    [],
  );
  useEffect(() => {
    if (navigateToOrder && (params.has("pay") || params.has("created")))
      router.replace(path, { scroll: false });
  }, [navigateToOrder, params, path, router]);

  const confirm = useCallback(
    async (receipt: PaymentReceipt, signal: AbortSignal) => {
      await api(
        "/orders/" +
          encodeURIComponent(order.number) +
          (config?.demo ? "/payment/demo-complete" : "/payment/verify"),
        {
          method: "POST",
          signal,
          body: JSON.stringify({
            email: order.customer_email,
            transaction_id: receipt.transaction_id,
          }),
        },
      );
      let current = await trackOrder(
        order.number,
        order.customer_email,
        signal,
      );
      for (
        let attempt = 0;
        attempt < 5 && current.payment_status !== "paid";
        attempt++
      ) {
        await pause(signal);
        await api(
          "/orders/" + encodeURIComponent(order.number) + "/payment/verify",
          {
            method: "POST",
            signal,
            body: JSON.stringify({
              email: order.customer_email,
              transaction_id: receipt.transaction_id,
            }),
          },
        );
        current = await trackOrder(order.number, order.customer_email, signal);
      }
      if (current.payment_status !== "paid")
        throw new Error(
          "Ожидаем подтверждение платежа. Можно проверить статус ещё раз.",
        );
      clearPaymentReceipt(order.number);
      return current;
    },
    [config?.demo, order.customer_email, order.number],
  );

  const check = useCallback(async () => {
    if (!config || active.current) return;
    const receipt = readPaymentReceipt(
      order.number,
      order.total_amount,
      config.demo ? "public_demo" : "cloudpayments",
    );
    if (!receipt) return;
    const controller = new AbortController();
    active.current = controller;
    setPending(true);
    setAwaiting(true);
    setError("");
    setNotice("");
    try {
      const current = await confirm(receipt, controller.signal);
      if (!controller.signal.aborted) {
        onUpdated(current);
        refresh();
        if (navigateToOrder) router.replace(path, { scroll: false });
      }
    } catch (e) {
      if (!controller.signal.aborted)
        setError(
          e instanceof Error ? e.message : "Не удалось проверить оплату.",
        );
    } finally {
      if (!controller.signal.aborted) setPending(false);
      if (active.current === controller) active.current = null;
    }
  }, [
    config,
    confirm,
    onUpdated,
    navigateToOrder,
    order.number,
    order.total_amount,
    path,
    refresh,
    router,
  ]);

  const pay = useCallback(async () => {
    if (
      !config ||
      (!config.enabled && !config.demo) ||
      !widgetReady ||
      !payable ||
      active.current
    )
      return;
    if (
      readPaymentReceipt(
        order.number,
        order.total_amount,
        config.demo ? "public_demo" : "cloudpayments",
      )
    ) {
      setAwaiting(true);
      await check();
      return;
    }
    const controller = new AbortController();
    active.current = controller;
    setPending(true);
    setError("");
    setNotice("");
    let success = false;
    let confirmation: Promise<BuyerOrder> | undefined;
    const finish = (result: WidgetResult) => {
      if (!isSuccess(result) || confirmation) return;
      const id = String(result.data?.transactionId ?? "");
      if (!/^[1-9]\d{0,18}$/.test(id)) return;
      success = true;
      const receipt: PaymentReceipt = {
        transaction_id: id,
        amount: order.total_amount,
        mode: config.demo ? "public_demo" : "cloudpayments",
      };
      // Незавершённое подтверждение можно восстановить после обновления страницы.
      savePaymentReceipt(order.number, receipt);
      setAwaiting(true);
      confirmation = confirm(receipt, controller.signal);
      void confirmation.catch(() => {});
    };
    try {
      if (!window.cp) throw new Error("Платёжная форма недоступна.");
      const intent = await api<Record<string, unknown>>(
        "/orders/" +
          encodeURIComponent(order.number) +
          "/payment-intent?email=" +
          encodeURIComponent(order.customer_email),
        { signal: controller.signal },
      );
      delete intent.autoClose;
      intent.skin = "classic";
      intent.appearance = {
        colors: {
          primaryButtonColor: "#b71419",
          primaryHoverButtonColor: "#a31217",
          primaryButtonTextColor: "#ffffff",
          primaryButtonHoverTextColor: "#ffffff",
        },
      };
      const widget = new window.cp.CloudPayments();
      // Подтверждение сохраняется сразу после успеха, а окно закрывает сам покупатель.
      widget.oncomplete = finish;
      onWidgetOpenChange?.(true);
      let result: WidgetResult;
      try {
        result = await widget.start(intent);
      } finally {
        onWidgetOpenChange?.(false);
      }
      if (controller.signal.aborted) return;
      finish(result);
      if (confirmation) {
        const current = await confirmation;
        if (!controller.signal.aborted) {
          onUpdated(current);
          refresh();
          if (navigateToOrder) router.replace(path, { scroll: false });
        }
      } else if (result.type === "cancel" || result.status === "cancel") {
        setNotice("Оплата отменена. Заказ сохранён.");
      } else if (isSuccess(result)) {
        setAwaiting(true);
        throw new Error(
          "Не удалось получить подтверждение платежа. Обновите заказ.",
        );
      } else setError("Оплата не прошла. Можно повторить попытку.");
    } catch (e) {
      if (!controller.signal.aborted) {
        try {
          const current = await trackOrder(
            order.number,
            order.customer_email,
            controller.signal,
          );
          if (current.payment_status === "paid") {
            clearPaymentReceipt(order.number);
            onUpdated(current);
            refresh();
            return;
          }
          if (current.status === "cancelled") onUpdated(current);
        } catch {}
        setError(e instanceof Error ? e.message : "Не удалось открыть оплату.");
      }
    } finally {
      if (!controller.signal.aborted) {
        setPending(false);
        if (!success) setAwaiting(false);
      }
      if (active.current === controller) active.current = null;
    }
  }, [
    check,
    config,
    confirm,
    onUpdated,
    navigateToOrder,
    order.customer_email,
    order.number,
    order.total_amount,
    path,
    payable,
    refresh,
    router,
    widgetReady,
    onWidgetOpenChange,
  ]);

  useEffect(() => {
    if (!payable || !config || (!config.enabled && !config.demo)) return;
    const receipt = readPaymentReceipt(
      order.number,
      order.total_amount,
      config.demo ? "public_demo" : "cloudpayments",
    );
    if (receipt && !resumed.current) {
      resumed.current = true;
      autoStarted.current = true;
      void check();
      return;
    }
    if (autoRequested.current && !autoStarted.current && widgetReady) {
      autoStarted.current = true;
      void pay();
    }
  }, [
    check,
    config,
    order.number,
    order.total_amount,
    pay,
    payable,
    widgetReady,
  ]);

  if (!payable) return null;
  const enabled = Boolean(config?.enabled || config?.demo);
  return (
    <>
      {enabled && (
        <Button
          type="button"
          disabled={pending || !widgetReady}
          onClick={awaiting ? check : pay}
        >
          {pending
            ? "Проверка оплаты..."
            : awaiting
              ? "Проверить оплату"
              : !widgetReady
                ? "Загрузка оплаты..."
                : label}
        </Button>
      )}
      {!config && (
        <Button
          type="button"
          variant="outline"
          disabled={!error}
          onClick={() => setRevision((v) => v + 1)}
        >
          {error ? "Повторить" : "Загрузка оплаты..."}
        </Button>
      )}
      {config && !enabled && (
        <p role="status">Онлайн-оплата временно недоступна.</p>
      )}
      {notice && <p role="status">{notice}</p>}
      {error && (
        <p role="alert" className="shop-field-error">
          {error}
        </p>
      )}
      {enabled && (
        <Script
          id="cloudpayments-widget"
          src="https://widget.cloudpayments.ru/bundles/cloudpayments.js"
          onReady={() => {
            setWidgetReady(Boolean(window.cp));
            if (!window.cp) setError("Платёжная форма недоступна.");
          }}
          onError={() =>
            setError("Не удалось загрузить платёжную форму. Обновите страницу.")
          }
        />
      )}
    </>
  );
}
