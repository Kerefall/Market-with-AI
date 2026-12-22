"use client";
import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { useEffect, useState, type ReactNode } from "react";
import {
  ClipboardCheck,
  Flag,
  MessageSquare,
  Users,
  Store,
  ScrollText,
  Sparkles,
  LogOut,
  Menu,
} from "lucide-react";
import { api } from "@/lib/api";
import type { User } from "@/lib/market-store";
import { Button } from "@/components/ui/button";
const links = [
  { href: "moderation", label: "Модерация", icon: ClipboardCheck },
  { href: "complaints", label: "Жалобы", icon: Flag },
  { href: "reviews", label: "Отзывы", icon: MessageSquare },
  { href: "users", label: "Пользователи", icon: Users },
  { href: "shops", label: "Магазины", icon: Store },
  { href: "journal", label: "Журнал", icon: ScrollText },
  { href: "assistant", label: "Настройка Люси", icon: Sparkles },
];
export function AdminShell({ children }: { children: ReactNode }) {
  const [path, setUser] = useState<User | null>(null);
  const [error, setError] = useState("");
  const [open, setOpen] = useState(false);
  const router = useRouter();
  const pathname = usePathname();
  useEffect(() => {
    const controller = new AbortController();
    api<User>("/me", { signal: controller.signal })
      .then((user) => {
        if (user.role !== "admin") {
          router.replace(
            user.role === "seller" ? "/seller/overview" : "/catalog/profile",
          );
          return;
        }
        setUser(user);
      })
      .catch((e) => {
        if (controller.signal.aborted) return;
        if (e.status === 401)
          router.replace("/login?next=" + encodeURIComponent(pathname));
        else setError(e.message);
      });
    return () => controller.abort();
  }, [router, pathname]);
  if (error)
    return (
      <div className="seller-app p-8" role="alert">
        {error}
      </div>
    );
  if (!path)
    return (
      <div className="seller-app p-8" role="status">
        Загрузка кабинета...
      </div>
    );
  return (
    <div className="seller-app admin-app">
      <aside className="seller-sidebar">
        <Link href="/admin/moderation" className="seller-brand">
          <div className="seller-brand-mark">m</div>
          <div>
            <strong>market</strong>
            <span>администратор</span>
          </div>
        </Link>
        <Button
          className="seller-mobile-toggle"
          variant="outline"
          aria-expanded={open}
          onClick={() => setOpen(!open)}
        >
          <Menu size={16} />
          Разделы кабинета
        </Button>
        <nav
          className="seller-nav"
          data-open={open}
          aria-label="Разделы администратора"
        >
          {links.map(({ href, label, icon: Icon }) => (
            <Link
              key={href}
              href={"/admin/" + href}
              aria-current={pathname === "/admin/" + href ? "page" : undefined}
              onClick={() => setOpen(false)}
            >
              <Icon size={17} />
              {label}
            </Link>
          ))}
        </nav>
        <div className="seller-user">
          <span className="seller-user-avatar">
            <Users size={20} />
          </span>
          <span className="flex-1 truncate">
            {path.email}
            <small>Администратор</small>
          </span>
          <button
            aria-label="Выйти"
            onClick={async () => {
              try {
                await api("/auth/logout", { method: "POST" });
                router.replace("/login");
                router.refresh();
              } catch (e) {
                setError(e instanceof Error ? e.message : "Не удалось выйти.");
              }
            }}
          >
            <LogOut size={17} />
          </button>
        </div>
      </aside>
      <main className="seller-main" id="main-content">
        {children}
      </main>
    </div>
  );
}
