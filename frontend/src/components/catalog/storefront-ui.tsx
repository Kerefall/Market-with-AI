"use client";

import Link from "next/link";
import Image from "next/image";
import { useEffect, useState } from "react";
import { Check, Heart, ImageIcon, Minus, Plus, ShoppingBag } from "lucide-react";
import { Button } from "@/components/ui/button";
import { api } from "@/lib/api";
import { formatPrice, type Product } from "@/lib/market-store";
import { useFavorites } from "@/lib/favorites";
import { useShopping } from "@/lib/shopping";
import { ProductPhoto } from "./product-photo";

export function Wordmark({
  priority = false,
  logo,
}: {
  priority?: boolean;
  logo?: string;
}) {
  return (
    <span className="shop-wordmark">
      <Image
        src={logo || "/images/brand/market-icon.svg"}
        alt={logo ? "Логотип магазина" : "Значок Market"}
        width={32}
        height={32}
        priority={priority}
        unoptimized
        className="shop-wordmark-icon"
      />
      <Image
        src="/images/brand/market-word.svg"
        alt="market"
        width={224}
        height={32}
        priority={priority}
        className="shop-wordmark-text"
      />
    </span>
  );
}
export function Quantity({
  value,
  max,
  onChange,
  label = "Количество",
}: {
  value: number;
  max: number;
  onChange: (value: number) => void;
  label?: string;
}) {
  return (
    <div className="shop-quantity" role="group" aria-label={label}>
      <button
        type="button"
        aria-label={"Уменьшить: " + label}
        onClick={() => onChange(value - 1)}
        disabled={value <= 1}
      >
        <Minus size={13} />
      </button>
      <input
        type="number"
        min={1}
        max={Math.min(max, 1000)}
        value={value}
        aria-label={label}
        onChange={(event) => onChange(Number(event.target.value))}
      />
      <button
        type="button"
        aria-label={"Увеличить: " + label}
        onClick={() => onChange(value + 1)}
        disabled={value >= Math.min(max, 1000)}
      >
        <Plus size={13} />
      </button>
    </div>
  );
}
export function ProductCard({ product }: { product: Product }) {
  const { add, lines, quantity, remove } = useShopping();
  const [added, setAdded] = useState(0);
  // Карточку подгружаем, когда на неё навели мышь или палец: к нажатию она уже готова.
  const [near, setNear] = useState(false);
  function approach() {
    if (near) return;
    setNear(true);
    void api("/catalog/products/" + product.id).catch(() => {});
  }
  useEffect(() => {
    if (!added) return;
    const timer = window.setTimeout(() => setAdded(0), 2200);
    return () => window.clearTimeout(timer);
  }, [added]);
  // У товара с вариантами в корзине может быть несколько строк: показываем сумму, меняем последнюю.
  const inCart = lines.filter((line) => line.id.split(":")[0] === product.id);
  const line = inCart.at(-1);
  const total = inCart.reduce((sum, item) => sum + item.quantity, 0);
  function put() {
    if (add(product, 1, line?.id.split(":")[1], true))
      setAdded((value) => value + 1);
  }
  const { ids, toggle, pending } = useFavorites();
  return (
    <article className="shop-product-card" onPointerEnter={approach} onFocus={approach}>
      <button
        type="button"
        className="shop-product-favorite"
        aria-label={
          (ids.includes(product.id)
            ? "Убрать из избранного: "
            : "В избранное: ") + product.name
        }
        aria-pressed={ids.includes(product.id)}
        disabled={pending}
        onClick={() => void toggle(product.id)}
      >
        <Heart
          size={20}
          fill={ids.includes(product.id) ? "currentColor" : "none"}
        />
      </button>
      <Link
        href={"/catalog/" + product.id}
        prefetch={near ? true : null}
        className="shop-product-image"
        aria-label={product.name}
      >
        <ProductPhoto photo={product.photo} name="" />
      </Link>
      <span role="status" className="shop-product-added-area">
        {added > 0 && (
          <span className="shop-product-added">
            <Check size={16} aria-hidden="true" />
            Товар добавлен в корзину
          </span>
        )}
      </span>
      <div className="shop-product-bottom">
        <div className="shop-product-caption">
          <strong>
            {formatPrice(product.price)}
            {product.originalPrice && product.originalPrice > product.price ? (
              <small className="shop-product-original-price">
                {formatPrice(product.originalPrice)}
              </small>
            ) : null}
          </strong>
          <Link className="shop-product-name" prefetch={near ? true : null} href={"/catalog/" + product.id}>
            {product.name}
          </Link>
        </div>
        {line ? (
          <div className="shop-card-quantity" role="group" aria-label={"В корзине: " + product.name}>
            <button
              type="button"
              aria-label={"Убрать одну штуку: " + product.name}
              onClick={() => {
                setAdded(0);
                if (line.quantity > 1) quantity(line.id, line.quantity - 1);
                else remove(line.id);
              }}
            >
              <Minus size={14} />
            </button>
            <span aria-live="polite">{total}</span>
            <button
              type="button"
              aria-label={"Добавить ещё одну: " + product.name}
              disabled={line.quantity >= Math.min((line.product ?? product).stock, 1000)}
              onClick={put}
            >
              <Plus size={14} />
            </button>
          </div>
        ) : (
          <Button
            size="icon-sm"
            aria-label={"В корзину: " + product.name}
            disabled={!product.stock}
            onClick={put}
          >
            <Plus size={14} />
          </Button>
        )}
      </div>
      {!product.stock && <p className="shop-muted">Нет в наличии</p>}
    </article>
  );
}
export function EmptyState({
  title,
  children,
}: {
  title: string;
  children?: React.ReactNode;
}) {
  return (
    <div className="shop-empty">
      <ShoppingBag size={30} strokeWidth={1.4} aria-hidden="true" />
      <h2>{title}</h2>
      {children}
    </div>
  );
}

export function ImagePlaceholder() {
  return (
    <div className="shop-image-placeholder" role="img" aria-label="Изображение">
      <ImageIcon size={36} strokeWidth={1.2} aria-hidden="true" />
    </div>
  );
}
