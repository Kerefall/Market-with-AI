"use client";
import { SelectField } from "@/components/ui/select";

import { useState, type FormEvent } from "react";
import { Plus } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import { selectShop, saveStoreProfile, useMarket } from "@/lib/market-store";
import { api } from "@/lib/api";
import { SellerImagePicker } from "./image-picker";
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
  const [heroImage, setHeroImage] = useState<string>();
  const [footerImage, setFooterImage] = useState<string>();
  const currentLogo = logo ?? profile.logo ?? "";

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
      const saved = await saveStoreProfile({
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
        heroImage: heroImage ?? profile.heroImage ?? "",
        footerImage: footerImage ?? profile.footerImage ?? "",
      });
      setLogo(saved.logo ?? "");
      setHeroImage(saved.heroImage ?? "");
      setFooterImage(saved.footerImage ?? "");
      setMessage({
        text: saved.changesPending
          ? "Сохранено. Изменения появятся на витрине после проверки."
          : saved.status === "pending"
            ? "Профиль сохранён и отправлен на проверку."
            : "Профиль сохранён.",
      });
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
      {profile.status === "approved" &&
        (profile.changesPending || profile.changesReason) && (
          <div
            role="status"
            className="mb-4 rounded-lg border bg-white p-4 text-sm"
          >
            {profile.changesPending ? (
              <p>
                Изменения профиля на проверке. Пока покупатели видят прежнюю
                версию магазина.
              </p>
            ) : (
              <>
                <p className="font-medium text-destructive">
                  Модератор отклонил последние изменения, магазин работает в
                  прежнем виде
                </p>
                <p className="mt-1 whitespace-pre-line break-words">
                  Причина: {profile.changesReason}
                </p>
              </>
            )}
          </div>
        )}
      {(profile.status === "rejected" || profile.status === "blocked") && (
        <div
          role="status"
          className="mb-4 rounded-lg border border-destructive/30 bg-white p-4 text-sm"
        >
          <p className="font-medium text-destructive">
            {profile.status === "blocked"
              ? "Магазин заблокирован, его товары не видны покупателям"
              : "Модератор отклонил магазин"}
          </p>
          {profile.rejectionReason && (
            <p className="mt-1 whitespace-pre-line break-words">
              Причина: {profile.rejectionReason}
            </p>
          )}
          {profile.status === "rejected" && (
            <p className="seller-muted mt-1">
              Исправьте профиль и сохраните его: магазин снова уйдёт на
              проверку.
            </p>
          )}
        </div>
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
                <div className="seller-store-images">
                  <SellerImagePicker
                    label="Логотип"
                    showReplace
                    square
                    value={currentLogo}
                    onChange={setLogo}
                    disabled={reading || saving}
                    onReadingChange={setReading}
                    onError={(text) => setMessage({ text, error: true })}
                  />
                  <SellerImagePicker
                    label="Картинка на главной"
                    showReplace
                    value={heroImage ?? profile.heroImage ?? ""}
                    onChange={setHeroImage}
                    disabled={reading || saving}
                    onReadingChange={setReading}
                    onError={(text) => setMessage({ text, error: true })}
                  />
                  <SellerImagePicker
                    label="Картинка в нижнем блоке"
                    showReplace
                    value={footerImage ?? profile.footerImage ?? ""}
                    onChange={setFooterImage}
                    disabled={reading || saving}
                    onReadingChange={setReading}
                    onError={(text) => setMessage({ text, error: true })}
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
                    <SelectField
                      className="seller-select"
                      name="legalForm"
                      defaultValue={profile.legalForm ?? ""}
                    >
                      <option value="">Выберите</option>
                      <option>ИП</option>
                      <option>ООО</option>
                      <option>Самозанятый</option>
                    </SelectField>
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
                        setHeroImage(undefined);
                        setFooterImage(undefined);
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
              {profile.status === "rejected"
                ? "Сохранить и отправить на проверку"
                : "Сохранить"}
            </Button>
            <Button
              type="reset"
              variant="outline"
              disabled={reading || saving}
              onClick={() => {
                setLogo(undefined);
                setHeroImage(undefined);
                setFooterImage(undefined);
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
              setHeroImage(undefined);
              setFooterImage(undefined);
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
