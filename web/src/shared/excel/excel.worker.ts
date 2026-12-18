import { readWorkbook } from "./read";

self.onmessage = (e: MessageEvent<{ buffer: ArrayBuffer; name: string }>) => {
  self.postMessage(readWorkbook(e.data.buffer, e.data.name));
};
