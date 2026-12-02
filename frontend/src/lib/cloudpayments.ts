export type WidgetResult = {
  type?: "cancel" | "payment" | "installment" | "error";
  status?: "success" | "fail" | "appointment" | "reject" | "cancel";
  data?: { transactionId?: number | string };
};
export type PaymentReceipt = {
  transaction_id: string;
  amount: number;
  mode: "public_demo" | "cloudpayments";
};
const receipts = new Map<string, PaymentReceipt>();
const receiptKey = (number: string) => "market-payment-receipt:" + number;
export function savePaymentReceipt(number: string, receipt: PaymentReceipt) {
  receipts.set(number, receipt);
  try {
    localStorage.setItem(receiptKey(number), JSON.stringify(receipt));
  } catch {}
}
export function readPaymentReceipt(
  number: string,
  amount: number,
  mode: PaymentReceipt["mode"],
): PaymentReceipt | null {
  try {
    const raw = localStorage.getItem(receiptKey(number));
    if (raw) receipts.set(number, JSON.parse(raw));
  } catch {}
  const receipt = receipts.get(number);
  return receipt &&
    receipt.mode === mode &&
    receipt.amount === amount &&
    /^[1-9]\d{0,18}$/.test(receipt.transaction_id)
    ? receipt
    : null;
}
export function clearPaymentReceipt(number: string) {
  receipts.delete(number);
  try {
    localStorage.removeItem(receiptKey(number));
  } catch {}
}
