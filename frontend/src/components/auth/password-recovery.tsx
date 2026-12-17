"use client";
import Link from "next/link";
import Image from "next/image";
import { useSearchParams } from "next/navigation";
import { useState, type FormEvent } from "react";
import { api } from "@/lib/api";
import { Input } from "@/components/ui/input";
import { Button } from "@/components/ui/button";
import { PasswordField, passwordError } from "./password-fields";
import "./auth.css";

export function PasswordRecovery({ reset = false }: { reset?: boolean }) {
  const params = useSearchParams();
  const buyer = params.get("audience") === "buyer";
  const token = params.get("token");
  const [pending, setPending] = useState(false);
  const [done, setDone] = useState(false);
  const [error, setError] = useState("");
  const suffix = params.get("shop")
    ? "?shop=" + encodeURIComponent(params.get("shop")!)
    : "";
  const login = (buyer ? "/buyer/login" : "/login") + suffix;
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = event.currentTarget;
    const data = new FormData(form);
    const invalid = reset ? passwordError(data) : "";
    setError(invalid);
    if (invalid) {
      form
        .querySelector<HTMLInputElement>('input[name="confirmation"]')
        ?.focus();
      return;
    }
    setPending(true);
    try {
      await api(reset ? "/auth/password/reset" : "/auth/password/forgot", {
        method: "POST",
        body: JSON.stringify(
          reset
            ? { token, password: data.get("password") }
            : { email: String(data.get("email")).trim() },
        ),
      });
      setDone(true);
    } catch (error) {
      setError(
        error instanceof Error ? error.message : "Не удалось выполнить запрос.",
      );
    } finally {
      setPending(false);
    }
  }
  return (
    <main className={"auth-page " + (buyer ? "auth-buyer" : "auth-seller")}>
      <div className="auth-content">
        <Link href={login} className="auth-logo">
          <Image
            src="/images/brand/market-auth-white.svg"
            alt="market"
            width={182}
            height={52}
            priority
          />
        </Link>
        <section className="auth-card">
          <h1>{reset ? "Новый пароль" : "Восстановление пароля"}</h1>
          {done ? (
            <p role="status">
              {reset
                ? "Пароль сохранён. Войдите с новым паролем."
                : "Если аккаунт с этой почтой существует, мы отправили письмо со ссылкой для восстановления пароля."}
            </p>
          ) : reset && !token ? (
            <p role="alert" className="auth-error">
              В ссылке нет кода восстановления. Запросите новое письмо.
            </p>
          ) : (
            <form onSubmit={submit}>
              {reset ? (
                <>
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
                  <p className="auth-hint">Минимум 8 символов</p>
                </>
              ) : (
                <label className="auth-field">
                  Электронная почта
                  <Input
                    name="email"
                    type="email"
                    required
                    maxLength={254}
                    autoComplete="email"
                    placeholder="Введите почту"
                    disabled={pending}
                  />
                </label>
              )}
              {error && (
                <p role="alert" className="auth-error">
                  {error}
                </p>
              )}
              <Button disabled={pending}>
                {pending
                  ? "Подождите..."
                  : reset
                    ? "Сохранить пароль"
                    : "Отправить письмо"}
              </Button>
            </form>
          )}
          {reset && !done && (
            <p className="auth-switch">
              <Link
                href={
                  "/forgot-password?" +
                  new URLSearchParams({
                    audience: buyer ? "buyer" : "seller",
                    ...(params.get("shop")
                      ? { shop: params.get("shop")! }
                      : {}),
                  })
                }
              >
                Запросить новую ссылку
              </Link>
            </p>
          )}
          <p className="auth-switch">
            <Link href={login}>Вернуться ко входу</Link>
          </p>
        </section>
      </div>
    </main>
  );
}
