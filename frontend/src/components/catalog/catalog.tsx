"use client";

import { DropdownMenu } from "radix-ui";
import { Check, ChevronDown, ChevronLeft, ChevronRight } from "lucide-react";
import { useEffect, useState } from "react";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { pageSize } from "@/lib/catalog-query";
import { CardsSkeleton, StoreSkeleton } from "./store-skeleton";
import { api } from "@/lib/api";
import {
  productFromApi,
  categoryTree,
  useMarket,
  type ApiProduct,
  type Product,
} from "@/lib/market-store";
import { storeLink } from "@/lib/shopping";
import { CatalogCollections, useCatalogCollections } from "./collections";
import { EmptyState, ProductCard } from "./storefront-ui";

const sorts: Record<string, string> = {
  newest: "По новизне",
  price_asc: "Сначала дешевле",
  price_desc: "Сначала дороже",
};
export function Catalog({ collectionId }: { collectionId?: string }) {
  const { profile, categoryOptions, ready } = useMarket();
  const params = useSearchParams();
  const router = useRouter();
  const collections = useCatalogCollections(
    collectionId && profile.status === "approved" ? profile.id : undefined,
  );
  const collection = collections.items.find(
    (item) => String(item.id) === collectionId,
  );
  const basePath = collectionId
    ? "/catalog/collections/" + collectionId
    : "/catalog";
  const [products, setProducts] = useState<Product[]>([]);
  const [total, setTotal] = useState(0);
  const [corrected, setCorrected] = useState("");
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [retry, setRetry] = useState(0);
  const category = collectionId ? "" : (params.get("category") ?? "");
  const sort = sorts[params.get("sort") ?? ""]
    ? params.get("sort")!
    : "newest";
  const requestedPage = Number(params.get("page"));
  const page =
    Number.isSafeInteger(requestedPage) && requestedPage > 0
      ? requestedPage
      : 1;
  const query = params.toString();
  function update(patch: Record<string, string>) {
    const next = new URLSearchParams(params.toString());
    Object.entries(patch).forEach(([key, value]) =>
      value ? next.set(key, value) : next.delete(key),
    );
    if (!("page" in patch)) next.delete("page");
    if (collectionId) {
      next.delete("collection");
      next.delete("category");
    }
    router.push(basePath + "?" + next, { scroll: false });
  }
  useEffect(() => {
    if (!ready || !profile.id) return;
    const controller = new AbortController();
    async function load() {
      setLoading(true);
      setError("");
      const search = new URLSearchParams(query);
      const request = new URLSearchParams({
        shop_id: profile.id!,
        limit: String(pageSize),
        offset: String((page - 1) * pageSize),
        in_stock: search.get("stock") === "1" ? "available" : "all",
      });
      request.set("sort", sort === "newest" ? "new" : sort);
      if (collectionId) request.set("collection_id", collectionId);
      for (const [from, to] of [
        ["q", "q"],
        ["category", "category_id"],
        ["min", "min_price"],
        ["max", "max_price"],
      ])
        if (search.get(from) && !(collectionId && from === "category"))
          request.set(to, search.get(from)!);
      try {
        const data = await api<{
          items: ApiProduct[];
          total: number;
          corrected_query?: string;
        }>(
          "/catalog/products?" + request,
          { signal: controller.signal },
        );
        if (!controller.signal.aborted) {
          setProducts(
            data.items.map((product) =>
              productFromApi(product, categoryOptions),
            ),
          );
          setTotal(data.total);
          setCorrected(data.corrected_query ?? "");
        }
      } catch (error) {
        if (!controller.signal.aborted)
          setError(
            error instanceof Error
              ? error.message
              : "Не удалось загрузить товары.",
          );
      } finally {
        if (!controller.signal.aborted) setLoading(false);
      }
    }
    void load();
    return () => controller.abort();
  }, [
    ready,
    profile.id,
    categoryOptions,
    query,
    page,
    sort,
    retry,
    collectionId,
  ]);
  if (!ready) return <StoreSkeleton />;
  if (!profile.id) return <EmptyState title="Магазин не найден" />;
  if (collectionId && collections.loading)
    return (
      <p role="status" className="shop-loading">
        Загрузка подборки...
      </p>
    );
  if (collectionId && (collections.error || !collection))
    return (
      <EmptyState title={collections.error || "Подборка не найдена"}>
        <Link href={storeLink("/catalog", profile.id)}>
          Вернуться в каталог
        </Link>
      </EmptyState>
    );
  return (
    <div
      className={
        "shop-catalog-layout" + (collectionId ? " shop-collection-page" : "")
      }
    >
      <aside className="shop-filters" aria-label="Фильтры товаров">
        {!collectionId && (
          <>
            <h2>Категории</h2>
            <button
              className={!category ? "is-active" : ""}
              onClick={() => update({ category: "" })}
            >
              Все товары
            </button>
            {categoryTree(categoryOptions).map((item) => (
              <button
                key={item.id}
                className={
                  (category === String(item.id) ? "is-active " : "") +
                  (item.parent ? "shop-subcategory" : "")
                }
                onClick={() => update({ category: String(item.id) })}
              >
                {item.name}
              </button>
            ))}
          </>
        )}
        <form
          key={query}
          onSubmit={(event) => {
            event.preventDefault();
            const data = new FormData(event.currentTarget);
            const min = String(data.get("min") ?? "");
            const max = String(data.get("max") ?? "");
            if (
              (min && Number(min) < 0) ||
              (max && Number(max) < 0) ||
              (min && max && Number(min) > Number(max))
            ) {
              setError("Некорректный диапазон цены.");
              return;
            }
            update({ min, max, stock: data.get("stock") === "on" ? "1" : "" });
          }}
        >
          <h2>Фильтры</h2>
          <span className="shop-filter-label">Цена, ₽</span>
          <div className="shop-price-inputs">
            <Input
              name="min"
              type="number"
              min={0}
              step="0.01"
              aria-label="Цена от"
              placeholder="от"
              defaultValue={params.get("min") ?? ""}
            />
            <Input
              name="max"
              type="number"
              min={0}
              step="0.01"
              aria-label="Цена до"
              placeholder="до"
              defaultValue={params.get("max") ?? ""}
            />
          </div>
          <label className="shop-stock-check">
            <input
              name="stock"
              type="checkbox"
              defaultChecked={params.get("stock") === "1"}
            />
            Только в наличии
          </label>
          <Button type="submit">Применить</Button>
          {(category ||
            params.get("min") ||
            params.get("max") ||
            params.get("q") ||
            params.get("stock")) && (
            <Button
              type="button"
              variant="ghost"
              onClick={() =>
                router.push(storeLink(basePath, profile.id), { scroll: false })
              }
            >
              Сбросить фильтры
            </Button>
          )}
        </form>
      </aside>
      <div className="shop-catalog-content">
        {collectionId && (
          <Link
            className="shop-collection-back"
            href={storeLink("/catalog", profile.id)}
          >
            <ChevronLeft size={16} /> Вернуться в каталог
          </Link>
        )}
        <h1 className="shop-page-title">{collection?.name ?? "Каталог"}</h1>
        {!collectionId && <CatalogCollections />}
        <div className="shop-section-heading">
          <h2>
            {params.get("q")
              ? "Результаты поиска"
              : collectionId
                ? "Товары подборки"
                : "Выбрали для вас"}
          </h2>
          <DropdownMenu.Root>
            <DropdownMenu.Trigger asChild>
              <Button variant="secondary" className="shop-sort">
                {sorts[sort]}
                <ChevronDown size={13} />
              </Button>
            </DropdownMenu.Trigger>
            <DropdownMenu.Portal>
              <DropdownMenu.Content
                className="store-theme shop-menu"
                align="end"
                sideOffset={5}
              >
                <DropdownMenu.RadioGroup
                  value={sort}
                  onValueChange={(value) => update({ sort: value })}
                >
                  {Object.entries(sorts).map(([value, label]) => (
                    <DropdownMenu.RadioItem
                      key={value}
                      value={value}
                      className="shop-menu-item"
                    >
                      <span>{label}</span>
                      <DropdownMenu.ItemIndicator>
                        <Check size={14} />
                      </DropdownMenu.ItemIndicator>
                    </DropdownMenu.RadioItem>
                  ))}
                </DropdownMenu.RadioGroup>
              </DropdownMenu.Content>
            </DropdownMenu.Portal>
          </DropdownMenu.Root>
        </div>
        {loading ? (
          <div role="status">
            <span className="sr-only">
              Загрузка товаров...
            </span>
            <CardsSkeleton />
          </div>
        ) : error ? (
          <div role="alert" className="shop-message">
            <p>{error}</p>
            <Button
              variant="outline"
              onClick={() => setRetry((value) => value + 1)}
            >
              Повторить
            </Button>
          </div>
        ) : (
          <>
            <p className="shop-result-count" role="status">
              {corrected && (
                <>
                  По запросу «{params.get("q")}» ничего нет. Показываем
                  результаты для <strong>«{corrected}»</strong>.{" "}
                </>
              )}
              Найдено товаров: {total}
            </p>
            {products.length ? (
              <div className="shop-product-grid">
                {products.map((product) => (
                  <ProductCard key={product.id} product={product} />
                ))}
              </div>
            ) : (
              <EmptyState title={params.get("q") || category || params.get("min") || params.get("max") || params.get("stock") ? "Ничего не найдено" : "В каталоге пока пусто"}>
                <p className="shop-muted">{params.get("q") || category || params.get("min") || params.get("max") || params.get("stock") ? "По выбранным фильтрам нет товаров." : "Здесь появятся товары магазина."}</p>
              </EmptyState>
            )}
            {total > 20 && (
              <nav className="shop-pagination" aria-label="Страницы каталога">
                <Button
                  variant="outline"
                  disabled={page === 1}
                  onClick={() => update({ page: String(page - 1) })}
                >
                  <ChevronLeft size={16} />
                  Назад
                </Button>
                <span>
                  Страница {page} из {Math.ceil(total / 20)}
                </span>
                <Button
                  variant="outline"
                  disabled={page * 20 >= total}
                  onClick={() => update({ page: String(page + 1) })}
                >
                  Далее
                  <ChevronRight size={16} />
                </Button>
              </nav>
            )}
          </>
        )}
      </div>
    </div>
  );
}
