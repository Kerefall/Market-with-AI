"use client";

import { useState } from "react";
import { api } from "@/lib/api";
import { formatPrice } from "@/lib/market-store";
import type { PaymentStatus } from "@/lib/order-payment";
import { Button } from "@/components/ui/button";
import { FormDialog } from "./seller-ui";

export function CancelOrderDialog({
  order,
  open,
  onOpenChange,
  onCancelled,
}: {
  order: { id: string | number; amount: number; paymentStatus: PaymentStatus; status?: string };
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onCancelled: () => void;
}) {
  const [pending, setPending] = useState(false);
  const [error, setError] = useState("");
  const refund = order.amount > 0 && order.paymentStatus === "paid";
  const cancelled = order.status === "cancelled";
  return (
    <FormDialog
      open={open}
      onOpenChange={(value) => {
        if (!pending) {
          setError("");
          onOpenChange(value);
        }
      }}
      title={cancelled ? "Оформить возврат оплаты?" : refund ? "Отменить заказ и оформить возврат?" : "Отменить заказ?"}
      description={
        refund
          ? `${cancelled ? "Заказ уже отменён." : "Товары вернутся на склад."} Оформим возврат ${formatPrice(order.amount)} на карту покупателя. Статус возврата появится в заказе.`
          : "Товары из заказа вернутся на склад. Отмену нельзя отменить."
      }
    >
      {error && <p role="alert" className="text-destructive mt-3">{error}</p>}
      <div className="seller-form-actions">
        <Button
          disabled={pending}
          onClick={async () => {
            setPending(true);
            setError("");
            try {
              await api(`/seller/orders/${order.id}/status`, {
                method: "PATCH",
                body: JSON.stringify({ status: "cancelled" }),
              });
              onCancelled();
              onOpenChange(false);
            } catch (e) {
              setError(e instanceof Error ? e.message : "Не удалось отменить заказ.");
            } finally {
              setPending(false);
            }
          }}
        >
          {pending ? "Отмена..." : refund ? cancelled ? "Оформить возврат" : "Отменить и оформить возврат" : "Отменить заказ"}
        </Button>
        <Button variant="outline" disabled={pending} onClick={() => onOpenChange(false)}>
          {cancelled ? "Назад" : "Оставить заказ"}
        </Button>
      </div>
    </FormDialog>
  );
}
