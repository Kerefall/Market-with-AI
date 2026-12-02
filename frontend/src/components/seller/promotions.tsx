"use client";
import { useCallback, useEffect, useState, type FormEvent } from "react";
import { DropdownMenu } from "radix-ui";
import { Plus } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { api } from "@/lib/api";
import { formatPrice, useMarket } from "@/lib/market-store";
import { Badge, FormDialog, PageHeader, Panel, RowMenu } from "./seller-ui";
type Promo = {
  id: number;
  name: string;
  code: string;
  discount_percent: number;
  min_amount: number;
  starts_at: string;
  ends_at: string;
  usage_limit: number;
  used_count: number;
  active: boolean;
};
function localTime(value: string) {
  const date = new Date(value);
  return new Date(date.getTime() - date.getTimezoneOffset() * 60000)
    .toISOString()
    .slice(0, 16);
}
export function Promotions() {
  const { profile, hasShop } = useMarket();
  const [items, setItems] = useState<Promo[]>([]);
  const [now] = useState(() => new Date());

  const [editing, setEditing] = useState<Partial<Promo> | null>(null);
  const [removing, setRemoving] = useState<Promo | null>(null);
  const [pending, setPending] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const load = useCallback(async () => {
    if (!hasShop) return;
    const data = await api<Promo[]>("/seller/promotions");
    setItems(data);
  }, [hasShop]);
  useEffect(() => {
    if (!hasShop) return;
    const controller = new AbortController();
    api<Promo[]>("/seller/promotions", { signal: controller.signal })
      .then(setItems)
      .catch((e) => {
        if (!controller.signal.aborted) setError(e.message);
      });
    return () => controller.abort();
  }, [hasShop, profile.id]);
  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    setPending(true);
    setError("");
    try {
      await api("/seller/promotions" + (editing?.id ? "/" + editing.id : ""), {
        method: editing?.id ? "PATCH" : "POST",
        body: JSON.stringify({
          name: data.get("name"),
          code: data.get("code"),
          discount_percent: Number(data.get("discount_percent")),
          min_amount: Number(data.get("min_amount")),
          starts_at: new Date(String(data.get("starts_at"))).toISOString(),
          ends_at: new Date(String(data.get("ends_at"))).toISOString(),
          usage_limit: Number(data.get("usage_limit")),
          active: data.get("active") === "on",
        }),
      });
      await load();
      setEditing(null);
      setNotice("Промокод сохранён.");
    } catch (e) {
      setError(
        e instanceof Error ? e.message : "Не удалось сохранить промокод.",
      );
    } finally {
      setPending(false);
    }
  }
  async function toggle(item: Promo) {
    setPending(true);
    setError("");
    try {
      const { id, ...body } = item;
      await api("/seller/promotions/" + id, {
        method: "PATCH",
        body: JSON.stringify({ ...body, active: !item.active }),
      });
      await load();
    } catch (e) {
      setError(
        e instanceof Error ? e.message : "Не удалось изменить промокод.",
      );
    } finally {
      setPending(false);
    }
  }
  return (
    <>
      <PageHeader
        eyebrow="Развитие магазина"
        title="Продвижение"
        description="Промокоды и скидки для покупателей"
      >
        <Button
          disabled={!hasShop}
          onClick={() => {
            setEditing({
              starts_at: new Date().toISOString(),
              ends_at: new Date(Date.now() + 30 * 86400000).toISOString(),
            });
            setError("");
          }}
        >
          <Plus size={16} />
          Создать акцию
        </Button>
      </PageHeader>
      {error && (
        <p className="text-destructive mb-4" role="alert">
          {error}
        </p>
      )}
      {notice && (
        <p role="status" className="text-primary mb-4">
          {notice}
        </p>
      )}
      <div className="promotion-cards">
        {items.map((item) => (
          <Panel key={item.id}>
            <div className="promotion-card">
              <div className="flex justify-between gap-3">
                <Badge>Промокод</Badge>
                <Badge
                  tone={
                    !item.active
                      ? "gray"
                      : new Date(item.starts_at) > now
                        ? "yellow"
                        : new Date(item.ends_at) < now
                          ? "gray"
                          : "green"
                  }
                >
                  {!item.active
                    ? "Приостановлен"
                    : new Date(item.ends_at) < now
                      ? "Завершён"
                      : new Date(item.starts_at) > now
                        ? "Запланирован"
                        : "Активный"}
                </Badge>
              </div>
              <p className="seller-muted">{item.name}</p>
              <h2>{item.code}</h2>
              <p>
                {item.discount_percent}% на заказ от{" "}
                {formatPrice(item.min_amount)} · до{" "}
                {new Date(item.ends_at).toLocaleDateString("ru-RU")}
              </p>
              <div className="promotion-card-bottom">
                <strong>
                  Использований: {item.used_count} / {item.usage_limit}
                </strong>
                <button disabled={pending} onClick={() => void toggle(item)}>
                  {item.active
                    ? new Date(item.starts_at) > now
                      ? "Отменить запуск"
                      : "Приостановить"
                    : "Возобновить"}
                </button>
                <RowMenu label={"Промокод: " + item.code}>
                  <DropdownMenu.Item
                    className="seller-menu-item"
                    onSelect={() => {
                      setEditing(item);
                      setError("");
                    }}
                  >
                    Редактировать
                  </DropdownMenu.Item>
                  <DropdownMenu.Item
                    className="seller-menu-item"
                    onSelect={() => setRemoving(item)}
                  >
                    Удалить
                  </DropdownMenu.Item>
                </RowMenu>
              </div>
            </div>
          </Panel>
        ))}
        {!items.length && (
          <Panel>
            <div className="p-6 seller-muted">Промокодов пока нет</div>
          </Panel>
        )}
      </div>
      <FormDialog
        open={editing !== null}
        onOpenChange={(value) => {
          if (!value && !pending) setEditing(null);
        }}
        title={editing?.id ? "Редактировать промокод" : "Создать промокод"}
        description="Скидка применяется при оформлении заказа в вашем магазине."
      >
        {editing && (
          <form
            key={editing.id ?? "new"}
            className="admin-detail promo-form"
            onSubmit={save}
          >
            <label className="seller-field">
              Название
              <Input
                name="name"
                defaultValue={editing.name}
                required
                maxLength={100}
              />
            </label>
            <div className="seller-fields">
              <label className="seller-field">
                Промокод
                <Input
                  name="code"
                  defaultValue={editing.code}
                  required
                  pattern="[A-Za-z0-9_-]{1,32}"
                  maxLength={32}
                />
              </label>
              <label className="seller-field">
                Скидка, %
                <Input
                  type="number"
                  name="discount_percent"
                  defaultValue={editing.discount_percent ?? 10}
                  min={1}
                  max={100}
                  required
                />
              </label>
              <label className="seller-field">
                Минимальная сумма, ₽
                <Input
                  type="number"
                  name="min_amount"
                  defaultValue={editing.min_amount ?? 0}
                  min={0}
                  step="0.01"
                  required
                />
              </label>
              <label className="seller-field">
                Лимит использований
                <Input
                  type="number"
                  name="usage_limit"
                  defaultValue={editing.usage_limit ?? 100}
                  min={1}
                  max={1000000}
                  required
                />
              </label>
              <label className="seller-field">
                Начало
                <Input
                  type="datetime-local"
                  name="starts_at"
                  defaultValue={localTime(
                    editing.starts_at ?? now.toISOString(),
                  )}
                  required
                />
              </label>
              <label className="seller-field">
                Окончание
                <Input
                  type="datetime-local"
                  name="ends_at"
                  defaultValue={localTime(editing.ends_at ?? now.toISOString())}
                  required
                />
              </label>
            </div>
            <label className="flex gap-2">
              <input
                type="checkbox"
                name="active"
                defaultChecked={editing.active ?? true}
              />
              Активен
            </label>
            {error && (
              <p role="alert" className="text-destructive">
                {error}
              </p>
            )}
            <div className="flex gap-2">
              <Button disabled={pending}>Сохранить</Button>
              <Button
                type="button"
                variant="outline"
                disabled={pending}
                onClick={() => setEditing(null)}
              >
                Отмена
              </Button>
            </div>
          </form>
        )}
      </FormDialog>
      <FormDialog
        open={Boolean(removing)}
        onOpenChange={(value) => {
          if (!value && !pending) setRemoving(null);
        }}
        title="Удалить промокод?"
        description={removing?.code ?? ""}
      >
        <Button
          className="mt-4"
          disabled={pending}
          onClick={async () => {
            if (!removing) return;
            setPending(true);
            try {
              await api("/seller/promotions/" + removing.id, {
                method: "DELETE",
              });
              setRemoving(null);
              await load();
            } catch (e) {
              setError(
                e instanceof Error ? e.message : "Не удалось удалить промокод.",
              );
            } finally {
              setPending(false);
            }
          }}
        >
          Удалить
        </Button>
      </FormDialog>
    </>
  );
}
