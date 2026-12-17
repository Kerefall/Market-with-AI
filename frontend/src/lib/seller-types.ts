import type { PaymentStatus } from "./order-payment";

export type SellerOrder = {
  id: string;
  number?: string;
  customer: string;
  date: string;
  amount: number;
  paid: boolean;
  paymentStatus: PaymentStatus;
  shipBy: string;
  delivery: string;
  deliveryMethod?: "courier" | "pickup" | "collection";
  status: "new" | "assembling" | "shipped" | "delivered" | "cancelled";
};

export type StockMovement = {
  id: string;
  product: string;
  delta: number;
  kind: "reserve" | "receipt" | "sale" | "writeoff" | "return" | "adjustment";
  date: string;
  note: string;
};

export const orderStatuses = {
  new: "Новый",
  assembling: "Собирается",
  shipped: "Отправлен",
  delivered: "Доставлен",
  cancelled: "Отменён",
};

export function formatDate(value: string) {
  if (!value) return "−";
  return new Intl.DateTimeFormat("ru-RU", {
    timeZone: "Asia/Yekaterinburg",
  }).format(new Date(value.length === 10 ? value + "T12:00:00+05:00" : value));
}
