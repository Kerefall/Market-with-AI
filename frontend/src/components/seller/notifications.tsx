"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { Bell } from "lucide-react";
import { Popover } from "radix-ui";
import { api } from "@/lib/api";

type Notification = {
  id: number;
  title: string;
  body: string;
  link: string;
  read: boolean;
  created_at: string;
};
type Inbox = { items: Notification[]; unread: number };
const time = new Intl.DateTimeFormat("ru-RU", {
  day: "numeric",
  month: "long",
  hour: "2-digit",
  minute: "2-digit",
});

export function Notifications() {
  const [inbox, setInbox] = useState<Inbox>({ items: [], unread: 0 });
  const [open, setOpen] = useState(false);
  useEffect(() => {
    const controller = new AbortController();
    const load = () => {
      if (document.hidden) return;
      // Сбой не показываем: колокольчик обновится при следующей проверке.
      api<Inbox>("/seller/notifications?limit=20", {
        signal: controller.signal,
      })
        .then((data) => {
          if (!controller.signal.aborted) setInbox(data);
        })
        .catch(() => {});
    };
    load();
    const timer = setInterval(load, 30_000);
    document.addEventListener("visibilitychange", load);
    return () => {
      controller.abort();
      clearInterval(timer);
      document.removeEventListener("visibilitychange", load);
    };
  }, []);
  function toggle(next: boolean) {
    setOpen(next);
    if (next && inbox.unread && inbox.items[0]) {
      const upTo = inbox.items[0].id;
      api("/seller/notifications/read", {
        method: "POST",
        body: JSON.stringify({ up_to: upTo }),
      })
        .then(() => setInbox((current) => ({ ...current, unread: 0 })))
        .catch(() => {});
    }
    // Пометка «новое» остаётся, пока окно открыто.
    if (!next)
      setInbox((current) => ({
        ...current,
        items: current.items.map((item) => ({ ...item, read: true })),
      }));
  }
  return (
    <Popover.Root open={open} onOpenChange={toggle}>
      <Popover.Trigger asChild>
        <button
          type="button"
          className="seller-bell"
          aria-label={
            inbox.unread
              ? "Уведомления, новых: " + inbox.unread
              : "Уведомления"
          }
        >
          <Bell size={18} aria-hidden="true" />
          {inbox.unread > 0 && (
            <span aria-hidden="true">
              {inbox.unread > 99 ? "99+" : inbox.unread}
            </span>
          )}
        </button>
      </Popover.Trigger>
      <Popover.Portal>
        <Popover.Content
          className="seller-inbox"
          align="start"
          sideOffset={8}
          collisionPadding={12}
          aria-label="Уведомления"
        >
          <h2>Уведомления</h2>
          {inbox.items.length ? (
            <ul>
              {inbox.items.map((item) => (
                <li key={item.id}>
                  <Link
                    href={item.link || "/seller/overview"}
                    data-new={!item.read}
                    onClick={() => toggle(false)}
                  >
                    <strong>{item.title}</strong>
                    {item.body && <span>{item.body}</span>}
                    <small>{time.format(new Date(item.created_at))}</small>
                  </Link>
                </li>
              ))}
            </ul>
          ) : (
            <p>
              Здесь появятся новые заказы, решения модератора и предупреждения
              об остатках.
            </p>
          )}
        </Popover.Content>
      </Popover.Portal>
    </Popover.Root>
  );
}
