"use client";
import { useId, useState } from "react";
import { Eye, EyeOff } from "lucide-react";
import { Input } from "@/components/ui/input";

export function PasswordField({
  name,
  label,
  current,
  disabled,
}: {
  name: string;
  label: string;
  current?: boolean;
  disabled?: boolean;
}) {
  const id = useId();
  const [visible, setVisible] = useState(false);
  return (
    <div className="auth-field seller-field">
      <label htmlFor={id}>{label}</label>
      <span className="auth-password">
        <Input
          id={id}
          name={name}
          type={visible ? "text" : "password"}
          autoComplete={current ? "current-password" : "new-password"}
          required
          minLength={current ? undefined : 8}
          maxLength={72}
          disabled={disabled}
        />
        <button
          type="button"
          aria-label={visible ? "Скрыть пароль" : "Показать пароль"}
          aria-pressed={visible}
          onClick={() => setVisible(!visible)}
        >
          {visible ? <EyeOff size={16} /> : <Eye size={16} />}
        </button>
      </span>
    </div>
  );
}
export function passwordError(data: FormData) {
  const password = String(data.get("password") ?? "");
  if (password.length < 8) return "Минимум 8 символов.";
  if (new TextEncoder().encode(password).length > 72)
    return "Пароль слишком длинный.";
  if (password !== data.get("confirmation")) return "Пароли не совпадают.";
  return "";
}
