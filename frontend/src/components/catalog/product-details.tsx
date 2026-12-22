"use client";

import Link from "next/link";
import { ChevronRight, Store } from "lucide-react";
import { useRouter } from "next/navigation";
import { useEffect, useState } from "react";
import { Button } from "@/components/ui/button";
import { api } from "@/lib/api";
import {
  formatPrice,
  productFromApi,
  useMarket,
  type ApiProduct,
} from "@/lib/market-store";
import { variantProduct, storeLink, useShopping } from "@/lib/shopping";
import { ProductReviews } from "./product-reviews";
import { ReportButton } from "./report-button";
import { ProductPhoto } from "./product-photo";
import { EmptyState, ProductCard, Quantity } from "./storefront-ui";

// Подсказки дополнительные: если они не загрузились, страница работает без них.
function useSuggested(id: string) {
  const { categoryOptions } = useMarket();
  const [result, setResult] = useState<{
    id: string;
    basis: string;
    items: ApiProduct[];
  }>();
  useEffect(() => {
    const controller = new AbortController();
    api<{ basis: string; items: ApiProduct[] }>(
      "/catalog/products/" + id + "/related",
      { signal: controller.signal },
    )
      .then((data) => {
        if (!controller.signal.aborted) setResult({ id, ...data });
      })
      .catch(() => {});
    return () => controller.abort();
  }, [id]);
  if (result?.id !== id) return undefined;
  return {
    basis: result.basis,
    items: result.items.map((item) => productFromApi(item, categoryOptions)),
  };
}

export function ProductDetails({ id }: { id: string }) {
  const { products, profile, categoryOptions, ready, storeReady } = useMarket();
  const { add, lines } = useShopping();
  const router = useRouter();
  const suggested = useSuggested(id);
  const [photo, setPhoto] = useState(0);
  const [quantity, setQuantity] = useState(1);
  const [descriptionOpen, setDescriptionOpen] = useState(false);
  const [variantId, setVariantId] = useState("");
  const baseProduct = products.find(
    (item) => item.id === id && item.status === "published",
  );
  const activeVariant =
    baseProduct?.variantRows?.find((item) => item.id === variantId) ??
    baseProduct?.variantRows?.find((item) => item.stock > 0) ??
    baseProduct?.variantRows?.[0];
  const product = baseProduct?.variantRows?.length
    ? variantProduct(baseProduct, activeVariant?.id)
    : baseProduct;
  if (!storeReady)
    return (
      <p role="status" className="shop-loading">
        Загрузка товара...
      </p>
    );
  if (!product)
    return (
      <EmptyState title="Товар не найден">
        <Link href={storeLink("/catalog", profile.id)}>К каталогу</Link>
      </EmptyState>
    );
  const images = product.images?.length
    ? product.images
    : product.photo
      ? [product.photo]
      : [];
  const attributes = (product.attributes ?? []).filter(
    (item) => item.name && item.value,
  );
  const suggestedIds = suggested?.items.map((item) => item.id) ?? [];
  const related = products
    .filter(
      (item) =>
        item.id !== id &&
        item.category === product.category &&
        !suggestedIds.includes(item.id),
    )
    .slice(0, 5);
  const inCart =
    lines.find(
      (item) => item.id === id + (activeVariant ? ":" + activeVariant.id : ""),
    )?.quantity ?? 0;
  const categoryId = categoryOptions.find(
    (item) => item.name === product.category,
  )?.id;
  return (
    <>
      <nav className="shop-breadcrumbs" aria-label="Хлебные крошки">
        <Link href={storeLink("/catalog", profile.id)}>Каталог</Link>
        <ChevronRight size={12} />
        <Link
          href={
            storeLink("/catalog", profile.id) +
            (profile.id ? "&" : "?") +
            "category=" +
            (categoryId ?? "")
          }
        >
          {product.category}
        </Link>
        <ChevronRight size={12} />
        <span>{product.name}</span>
      </nav>
      <div className="shop-detail-grid">
        <section className="shop-gallery" aria-label="Фотографии товара">
          <div className="shop-thumbnails">
            {images.map((image, index) => (
              <button
                key={image + index}
                aria-label={"Фото " + (index + 1)}
                aria-pressed={photo === index}
                onClick={() => setPhoto(index)}
              >
                <ProductPhoto photo={image} name="" />
              </button>
            ))}
          </div>
          <ProductPhoto
            natural
            photo={images[Math.min(photo, images.length - 1)] ?? ""}
            name={product.name}
          />
        </section>
        <section className="shop-detail-info">
          <h1>{product.name}</h1>
          {product.brand && <p className="shop-muted">{product.brand}</p>}
          {baseProduct?.variantRows?.length ? (
            <div className="shop-variant-picker">
              <h2>Вариант</h2>
              <div className="shop-delivery-options">
                {baseProduct.variantRows.map((item) => (
                  <button
                    type="button"
                    key={item.id}
                    className={activeVariant?.id === item.id ? "is-active" : ""}
                    aria-pressed={activeVariant?.id === item.id}
                    onClick={() => {
                      setVariantId(item.id);
                      setQuantity(1);
                    }}
                  >
                    {[item.color, item.size].filter(Boolean).join(" ") ||
                      item.sku ||
                      "Вариант"}
                  </button>
                ))}
              </div>
            </div>
          ) : null}
          <div className="shop-detail-heading">
            <h2>О товаре</h2>
            {product.description && (
              <button
                onClick={() => setDescriptionOpen((value) => !value)}
                aria-expanded={descriptionOpen}
              >
                Описание
                <ChevronRight size={12} />
              </button>
            )}
          </div>
          {descriptionOpen && (
            <p className="shop-product-description">{product.description}</p>
          )}
          <dl className="shop-attributes">
            {product.sku && (
              <div>
                <dt>Артикул</dt>
                <dd>{product.sku}</dd>
              </div>
            )}
            {attributes.map((item, index) => (
              <div key={index}>
                <dt>{item.name}</dt>
                <dd>{item.value}</dd>
              </div>
            ))}
          </dl>
          {product.details &&
            product.details.trim() !== product.description.trim() && (
              <p className="shop-product-description">{product.details}</p>
            )}
          {!descriptionOpen && product.description && (
            <p className="shop-product-description">{product.description}</p>
          )}
        </section>
        <aside className="shop-purchase">
          <div className="shop-purchase-card">
            <strong className="shop-detail-price">
              {formatPrice(product.price)}
            </strong>
            <p className="shop-muted">
              {product.stock > 0
                ? "В наличии: " + product.stock + " шт."
                : "Нет в наличии"}
            </p>
            <div className="shop-buy-line">
              <Quantity
                value={quantity}
                max={product.stock}
                onChange={(value) => {
                  if (value >= 1 && value <= Math.min(product.stock, 1000))
                    setQuantity(value);
                }}
              />
              <Button
                disabled={!product.stock}
                onClick={() => add(baseProduct!, quantity, activeVariant?.id)}
              >
                В корзину
              </Button>
            </div>
            <Button
              variant="secondary"
              disabled={!product.stock}
              onClick={() => {
                if (add(baseProduct!, quantity, activeVariant?.id))
                  router.push(
                    storeLink("/catalog/cart", profile.id) +
                      (profile.id ? "&" : "?") +
                      "checkout=1",
                  );
              }}
            >
              Купить сейчас
            </Button>
            {inCart > 0 && (
              <Link
                className="shop-in-cart"
                href={storeLink("/catalog/cart", profile.id)}
              >
                В корзине: {inCart} шт.
                <ChevronRight size={13} />
              </Link>
            )}
          </div>
          <Link
            className="shop-vendor-card"
            href={storeLink("/catalog/home", profile.id)}
          >
            <Store size={22} />
            <span>
              <strong>{profile.name || "Магазин"}</strong>
              <span>Все товары магазина</span>
            </span>
            <ChevronRight size={15} />
          </Link>
          <ReportButton kind="product" id={id} />
        </aside>
      </div>
      {ready && <ProductReviews id={id} />}
      {suggested && suggested.items.length > 0 && (
        <section className="shop-related">
          <h2 className="shop-section-title">
            {suggested.basis === "together"
              ? "С этим товаром покупают"
              : "Популярное в магазине"}
          </h2>
          <div className="shop-product-rail">
            {suggested.items.map((item) => (
              <ProductCard key={item.id} product={item} />
            ))}
          </div>
        </section>
      )}
      {related.length > 0 && (
        <section className="shop-related">
          <h2 className="shop-section-title">Из этой категории</h2>
          <div className="shop-product-rail">
            {related.map((item) => (
              <ProductCard key={item.id} product={item} />
            ))}
          </div>
        </section>
      )}
    </>
  );
}
