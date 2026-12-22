"use client";

import Link from "next/link";
import Image from "next/image";
import { Eye, EyeOff } from "lucide-react";
import { useRouter, useSearchParams } from "next/navigation";
import { useState, type FormEvent } from "react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { api } from "@/lib/api";
import "./auth.css";

export function AuthForm({
  mode,
  audience = "seller",
}: {
  mode: "login" | "register";
  audience?: "seller" | "buyer";
}) {
  const router = useRouter();
  const params = useSearchParams();
  const shop = params.get("shop");
  const next = params.get("next");
  const shopSuffix = shop ? "?shop=" + encodeURIComponent(shop) : "";
  // Между входом и регистрацией сохраняем страницу, с которой пришёл покупатель.
  const switchQuery = new URLSearchParams({
    ...(shop ? { shop } : {}),
    ...(next ? { next } : {}),
  }).toString();
  const switchSuffix = switchQuery ? "?" + switchQuery : "";
  const registering = mode === "register";
  const buyer = audience === "buyer";
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [error, setError] = useState("");
  const [pending, setPending] = useState(false);
  const [visible, setVisible] = useState(false);
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = event.currentTarget;
    const data = new FormData(form);
    const email = String(data.get("email") ?? "").trim();
    const password = String(data.get("password") ?? "");
    const found: Record<string, string> = {};
    if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email))
      found.email = "Некорректный адрес электронной почты.";
    if (!password) found.password = "Обязательное поле.";
    if (registering && password.length < 8)
      found.password = "Минимум 8 символов.";
    if (new TextEncoder().encode(password).length > 72)
      found.password = "Пароль слишком длинный.";
    setErrors(found);
    setError("");
    if (Object.keys(found).length) {
      (
        form.elements.namedItem(Object.keys(found)[0]) as HTMLInputElement
      )?.focus();
      return;
    }
    setPending(true);
    try {
      const body = JSON.stringify({ email, password, role: audience });
      if (registering) await api("/auth/register", { method: "POST", body });
      const result = await api<{ user: { role: string } }>("/auth/login", {
        method: "POST",
        body,
      });
      const target = next;
      const role = result.user.role;
      // Чужой кабинет после входа не открываем: он всё равно недоступен.
      const allowed = (prefix: string) =>
        prefix === "/catalog" ||
        (prefix === "/seller" && role === "seller") ||
        (prefix === "/admin" && role === "admin");
      router.replace(
        target &&
          ["/catalog", "/seller", "/admin"].some(
            (prefix) => target.startsWith(prefix) && allowed(prefix),
          )
          ? target
          : role === "admin"
              ? "/admin/moderation"
              : role === "buyer"
                ? "/catalog/profile" + shopSuffix
                : "/seller/overview",
      );
      router.refresh();
    } catch (error) {
      setError(error instanceof Error ? error.message : "Не удалось войти.");
    } finally {
      setPending(false);
    }
  }
  const base = buyer ? "/buyer" : "";
  return (
    <main
      className={"auth-page " + (buyer ? "auth-buyer" : "auth-seller")}
      aria-label={buyer ? "Аккаунт покупателя" : "Аккаунт владельца магазина"}
    >
      <div className="auth-content">
        <Link
          href={buyer ? "/catalog/home" + shopSuffix : "/login"}
          className="auth-logo"
          aria-label="market"
        >
          <Image
            src="/images/brand/market-auth-white.svg"
            alt="market"
            width={182}
            height={52}
            priority
          />
        </Link>
        <section className="auth-card">
          <h1 id="auth-title">{registering ? "Регистрация" : "Вход"}</h1>
          <nav className="auth-roles" aria-label="Кто вы">
            {[
              { label: "Покупатель", active: buyer, path: "/buyer" },
              { label: "Продавец", active: !buyer, path: "" },
            ].map((role) => (
              <Link
                key={role.label}
                href={
                  role.path + (registering ? "/register" : "/login") + shopSuffix
                }
                aria-current={role.active ? "page" : undefined}
              >
                {role.label}
              </Link>
            ))}
          </nav>
          {buyer && next && (
            <p className="auth-hint mb-4">
              Войдите или зарегистрируйтесь, чтобы пользоваться корзиной и
              избранным. Выбранный товар сохранится.
            </p>
          )}
          <form onSubmit={submit} noValidate aria-labelledby="auth-title">
            <div className="auth-field">
              <Label htmlFor="email">Электронная почта</Label>
              <Input
                id="email"
                name="email"
                type="email"
                placeholder="Введите почту"
                autoComplete="email"
                required
                maxLength={254}
                disabled={pending}
                aria-invalid={Boolean(errors.email)}
                aria-describedby={errors.email ? "email-error" : undefined}
                onChange={() => {
                  setErrors((current) => ({ ...current, email: "" }));
                  setError("");
                }}
              />
              {errors.email && (
                <p id="email-error" className="auth-error">
                  {errors.email}
                </p>
              )}
            </div>
            <div className="auth-field">
              <Label htmlFor="password">
                {registering ? "Придумайте пароль" : "Пароль"}
              </Label>
              <div className="auth-password">
                <Input
                  id="password"
                  name="password"
                  type={visible ? "text" : "password"}
                  placeholder={registering ? "Пароль" : "Введите пароль"}
                  autoComplete={
                    registering ? "new-password" : "current-password"
                  }
                  required
                  maxLength={72}
                  disabled={pending}
                  aria-invalid={Boolean(errors.password)}
                  aria-describedby={
                    errors.password
                      ? "password-error"
                      : registering
                        ? "password-hint"
                        : undefined
                  }
                  onChange={() => {
                    setErrors((current) => ({ ...current, password: "" }));
                    setError("");
                  }}
                />
                <button
                  type="button"
                  aria-label={visible ? "Скрыть пароль" : "Показать пароль"}
                  aria-pressed={visible}
                  onClick={() => setVisible((value) => !value)}
                >
                  {visible ? <EyeOff size={16} /> : <Eye size={16} />}
                </button>
              </div>
              {registering && !errors.password && (
                <p id="password-hint" className="auth-hint">
                  Минимум 8 символов
                </p>
              )}
              {errors.password && (
                <p id="password-error" className="auth-error">
                  {errors.password}
                </p>
              )}
            </div>
            {!registering && (
              <Link
                className="auth-forgot"
                href={
                  "/forgot-password?" +
                  new URLSearchParams({ audience, ...(shop ? { shop } : {}) })
                }
              >
                Забыли пароль?
              </Link>
            )}
            {error && (
              <p role="alert" className="auth-error">
                {error}
              </p>
            )}
            <Button type="submit" disabled={pending}>
              {pending ? "Подождите..." : registering ? "Регистрация" : "Войти"}
            </Button>
          </form>
          <p className="auth-switch">
            {registering ? "Уже есть аккаунт? " : "Нет аккаунта? "}
            <Link
              href={
                base +
                (registering ? "/login" : "/register") +
                switchSuffix
              }
            >
              {registering ? "Войти" : "Зарегистрироваться"}
            </Link>
          </p>
        </section>
        <Link href={"/catalog/home" + shopSuffix} className="auth-back">
          {buyer ? "Продолжить без регистрации" : "Перейти в магазин"}
        </Link>
      </div>
    </main>
  );
}
