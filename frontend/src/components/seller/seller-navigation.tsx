"use client";

import Image from "next/image";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { useState } from "react";
import { useRouter } from "next/navigation";
import { api } from "@/lib/api";
import { DropdownMenu } from "radix-ui";
import {
  ChevronDown,
  Check,
  ChartNoAxesCombined,
  House,
  LayoutGrid,
  LogOut,
  Menu,
  Package,
  ReceiptText,
  ShoppingBasket,
  Sparkles,
  Store,
  TrendingUp,
} from "lucide-react";
import { Button } from "@/components/ui/button";
import { selectShop, useMarket } from "@/lib/market-store";
import { Notifications } from "./notifications";
import { PasswordChange } from "./password-change";

const navigation = [
  { href: "/seller/overview", label: "Обзор", icon: House },
  { href: "/seller/products", label: "Товары", icon: LayoutGrid },
  { href: "/seller/orders", label: "Заказы", icon: ReceiptText },
  { href: "/seller/inventory", label: "Склад", icon: Package },
  { href: "/seller/analytics", label: "Аналитика", icon: ChartNoAxesCombined },
  { href: "/seller/promotions", label: "Продвижение", icon: TrendingUp },
  { href: "/seller", label: "Мои магазины", icon: ShoppingBasket },
  { href: "/seller/assistant", label: "ИИ-помощник Люся", icon: Sparkles },
];

export function SellerNavigation() {
  const pathname = usePathname();
  const { profile, user, shops } = useMarket();
  const router = useRouter();
  const [isOpen, setIsOpen] = useState(false);

  return (
    <aside className="seller-sidebar">
      <Link
        href="/seller/overview"
        aria-label="market, обзор"
        className="seller-brand"
      >
        <div className="seller-brand-mark">m</div>
        <div>
          <strong>market</strong>
          <span>платформа продаж</span>
        </div>
      </Link>
      <Notifications />
      <div className="seller-store-switch">
        <Link
          href={"/catalog/home" + (profile.id ? "?shop=" + profile.id : "")}
          aria-label={"Открыть магазин «" + profile.name + "»"}
          className="seller-store-link"
        >
          <span className="seller-store-avatar">
            {profile.logo ? (
              <Image
                src={profile.logo}
                alt={"Логотип магазина «" + profile.name + "»"}
                width={36}
                height={36}
                unoptimized
              />
            ) : (
              <Store size={20} aria-hidden="true" />
            )}
          </span>
          <span className="min-w-0 flex-1 truncate">
            {profile.name || "Мой магазин"}
            <small>Открыть магазин</small>
          </span>
        </Link>
        <DropdownMenu.Root>
          <DropdownMenu.Trigger asChild>
            <button
              type="button"
              className="seller-store-toggle"
              aria-label="Выбрать магазин"
            >
              <ChevronDown size={16} aria-hidden="true" />
            </button>
          </DropdownMenu.Trigger>
          <DropdownMenu.Portal>
            <DropdownMenu.Content
              className="seller-menu seller-store-menu"
              aria-label="Магазины"
              align="end"
              sideOffset={6}
              collisionPadding={12}
            >
              <DropdownMenu.Label className="px-2.5 py-1.5 text-xs text-muted-foreground">
                Магазины
              </DropdownMenu.Label>
              <DropdownMenu.RadioGroup
                value={profile.id ?? ""}
                onValueChange={selectShop}
              >
                {shops.map((shop) => (
                  <DropdownMenu.RadioItem
                    key={shop.id}
                    value={shop.id!}
                    className="seller-menu-item"
                  >
                    <span className="min-w-0 flex-1 truncate">{shop.name}</span>
                    <DropdownMenu.ItemIndicator>
                      <Check size={16} color="#0c8462" />
                    </DropdownMenu.ItemIndicator>
                  </DropdownMenu.RadioItem>
                ))}
              </DropdownMenu.RadioGroup>
            </DropdownMenu.Content>
          </DropdownMenu.Portal>
        </DropdownMenu.Root>
      </div>
      <Button
        className="seller-mobile-toggle"
        variant="outline"
        aria-controls="seller-navigation"
        aria-expanded={isOpen}
        onClick={() => setIsOpen(!isOpen)}
      >
        <Menu size={16} /> Разделы кабинета
      </Button>
      <nav
        id="seller-navigation"
        className="seller-nav"
        data-open={isOpen}
        aria-label="Разделы кабинета продавца"
      >
        {navigation.map(({ href, label, icon: Icon }) => {
          const active =
            pathname === href ||
            (href !== "/seller" && pathname.startsWith(href + "/"));
          return (
            <Link
              key={href}
              href={href}
              aria-current={active ? "page" : undefined}
              onClick={() => setIsOpen(false)}
            >
              <Icon size={17} aria-hidden="true" />
              {label}
            </Link>
          );
        })}
      </nav>
      <div className="mt-auto">
        <PasswordChange />
        <div className="seller-user">
          <span className="seller-user-avatar">
            <Image
              src="/images/user-avatar.jpg"
              alt="Аватар пользователя"
              width={32}
              height={32}
              className="size-8 rounded-full object-cover"
              unoptimized
            />
          </span>
          <span className="flex-1">
            {user?.email}
            <small>Владелец</small>
          </span>
          <button
            type="button"
            aria-label="Выйти"
            onClick={async () => {
              await api("/auth/logout", { method: "POST" });
              router.replace("/login");
              router.refresh();
            }}
          >
            <LogOut size={17} className="text-muted-foreground" />
          </button>
        </div>
      </div>
    </aside>
  );
}
