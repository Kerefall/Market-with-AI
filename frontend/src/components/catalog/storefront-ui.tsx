"use client";

import Link from "next/link";
import Image from "next/image";
import { Heart, ImageIcon, Minus, Plus, ShoppingBag } from "lucide-react";
import { Button } from "@/components/ui/button";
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
  const { add } = useShopping();
  const { ids, toggle, pending } = useFavorites();
  return (
    <article className="shop-product-card">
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
        className="shop-product-image"
        aria-label={product.name}
      >
        <ProductPhoto photo={product.photo} name="" />
      </Link>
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
          <Link className="shop-product-name" href={"/catalog/" + product.id}>
            {product.name}
          </Link>
        </div>
        <Button
          size="icon-sm"
          aria-label={"В корзину: " + product.name}
          disabled={!product.stock}
          onClick={() => add(product)}
        >
          <Plus size={14} />
        </Button>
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
