"use client";
import { SelectField } from "@/components/ui/select";

import { useState, type FormEvent } from "react";
import { DropdownMenu } from "radix-ui";
import { Minus, Plus } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { useStockForecast } from "@/lib/use-stock-forecast";
import { adjustStock, productSku, useMarket } from "@/lib/market-store";
import { formatDate } from "@/lib/seller-types";
import {
  FormDialog,
  PageHeader,
  Panel,
  ProductThumbnail,
  RowMenu,
  SearchInput,
} from "./seller-ui";

const movementLabels = {
  receipt: "Приход",
  writeoff: "Списание",
  sale: "Продажа",
  reserve: "Резерв",
  return: "Возврат",
  adjustment: "Корректировка",
};

// Прогноз по продажам за последние 30 дней.
function DaysLeft({ stock, days }: { stock: number; days?: number | null }) {
  if (!stock || days == null) return <span className="seller-muted">−</span>;
  if (days > 365) return "больше года";
  return (
    <span className={days <= 14 ? "font-medium text-destructive" : undefined}>
      {days < 1 ? "меньше дня" : "≈ " + days + " дн."}
    </span>
  );
}

export function Inventory() {
  const { products, movements } = useMarket();
  const forecast = useStockForecast();
  const [search, setSearch] = useState("");
  const [stockFilter, setStockFilter] = useState("");
  const [movementFilter, setMovementFilter] = useState("");
  const [showAll, setShowAll] = useState(false);
  const [operation, setOperation] = useState<{
    kind: "receipt" | "writeoff";
    productId?: string;
  }>();
  const [error, setError] = useState("");
  const [saving, setSaving] = useState(false);
  const [message, setMessage] = useState("");
  const query = search.trim().toLocaleLowerCase("ru-RU");
  const visible = products.filter(
    (product) =>
      (product.name + " " + productSku(product))
        .toLocaleLowerCase("ru-RU")
        .includes(query) &&
      (!stockFilter ||
        (stockFilter === "low"
          ? product.stock > 0 && product.stock <= 5
          : product.stock === 0)),
  );
  const matchingMovements = movements.filter(
    (movement) => !movementFilter || movement.kind === movementFilter,
  );
  const shownMovements = showAll
    ? matchingMovements
    : matchingMovements.slice(0, 5);

  function open(kind: "receipt" | "writeoff", productId?: string) {
    setError("");
    setMessage("");
    setOperation({ kind, productId: productId ?? products[0]?.id });
  }

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!operation) return;
    const data = new FormData(event.currentTarget);
    setSaving(true);
    try {
      await adjustStock(
        String(data.get("product")),
        Number(data.get("quantity")),
        operation.kind,
        String(data.get("note") ?? "").trim(),
        String(data.get("variant") ?? "") || undefined,
      );
      setMessage(
        operation.kind === "receipt" ? "Приход оформлен." : "Товар списан.",
      );
      setOperation(undefined);
    } catch (error) {
      setError(
        error instanceof Error
          ? error.message
          : "Не удалось сохранить операцию.",
      );
    } finally {
      setSaving(false);
    }
  }

  return (
    <>
      <PageHeader
        eyebrow="Управление запасами"
        title="Склад"
        description="Контролируйте наличие товаров и своевременно пополняйте остатки."
      >
        <Button
          variant="outline"
          onClick={() => open("writeoff")}
          disabled={!products.length}
        >
          <Minus size={16} />
          Списать товар
        </Button>
        <Button onClick={() => open("receipt")} disabled={!products.length}>
          <Plus size={16} />
          Оформить приход
        </Button>
      </PageHeader>
      <div className="seller-stock-layout">
        <Panel
          title="Наличие товаров"
          tools={
            <div className="flex flex-wrap gap-4">
              <SearchInput
                value={search}
                onChange={(event) => setSearch(event.target.value)}
                aria-label="Поиск по складу"
                className="w-40"
              />
              <SelectField
                className="seller-select"
                aria-label="Наличие товара"
                value={stockFilter}
                onChange={(event) => setStockFilter(event.target.value)}
              >
                <option value="">Все</option>
                <option value="low">Заканчивается</option>
                <option value="empty">Нет в наличии</option>
              </SelectField>
            </div>
          }
        >
          <div className="seller-table-scroll">
            <table className="seller-table">
              <thead>
                <tr>
                  <th scope="col">Товар</th>
                  <th scope="col">Артикул</th>
                  <th scope="col">Остаток, шт.</th>
                  <th scope="col">Хватит на</th>
                  <th scope="col">
                    <span className="sr-only">Действия</span>
                  </th>
                </tr>
              </thead>
              <tbody>
                {visible.map((product) => (
                  <tr key={product.id}>
                    <td>
                      <span className="seller-product-cell">
                        <ProductThumbnail photo={product.photo} name="" />
                        {product.name}
                      </span>
                    </td>
                    <td>{productSku(product)}</td>
                    <td>{product.stock}</td>
                    <td>
                      <DaysLeft
                        stock={product.stock}
                        days={forecast.get(product.id)}
                      />
                    </td>
                    <td>
                      <RowMenu label={"Остатки товара «" + product.name + "»"}>
                        <DropdownMenu.Item
                          className="seller-menu-item"
                          onSelect={() => open("receipt", product.id)}
                        >
                          Оформить приход
                        </DropdownMenu.Item>
                        <DropdownMenu.Item
                          className="seller-menu-item"
                          onSelect={() => open("writeoff", product.id)}
                        >
                          Списать товар
                        </DropdownMenu.Item>
                      </RowMenu>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
            {!visible.length && (
              <p className="seller-empty" role="status">
                Товары не найдены.
              </p>
            )}
          </div>
        </Panel>
        <Panel
          title="История движений"
          tools={
            <SelectField
              className="seller-select"
              aria-label="Тип движения"
              value={movementFilter}
              onChange={(event) => setMovementFilter(event.target.value)}
            >
              <option value="">Все</option>
              {Object.entries(movementLabels).map(([value, label]) => (
                <option key={value} value={value}>
                  {label}
                </option>
              ))}
            </SelectField>
          }
        >
          <div>
            {shownMovements.map((movement) => (
              <div className="seller-movement" key={movement.id}>
                <span
                  className={
                    "seller-movement-icon " +
                    (movement.delta > 0 ? "seller-movement-positive" : "")
                  }
                >
                  {movement.delta > 0 ? (
                    <Plus size={16} />
                  ) : (
                    <Minus size={16} />
                  )}
                </span>
                <div className="min-w-0 flex-1">
                  <p>
                    {movementLabels[movement.kind]} · {movement.product}
                  </p>
                  <p className="seller-muted mt-1 text-xs">
                    {formatDate(movement.date)} · {movement.note}
                  </p>
                </div>
                <span
                  className={
                    "whitespace-nowrap font-medium " +
                    (movement.delta > 0
                      ? "text-emerald-700"
                      : "text-orange-600")
                  }
                >
                  {movement.delta > 0 ? "+" : ""}
                  {movement.delta} шт.
                </span>
              </div>
            ))}
          </div>
          {!matchingMovements.length && (
            <p role="status" className="seller-empty">
              Операций не найдено.
            </p>
          )}
          {matchingMovements.length > 5 && (
            <div className="flex justify-center border-t p-4">
              <Button variant="outline" onClick={() => setShowAll(!showAll)}>
                {showAll ? "Свернуть" : "Показать все"}
              </Button>
            </div>
          )}
        </Panel>
      </div>
      {message && (
        <p className="mt-3 text-primary" role="status">
          {message}
        </p>
      )}
      <FormDialog
        open={Boolean(operation)}
        onOpenChange={(value) => {
          if (!value) setOperation(undefined);
        }}
        title={
          operation?.kind === "receipt" ? "Оформить приход" : "Списать товар"
        }
        description="Выберите товар и укажите количество."
      >
        <form onSubmit={submit}>
          <label className="seller-field">
            Товар
            <SelectField
              name="product"
              className="seller-select"
              required
              value={operation?.productId ?? ""}
              onChange={(event) =>
                setOperation((current) =>
                  current
                    ? { ...current, productId: event.target.value }
                    : current,
                )
              }
            >
              {products.map((product) => (
                <option key={product.id} value={product.id}>
                  {product.name}
                </option>
              ))}
            </SelectField>
          </label>
          {Boolean(
            products.find((p) => p.id === operation?.productId)?.variantRows
              ?.length,
          ) && (
            <label className="seller-field">
              Вариант
              <SelectField
                key={operation?.productId}
                name="variant"
                required
                className="seller-select"
              >
                {products
                  .find((p) => p.id === operation?.productId)
                  ?.variantRows?.map((v) => (
                    <option key={v.id} value={v.id}>
                      {[v.color, v.size, v.sku].filter(Boolean).join(" · ")} (
                      {v.stock} шт.)
                    </option>
                  ))}
              </SelectField>
            </label>
          )}
          <label className="seller-field">
            Количество, шт.
            <Input
              name="quantity"
              type="number"
              min={1}
              max={1000000}
              step={1}
              required
              defaultValue={1}
            />
          </label>
          <label className="seller-field">
            Комментарий
            <Input
              name="note"
              maxLength={200}
              placeholder={
                operation?.kind === "receipt"
                  ? "Поставка от поставщика"
                  : "Причина списания"
              }
            />
          </label>
          {error && (
            <p role="alert" className="text-destructive">
              {error}
            </p>
          )}
          <div className="seller-form-actions">
            <Button
              variant="outline"
              type="button"
              onClick={() => setOperation(undefined)}
            >
              Отмена
            </Button>
            <Button type="submit" disabled={saving}>
              {operation?.kind === "receipt"
                ? "Оформить приход"
                : "Списать товар"}
            </Button>
          </div>
        </form>
      </FormDialog>
    </>
  );
}
