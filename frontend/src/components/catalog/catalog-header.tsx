"use client";

import { useEffect } from "react";
import { recordShopEvent } from "@/lib/shop-events";
import Link from "next/link";
import { DropdownMenu } from "radix-ui";
import {
  Box,
  Heart,
  LayoutGrid,
  Search,
  ShoppingBasket,
  Sparkles,
  Store,
  UserRound,
} from "lucide-react";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { useFavorites } from "@/lib/favorites";
import { useMarket } from "@/lib/market-store";
import { storeLink, useShopping } from "@/lib/shopping";
import { Wordmark } from "./storefront-ui";

export function CatalogHeader() {
  const { profile, user } = useMarket();
  const { error: favoriteError } = useFavorites();
  const { count, notice } = useShopping();
  const router = useRouter();
  const pathname = usePathname();
  const searchParams = useSearchParams();
  useEffect(() => {
    if (profile.id && /^\/catalog(?:\/home|\/\d+)?$/.test(pathname))
      recordShopEvent(profile.id, "view");
  }, [profile.id, pathname]);
  return (
    <>
      <header className="shop-header">
        <nav className="shop-header-inner" aria-label="Навигация витрины">
          <Link
            href={storeLink("/catalog/home", profile.id)}
            aria-label="Главная магазина"
            className="shop-brand"
          >
            <Wordmark priority />
            <span className="shop-header-name">{profile.name}</span>
          </Link>
          <div className="shop-header-center">
            <Button asChild className="shop-catalog-link">
              <Link href={storeLink("/catalog", profile.id)}>
                <LayoutGrid aria-hidden="true" />
                Каталог
              </Link>
            </Button>
            <form
              role="search"
              className="shop-header-search"
              onSubmit={(event) => {
                event.preventDefault();
                const query = String(
                  new FormData(event.currentTarget).get("q") ?? "",
                ).trim();
                const params = new URLSearchParams();
                if (profile.id) params.set("shop", profile.id);
                if (query) params.set("q", query);
                router.push("/catalog?" + params);
              }}
            >
              <div className="shop-search-field">
                <Sparkles size={16} aria-hidden="true" />
                <Input
                  key={searchParams.get("q") ?? ""}
                  name="q"
                  aria-label="Поиск в магазине"
                  placeholder="Искать на Market"
                  defaultValue={searchParams.get("q") ?? ""}
                  maxLength={200}
                />
              </div>
              <Button type="submit" size="icon" aria-label="Найти">
                <Search aria-hidden="true" />
              </Button>
            </form>
          </div>
          <div className="shop-header-actions">
            {user ? (
              <DropdownMenu.Root>
                <DropdownMenu.Trigger asChild>
                  <button type="button" aria-label="Меню профиля">
                    <UserRound aria-hidden="true" />
                    <span>Профиль</span>
                  </button>
                </DropdownMenu.Trigger>
                <DropdownMenu.Portal>
                  <DropdownMenu.Content
                    className="store-theme shop-menu"
                    align="end"
                    sideOffset={8}
                    collisionPadding={12}
                  >
                    <DropdownMenu.Item asChild className="shop-menu-item">
                      <Link href={storeLink("/catalog/profile", profile.id)}>
                        <UserRound size={16} />
                        Мой профиль
                      </Link>
                    </DropdownMenu.Item>
                    {user.role !== "buyer" && (
                      <DropdownMenu.Item asChild className="shop-menu-item">
                        <Link
                          href={
                            user.role === "admin"
                              ? "/admin/moderation"
                              : "/seller/overview"
                          }
                        >
                          <Store size={16} aria-hidden="true" />
                          {user.role === "admin"
                            ? "В кабинет администратора"
                            : "В кабинет продавца"}
                        </Link>
                      </DropdownMenu.Item>
                    )}
                  </DropdownMenu.Content>
                </DropdownMenu.Portal>
              </DropdownMenu.Root>
            ) : (
              <Link
                href={storeLink("/buyer/login", profile.id)}
                aria-current={
                  pathname.startsWith("/buyer") ? "page" : undefined
                }
              >
                <UserRound aria-hidden="true" />
                <span>Войти</span>
              </Link>
            )}
            <Link
              href={storeLink("/catalog/orders", profile.id)}
              aria-current={
                pathname.startsWith("/catalog/orders") ? "page" : undefined
              }
            >
              <Box aria-hidden="true" />
              <span>Заказы</span>
            </Link>
            <Link
              href={storeLink("/catalog/favorites", profile.id)}
              aria-current={
                pathname === "/catalog/favorites" ? "page" : undefined
              }
            >
              <Heart aria-hidden="true" />
              <span>Избранное</span>
            </Link>
            <Link
              href={storeLink("/catalog/cart", profile.id)}
              className="shop-cart-link"
              aria-current={pathname === "/catalog/cart" ? "page" : undefined}
            >
              <ShoppingBasket aria-hidden="true" />
              {count > 0 && <b>{count}</b>}
              <span>Корзина</span>
            </Link>
          </div>
        </nav>
      </header>
      {favoriteError && (
        <p role="alert" className="shop-container shop-field-error">
          {favoriteError}
        </p>
      )}
      <span className="sr-only" role="status" aria-live="polite">
        {notice}
      </span>
    </>
  );
}
export function CatalogFooter() {
  const { profile } = useMarket();
  return (
    <footer className="shop-footer">
      <Link
        href={storeLink("/catalog/home", profile.id)}
        aria-label="Главная магазина"
      >
        <Wordmark />
      </Link>
      <div>
        <Link href={storeLink("/catalog", profile.id)}>Каталог</Link>
        <Link href={storeLink("/catalog/orders", profile.id)}>Заказы</Link>
      </div>
    </footer>
  );
}
