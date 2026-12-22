"use client";
import { useRouter } from "next/navigation";
import { useState, type FormEvent } from "react";
import { KeyRound } from "lucide-react";
import { Button } from "@/components/ui/button";
import {
  PasswordField,
  passwordError,
} from "@/components/auth/password-fields";
import { api } from "@/lib/api";
import { FormDialog } from "./seller-ui";
import "../auth/auth.css";

export function PasswordChange() {
  const router = useRouter();
  const [open, setOpen] = useState(false);
  const [pending, setPending] = useState(false);
  const [error, setError] = useState("");
  const [done, setDone] = useState(false);
  async function revoke() {
    setPending(true);
    setError("");
    try {
      await api("/me/sessions/revoke", { method: "POST" });
      router.replace("/login");
      router.refresh();
    } catch (error) {
      setError(error instanceof Error ? error.message : "Не удалось выйти.");
      setPending(false);
    }
  }
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = event.currentTarget;
    const data = new FormData(form);
    const invalid = passwordError(data);
    setError(invalid);
    if (invalid) {
      form
        .querySelector<HTMLInputElement>('input[name="confirmation"]')
        ?.focus();
      return;
    }
    setPending(true);
    try {
      await api("/me/password", {
        method: "POST",
        body: JSON.stringify({
          current_password: data.get("current"),
          new_password: data.get("password"),
        }),
      });
      setDone(true);
    } catch (error) {
      setError(
        error instanceof Error ? error.message : "Не удалось изменить пароль.",
      );
    } finally {
      setPending(false);
    }
  }
  return (
    <>
      <button
        type="button"
        className="seller-password-link"
        onClick={() => {
          setError("");
          setDone(false);
          setOpen(true);
        }}
      >
        <KeyRound size={16} />
        Сменить пароль
      </button>
      <FormDialog
        open={open}
        onOpenChange={(next) => {
          if (!pending) setOpen(next);
        }}
        title="Сменить пароль"
        description="После смены пароля остальные сеансы будут завершены."
      >
        {done ? (
          <>
            <p role="status" className="my-5">
              Пароль сохранён.
            </p>
            <Button onClick={() => setOpen(false)}>Готово</Button>
          </>
        ) : (
          <form onSubmit={submit}>
            <PasswordField
              name="current"
              label="Текущий пароль"
              current
              disabled={pending}
            />
            <PasswordField
              name="password"
              label="Новый пароль"
              disabled={pending}
            />
            <PasswordField
              name="confirmation"
              label="Повторите пароль"
              disabled={pending}
            />
            {error && (
              <p role="alert" className="auth-error my-3">
                {error}
              </p>
            )}
            <button
              type="button"
              className="seller-revoke"
              disabled={pending}
              onClick={revoke}
            >
              Выйти на всех устройствах
            </button>
            <div className="seller-form-actions">
              <Button disabled={pending}>
                {pending ? "Сохранение..." : "Сохранить"}
              </Button>
              <Button
                type="button"
                variant="outline"
                disabled={pending}
                onClick={() => setOpen(false)}
              >
                Отмена
              </Button>
            </div>
          </form>
        )}
      </FormDialog>
    </>
  );
}
