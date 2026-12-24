/**
 * An app with a backend for the backend checks' tests, run as a process of
 * its own because one of its messages stops it. Two users sign in (a
 * cookie); its known faults are marked BUG. Prints its address when ready.
 */
import { createServer, type IncomingMessage } from "node:http";
import type { AddressInfo } from "node:net";

import { Server } from "socket.io";

const USERS: Record<string, string> = {
  "ann@example.test": "pw-ann-1",
  "bob@example.test": "pw-bob-1",
};

const PAGE = `<!doctype html><meta charset="utf-8"><title>Orders</title><h1>Orders</h1>
<form id="f"><input name="email" type="email" aria-label="Email"><input name="password" type="password" aria-label="Password">
<button>Sign in</button></form><p id="s"></p>
<script src="/socket.io/socket.io.js"></script><script>
const send = (method, url, body) => fetch(url, { method, headers: { "content-type": "application/json" }, body: body && JSON.stringify(body) });
document.cookie = "theme=dark";
send("POST", "/api/hint", {});
document.getElementById("f").addEventListener("submit", async (e) => {
  e.preventDefault();
  await send("POST", "/api/login", Object.fromEntries(new FormData(e.target)));
  await send("GET", "/api/orders/71");
  await send("GET", "/api/notes/71");
  await send("GET", "/api/outline/71");
  await send("GET", "/api/me");
  await send("PUT", "/api/rename?id=71", { title: "Mine" });
  await send("POST", "/api/orders", { item: "Tea", count: 2 });
  await send("DELETE", "/api/orders/71");
  const socket = io();
  socket.on("connect", () => {
    socket.emit("say", "hello");
    socket.emit("move", { x: 1, y: 2 });
    setTimeout(() => { document.getElementById("s").textContent = "Ready"; }, 200);
  });
});
</script>`;

async function bodyOf(req: IncomingMessage): Promise<unknown> {
  let text = "";
  for await (const chunk of req) text += String(chunk);
  return JSON.parse(text);
}

const server = createServer((req, res) => {
  const answer = (status: number, body: unknown, headers = {}) => {
    res.writeHead(status, { "content-type": "application/json", ...headers });
    res.end(JSON.stringify(body));
  };
  const user = /user=([^;]+)/.exec(req.headers.cookie ?? "")?.[1];
  const route = `${req.method ?? ""} ${req.url ?? ""}`;
  void (async () => {
    if (route === "GET /") {
      res.writeHead(200, { "content-type": "text/html" });
      res.end(PAGE);
    } else if (route === "POST /api/hint") {
      answer(200, {}); // meant for visitors
    } else if (route === "POST /api/login") {
      const b = (await bodyOf(req)) as { email?: string; password?: string } | null;
      const known = b?.email !== undefined && USERS[b.email] === b.password;
      if (known) answer(200, { ok: true }, { "set-cookie": `user=${String(b.email)}; HttpOnly` });
      else answer(401, { error: "wrong address or password" });
    } else if (route === "DELETE /api/orders/71") {
      answer(200, { ok: true }); // BUG: anyone may delete
    } else if (user === undefined) {
      answer(401, { error: "sign in" });
    } else if (route === "PUT /api/rename?id=71") {
      await bodyOf(req);
      answer(200, { ok: true }); // BUG: every user may rename it
    } else if (route === "GET /api/me") {
      answer(200, { user });
    } else if (route === "GET /api/orders/71") {
      answer(200, { id: 71, item: "Tea" }); // BUG: every user sees it
    } else if (route.startsWith("GET /api/outline/")) {
      answer(200, { loading: req.url }); // the same for every user and record
    } else if (route === "GET /api/notes/71") {
      answer(user.startsWith("ann") ? 200 : 403, { id: 71 });
    } else if (route === "POST /api/orders") {
      const b = (await bodyOf(req)) as { item: string };
      answer(201, { item: b.item.toUpperCase() }); // BUG: no item is a 500
    } else {
      answer(404, { error: "not found" });
    }
  })().catch((e: unknown) => {
    // Input that is not JSON is refused as it should be.
    answer(e instanceof SyntaxError ? 400 : 500, { error: String(e) });
  });
});

new Server(server).on("connection", (socket) => {
  socket.on("say", (text: unknown) => socket.emit("said", typeof text === "string" ? text : ""));
  socket.on("move", (to: { x: number }) => socket.emit("moved", to.x)); // BUG: null stops the app
});
server.listen(0, "127.0.0.1", () => {
  process.stdout.write(`http://127.0.0.1:${String((server.address() as AddressInfo).port)}\n`);
});
