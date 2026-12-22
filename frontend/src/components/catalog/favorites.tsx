"use client";
import Link from "next/link";
import { useEffect, useState } from "react";
import { api, ApiError } from "@/lib/api";
import { useFavorites } from "@/lib/favorites";
import {
  productFromApi,
  useMarket,
  type Product,
  type ApiProduct,
} from "@/lib/market-store";
import { Button } from "@/components/ui/button";
import { storeLink } from "@/lib/shopping";
import { EmptyState, ProductCard } from "./storefront-ui";
export function Favorites() {
  const { ids, error: favoriteError } = useFavorites();
  const { categoryOptions, profile } = useMarket();
  const [products, setProducts] = useState<Product[]>([]);
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(true);
  useEffect(() => {
    const controller = new AbortController();
    Promise.all(
      ids.map(async (id) => {
        try {
          return productFromApi(
            await api<ApiProduct>("/catalog/products/" + id, {
              signal: controller.signal,
            }),
            categoryOptions,
          );
        } catch (e) {
          if (e instanceof ApiError && e.status === 404) return null;
          throw e;
        }
      }),
    )
      .then((items) => {
        if (!controller.signal.aborted)
          setProducts(items.filter((p): p is Product => p !== null));
      })
      .catch((e) => {
        if (!controller.signal.aborted) setError(e.message);
      })
      .finally(() => {
        if (!controller.signal.aborted) setLoading(false);
      });
    return () => controller.abort();
  }, [ids, categoryOptions]);
  return (
    <>
      <h1 className="shop-page-title">Избранное</h1>
      {(error || favoriteError) && (
        <p role="alert" className="shop-field-error">
          {error || favoriteError}
        </p>
      )}
      {loading ? (
        <p role="status">Загрузка избранного...</p>
      ) : products.length ? (
        <div className="shop-product-grid">
          {products.map((product) => (
            <ProductCard key={product.id} product={product} />
          ))}
        </div>
      ) : (
        <EmptyState title="В избранном пока нет товаров">
          <Button asChild>
            <Link href={storeLink("/catalog", profile.id)}>Перейти в каталог</Link>
          </Button>
        </EmptyState>
      )}
    </>
  );
}
