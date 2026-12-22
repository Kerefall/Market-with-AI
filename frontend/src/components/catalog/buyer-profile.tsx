"use client";

import Link from "next/link";
import { LogOut, MapPin, Plus, Trash2, UserRound } from "lucide-react";
import { useEffect, useState, type FormEvent } from "react";
import { useRouter } from "next/navigation";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { api } from "@/lib/api";
import { useMarket } from "@/lib/market-store";
import { storeLink } from "@/lib/shopping";
export type BuyerAddress = {
  id: number;
  method: string;
  address: string;
  is_default: boolean;
};

export function BuyerProfile() {
  const { user, ready, profile, refresh } = useMarket();
  const router = useRouter();
  const userId = user?.id;
  const [delivery, setDelivery] = useState("pickup");
  const [addresses, setAddresses] = useState<BuyerAddress[]>([]);
  const [adding, setAdding] = useState(false);
  const [pending, setPending] = useState(false);
  const [message, setMessage] = useState("");
  const [error, setError] = useState("");
  const [email, setEmail] = useState<string>();
  useEffect(() => {
    if (!userId) return;
    const controller = new AbortController();
    api<BuyerAddress[]>("/buyer/addresses", { signal: controller.signal })
      .then(setAddresses)
      .catch((e) => {
        if (!controller.signal.aborted) setError(e.message);
      });
    return () => controller.abort();
  }, [userId]);
  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    setPending(true);
    setError("");
    setMessage("");
    try {
      await api("/me", {
        method: "PATCH",
        body: JSON.stringify(Object.fromEntries(data)),
      });
      refresh();
      setEmail(undefined);
      setMessage("Изменения сохранены.");
    } catch (e) {
      setError(
        e instanceof Error ? e.message : "Не удалось сохранить профиль.",
      );
    } finally {
      setPending(false);
    }
  }
  async function address(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    setPending(true);
    setError("");
    try {
      const item = await api<BuyerAddress>("/buyer/addresses", {
        method: "POST",
        body: JSON.stringify({
          method: delivery,
          address: data.get("address"),
          is_default: data.get("default") === "on",
        }),
      });
      setAddresses(await api<BuyerAddress[]>("/buyer/addresses"));
      setAdding(false);
      setMessage("Адрес сохранён.");
      void item;
    } catch (e) {
      setError(e instanceof Error ? e.message : "Не удалось сохранить адрес.");
    } finally {
      setPending(false);
    }
  }
  async function remove(id: number) {
    setPending(true);
    setError("");
    try {
      await api("/buyer/addresses/" + id, { method: "DELETE" });
      setAddresses((items) => items.filter((item) => item.id !== id));
    } catch (e) {
      setError(e instanceof Error ? e.message : "Не удалось удалить адрес.");
    } finally {
      setPending(false);
    }
  }
  if (!ready) return <p role="status">Загрузка профиля...</p>;
  if (!user)
    return (
      <>
        <h1 className="shop-page-title">Профиль</h1>
        <p className="shop-muted">Для сохранения профиля нужен аккаунт.</p>
        <Button asChild>
          <Link href={storeLink("/buyer/login", profile.id)}>Войти</Link>
        </Button>
      </>
    );
  return (
    <>
      <h1 className="shop-page-title">Профиль</h1>
      {user.role !== "buyer" && (
        <p className="shop-muted">
          Вы вошли как {user.role === "admin" ? "администратор" : "продавец"}.
          Чтобы покупать с другого аккаунта,{" "}
          <Link className="underline" href={storeLink("/buyer/login", profile.id)}>
            войдите как покупатель
          </Link>
          : вход в кабинет сохранится.
        </p>
      )}
      {error && (
        <p role="alert" className="shop-field-error">
          {error}
        </p>
      )}
      {message && <p role="status">{message}</p>}
      <div className="shop-profile-grid">
        <section className="shop-profile-card">
          <h2>
            <UserRound size={16} />
            Учетные данные
          </h2>
          <form
            key={user.id + user.email + user.display_name}
            className="shop-profile-fields"
            onSubmit={save}
          >
            <span className="shop-profile-avatar">
              <UserRound size={28} />
            </span>
            <label className="shop-profile-name">
              Имя в профиле
              <Input
                name="display_name"
                autoComplete="name"
                placeholder="Имя"
                maxLength={100}
                defaultValue={user.display_name}
              />
            </label>
            <label>
              Электронная почта
              <Input
                name="email"
                type="email"
                required
                autoComplete="email"
                maxLength={254}
                defaultValue={user.email}
                onChange={(event) => setEmail(event.target.value)}
              />
            </label>
            {email !== undefined &&
              email.trim().toLowerCase() !== user.email && (
                <label>
                  Текущий пароль
                  <Input
                    name="current_password"
                    type="password"
                    required
                    autoComplete="current-password"
                    maxLength={72}
                  />
                  <small className="shop-muted">
                    Нужен для смены адреса, по которому вы входите. На других
                    устройствах потребуется войти заново.
                  </small>
                </label>
              )}
            <label>
              Телефон
              <Input
                name="phone"
                type="tel"
                autoComplete="tel"
                maxLength={25}
                defaultValue={user.phone}
              />
            </label>
            <Button disabled={pending}>
              {pending ? "Сохранение..." : "Сохранить изменения"}
            </Button>
            <button
              type="button"
              className="shop-profile-logout"
              onClick={async () => {
                try {
                  await api("/auth/logout", { method: "POST" });
                  router.replace(storeLink("/buyer/login", profile.id));
                  router.refresh();
                } catch (e) {
                  setError(
                    e instanceof Error ? e.message : "Не удалось выйти.",
                  );
                }
              }}
            >
              <LogOut size={16} />
              Выйти из аккаунта
            </button>
            <button
              type="button"
              className="shop-profile-logout"
              onClick={async () => {
                try {
                  await api("/me/sessions/revoke", { method: "POST" });
                  router.replace(storeLink("/buyer/login", profile.id));
                  router.refresh();
                } catch (e) {
                  setError(
                    e instanceof Error ? e.message : "Не удалось выйти.",
                  );
                }
              }}
            >
              <LogOut size={16} />
              Выйти на всех устройствах
            </button>
          </form>
        </section>
        <section className="shop-profile-card shop-profile-addresses">
          <h2>
            <MapPin size={16} />
            Адреса доставки
          </h2>
          <div
            className="shop-delivery-options"
            role="group"
            aria-label="Способ доставки"
          >
            {[
              { value: "pickup", label: "Пункт выдачи" },
              { value: "courier", label: "Курьер" },
            ].map((item) => (
              <label
                key={item.value}
                className={delivery === item.value ? "is-active" : ""}
              >
                <input
                  type="radio"
                  name="profile_delivery"
                  checked={delivery === item.value}
                  onChange={() => {
                    setDelivery(item.value);
                    setAdding(false);
                  }}
                />
                {item.label}
              </label>
            ))}
          </div>
          <div className="shop-address-list">
            {addresses
              .filter((item) => item.method === delivery)
              .map((item) => (
                <div className="shop-address-row" key={item.id}>
                  <MapPin size={18} />
                  <span>
                    {item.address}
                    {item.is_default && <small>По умолчанию</small>}
                  </span>
                  <Button
                    variant="ghost"
                    size="icon-sm"
                    aria-label={"Удалить адрес: " + item.address}
                    disabled={pending}
                    onClick={() => remove(item.id)}
                  >
                    <Trash2 size={16} />
                  </Button>
                </div>
              ))}
            {!addresses.some((item) => item.method === delivery) && (
              <div className="shop-profile-empty-address">Адресов пока нет</div>
            )}
          </div>
          {adding ? (
            <form className="shop-address-form" onSubmit={address}>
              <label className="shop-form-field">
                {delivery === "pickup"
                  ? "Адрес пункта выдачи"
                  : "Адрес доставки"}
                <Input name="address" required maxLength={500} autoFocus />
              </label>
              <label className="shop-check">
                <input name="default" type="checkbox" defaultChecked />
                Использовать по умолчанию
              </label>
              <div className="flex gap-2">
                <Button disabled={pending}>Сохранить</Button>
                <Button
                  type="button"
                  variant="outline"
                  onClick={() => setAdding(false)}
                >
                  Отмена
                </Button>
              </div>
            </form>
          ) : (
            <Button type="button" onClick={() => setAdding(true)}>
              <Plus size={16} />
              {delivery === "pickup"
                ? "Добавить пункт выдачи"
                : "Добавить адрес"}
            </Button>
          )}
        </section>
      </div>
    </>
  );
}
