"use client";
import { useEffect, useState, type FormEvent } from "react";
import Image from "next/image";
import { DropdownMenu } from "radix-ui";
import { Plus, CalendarDays } from "lucide-react";
import { api, uploadImage } from "@/lib/api";
import { useMarket, formatPrice } from "@/lib/market-store";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { DatePicker } from "@/components/ui/date-picker";
import { Badge, FormDialog, Panel, RowMenu } from "./seller-ui";
import { SellerImagePicker } from "./image-picker";
import { promoDate } from "./promo-editor";
type Entry = {
  id: number;
  name: string;
  cover_image_url?: string;
  product_ids: number[];
  active: boolean;
  status?: "pending" | "published" | "rejected";
  reason?: string;
  discount_percent?: number;
  starts_at?: string;
  ends_at?: string;
};
function local(value: string) {
  const d = new Date(value);
  return new Date(d.getTime() - d.getTimezoneOffset() * 60000)
    .toISOString()
    .slice(0, 16);
}
export function MerchandisePromotions({
  kind,
}: {
  kind: "collections" | "discounts";
}) {
  const { profile } = useMarket();
  return <MerchandiseView key={kind + profile.id} kind={kind} />;
}
function MerchandiseView({ kind }: { kind: "collections" | "discounts" }) {
  const { hasShop } = useMarket();
  const discount = kind === "discounts";
  const endpoint = "/seller/" + kind;
  const [items, setItems] = useState<Entry[] | null>(null);
  const [editing, setEditing] = useState<Partial<Entry> | null>(null);
  const [removing, setRemoving] = useState<Entry | null>(null);
  const [pending, setPending] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    if (!hasShop) return;
    const controller = new AbortController();
    api<Entry[]>(endpoint, { signal: controller.signal })
      .then(setItems)
      .catch((e) => {
        if (!controller.signal.aborted) setError(e.message);
      });
    return () => controller.abort();
  }, [hasShop, endpoint]);
  useEffect(() => {
    const timer = window.setInterval(() => {
      if (!document.hidden) setNow(Date.now());
    }, 1000);
    return () => window.clearInterval(timer);
  }, []);
  async function reload() {
    setItems(await api<Entry[]>(endpoint));
  }
  async function save(value: Partial<Entry>) {
    setPending(true);
    setError("");
    try {
      const cover = await uploadImage(value.cover_image_url ?? "");
      await api(endpoint + (editing?.id ? "/" + editing.id : ""), {
        method: editing?.id ? "PATCH" : "POST",
        body: JSON.stringify({ ...value, cover_image_url: cover }),
      });
      await reload();
      setEditing(null);
      setNotice(discount ? "Скидка сохранена." : "Подборка сохранена. Новые тексты и обложка появятся после проверки.");
    } catch (e) {
      setError(e instanceof Error ? e.message : "Не удалось сохранить.");
    } finally {
      setPending(false);
    }
  }
  async function toggle(item: Entry) {
    setPending(true);
    setError("");
    try {
      await api(endpoint + "/" + item.id, {
        method: "PATCH",
        body: JSON.stringify({ ...item, active: !item.active }),
      });
      await reload();
    } catch (e) {
      setError(e instanceof Error ? e.message : "Не удалось изменить статус.");
    } finally {
      setPending(false);
    }
  }
  function edit(item: Partial<Entry>) {
    setEditing(item);
    setError("");
    setNotice("");
  }
  return (
    <>
      <div className="seller-promotion-toolbar">
        <p className="seller-muted">
          {discount
            ? "Скидка применяется к выбранным товарам автоматически, без промокода"
            : "Включённые подборки появятся в каталоге магазина после проверки"}
        </p>
        <Button disabled={!hasShop || pending} onClick={() => edit({})}>
          <Plus size={16} />
          {discount ? "Создать скидку" : "Создать подборку"}
        </Button>
      </div>
      {error && !editing && !removing && (
        <p className="text-destructive mb-4" role="alert">
          {error}
        </p>
      )}
      {notice && (
        <p className="text-primary mb-4" role="status">
          {notice}
        </p>
      )}
      <div className="promotion-cards">
        {items?.map((item) => {
          const scheduled =
            discount &&
            item.active &&
            new Date(item.starts_at!).getTime() > now;
          const expired = discount && new Date(item.ends_at!).getTime() <= now;
          const active =
            item.active &&
            !scheduled &&
            !expired &&
            (discount || item.status === "published");
          return (
            <Panel key={item.id}>
              <div className="promotion-card">
                <div className="flex justify-between gap-3">
                  <Badge>{discount ? "Скидка на товары" : "Подборка"}</Badge>
                  <Badge tone={active ? "green" : "gray"}>
                    {!discount && item.status === "pending"
                      ? "На проверке"
                      : !discount && item.status === "rejected"
                        ? "Отклонена"
                        : active
                          ? "Активный"
                          : "Неактивный"}
                  </Badge>
                </div>
                <p className="seller-muted">{item.name}</p>
                {!discount && item.status === "rejected" && item.reason && (
                  <p className="text-destructive text-sm break-words">
                    Причина: {item.reason}
                  </p>
                )}
                {discount ? (
                  <h2>−{item.discount_percent}%</h2>
                ) : (
                  <>
                    {item.cover_image_url && (
                      <div className="seller-merchandise-cover">
                        <Image
                          src={item.cover_image_url}
                          alt={item.name}
                          fill
                          unoptimized
                        />
                      </div>
                    )}
                  </>
                )}
                {discount && (
                  <div className="seller-promo-period">
                    <CalendarDays size={16} />
                    <div>
                      {scheduled && <strong>Запланирована</strong>}
                      <p>С {promoDate(item.starts_at!)}</p>
                      <p>До {promoDate(item.ends_at!)}</p>
                      {expired && <p>Период действия закончился</p>}
                    </div>
                  </div>
                )}
                <p className="seller-merchandise-count">
                  Выбрано товаров: {item.product_ids.length}
                </p>
                <div className="promotion-card-bottom">
                  <button
                    disabled={pending}
                    onClick={() => (expired ? edit(item) : void toggle(item))}
                  >
                    {expired
                      ? "Изменить период"
                      : item.active
                        ? "Выключить"
                        : "Включить"}
                  </button>
                  <RowMenu label={item.name}>
                    <DropdownMenu.Item
                      className="seller-menu-item"
                      onSelect={() => edit(item)}
                    >
                      Редактировать
                    </DropdownMenu.Item>
                    <DropdownMenu.Item
                      className="seller-menu-item"
                      disabled={pending}
                      onSelect={() => {
                        setRemoving(item);
                        setError("");
                      }}
                    >
                      Удалить
                    </DropdownMenu.Item>
                  </RowMenu>
                </div>
              </div>
            </Panel>
          );
        })}
        {items === null && !error && (
          <Panel>
            <div className="p-6 seller-muted" role="status">
              Загрузка...
            </div>
          </Panel>
        )}
        {items?.length === 0 && (
          <Panel>
            <div className="seller-promo-empty">
              <h2>{discount ? "Скидок пока нет" : "Подборок пока нет"}</h2>
              <p className="seller-muted">
                {discount
                  ? "Выберите товары, размер скидки и период действия"
                  : "Добавьте товары в первую подборку вашего магазина"}
              </p>
            </div>
          </Panel>
        )}
      </div>
      <FormDialog
        open={editing !== null}
        onOpenChange={(open) => {
          if (!open && !pending) setEditing(null);
        }}
        title={
          (editing?.id ? "Редактировать " : "Создать ") +
          (discount ? "скидку" : "подборку")
        }
        description={
          discount
            ? "Из нескольких действующих скидок на один товар применяется наибольшая."
            : "Подборки выводятся в каталоге по две в ряд. Можно загрузить обложку или использовать фото первого товара."
        }
        className="seller-promo-dialog"
      >
        {editing && (
          <MerchandiseEditor
            key={editing.id ?? "new"}
            initial={editing}
            discount={discount}
            pending={pending}
            error={error}
            onSave={save}
            onCancel={() => setEditing(null)}
          />
        )}
      </FormDialog>
      <FormDialog
        open={removing !== null}
        onOpenChange={(open) => {
          if (!open && !pending) setRemoving(null);
        }}
        title={discount ? "Удалить скидку?" : "Удалить подборку?"}
        description={removing?.name ?? ""}
      >
        {error && (
          <p role="alert" className="text-destructive mt-3">
            {error}
          </p>
        )}
        <div className="seller-form-actions">
          <Button
            disabled={pending}
            onClick={async () => {
              if (!removing) return;
              setPending(true);
              setError("");
              try {
                await api(endpoint + "/" + removing.id, { method: "DELETE" });
                await reload();
                setRemoving(null);
              } catch (e) {
                setError(
                  e instanceof Error ? e.message : "Не удалось удалить.",
                );
              } finally {
                setPending(false);
              }
            }}
          >
            Удалить
          </Button>
          <Button
            variant="outline"
            disabled={pending}
            onClick={() => setRemoving(null)}
          >
            Отмена
          </Button>
        </div>
      </FormDialog>
    </>
  );
}
function MerchandiseEditor({
  initial,
  discount,
  pending,
  error,
  onSave,
  onCancel,
}: {
  initial: Partial<Entry>;
  discount: boolean;
  pending: boolean;
  error: string;
  onSave: (value: Partial<Entry>) => Promise<void>;
  onCancel: () => void;
}) {
  const { products } = useMarket();
  const [name, setName] = useState(initial.name ?? "");
  const [cover, setCover] = useState(initial.cover_image_url ?? "");
  const [reading, setReading] = useState(false);
  const [localError, setError] = useState("");
  const [ids, setIDs] = useState<number[]>(
    (initial.product_ids ?? []).filter((id) =>
      products.some((product) => Number(product.id) === id),
    ),
  );
  const [query, setQuery] = useState("");
  const [percent, setPercent] = useState(
    String(initial.discount_percent ?? 10),
  );
  const [start, setStart] = useState(() =>
    local(initial.starts_at ?? new Date().toISOString()),
  );
  const [end, setEnd] = useState(() =>
    local(
      initial.ends_at ?? new Date(Date.now() + 30 * 86400000).toISOString(),
    ),
  );
  const [active, setActive] = useState(initial.active ?? true);
  async function submit(event: FormEvent) {
    event.preventDefault();
    setError("");
    if (!ids.length) {
      setError("Выберите хотя бы один товар.");
      return;
    }
    if (discount && (!start || !end || new Date(end) <= new Date(start))) {
      setError("Укажите дату и время окончания позже начала.");
      return;
    }
    await onSave({
      name: name.trim(),
      cover_image_url: cover,
      product_ids: ids,
      active,
      ...(discount
        ? {
            discount_percent: Number(percent),
            starts_at: new Date(start).toISOString(),
            ends_at: new Date(end).toISOString(),
          }
        : {}),
    });
  }
  const available = products.filter((p) =>
    p.name
      .toLocaleLowerCase("ru-RU")
      .includes(query.toLocaleLowerCase("ru-RU")),
  );
  return (
    <form className="seller-promo-form" onSubmit={submit}>
      <div className="seller-promo-fields">
        <fieldset disabled={pending || reading}>
          <section>
            <label className="seller-field">
              Название
              <Input
                value={name}
                onChange={(event) => setName(event.target.value)}
                required
                maxLength={100}
                placeholder={
                  discount
                    ? "Например, скидка на садовые инструменты"
                    : "Например, всё для дачи"
                }
              />
            </label>
            {discount && (
              <label className="seller-field">
                Скидка, %
                <Input
                  type="number"
                  value={percent}
                  onChange={(event) => setPercent(event.target.value)}
                  required
                  min={1}
                  max={100}
                />
              </label>
            )}
          </section>
          {discount && (
            <section>
              <h3>Период действия</h3>
              <div className="seller-fields">
                <label className="seller-field">
                  С какого числа
                  <DatePicker
                    type="datetime-local"
                    value={start}
                    onChange={(event) => setStart(event.target.value)}
                    required
                  />
                </label>
                <label className="seller-field">
                  По какое число
                  <DatePicker
                    type="datetime-local"
                    value={end}
                    onChange={(event) => setEnd(event.target.value)}
                    required
                  />
                </label>
              </div>
              <p className="seller-muted">
                Будущая дата запуска запланирует скидку автоматически.
              </p>
            </section>
          )}
          <section>
            <h3>Товары · выбрано {ids.length} / 200</h3>
            <Input
              aria-label="Поиск товаров для акции"
              placeholder="Найти товар"
              value={query}
              onChange={(event) => setQuery(event.target.value)}
            />
            <div className="seller-merchandise-products">
              {available.map((product) => (
                <label key={product.id} className="seller-merchandise-product">
                  <input
                    type="checkbox"
                    checked={ids.includes(Number(product.id))}
                    disabled={
                      !ids.includes(Number(product.id)) && ids.length >= 200
                    }
                    onChange={(event) =>
                      setIDs((current) =>
                        event.target.checked
                          ? [...current, Number(product.id)]
                          : current.filter((id) => id !== Number(product.id)),
                      )
                    }
                  />
                  <span>
                    <strong>{product.name}</strong>
                    <small>
                      {formatPrice(product.price)} ·{" "}
                      {product.status === "published"
                        ? "Опубликован"
                        : "Ещё не опубликован"}
                    </small>
                  </span>
                </label>
              ))}
              {!available.length && (
                <p className="seller-muted">Товары не найдены</p>
              )}
            </div>
            <p className="seller-muted">
              Покупателям доступны только опубликованные товары.
            </p>
          </section>
          <label className="seller-promo-active">
            <input
              type="checkbox"
              checked={active}
              onChange={(event) => setActive(event.target.checked)}
            />
            <span>
              {discount ? "Включить скидку" : "Показывать подборку в каталоге"}
            </span>
          </label>
        </fieldset>
      </div>
      <aside
        className={
          "seller-promo-preview" +
          (!discount ? " seller-merchandise-upload" : "")
        }
      >
        {!discount ? (
          <SellerImagePicker
            label="Обложка подборки"
            value={cover}
            onChange={setCover}
            disabled={pending || reading}
            onReadingChange={setReading}
            onError={setError}
          />
        ) : (
          <>
            <span className="seller-eyebrow">Предпросмотр</span>
            <strong>−{percent || 0}%</strong>
          </>
        )}
        <h3>{name || "Название"}</h3>
        <p>Выбрано товаров: {ids.length}</p>
        {discount && (
          <dl>
            <div>
              <dt>Начало</dt>
              <dd>{promoDate(start)}</dd>
            </div>
            <div>
              <dt>Окончание</dt>
              <dd>{promoDate(end)}</dd>
            </div>
          </dl>
        )}
      </aside>
      <footer className="seller-promo-footer">
        {(localError || error) && (
          <p role="alert" className="text-destructive">
            {localError || error}
          </p>
        )}
        <div>
          <Button
            type="button"
            variant="outline"
            disabled={pending || reading}
            onClick={onCancel}
          >
            Отмена
          </Button>
          <Button disabled={pending || reading}>
            {pending
              ? "Сохранение..."
              : initial.id
                ? "Сохранить изменения"
                : discount
                  ? "Создать скидку"
                  : "Создать подборку"}
          </Button>
        </div>
      </footer>
    </form>
  );
}
