"use client";
import { useCallback, useEffect, useState } from "react";
import { DropdownMenu } from "radix-ui";
import { CalendarDays, Plus, TicketPercent } from "lucide-react";
import { Button } from "@/components/ui/button";
import { api } from "@/lib/api";
import { formatPrice, useMarket } from "@/lib/market-store";
import { Badge, FormDialog, PageHeader, Panel, RowMenu } from "./seller-ui";
import { MerchandisePromotions } from "./merchandise-promotions";
import {
  PromoEditor,
  promoDate,
  promoState,
  type Promo,
  type PromoInput,
} from "./promo-editor";

export function Promotions() {
  const { profile } = useMarket();
  return <PromotionsPage key={profile.id ?? "empty"} />;
}
function PromotionsPage() {
  const [tab, setTab] = useState("promo");
  return (
    <>
      <PageHeader
        eyebrow="Развитие магазина"
        title="Продвижение"
        description="Промокоды, скидки на товары и подборки для каталога"
      />
      <div className="seller-promotion-tabs" aria-label="Виды продвижения">
        {[
          ["promo", "Промокоды"],
          ["discounts", "Скидки на товары"],
          ["collections", "Подборки"],
        ].map(([value, label]) => (
          <Button
            key={value}
            variant={tab === value ? "default" : "outline"}
            aria-pressed={tab === value}
            onClick={() => setTab(value)}
          >
            {label}
          </Button>
        ))}
      </div>
      {tab === "promo" ? (
        <PromotionsView />
      ) : (
        <MerchandisePromotions
          key={tab}
          kind={tab as "discounts" | "collections"}
        />
      )}
    </>
  );
}
function PromotionsView() {
  const { hasShop } = useMarket();
  const [items, setItems] = useState<Promo[] | null>(null);
  const [now, setNow] = useState(() => Date.now());
  const [filter, setFilter] = useState("all");
  const [editing, setEditing] = useState<Partial<Promo> | null>(null);
  const [removing, setRemoving] = useState<Promo | null>(null);
  const [pending, setPending] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const load = useCallback(async () => {
    if (!hasShop) return;
    setItems(await api<Promo[]>("/seller/promotions"));
  }, [hasShop]);
  useEffect(() => {
    if (!hasShop) return;
    const controller = new AbortController();
    api<Promo[]>("/seller/promotions", { signal: controller.signal })
      .then(setItems)
      .catch((error) => {
        if (!controller.signal.aborted) setError(error.message);
      });
    return () => controller.abort();
  }, [hasShop]);
  useEffect(() => {
    const update = () => {
      if (!document.hidden) setNow(Date.now());
    };
    const timer = window.setInterval(update, 1000);
    window.addEventListener("focus", update);
    return () => {
      window.clearInterval(timer);
      window.removeEventListener("focus", update);
    };
  }, []);
  async function save(value: PromoInput) {
    setPending(true);
    setError("");
    try {
      await api("/seller/promotions" + (editing?.id ? "/" + editing.id : ""), {
        method: editing?.id ? "PATCH" : "POST",
        body: JSON.stringify(value),
      });
      await load();
      setEditing(null);
      setNotice("Промокод сохранён.");
    } catch (error) {
      setError(
        error instanceof Error
          ? error.message
          : "Не удалось сохранить промокод.",
      );
    } finally {
      setPending(false);
    }
  }
  function edit(item: Partial<Promo>) {
    setEditing(item);
    setError("");
    setNotice("");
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
    } catch (error) {
      setError(
        error instanceof Error
          ? error.message
          : "Не удалось изменить промокод.",
      );
    } finally {
      setPending(false);
    }
  }
  const visible = (items ?? []).filter(
    (item) =>
      filter === "all" ||
      (promoState(item, now) === "active") === (filter === "active"),
  );
  return (
    <>
      {error && !editing && !removing && (
        <p className="text-destructive mb-4" role="alert">
          {error}
        </p>
      )}
      {notice && (
        <p role="status" className="text-primary mb-4">
          {notice}
        </p>
      )}
      <div className="seller-promotion-toolbar">
        <div className="seller-promo-filters" aria-label="Статус промокодов">
          {[
            ["all", "Все"],
            ["active", "Активные"],
            ["inactive", "Неактивные"],
          ].map(([value, label]) => (
            <Button
              key={value}
              variant={filter === value ? "default" : "outline"}
              aria-pressed={filter === value}
              onClick={() => setFilter(value)}
            >
              {label}
            </Button>
          ))}
        </div>
        <Button disabled={!hasShop || pending} onClick={() => edit({})}>
          <Plus size={16} />
          Создать промокод
        </Button>
      </div>
      <div className="promotion-cards">
        {visible.map((item) => {
          const phase = promoState(item, now);
          return (
            <Panel key={item.id}>
              <div className="promotion-card">
                <div className="flex justify-between gap-3">
                  <Badge>Промокод</Badge>
                  <Badge tone={phase === "active" ? "green" : "gray"}>
                    {phase === "active" ? "Активный" : "Неактивный"}
                  </Badge>
                </div>
                <p className="seller-muted">{item.name}</p>
                <h2>{item.code}</h2>
                <p>
                  {item.discount_percent}% на заказ от{" "}
                  {formatPrice(item.min_amount)}
                </p>
                <div className="seller-promo-period">
                  <CalendarDays size={16} />
                  <div>
                    {phase === "scheduled" && <strong>Запланирован</strong>}
                    <p>С {promoDate(item.starts_at)}</p>
                    <p>До {promoDate(item.ends_at)}</p>
                  </div>
                </div>
                {(phase === "expired" ||
                  phase === "exhausted" ||
                  phase === "disabled") && (
                  <p className="seller-muted">
                    {phase === "expired"
                      ? "Период действия закончился"
                      : phase === "exhausted"
                        ? "Лимит использований исчерпан"
                        : "Выключен вручную"}
                  </p>
                )}
                <div className="promotion-card-bottom">
                  <strong>
                    Использований: {item.used_count} / {item.usage_limit}
                  </strong>
                  <button
                    disabled={pending}
                    onClick={() => {
                      if (phase === "expired" || phase === "exhausted")
                        edit(item);
                      else void toggle(item);
                    }}
                  >
                    {phase === "expired"
                      ? "Изменить период"
                      : phase === "exhausted"
                        ? "Изменить лимит"
                        : item.active
                          ? "Выключить"
                          : "Включить"}
                  </button>
                  <RowMenu label={"Промокод: " + item.code}>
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
              Загрузка промокодов...
            </div>
          </Panel>
        )}
        {items !== null && !visible.length && (
          <Panel>
            <div className="seller-promo-empty">
              <TicketPercent size={30} />
              <h2>
                {items.length
                  ? "Промокодов с таким статусом нет"
                  : "Промокодов пока нет"}
              </h2>
              <p className="seller-muted">
                {items.length
                  ? "Выберите другой фильтр"
                  : "Создайте первый промокод и задайте условия скидки"}
              </p>
              {!items.length && (
                <Button onClick={() => edit({})} disabled={!hasShop}>
                  Создать промокод
                </Button>
              )}
            </div>
          </Panel>
        )}
      </div>
      <FormDialog
        open={editing !== null}
        onOpenChange={(value) => {
          if (!value && !pending) setEditing(null);
        }}
        className="seller-promo-dialog"
        title={editing?.id ? "Редактировать промокод" : "Создать промокод"}
        description="Настройте скидку, период действия и ограничения. Справа можно проверить условия перед сохранением."
      >
        {editing && (
          <PromoEditor
            key={editing.id ?? "new"}
            initial={editing}
            now={now}
            pending={pending}
            error={error}
            onSave={save}
            onCancel={() => setEditing(null)}
          />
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
        {error && (
          <p className="text-destructive mt-3" role="alert">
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
                await api("/seller/promotions/" + removing.id, {
                  method: "DELETE",
                });
                setRemoving(null);
                await load();
              } catch (error) {
                setError(
                  error instanceof Error
                    ? error.message
                    : "Не удалось удалить промокод.",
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
