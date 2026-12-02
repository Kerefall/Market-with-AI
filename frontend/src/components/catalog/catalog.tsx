"use client";

import Link from "next/link";
import Image from "next/image";
import { DropdownMenu } from "radix-ui";
import {
  ArrowRight,
  Check,
  ChevronDown,
  ChevronLeft,
  ChevronRight,
} from "lucide-react";
import { useEffect, useState } from "react";
import { useRouter, useSearchParams } from "next/navigation";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { api } from "@/lib/api";
import {
  productFromApi,
  useMarket,
  type ApiProduct,
  type Product,
} from "@/lib/market-store";
import { storeLink } from "@/lib/shopping";
import { EmptyState, ProductCard } from "./storefront-ui";

const sorts: Record<string, string> = {
  newest: "По новизне",
  price_asc: "Сначала дешевле",
  price_desc: "Сначала дороже",
};
export function Catalog() {
  const { profile, categoryOptions, ready } = useMarket();
  const params = useSearchParams();
  const router = useRouter();
  const [products, setProducts] = useState<Product[]>([]);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [retry, setRetry] = useState(0);
  const category = params.get("category") ?? "";
  const sort = sorts[params.get("sort") ?? ""] ? params.get("sort")! : "newest";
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
    router.push("/catalog?" + next, { scroll: false });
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
        limit: "20",
        offset: String((page - 1) * 20),
        sort: sort === "newest" ? "new" : sort,
        in_stock: search.get("stock") === "1" ? "available" : "all",
      });
      for (const [from, to] of [
        ["q", "q"],
        ["category", "category_id"],
        ["min", "min_price"],
        ["max", "max_price"],
      ])
        if (search.get(from)) request.set(to, search.get(from)!);
      try {
        const data = await api<{ items: ApiProduct[]; total: number }>(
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
  }, [ready, profile.id, categoryOptions, query, page, sort, retry]);
  if (!ready) return null;
  if (!profile.id) return <EmptyState title="Магазин не найден" />;
  return (
    <div className="shop-catalog-layout">
      <aside className="shop-filters" aria-label="Фильтры товаров">
        <h2>Категории</h2>
        <button
          className={!category ? "is-active" : ""}
          onClick={() => update({ category: "" })}
        >
          Все товары
        </button>
        {categoryOptions.map((item) => (
          <button
            key={item.id}
            className={
              (category === String(item.id) ? "is-active " : "") +
              (item.parent_id ? "shop-subcategory" : "")
            }
            onClick={() => update({ category: String(item.id) })}
          >
            {item.name}
          </button>
        ))}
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
              onClick={() => router.push(storeLink("/catalog", profile.id))}
            >
              Сбросить фильтры
            </Button>
          )}
        </form>
      </aside>
      <div className="shop-catalog-content">
        <h1 className="shop-page-title">Каталог</h1>
        <div className="shop-catalog-banners">
          <Link
            href={storeLink("/catalog", profile.id)}
            className="shop-banner-large"
          >
            <span>
              <small>Для дома</small>
              <strong>
                Уют в<br />
                деталях
              </strong>
              <span className="shop-banner-link">
                Керамика и декор
                <ArrowRight size={12} />
              </span>
            </span>
            <Image
              src="/images/storefront/home-editorial.webp"
              alt="Керамика и декор для дома"
              fill
              sizes="(max-width: 700px) 60vw, 40vw"
              className="object-cover"
            />
          </Link>
          <Link
            href={
              storeLink("/catalog", profile.id) +
              (profile.id ? "&" : "?") +
              "max=1000"
            }
            className="shop-banner-small"
          >
            <span>
              <small>Подборка</small>
              <strong>До 1 000 ₽</strong>
              <span className="shop-banner-link">
                Выбрать подарок
                <ArrowRight size={12} />
              </span>
            </span>
            <Image
              src="/images/storefront/vase.webp"
              alt="Керамическая ваза"
              fill
              sizes="(max-width: 700px) 40vw, 20vw"
              className="object-cover"
            />
          </Link>
        </div>
        <div className="shop-section-heading">
          <h2>{params.get("q") ? "Результаты поиска" : "Выбрали для вас"}</h2>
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
          <p role="status" className="shop-loading">
            Загрузка товаров...
          </p>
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
              Найдено товаров: {total}
            </p>
            {products.length ? (
              <div className="shop-product-grid">
                {products.map((product) => (
                  <ProductCard key={product.id} product={product} />
                ))}
              </div>
            ) : (
              <EmptyState title="Ничего не найдено">
                <p className="shop-muted">По выбранным фильтрам нет товаров.</p>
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
