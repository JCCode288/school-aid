import QRCode from "qrcode";

export function toDataURL(text: string): Promise<string> {
  return QRCode.toDataURL(text, { margin: 1, width: 220 });
}
