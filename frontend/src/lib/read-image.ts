const maxSize = 750_000;
const types = ["image/png", "image/jpeg", "image/webp"];

function dataUrl(blob: Blob): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => resolve(String(reader.result));
    reader.onerror = () =>
      reject(new Error("Не удалось прочитать изображение."));
    reader.readAsDataURL(blob);
  });
}

// Снимок с телефона весит несколько мегабайт: уменьшаем его в браузере до размера, который принимает сервер.
async function compress(file: File): Promise<Blob> {
  const source = await createImageBitmap(file);
  try {
    for (const [side, quality] of [
      [1600, 0.85],
      [1600, 0.7],
      [1200, 0.7],
      [900, 0.6],
    ]) {
      const scale = Math.min(1, side / Math.max(source.width, source.height));
      const canvas = document.createElement("canvas");
      canvas.width = Math.max(1, Math.round(source.width * scale));
      canvas.height = Math.max(1, Math.round(source.height * scale));
      const context = canvas.getContext("2d");
      if (!context) break;
      // У JPEG нет прозрачности: без подложки прозрачный фон стал бы чёрным.
      context.fillStyle = "#fff";
      context.fillRect(0, 0, canvas.width, canvas.height);
      context.drawImage(source, 0, 0, canvas.width, canvas.height);
      const blob = await new Promise<Blob | null>((resolve) =>
        canvas.toBlob(resolve, "image/jpeg", quality),
      );
      if (blob && blob.size <= maxSize) return blob;
    }
  } finally {
    source.close();
  }
  throw new Error("Не удалось уменьшить изображение. Выберите другое.");
}

// jpeg: распознавание фото принимает только PNG и JPG, поэтому WebP перекодируем.
export async function readImage(file: File, jpeg = false): Promise<string> {
  if (!types.includes(file.type))
    throw new Error("Выберите изображение PNG, JPG или WebP.");
  if (file.size <= maxSize && !(jpeg && file.type === "image/webp"))
    return dataUrl(file);
  if (file.size > 30_000_000)
    throw new Error("Изображение больше 30 МБ. Выберите другое.");
  let blob: Blob;
  try {
    blob = await compress(file);
  } catch (error) {
    if (error instanceof DOMException)
      throw new Error("Файл не похож на изображение PNG, JPG или WebP.");
    throw error;
  }
  return dataUrl(blob);
}
