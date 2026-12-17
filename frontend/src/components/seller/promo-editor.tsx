"use client";

import { useState, type FormEvent } from "react";
import { CalendarDays, TicketPercent } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { DatePicker } from "@/components/ui/date-picker";
import { formatPrice } from "@/lib/market-store";

export type Promo = {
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
export type PromoInput = Omit<Promo, "id" | "used_count">;
export function promoState(item: Promo, now: number) {
  if (!item.active) return "disabled";
  if (new Date(item.ends_at).getTime() <= now) return "expired";
  if (item.used_count >= item.usage_limit) return "exhausted";
  if (new Date(item.starts_at).getTime() > now) return "scheduled";
  return "active";
}
export function promoDate(value: string) {
  const date = new Date(value);
  if (!Number.isFinite(date.getTime())) return "Дата не выбрана";
  return date.toLocaleString("ru-RU", {
    day: "numeric",
    month: "short",
    year: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  });
}
function localTime(value: string) {
  const date = new Date(value);
  return new Date(date.getTime() - date.getTimezoneOffset() * 60000)
    .toISOString()
    .slice(0, 16);
}
export function PromoEditor({
  initial,
  pending,
  error,
  now,
  onSave,
  onCancel,
}: {
  initial: Partial<Promo>;
  pending: boolean;
  error: string;
  now: number;
  onSave: (value: PromoInput) => Promise<void>;
  onCancel: () => void;
}) {
  const [draft, setDraft] = useState(() => ({
    name: initial.name ?? "",
    code: initial.code ?? "",
    discount_percent: String(initial.discount_percent ?? 10),
    min_amount: String(initial.min_amount ?? 0),
    usage_limit: String(initial.usage_limit ?? 100),
    starts_at: localTime(initial.starts_at ?? new Date().toISOString()),
    ends_at: localTime(
      initial.ends_at ?? new Date(Date.now() + 30 * 86400000).toISOString(),
    ),
    active: initial.active ?? true,
  }));
  const [validation, setValidation] = useState("");
  function field(key: keyof typeof draft, value: string | boolean) {
    setDraft((current) => ({ ...current, [key]: value }));
    setValidation("");
  }
  const scheduled = new Date(draft.starts_at).getTime() > now;
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const start = new Date(draft.starts_at);
    const end = new Date(draft.ends_at);
    if (
      !Number.isFinite(start.getTime()) ||
      !Number.isFinite(end.getTime()) ||
      end <= start
    ) {
      setValidation("Укажите дату и время окончания позже начала.");
      return;
    }
    await onSave({
      ...draft,
      code: draft.code.trim().toUpperCase(),
      name: draft.name.trim(),
      starts_at: start.toISOString(),
      ends_at: end.toISOString(),
      discount_percent: Number(draft.discount_percent),
      min_amount: Number(draft.min_amount),
      usage_limit: Number(draft.usage_limit),
    });
  }
  return (
    <form className="seller-promo-form" onSubmit={submit}>
      <div className="seller-promo-fields">
        <fieldset disabled={pending}>
          <section>
            <h3>Основная информация</h3>
            <label className="seller-field">
              Название
              <Input
                name="name"
                placeholder="Например, скидка для новых покупателей"
                value={draft.name}
                onChange={(event) => field("name", event.target.value)}
                required
                maxLength={100}
              />
            </label>
            <div className="seller-fields">
              <label className="seller-field">
                Промокод
                <Input
                  name="code"
                  placeholder="WELCOME10"
                  value={draft.code}
                  onChange={(event) =>
                    field("code", event.target.value.toUpperCase())
                  }
                  pattern="[A-Za-z0-9_-]{1,32}"
                  required
                  maxLength={32}
                />
                <small>Латинские буквы, цифры, дефис или подчёркивание</small>
              </label>
              <label className="seller-field">
                Скидка, %
                <Input
                  type="number"
                  name="discount_percent"
                  value={draft.discount_percent}
                  onChange={(event) =>
                    field("discount_percent", event.target.value)
                  }
                  min={1}
                  max={100}
                  required
                />
              </label>
            </div>
          </section>
          <section>
            <h3>Период действия</h3>
            <p className="seller-muted">
              Для отложенного запуска выберите дату и время в будущем.
            </p>
            <div className="seller-fields">
              <label className="seller-field">
                С какого числа
                <DatePicker
                  type="datetime-local"
                  name="starts_at"
                  value={draft.starts_at}
                  onChange={(event) => field("starts_at", event.target.value)}
                  required
                />
              </label>
              <label className="seller-field">
                По какое число
                <DatePicker
                  type="datetime-local"
                  name="ends_at"
                  value={draft.ends_at}
                  onChange={(event) => field("ends_at", event.target.value)}
                  required
                />
              </label>
            </div>
          </section>
          <section>
            <h3>Условия использования</h3>
            <div className="seller-fields">
              <label className="seller-field">
                Минимальная сумма заказа, ₽
                <Input
                  type="number"
                  name="min_amount"
                  value={draft.min_amount}
                  onChange={(event) => field("min_amount", event.target.value)}
                  min={0}
                  step="0.01"
                  required
                />
                <small>0 — без ограничения по сумме</small>
              </label>
              <label className="seller-field">
                Лимит использований
                <Input
                  type="number"
                  name="usage_limit"
                  value={draft.usage_limit}
                  onChange={(event) => field("usage_limit", event.target.value)}
                  min={1}
                  max={1000000}
                  required
                />
                <small>Всего применений во всех заказах</small>
              </label>
            </div>
          </section>
          <label className="seller-promo-active">
            <input
              type="checkbox"
              checked={draft.active}
              onChange={(event) => field("active", event.target.checked)}
            />
            <span>
              Включить промокод
              <small>
                {draft.active
                  ? scheduled
                    ? "Запустится автоматически в указанное время"
                    : "Будет доступен в указанный период"
                  : "Сохранится неактивным до включения"}
              </small>
            </span>
          </label>
        </fieldset>
      </div>
      <aside className="seller-promo-preview">
        <span className="seller-eyebrow">Предпросмотр</span>
        <TicketPercent size={26} />
        <h3>{draft.code || "ПРОМОКОД"}</h3>
        <p>{draft.name || "Название промокода"}</p>
        <strong>{draft.discount_percent || 0}%</strong>
        <p>на заказ от {formatPrice(Number(draft.min_amount) || 0)}</p>
        <hr />
        <p>
          <CalendarDays size={15} />
          {!draft.active
            ? "Неактивный"
            : scheduled
              ? "Запланирован"
              : new Date(draft.ends_at).getTime() <= now
                ? "Неактивный"
                : "Активный"}
        </p>
        <dl>
          <div>
            <dt>Начало</dt>
            <dd>{promoDate(draft.starts_at)}</dd>
          </div>
          <div>
            <dt>Окончание</dt>
            <dd>{promoDate(draft.ends_at)}</dd>
          </div>
          <div>
            <dt>Использовано</dt>
            <dd>
              {initial.used_count ?? 0} / {draft.usage_limit || 0}
            </dd>
          </div>
        </dl>
      </aside>
      <footer className="seller-promo-footer">
        {(validation || error) && (
          <p className="text-destructive" role="alert">
            {validation || error}
          </p>
        )}
        <div>
          <Button
            type="button"
            variant="outline"
            disabled={pending}
            onClick={onCancel}
          >
            Отмена
          </Button>
          <Button disabled={pending}>
            {pending
              ? "Сохранение..."
              : initial.id
                ? "Сохранить изменения"
                : draft.active && scheduled
                  ? "Запланировать промокод"
                  : "Создать промокод"}
          </Button>
        </div>
      </footer>
    </form>
  );
}
