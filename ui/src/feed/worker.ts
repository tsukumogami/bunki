import { Hub, type FromHub, type ToHub } from "./hub";

// The shared worker that reads the feed for every window. It runs one hub,
// and each window that connects talks to it over a port of its own.
//
// It's an entry point of the build, so nothing imports it: client.ts starts it
// by the address the page's HTML carries.

// ConnectScope is what the worker uses of its global scope. The compiler reads
// this file with the page's types, which have no worker's.
interface ConnectScope {
  onconnect: ((event: MessageEvent) => void) | null;
  addEventListener(type: "error", listener: (event: ErrorEvent) => void): void;
  addEventListener(type: "unhandledrejection", listener: (event: PromiseRejectionEvent) => void): void;
}

const hub = new Hub((input, init) => fetch(input, init));

const scope = globalThis as unknown as ConnectScope;
scope.addEventListener("error", (event) => hub.failed(event.message));
scope.addEventListener("unhandledrejection", (event) => hub.failed(event.reason));

scope.onconnect = (event) => {
  const port = event.ports[0];
  if (port === undefined) {
    return;
  }
  const said = hub.join((message: FromHub) => port.postMessage(message));
  port.onmessage = (e: MessageEvent<ToHub>) => said(e.data);
};
