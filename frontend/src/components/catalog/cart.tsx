"use client";

import Link from "next/link";
import { Dialog } from "radix-ui";
import { ArrowRight, Heart, Share2, Trash2, X } from "lucide-react";
import { useRouter, useSearchParams } from "next/navigation";
import { useCallback, useEffect, useRef, useState } from "react";
import { Button } from "@/components/ui/button";
import { useFavorites } from "@/lib/favorites";
import { formatPrice, useMarket } from "@/lib/market-store";
import { storeLink, useShopping } from "@/lib/shopping";
import { ProductPhoto } from "./product-photo";
import { CheckoutForm, type CheckoutDraft } from "./checkout-form";
import { EmptyState, Quantity } from "./storefront-ui";

export function Cart() {
  const { lines, ready, refreshing, error, quantity, select, remove, refresh } =
    useShopping();
  const { profile } = useMarket();
  const { ids: favoriteIds, toggle } = useFavorites();
  const [notice, setNotice] = useState("");
  const params = useSearchParams();
  const router = useRouter();
  const [opened, setOpened] = useState(false);
  const [draft, setDraft] = useState<CheckoutDraft | null>(null);
  const panel = useRef<HTMLDivElement>(null);
  const widgetOpen = useRef(false);
  const [paymentOpen, setPaymentOpen] = useState(false);
  const changeWidgetOpen = useCallback((value: boolean) => {
    widgetOpen.current = value;
    setPaymentOpen(value);
  }, []);
  const open = opened || params.get("checkout") === "1";
  const checkoutOpen = open && lines.length > 0;
  useEffect(() => {
    if (!checkoutOpen) return;
    const previous = document.body.style.overflow;
    document.body.style.overflow = "hidden";
    return () => {
      document.body.style.overflow = previous;
    };
  }, [checkoutOpen]);
  const selected = lines.filter((item) => item.selected);
  const total = selected.reduce(
    (sum, item) => sum + (item.product?.price ?? 0) * item.quantity,
    0,
  );
  const invalid = selected.some(
    (item) => !item.product || item.quantity > item.product.stock,
  );
  function changeOpen(value: boolean) {
    if (!value && widgetOpen.current) return;
    setOpened(value);
    if (!value && params.has("checkout")) {
      const next = new URLSearchParams(params.toString());
      next.delete("checkout");
      router.replace("/catalog/cart?" + next, { scroll: false });
    }
  }
  if (!ready)
    return (
      <p role="status" className="shop-loading">
        Загрузка корзины...
      </p>
    );
  return (
    <>
      <h1 className="shop-page-title">Корзина</h1>
      {notice && <p role="status">{notice}</p>}
      {!lines.length ? (
        <EmptyState title="Корзина пока пуста">
          <Button asChild>
            <Link href={storeLink("/catalog", profile.id)}>
              Перейти в каталог
            </Link>
          </Button>
        </EmptyState>
      ) : (
        <div className="shop-cart-layout">
          <div className="shop-cart-items">
            {lines.map((line) => (
              <article
                className={
                  "shop-cart-item" + (line.selected ? " is-selected" : "")
                }
                key={line.id}
              >
                <label className="shop-cart-select">
                  <input
                    type="checkbox"
                    checked={line.selected}
                    onChange={(event) => select(line.id, event.target.checked)}
                    aria-label={
                      "Выбрать: " + (line.product?.name ?? "товар №" + line.id)
                    }
                  />
                </label>
                <Link
                  href={"/catalog/" + line.id.split(":")[0]}
                  className="shop-cart-photo"
                >
                  <ProductPhoto photo={line.product?.photo ?? ""} name="" />
                </Link>
                <div className="shop-cart-item-content">
                  <Link
                    href={"/catalog/" + line.id.split(":")[0]}
                    className="shop-cart-name"
                  >
                    {line.product?.name ??
                      (refreshing ? "Загрузка товара..." : "Товар недоступен")}
                  </Link>
                  <p className="shop-muted">
                    {line.product?.category}
                    {line.product?.variantRows?.length
                      ? " · " + line.product.variants
                      : ""}
                  </p>
                  <div className="shop-cart-item-actions">
                    {line.product && (
                      <Quantity
                        value={line.quantity}
                        max={line.product.stock}
                        onChange={(value) => quantity(line.id, value)}
                        label={"Количество: " + line.product.name}
                      />
                    )}
                    <button
                      type="button"
                      onClick={() => {
                        lines.forEach((item) =>
                          select(item.id, item.id === line.id),
                        );
                        changeOpen(true);
                      }}
                      disabled={!line.product || !line.product.stock}
                      className="shop-cart-extra"
                    >
                      Купить сейчас
                    </button>
                    <button
                      type="button"
                      onClick={() => void toggle(line.id.split(":")[0])}
                      aria-pressed={favoriteIds.includes(line.id.split(":")[0])}
                      className="shop-cart-extra shop-cart-icon"
                      aria-label="В избранное"
                    >
                      <Heart
                        size={16}
                        fill={
                          favoriteIds.includes(line.id.split(":")[0])
                            ? "currentColor"
                            : "none"
                        }
                      />
                    </button>
                    <button
                      className="shop-remove"
                      onClick={() => remove(line.id)}
                      aria-label={
                        "Удалить: " +
                        (line.product?.name ?? "товар №" + line.id)
                      }
                    >
                      <Trash2 size={15} />
                    </button>
                    <button
                      type="button"
                      onClick={async () => {
                        try {
                          await navigator.clipboard.writeText(
                            location.origin +
                              "/catalog/" +
                              line.id.split(":")[0],
                          );
                          setNotice("Ссылка скопирована.");
                        } catch {
                          setNotice("Не удалось скопировать ссылку.");
                        }
                      }}
                      className="shop-cart-extra shop-cart-icon"
                      aria-label="Поделиться товаром"
                    >
                      <Share2 size={16} />
                    </button>
                  </div>
                  {line.product && line.quantity > line.product.stock && (
                    <p className="shop-field-error">
                      Доступно: {line.product.stock} шт.
                    </p>
                  )}
                </div>
                <strong className="shop-cart-price">
                  {line.product
                    ? formatPrice(line.product.price * line.quantity)
                    : ""}
                </strong>
              </article>
            ))}
          </div>
          <aside className="shop-cart-summary">
            <Button
              disabled={
                !selected.length || invalid || refreshing || Boolean(error)
              }
              onClick={() => changeOpen(true)}
            >
              Перейти к оформлению
              <ArrowRight size={14} />
            </Button>
            <p className="shop-muted">
              Способ получения можно выбрать при оформлении заказа
            </p>
            <h2>
              Корзина
              <span>
                {selected.reduce((sum, item) => sum + item.quantity, 0)} шт.
              </span>
            </h2>
            <p>
              Товары<strong>{formatPrice(total)}</strong>
            </p>
            <p className="shop-grand-total">
              Итого<strong>{formatPrice(total)}</strong>
            </p>
            {invalid && !refreshing && (
              <p className="shop-field-error">
                Не все выбранные товары доступны в нужном количестве.
              </p>
            )}
            {refreshing && (
              <p role="status" className="shop-muted">
                Обновляем наличие...
              </p>
            )}
          </aside>
        </div>
      )}
      {error && (
        <div role="alert" className="shop-message">
          <p>{error}</p>
          <Button variant="outline" onClick={refresh}>
            Повторить
          </Button>
        </div>
      )}
      <Dialog.Root modal={false} open={checkoutOpen} onOpenChange={changeOpen}>
        <Dialog.Portal>
          <div
            className="shop-dialog-overlay"
            aria-hidden="true"
            onClick={() => changeOpen(false)}
          />
          <Dialog.Content
            ref={panel}
            className="store-theme shop-checkout-dialog"
            aria-modal="true"
            onInteractOutside={(event) => event.preventDefault()}
            onFocusOutside={(event) => {
              event.preventDefault();
              if (!widgetOpen.current) panel.current?.focus();
            }}
            onEscapeKeyDown={(event) => {
              if (widgetOpen.current) event.preventDefault();
            }}
          >
            <Dialog.Title>Оформление</Dialog.Title>
            <Dialog.Description className="sr-only">
              Контактные данные, способ получения и итоговая сумма заказа.
            </Dialog.Description>
            <Dialog.Close asChild>
              <Button
                variant="ghost"
                size="icon-sm"
                disabled={paymentOpen}
                aria-label="Закрыть оформление"
                className="shop-dialog-close"
              >
                <X size={18} />
              </Button>
            </Dialog.Close>
            <CheckoutForm
              draft={draft}
              onDraftChange={setDraft}
              onWidgetOpenChange={changeWidgetOpen}
            />
          </Dialog.Content>
        </Dialog.Portal>
      </Dialog.Root>
    </>
  );
}
