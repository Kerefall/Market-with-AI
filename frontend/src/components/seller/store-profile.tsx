"use client";

import Image from "next/image";
import { useRef, useState, type ChangeEvent, type FormEvent } from "react";
import { Plus, Store, X } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import { selectShop, saveStoreProfile, useMarket } from "@/lib/market-store";
import { api } from "@/lib/api";
import { readImage } from "@/lib/read-image";
import { FormDialog, PageHeader, Panel } from "./seller-ui";

export function StoreProfileForm() {
  const { profile } = useMarket();
  return <StoreProfileEditor key={profile.id ?? "new"} />;
}
function StoreProfileEditor() {
  const { profile, ready, shops } = useMarket();
  const [adding, setAdding] = useState(false);
  const [message, setMessage] = useState<{ text: string; error?: boolean }>();
  const [logo, setLogo] = useState<string>();
  const [saving, setSaving] = useState(false);
  const [reading, setReading] = useState(false);
  const fileInput = useRef<HTMLInputElement>(null);
  const currentLogo = logo ?? profile.logo ?? "";

  async function changeLogo(event: ChangeEvent<HTMLInputElement>) {
    const file = event.target.files?.[0];
    if (!file) return;
    event.target.value = "";
    setReading(true);
    setMessage(undefined);
    try {
      setLogo(await readImage(file));
    } catch (error) {
      setMessage({
        error: true,
        text:
          error instanceof Error
            ? error.message
            : "Не удалось прочитать логотип.",
      });
    } finally {
      setReading(false);
    }
  }

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    const value = (name: string) => String(data.get(name) ?? "").trim();
    if (!value("name")) {
      setMessage({ error: true, text: "Введите название магазина." });
      return;
    }
    setSaving(true);
    try {
      await saveStoreProfile({
        ...profile,
        name: value("name"),
        description: value("description"),
        phone: value("phone"),
        email: value("email"),
        legalForm: value("legalForm"),
        legalName: value("legalName"),
        taxId: value("taxId"),
        address: value("address"),
        bankAccount: value("bankAccount"),
        logo: currentLogo,
      });
      setMessage({ text: "Профиль сохранён." });
    } catch (error) {
      setMessage({
        text:
          error instanceof Error
            ? error.message
            : "Не удалось сохранить профиль.",
        error: true,
      });
    } finally {
      setSaving(false);
    }
  }

  return (
    <>
      <PageHeader
        eyebrow="Профиль и магазины"
        title="Мои магазины"
        description="Профиль магазина, контакты, реквизиты и переключение между магазинами"
      >
        <Button onClick={() => setAdding(true)}>
          <Plus size={16} />
          Добавить магазин
        </Button>
      </PageHeader>
      {profile.status === "pending" && (
        <p
          role="status"
          className="mb-4 rounded-lg border bg-white p-4 text-sm"
        >
          Магазин ожидает модерации. После одобрения его товары смогут
          появляться на витрине.
        </p>
      )}
      {!ready ? (
        <p role="status" className="seller-muted">
          Загрузка профиля…
        </p>
      ) : (
        <form
          key={profile.id ?? "new"}
          onSubmit={submit}
          onChange={() => setMessage(undefined)}
        >
          <div className="seller-store-layout">
            <Panel
              tools={
                <div>
                  <h2 className="seller-panel-title">Карточка магазина</h2>
                  <p className="seller-muted mt-1">
                    Информация отображается на публичной странице
                  </p>
                </div>
              }
            >
              <div className="seller-panel-body">
                <div className="mb-5 flex max-w-72 items-center gap-3 rounded-xl border p-2">
                  <span className="seller-store-avatar">
                    {currentLogo ? (
                      <Image
                        src={currentLogo}
                        width={36}
                        height={36}
                        alt="Логотип магазина"
                        unoptimized
                        className="h-9 w-9 rounded-md object-contain"
                      />
                    ) : (
                      <Store size={22} />
                    )}
                  </span>
                  <button
                    type="button"
                    className="flex-1 text-left"
                    disabled={reading || saving}
                    onClick={() => fileInput.current?.click()}
                  >
                    <span>Логотип</span>
                    <span className="seller-muted block text-xs">
                      {reading ? "Загрузка..." : "PNG, JPG, WebP"}
                    </span>
                  </button>
                  {currentLogo && (
                    <Button
                      type="button"
                      variant="ghost"
                      size="icon-sm"
                      disabled={reading || saving}
                      aria-label="Удалить логотип"
                      onClick={() => setLogo("")}
                    >
                      <X size={14} />
                    </Button>
                  )}
                  <input
                    ref={fileInput}
                    type="file"
                    accept="image/png,image/jpeg,image/webp"
                    onChange={changeLogo}
                    className="sr-only"
                    aria-label="Загрузить логотип магазина"
                    disabled={reading || saving}
                  />
                </div>
                <div className="seller-fields">
                  <label className="seller-field">
                    Название магазина *
                    <Input
                      name="name"
                      defaultValue={profile.name}
                      required
                      maxLength={100}
                      placeholder="Введите"
                    />
                  </label>
                  <label className="seller-field">
                    Контактный телефон
                    <Input
                      name="phone"
                      type="tel"
                      defaultValue={profile.phone}
                      maxLength={30}
                      placeholder="Введите"
                    />
                  </label>
                  <label className="seller-field">
                    Электронная почта
                    <Input
                      name="email"
                      type="email"
                      defaultValue={profile.email}
                      maxLength={254}
                      placeholder="Введите"
                    />
                  </label>
                  <label className="seller-field">
                    Организационно-правовая форма
                    <select
                      className="seller-select"
                      name="legalForm"
                      defaultValue={profile.legalForm ?? ""}
                    >
                      <option value="">Выберите</option>
                      <option>ИП</option>
                      <option>ООО</option>
                      <option>Самозанятый</option>
                    </select>
                  </label>
                  <label className="seller-field">
                    Юридическое наименование
                    <Input
                      name="legalName"
                      defaultValue={profile.legalName}
                      maxLength={200}
                      placeholder="Введите"
                    />
                  </label>
                  <label className="seller-field">
                    ИНН
                    <Input
                      name="taxId"
                      defaultValue={profile.taxId}
                      inputMode="numeric"
                      pattern="[0-9]{10}|[0-9]{12}"
                      maxLength={12}
                      title="10 или 12 цифр"
                      placeholder="Введите"
                    />
                  </label>
                  <label className="seller-field seller-field-wide">
                    Описание
                    <Textarea
                      name="description"
                      defaultValue={profile.description}
                      maxLength={1000}
                      placeholder="Введите"
                    />
                  </label>
                  <label className="seller-field">
                    Адрес
                    <Input
                      name="address"
                      defaultValue={profile.address}
                      maxLength={300}
                      placeholder="Введите"
                    />
                  </label>
                  <label className="seller-field">
                    Расчётный счёт
                    <Input
                      name="bankAccount"
                      defaultValue={profile.bankAccount}
                      pattern="[0-9]{20}"
                      inputMode="numeric"
                      maxLength={20}
                      title="20 цифр"
                      placeholder="Введите"
                    />
                  </label>
                </div>
              </div>
            </Panel>
            <aside className="seller-store-list">
              <Panel title="Магазины">
                <div className="p-4 seller-shop-list">
                  {shops.map((shop) => (
                    <button
                      type="button"
                      key={shop.id}
                      aria-pressed={shop.id === profile.id}
                      onClick={() => {
                        setLogo(undefined);
                        setMessage(undefined);
                        selectShop(shop.id!);
                      }}
                    >
                      {shop.name}
                    </button>
                  ))}
                </div>
              </Panel>
            </aside>
          </div>
          <div className="seller-form-actions">
            <Button type="submit" disabled={reading || saving}>
              Сохранить
            </Button>
            <Button
              type="reset"
              variant="outline"
              disabled={reading || saving}
              onClick={() => {
                setLogo(undefined);
                setMessage(undefined);
              }}
            >
              Отменить
            </Button>
          </div>
          {message && (
            <p
              className={
                "mt-3 " + (message.error ? "text-destructive" : "text-primary")
              }
              role={message.error ? "alert" : "status"}
            >
              {message.text}
            </p>
          )}
        </form>
      )}
      <FormDialog
        open={adding}
        onOpenChange={setAdding}
        title="Новый магазин"
        description="После создания магазин отправится на модерацию."
      >
        <form
          className="promo-form"
          onSubmit={async (event) => {
            event.preventDefault();
            const data = new FormData(event.currentTarget);
            setSaving(true);
            try {
              const shop = await api<{ id: number }>("/shop", {
                method: "POST",
                body: JSON.stringify({
                  name: data.get("name"),
                  description: data.get("description"),
                }),
              });
              setLogo(undefined);
              setAdding(false);
              selectShop(String(shop.id));
            } catch (e) {
              setMessage({
                error: true,
                text:
                  e instanceof Error
                    ? e.message
                    : "Не удалось создать магазин.",
              });
            } finally {
              setSaving(false);
            }
          }}
        >
          <label className="seller-field">
            Название
            <Input name="name" required maxLength={100} />
          </label>
          <label className="seller-field">
            Описание
            <Textarea name="description" maxLength={1000} />
          </label>
          {message?.error && (
            <p role="alert" className="text-destructive">
              {message.text}
            </p>
          )}
          <Button disabled={saving}>Создать магазин</Button>
        </form>
      </FormDialog>
    </>
  );
}
