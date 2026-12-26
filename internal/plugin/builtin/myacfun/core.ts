// core.ts — shared HTTP, header, parsing and formatting helpers for the
// MyAcFun plugin modules (ported from internal/acfun/client.go).

declare const host: {
  config(): { baseUrl: string; proxyUrl: string; direct: boolean };
  getCookieHeader(rawUrl: string): string;
  importCookie(rawCookie: string, targetUrl?: string): void;
  clearCookies(): void;
  nowMillis(): number;
};

export const ACFUN = "https://www.acfun.cn";
export const LIVE_ORIGIN = "https://live.acfun.cn";
export const UA =
  "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0.0.0 Safari/537.36";
export const BROWSER_UA =
  "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/136.0.0.0 Safari/537.36";

export function apiBase(): string {
  const b = (host.config().baseUrl || "").trim().replace(/\/+$/, "");
  if (!b || b === ACFUN) return ACFUN;
  return b;
}

// externalOrigin keeps auxiliary AcFun hosts (id.app, kuaishouzt, message,
// live) on their real domains by default while letting a configured baseUrl
// (proxy or test server) take over.
export function externalOrigin(def: string): string {
  const b = apiBase();
  if (b && b !== ACFUN) return b;
  return def;
}

// ---------- formatting helpers ----------

export function flex(v: any): string {
  if (v === null || v === undefined) return "";
  if (typeof v === "string") return v.trim();
  if (typeof v === "number" || typeof v === "boolean") return String(v);
  return "";
}

export function plainText(s: string): string {
  return String(s || "")
    .replace(/<[^>]*>/g, "")
    .replace(/&amp;/g, "&")
    .replace(/&lt;/g, "<")
    .replace(/&gt;/g, ">")
    .replace(/&quot;/g, '"')
    .replace(/&#39;/g, "'")
    .replace(/&nbsp;/g, " ")
    .trim();
}

export function cleanCover(s: string): string {
  const u = String(s || "").replace(/^https?:/, "https:").trim();
  if (!/^https?:\/\//.test(u)) return "";
  return u;
}

export function countOf(v: any): number {
  const s = flex(v).replace(/,/g, "");
  if (/^\d+$/.test(s)) return parseInt(s, 10);
  const m = s.match(/(\d+(?:\.\d+)?)\s*([万千亿])/);
  if (!m) return 0;
  const mult: Record<string, number> = { 万: 10000, 千: 1000, 亿: 100000000 };
  return Math.round(parseFloat(m[1]) * (mult[m[2]] || 1));
}

export function dateOfMillis(ms: number): string {
  if (!ms || ms <= 0) return "";
  const d = new Date(ms > 1e12 ? ms : ms * 1000);
  if (isNaN(d.getTime())) return "";
  return (
    d.getFullYear() +
    "-" +
    String(d.getMonth() + 1).padStart(2, "0") +
    "-" +
    String(d.getDate()).padStart(2, "0")
  );
}

export function parseClock(s: string): number {
  const parts = String(s || "").split(":").map((x) => parseInt(x, 10) || 0);
  if (parts.length === 3) return parts[0] * 3600 + parts[1] * 60 + parts[2];
  if (parts.length === 2) return parts[0] * 60 + parts[1];
  return 0;
}

export function formEncode(pairs: Array<[string, string]>): string {
  return pairs.map(([k, v]) => encodeURIComponent(k) + "=" + encodeURIComponent(v)).join("&");
}

// ---------- HTTP ----------

// cookieHeaderFor returns the cookies a request to rawURL carries. AcFun's
// session cookies are stored for www.acfun.cn (imported from login), while
// the token service on id.app.acfun.cn and the interaction host on
// kuaishouzt.com need that same session; merge the site's cookies into any
// AcFun-owned host the way the Go client sends its whole jar.
function cookieHeaderFor(rawURL: string): string {
  const own = host.getCookieHeader(rawURL) || "";
  let hostname = "";
  try {
    hostname = new URL(rawURL).hostname.toLowerCase();
  } catch (_) {
    return own;
  }
  const acfunHost =
    hostname === "acfun.cn" ||
    hostname.endsWith(".acfun.cn") ||
    hostname === "kuaishouzt.com" ||
    hostname.endsWith(".kuaishouzt.com");
  if (!acfunHost) return own;
  const site = host.getCookieHeader(ACFUN + "/") || "";
  if (!site) return own;
  const pairs: string[] = [];
  const seen: Record<string, number> = {};
  const add = (hdr: string) => {
    for (const part of hdr.split(";")) {
      const p = part.trim();
      const i = p.indexOf("=");
      if (i <= 0) continue;
      const name = p.slice(0, i).trim();
      if (seen[name] !== undefined) {
        pairs[seen[name]] = p;
      } else {
        seen[name] = pairs.length;
        pairs.push(p);
      }
    }
  };
  add(site);
  add(own);
  return pairs.join("; ");
}

export function browserHeaders(
  url: string,
  extra?: Record<string, string>,
  doc?: boolean,
): Record<string, string> {
  const origin = new URL(url).origin;
  const h: Record<string, string> = doc
    ? {
        "User-Agent": BROWSER_UA,
        Accept:
          "text/html,application/xhtml+xml,application/xml;q=0.9,image/avif,image/webp,image/apng,*/*;q=0.8",
        "Accept-Language": "zh-CN,zh;q=0.9,en;q=0.8",
        "Sec-Fetch-Dest": "document",
        "Sec-Fetch-Mode": "navigate",
        "Sec-Fetch-Site": "none",
        "Sec-Fetch-User": "?1",
        "Upgrade-Insecure-Requests": "1",
      }
    : {
        "User-Agent": UA,
        Accept: "application/json, text/plain, */*",
        Origin: origin,
      };
  h["Referer"] = ACFUN + "/";
  const ck = cookieHeaderFor(url);
  if (ck) h["Cookie"] = ck;
  if (extra) for (const k in extra) h[k] = extra[k];
  return h;
}

const FETCH_TIMEOUT_MS = 15000;

export async function request(
  url: string,
  method: string,
  body?: string,
  extra?: Record<string, string>,
  doc?: boolean,
): Promise<string> {
  const headers = browserHeaders(url, extra, doc);
  const opts: any = { method, headers, body };
  if (typeof AbortSignal !== "undefined" && typeof (AbortSignal as any).timeout === "function") {
    opts.signal = (AbortSignal as any).timeout(FETCH_TIMEOUT_MS);
  }
  const resp = await fetch(url, opts);
  if (resp.status === 401) throw new Error("acfun: session rejected (HTTP 401)");
  if (resp.status === 403) throw new Error("acfun: request forbidden (HTTP 403)");
  if (!resp.ok) throw new Error("acfun: HTTP " + resp.status);
  return await resp.text();
}

export async function getJSON(path: string, params?: Array<[string, string]>): Promise<any> {
  let url = /^https?:\/\//.test(path) ? path : apiBase() + path;
  if (params && params.length) url += (url.indexOf("?") >= 0 ? "&" : "?") + formEncode(params);
  return JSON.parse(await request(url, "GET"));
}

export async function postForm(
  path: string,
  form: Array<[string, string]>,
  absolute?: string,
  extra?: Record<string, string>,
): Promise<any> {
  const url = (absolute || apiBase()) + path;
  return JSON.parse(
    await request(url, "POST", formEncode(form), {
      "Content-Type": "application/x-www-form-urlencoded",
      ...(extra || {}),
    }),
  );
}

export async function getText(path: string, absolute?: string, extra?: Record<string, string>): Promise<string> {
  const url = /^https?:\/\//.test(path) ? path : (absolute || apiBase()) + path;
  return await request(url, "GET", undefined, extra);
}

export function resultError(what: string, result: any, msg?: string): Error {
  const m = String(msg || "").trim() || "request refused";
  return new Error("acfun: " + what + ": " + m + " (result " + result + ")");
}

// ---------- pageInfo / ksPlayJson ----------

const PAGE_INFO_PREFIXES = [
  "window.pageInfo = window.videoInfo = ",
  "window.pageInfo = window.bangumiData = ",
  "window.__INITIAL_STATE__ = ",
];

// extractJSONObject scans a balanced JSON object, ignoring braces inside strings.
export function extractJSONObject(text: string, start: number): any {
  let depth = 0;
  let inString = false;
  let escaped = false;
  let end = -1;
  for (let j = start; j < text.length; j++) {
    const ch = text.charAt(j);
    if (inString) {
      if (escaped) escaped = false;
      else if (ch === "\\") escaped = true;
      else if (ch === '"') inString = false;
      continue;
    }
    if (ch === '"') inString = true;
    else if (ch === "{") depth++;
    else if (ch === "}") {
      depth--;
      if (depth === 0) {
        end = j + 1;
        break;
      }
    }
  }
  if (end < 0) throw new Error("acfun: truncated page data");
  return JSON.parse(text.slice(start, end));
}

export function parsePageInfo(html: string): any {
  for (const p of PAGE_INFO_PREFIXES) {
    const i = html.indexOf(p);
    if (i >= 0) return extractJSONObject(html, i + p.length);
  }
  throw new Error("acfun: no page data");
}

export function trimMediaURL(raw: string): string {
  const u = String(raw || "").trim();
  try {
    const p = new URL(u);
    if (p.protocol !== "https:" || !p.host) return "";
    return u;
  } catch (_) {
    return "";
  }
}

export interface Source {
  label: string;
  type: string;
  url: string;
}

function sourceRank(t: string): number {
  switch (String(t || "").toLowerCase()) {
    case "4k":
    case "2160p":
      return 6;
    case "1080p+":
      return 5;
    case "1080p":
      return 4;
    case "720p":
      return 3;
    case "540p":
    case "480p":
      return 2;
  }
  return 1;
}

export function streamSources(ks: any): Source[] {
  const out: Source[] = [];
  const seen: Record<string, boolean> = {};
  for (const set of ks.adaptationSet || []) {
    for (const r of set.representation || []) {
      const u = trimMediaURL(r.url);
      if (!u || seen[u]) continue;
      seen[u] = true;
      const typ = String(r.qualityType || "").trim();
      const label = String(r.qualityLabel || "").trim() || typ.toUpperCase() || "默认";
      out.push({ label, type: typ, url: u });
    }
  }
  out.sort((a, b) => sourceRank(b.type) - sourceRank(a.type));
  return out;
}

export function pickStream(sources: Source[]): { url: string; quality: string } {
  for (const want of ["1080p+", "1080p", "720p", "480p"]) {
    for (const s of sources) {
      if (s.type.toLowerCase() === want && s.url) return { url: s.url, quality: s.label };
    }
  }
  if (sources.length) return { url: sources[0].url, quality: sources[0].label };
  return { url: "", quality: "" };
}
