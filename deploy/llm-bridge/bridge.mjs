#!/usr/bin/env node
/**
 * Local OpenAI-compatible proxy.
 * PC (with VPN) → OpenAI; VPS reaches this via SSH reverse tunnel.
 *
 * Env:
 *   LLM_API_KEY / OPENAI_API_KEY  — required
 *   LLM_UPSTREAM                  — default https://api.openai.com/v1
 *   PORT                          — default 8787
 *   BRIDGE_TOKEN                  — optional shared secret (x-754-bridge)
 */
import http from "node:http";
import https from "node:https";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));

function loadDotEnv() {
  const candidates = [
    path.resolve(__dirname, "../../.env"),
    path.resolve(process.cwd(), ".env"),
    path.resolve(__dirname, ".env"),
  ];
  for (const file of candidates) {
    if (!fs.existsSync(file)) continue;
    for (const line of fs.readFileSync(file, "utf8").split(/\r?\n/)) {
      const t = line.trim();
      if (!t || t.startsWith("#") || !t.includes("=")) continue;
      const i = t.indexOf("=");
      const k = t.slice(0, i).trim();
      let v = t.slice(i + 1).trim();
      if (
        (v.startsWith('"') && v.endsWith('"')) ||
        (v.startsWith("'") && v.endsWith("'"))
      ) {
        v = v.slice(1, -1);
      }
      if (process.env[k] === undefined) process.env[k] = v;
    }
    console.log(`[bridge] loaded env from ${file}`);
    break;
  }
}

loadDotEnv();

const PORT = Number(process.env.PORT || 8787);
const UPSTREAM = (process.env.LLM_UPSTREAM || "https://api.openai.com/v1").replace(
  /\/$/,
  "",
);
const API_KEY = process.env.LLM_API_KEY || process.env.OPENAI_API_KEY || "";
const BRIDGE_TOKEN = process.env.BRIDGE_TOKEN || "";

if (!API_KEY) {
  console.error("[bridge] missing LLM_API_KEY / OPENAI_API_KEY");
  process.exit(1);
}

const upstreamURL = new URL(UPSTREAM);

function proxy(req, res) {
  if (req.method === "OPTIONS") {
    res.writeHead(204, {
      "Access-Control-Allow-Origin": "*",
      "Access-Control-Allow-Headers": "*",
      "Access-Control-Allow-Methods": "GET,POST,OPTIONS",
    });
    res.end();
    return;
  }

  if (BRIDGE_TOKEN) {
    const got = req.headers["x-754-bridge"];
    if (got !== BRIDGE_TOKEN) {
      res.writeHead(401, { "Content-Type": "application/json" });
      res.end(JSON.stringify({ error: "unauthorized bridge" }));
      return;
    }
  }

  if (req.url === "/healthz") {
    res.writeHead(200, { "Content-Type": "application/json" });
    res.end(JSON.stringify({ ok: true, upstream: UPSTREAM }));
    return;
  }

  // Expect OpenAI-style paths: /v1/... or /chat/completions
  let rel = req.url || "/";
  if (rel.startsWith("/v1/")) rel = rel.slice(3); // -> /chat/...
  if (!rel.startsWith("/")) rel = "/" + rel;

  const chunks = [];
  req.on("data", (c) => chunks.push(c));
  req.on("end", () => {
    const body = Buffer.concat(chunks);
    const headers = {
      "content-type": req.headers["content-type"] || "application/json",
      authorization: `Bearer ${API_KEY}`,
      accept: "application/json",
      "user-agent": "754studio-llm-bridge/1.0",
      host: upstreamURL.host,
    };
    if (body.length) headers["content-length"] = String(body.length);

    const opts = {
      protocol: upstreamURL.protocol,
      hostname: upstreamURL.hostname,
      port: upstreamURL.port || (upstreamURL.protocol === "https:" ? 443 : 80),
      path: `${upstreamURL.pathname.replace(/\/$/, "")}${rel}`,
      method: req.method,
      headers,
    };

    const lib = opts.protocol === "https:" ? https : http;
    const up = lib.request(opts, (upRes) => {
      const outHeaders = { ...upRes.headers };
      delete outHeaders["transfer-encoding"];
      res.writeHead(upRes.statusCode || 502, outHeaders);
      upRes.pipe(res);
    });
    up.on("error", (err) => {
      console.error("[bridge] upstream error", err.message);
      if (!res.headersSent) {
        res.writeHead(502, { "Content-Type": "application/json" });
      }
      res.end(JSON.stringify({ error: "bridge upstream failed", detail: err.message }));
    });
    if (body.length) up.write(body);
    up.end();
  });
}

const server = http.createServer(proxy);
server.listen(PORT, "127.0.0.1", () => {
  console.log(`[bridge] listening http://127.0.0.1:${PORT} → ${UPSTREAM}`);
  console.log("[bridge] keep this + SSH tunnel running while VPN may change IP");
});
