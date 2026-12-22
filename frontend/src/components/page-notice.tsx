import Image from "next/image";
import type { ReactNode } from "react";

export function PageNotice({
  title,
  text,
  children,
}: {
  title: string;
  text: string;
  children: ReactNode;
}) {
  return (
    <main className="flex min-h-dvh flex-col items-center justify-center gap-3 p-6 text-center">
      <Image
        src="/images/lucy-robot.webp"
        alt=""
        width={1199}
        height={1312}
        className="h-44 w-auto"
        unoptimized
      />
      <h1 className="text-2xl font-semibold">{title}</h1>
      <p className="max-w-md text-gray-600">{text}</p>
      <div className="mt-3 flex flex-wrap justify-center gap-3">{children}</div>
    </main>
  );
}
