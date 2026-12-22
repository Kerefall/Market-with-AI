"use client";
import { useState, type FormEvent } from "react";
import { Dialog } from "radix-ui";
import { Flag, X } from "lucide-react";
import { Button } from "@/components/ui/button";
import { SelectField } from "@/components/ui/select";
import { Textarea } from "@/components/ui/textarea";
import { api } from "@/lib/api";
import { complaintReasons } from "@/lib/complaints";

const targets = { product: "товар", shop: "магазин", review: "отзыв" };

export function ReportButton({
  kind,
  id,
}: {
  kind: keyof typeof targets;
  id: string | number;
}) {
  const [open, setOpen] = useState(false);
  const [reason, setReason] = useState("fake");
  const [pending, setPending] = useState(false);
  const [done, setDone] = useState(false);
  const [error, setError] = useState("");
  async function send(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const comment = String(new FormData(event.currentTarget).get("comment"));
    setPending(true);
    setError("");
    try {
      await api("/complaints", {
        method: "POST",
        body: JSON.stringify({ kind, id: Number(id), reason, comment }),
      });
      setDone(true);
    } catch (error) {
      setError(
        error instanceof Error ? error.message : "Не удалось отправить жалобу.",
      );
    } finally {
      setPending(false);
    }
  }
  return (
    <Dialog.Root
      open={open}
      onOpenChange={(next) => {
        if (pending) return;
        setOpen(next);
        setDone(false);
        setError("");
      }}
    >
      <Dialog.Trigger className="shop-report">
        <Flag size={13} aria-hidden="true" />
        Пожаловаться{kind === "review" ? "" : " на " + targets[kind]}
      </Dialog.Trigger>
      <Dialog.Portal>
        <Dialog.Overlay className="shop-dialog-overlay" />
        <Dialog.Content className="shop-checkout-dialog store-theme shop-report-dialog">
          <Dialog.Title>Жалоба на {targets[kind]}</Dialog.Title>
          <Dialog.Description className="shop-muted">
            {done
              ? "Спасибо, администратор проверит жалобу."
              : "Администратор проверит жалобу и примет решение."}
          </Dialog.Description>
          <Dialog.Close className="shop-dialog-close" aria-label="Закрыть">
            <X size={18} />
          </Dialog.Close>
          {done ? (
            <Dialog.Close asChild>
              <Button>Готово</Button>
            </Dialog.Close>
          ) : (
            <form onSubmit={send}>
              <label className="shop-form-field">
                Причина
                <SelectField
                  className="shop-select"
                  value={reason}
                  onChange={(event) => setReason(event.target.value)}
                >
                  {Object.entries(complaintReasons).map(([value, label]) => (
                    <option key={value} value={value}>
                      {label}
                    </option>
                  ))}
                </SelectField>
              </label>
              <label className="shop-form-field">
                {reason === "other"
                  ? "Опишите проблему"
                  : "Комментарий (необязательно)"}
                <Textarea
                  name="comment"
                  maxLength={1000}
                  required={reason === "other"}
                />
              </label>
              {error && (
                <p role="alert" className="shop-field-error">
                  {error}
                </p>
              )}
              <Button disabled={pending}>
                {pending ? "Отправка..." : "Отправить жалобу"}
              </Button>
            </form>
          )}
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  );
}
