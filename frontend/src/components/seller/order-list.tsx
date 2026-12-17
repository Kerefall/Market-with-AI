"use client";
import { DatePicker } from "@/components/ui/date-picker";
import { SelectField } from "@/components/ui/select";

import { useState } from "react";
import Link from "next/link";
import { DropdownMenu } from "radix-ui";
import { Button } from "@/components/ui/button";
import { deliveryNames } from "@/lib/shopping";
import { canFulfill, orderPaymentLabel } from "@/lib/order-payment";
import { CancelOrderDialog } from "./cancel-order-dialog";
import { changeOrderStatus, formatPrice, useMarket } from "@/lib/market-store";
import {
  formatDate,
  orderStatuses,
  type SellerOrder,
} from "@/lib/seller-types";
import { Badge, PageHeader, Panel, RowMenu, SearchInput } from "./seller-ui";

const nextStatuses: Record<SellerOrder["status"], SellerOrder["status"][]> = {
  new: ["assembling", "cancelled"],
  assembling: ["shipped", "cancelled"],
  shipped: ["delivered"],
  delivered: [],
  cancelled: [],
};

export function OrderList() {
  const { orders, refresh } = useMarket();
  const [cancelling, setCancelling] = useState<SellerOrder>();
  const [pendingId, setPendingId] = useState<string>();
  const [search, setSearch] = useState("");
  const [from, setFrom] = useState("");
  const [to, setTo] = useState("");
  const [status, setStatus] = useState("");
  const [error, setError] = useState("");
  const query = search.toLocaleLowerCase("ru-RU").trim();
  const invalidDates = Boolean(from && to && from > to);
  const visible = orders.filter(
    (order) =>
      (order.id + " " + (order.number ?? "") + " " + order.customer)
        .toLocaleLowerCase("ru-RU")
        .includes(query) &&
      (!from || order.date >= from) &&
      (!to || order.date <= to) &&
      (!status || order.status === status),
  );

  return (
    <>
      <PageHeader
        eyebrow="Обработка заказов"
        title="Заказы"
        description="Фильтруйте заказы и обновляйте статус по мере обработки."
      />
      <Panel
        tools={
          <div className="seller-toolbar">
            <SearchInput
              value={search}
              onChange={(event) => setSearch(event.target.value)}
              aria-label="Поиск заказов"
            />
            <div className="flex items-center gap-3">
              <DatePicker
                type="date"
                className="w-40"
                aria-label="Заказы с даты"
                value={from}
                onChange={(event) => setFrom(event.target.value)}
              />
              <span className="seller-muted">−</span>
              <DatePicker
                type="date"
                className="w-40"
                aria-label="Заказы по дату"
                value={to}
                onChange={(event) => setTo(event.target.value)}
              />
            </div>
            <SelectField
              className="seller-select"
              aria-label="Статус заказа"
              value={status}
              onChange={(event) => setStatus(event.target.value)}
            >
              <option value="">Все</option>
              {Object.entries(orderStatuses).map(([value, title]) => (
                <option key={value} value={value}>
                  {title}
                </option>
              ))}
            </SelectField>
          </div>
        }
      >
        <div className="seller-table-scroll">
          <table className="seller-table">
            <thead>
              <tr>
                {[
                  "№ заказа",
                  "Покупатель",
                  "Дата заказа",
                  "Сумма, ₽",
                  "Оплата",
                  "Отправить до",
                  "Доставка",
                  "Статус",
                  "",
                ].map((label) => (
                  <th key={label} scope="col">
                    {label || <span className="sr-only">Действия</span>}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {visible.map((order) => (
                <tr key={order.id}>
                  <td>
                    <Link
                      className="seller-order-link"
                      href={"/seller/orders/" + order.id}
                    >
                      {order.number || "#" + order.id}
                    </Link>
                  </td>
                  <td>{order.customer}</td>
                  <td>{formatDate(order.date)}</td>
                  <td>{formatPrice(order.amount).replace("₽", "").trim()}</td>
                  <td>
                    <Badge tone={order.paid ? "green" : "orange"}>
                      {orderPaymentLabel(order.paymentStatus, order.amount, order.status)}
                    </Badge>
                  </td>
                  <td>{formatDate(order.shipBy)}</td>
                  <td>
                    {order.deliveryMethod
                      ? deliveryNames[order.deliveryMethod]
                      : formatDate(order.delivery)}
                  </td>
                  <td>
                    <Badge
                      tone={
                        order.status === "new" || order.status === "assembling"
                          ? "orange"
                          : order.status === "shipped"
                            ? "green"
                            : "gray"
                      }
                    >
                      {orderStatuses[order.status]}
                    </Badge>
                  </td>
                  <td>
                    <RowMenu label={"Действия с заказом #" + order.id}>
                      <DropdownMenu.Item asChild className="seller-menu-item">
                        <Link href={"/seller/orders/" + order.id}>
                          Открыть заказ
                        </Link>
                      </DropdownMenu.Item>
                      {order.status === "cancelled" && order.paymentStatus === "paid" && order.amount > 0 && (
                        <DropdownMenu.Item className="seller-menu-item" onSelect={() => setCancelling(order)}>Оформить возврат</DropdownMenu.Item>
                      )}
                      {nextStatuses[order.status].map((next) => (
                        <DropdownMenu.Item
                          key={next}
                          className="seller-menu-item"
                          disabled={pendingId === order.id || (next !== "cancelled" && !canFulfill(order.paymentStatus, order.amount))}
                          onSelect={async () => {
                            if (next === "cancelled") { setCancelling(order); return; }
                            setPendingId(order.id);
                            try {
                              await changeOrderStatus(order.id, next);
                              setError("");
                            } catch (error) {
                              setError(
                                error instanceof Error
                                  ? error.message
                                  : "Не удалось изменить статус заказа.",
                              );
                            } finally { setPendingId(undefined); }
                          }}
                        >
                          {orderStatuses[next]}
                        </DropdownMenu.Item>
                      ))}
                    </RowMenu>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
          {!visible.length && (
            <p className="seller-empty" role="status">
              Заказы не найдены.
            </p>
          )}
        </div>
      </Panel>
      {cancelling && (
        <CancelOrderDialog
          key={cancelling.id}
          order={cancelling}
          open
          onOpenChange={(open) => { if (!open) setCancelling(undefined); }}
          onCancelled={refresh}
        />
      )}
      {(invalidDates || error) && (
        <p className="mt-3 text-destructive" role="alert">
          {invalidDates
            ? "Дата начала должна быть раньше даты окончания."
            : error}
        </p>
      )}
      {(search || from || to || status) && (
        <Button
          variant="link"
          className="mt-2"
          onClick={() => {
            setSearch("");
            setFrom("");
            setTo("");
            setStatus("");
          }}
        >
          Сбросить фильтры
        </Button>
      )}
    </>
  );
}
