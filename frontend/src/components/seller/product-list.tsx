"use client";
import { SelectField } from "@/components/ui/select";

import Link from "next/link";
import { useState } from "react";
import { DropdownMenu } from "radix-ui";
import { Plus, Pencil, Eye, EyeOff, Trash2 } from "lucide-react";
import { productFormsEnabled } from "@/lib/seller-features";
import { Button } from "@/components/ui/button";
import {
  deleteProduct,
  formatPrice,
  productSku,
  toggleProductVisibility,
  useMarket,
  type Product,
} from "@/lib/market-store";
import { ProductImport } from "./product-import";
import {
  Badge,
  FormDialog,
  PageHeader,
  Panel,
  ProductThumbnail,
  RowMenu,
  SearchInput,
} from "./seller-ui";

const statuses = {
  published: "Опубликован",
  pending: "На модерации",
  draft: "Черновик",
  rejected: "Отклонён",
};

export function ProductList() {
  const { products, hasShop } = useMarket();
  const [search, setSearch] = useState("");
  const [status, setStatus] = useState("");
  const [removing, setRemoving] = useState<Product>();
  const [error, setError] = useState("");
  const query = search.trim().toLocaleLowerCase("ru-RU");
  const visible = products.filter(
    (product) =>
      (product.name + " " + productSku(product))
        .toLocaleLowerCase("ru-RU")
        .includes(query) &&
      (!status || product.status === status),
  );

  async function change(product: Product) {
    try {
      await toggleProductVisibility(product);
      setError("");
    } catch (error) {
      setError(
        error instanceof Error
          ? error.message
          : "Не удалось сохранить изменения.",
      );
    }
  }

  return (
    <>
      <PageHeader
        eyebrow="Управление ассортиментом"
        title="Товары"
        description={
          productFormsEnabled
            ? "Создавайте карточки, обновляйте остатки и управляйте публикацией."
            : "Список товаров магазина."
        }
      >
        {productFormsEnabled && hasShop && (
          <div className="flex flex-wrap gap-2">
            <ProductImport />
            <Button asChild>
              <Link href="/seller/products/new">
                <Plus size={16} />
                Добавить товар
              </Link>
            </Button>
          </div>
        )}
      </PageHeader>
      <Panel
        title="Товары"
        tools={
          <div className="seller-toolbar">
            <SearchInput
              value={search}
              onChange={(event) => setSearch(event.target.value)}
              aria-label="Поиск товаров"
            />
            <SelectField
              className="seller-select"
              value={status}
              onChange={(event) => setStatus(event.target.value)}
              aria-label="Статус товара"
            >
              <option value="">Все</option>
              {Object.entries(statuses).map(([value, label]) => (
                <option value={value} key={value}>
                  {label}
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
                  "Товар",
                  "Артикул",
                  "Категория",
                  "Цена, ₽",
                  "Остаток, шт.",
                  "Статус",
                  "",
                ].map((title) => (
                  <th key={title} scope="col">
                    {title || <span className="sr-only">Действия</span>}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {visible.map((product) => (
                <tr key={product.id}>
                  <td>
                    {productFormsEnabled ? (
                      <Link
                        href={"/seller/products/" + product.id + "/edit"}
                        className="seller-product-cell hover:text-primary"
                      >
                        <ProductThumbnail photo={product.photo} name="" />
                        {product.name}
                      </Link>
                    ) : (
                      <span className="seller-product-cell">
                        <ProductThumbnail photo={product.photo} name="" />
                        {product.name}
                      </span>
                    )}
                  </td>
                  <td>{productSku(product)}</td>
                  <td>{product.category}</td>
                  <td>{formatPrice(product.price).replace("₽", "").trim()}</td>
                  <td>{product.stock}</td>
                  <td>
                    <Badge
                      tone={
                        product.status === "published"
                          ? "green"
                          : product.status === "pending"
                            ? "orange"
                            : "gray"
                      }
                    >
                      {product.status === "published" && product.isHidden
                        ? "Скрыт"
                        : statuses[product.status]}
                    </Badge>
                    {product.status === "rejected" &&
                      product.rejectionReason && (
                        <p className="mt-1 max-w-56 whitespace-normal break-words text-xs text-muted-foreground">
                          Причина: {product.rejectionReason}
                        </p>
                      )}
                  </td>
                  <td>
                    <RowMenu
                      label={"Действия с товаром «" + product.name + "»"}
                    >
                      {productFormsEnabled && (
                        <DropdownMenu.Item asChild>
                          <Link
                            className="seller-menu-item"
                            href={"/seller/products/" + product.id + "/edit"}
                          >
                            <Pencil size={14} />
                            Редактировать
                          </Link>
                        </DropdownMenu.Item>
                      )}
                      <DropdownMenu.Item
                        className="seller-menu-item"
                        disabled={product.status === "pending"}
                        onSelect={() => {
                          void change(product);
                        }}
                      >
                        {product.status === "published" ? (
                          <EyeOff size={14} />
                        ) : (
                          <Eye size={14} />
                        )}
                        {product.status === "published"
                          ? product.isHidden
                            ? "Показать на витрине"
                            : "Скрыть с витрины"
                          : product.status === "pending"
                            ? "Ожидает модерации"
                            : "Отправить на модерацию"}
                      </DropdownMenu.Item>
                      <DropdownMenu.Item
                        className="seller-menu-item text-red-600"
                        onSelect={() => setRemoving(product)}
                      >
                        <Trash2 size={14} />
                        Удалить
                      </DropdownMenu.Item>
                    </RowMenu>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
          {!visible.length && (
            <p role="status" className="seller-empty">
              Товары не найдены.
            </p>
          )}
        </div>
      </Panel>
      {error && (
        <p role="alert" className="mt-3 text-destructive">
          {error}
        </p>
      )}
      <FormDialog
        open={Boolean(removing)}
        onOpenChange={(open) => {
          if (!open) setRemoving(undefined);
        }}
        title="Удалить товар?"
        description={removing?.name ?? ""}
      >
        <div className="seller-form-actions">
          <Button variant="outline" onClick={() => setRemoving(undefined)}>
            Отмена
          </Button>
          <Button
            variant="destructive"
            onClick={async () => {
              if (!removing) return;
              try {
                await deleteProduct(removing.id);
                setRemoving(undefined);
                setError("");
              } catch (error) {
                setError(
                  error instanceof Error
                    ? error.message
                    : "Не удалось удалить товар.",
                );
              }
            }}
          >
            Удалить
          </Button>
        </div>
      </FormDialog>
    </>
  );
}
