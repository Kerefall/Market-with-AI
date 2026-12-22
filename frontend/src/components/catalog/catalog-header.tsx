"use client";

import { useEffect } from "react";
import { recordShopEvent } from "@/lib/shop-events";
import Link from "next/link";
import { DropdownMenu } from "radix-ui";
import {
  Box,
  Check,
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
import { selectShop, useMarket } from "@/lib/market-store";
import { storeLink, useShopping } from "@/lib/shopping";
import { Wordmark } from "./storefront-ui";
import { BuyerAssistant } from "./buyer-assistant";

export function CatalogHeader() {
  const { profile, user, isOwnShop, products, ready } = useMarket();
  const { error: favoriteError } = useFavorites();
  const { count, notice, dismissNotice } = useShopping();
  const router = useRouter();
  const pathname = usePathname();
  const searchParams = useSearchParams();
  useEffect(() => {
    const productId = pathname.match(/^\/catalog\/(\d+)$/)?.[1];
    if (ready && profile.id && productId && products.some((product) => product.id === productId))
      recordShopEvent(profile.id, "view");
  }, [profile.id, pathname, products, ready]);
  useEffect(() => {
    if (!notice) return;
    const timer = window.setTimeout(dismissNotice, 4000);
    return () => window.clearTimeout(timer);
    // eslint-disable-next-line react-hooks/exhaustive-deps -- таймер заводим только на новое сообщение
  }, [notice]);
  return (
    <>
      <header className="shop-header">
        <nav className="shop-header-inner" aria-label="Навигация витрины">
          <Link
            prefetch
            href={storeLink("/catalog/home", profile.id)}
            aria-label="Главная магазина"
            className="shop-brand"
          >
            <Wordmark logo={profile.logo} priority />
            <span className="shop-header-name">
              <span>{profile.name}</span>
            </span>
          </Link>
          <div className="shop-header-center">
            <Button asChild className="shop-catalog-link">
              <Link prefetch href={storeLink("/catalog", profile.id)}>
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
          <div className={"shop-header-actions" + (user ? "" : " is-guest")}>
            {user && (
              <BuyerAssistant key={profile.id ?? "store"} shopId={profile.id} ready={ready} />
            )}
            {!ready && !user ? null : user ? (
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
                    {(user.role === "admin" || isOwnShop) && (
                      <DropdownMenu.Item asChild className="shop-menu-item">
                        <Link
                          onClick={() => {
                            if (isOwnShop && profile.id) selectShop(profile.id);
                          }}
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
            {user && (<>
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
            </>)}
          </div>
        </nav>
      </header>
      {favoriteError && (
        <p role="alert" className="shop-container shop-field-error">
          {favoriteError}
        </p>
      )}
      <div className="shop-toast-area" role="status" aria-live="polite">
        {notice && (
          <div className="shop-toast">
            {notice.added && <Check size={18} aria-hidden="true" />}
            <span>{notice.text}</span>
            {notice.added && (
              <Link href={storeLink("/catalog/cart", profile.id)} onClick={dismissNotice}>
                В корзину
              </Link>
            )}
          </div>
        )}
      </div>
    </>
  );
}
export function CatalogFooter() {
  const { profile, user } = useMarket();
  return (
    <footer className="shop-footer">
      <Link
        href={storeLink("/catalog/home", profile.id)}
        aria-label="Главная магазина"
      >
        <Wordmark logo={profile.logo} />
      </Link>
      <div>
        <Link href={storeLink("/catalog", profile.id)}>Каталог</Link>
        {user && <Link href={storeLink("/catalog/orders", profile.id)}>Заказы</Link>}
        <Link href="/login">Продавцам</Link>
      </div>
    </footer>
  );
}
