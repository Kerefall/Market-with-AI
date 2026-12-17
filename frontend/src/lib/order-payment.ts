export type PaymentStatus =
  | "unpaid"
  | "paid"
  | "failed"
  | "refund_pending"
  | "refunded"
  | "refund_failed";

export const paymentLabels: Record<PaymentStatus, string> = {
  unpaid: "Не оплачен",
  paid: "Оплачен",
  failed: "Оплата не прошла",
  refund_pending: "Возврат оформляется",
  refunded: "Возврат оформлен",
  refund_failed: "Возврат требует проверки",
};

export function canFulfill(paymentStatus: PaymentStatus, amount: number) {
  return amount === 0 || paymentStatus === "paid";
}

export function refundDescription(status: PaymentStatus) {
  if (status === "refund_pending")
    return "Оформляем возврат на карту, с которой оплачен заказ. Статус обновится автоматически.";
  if (status === "refunded")
    return "Возврат оформлен. Срок зачисления зависит от банка.";
  if (status === "refund_failed")
    return "Возврат пока не подтверждён. Свяжитесь с магазином для уточнения.";
  return "";
}

export function orderPaymentLabel(status: PaymentStatus, amount: number, orderStatus: string) {
  if (amount === 0) return "Оплата не требуется";
  if (status === "paid" && orderStatus === "cancelled") return "Возврат не подтверждён";
  return paymentLabels[status];
}
