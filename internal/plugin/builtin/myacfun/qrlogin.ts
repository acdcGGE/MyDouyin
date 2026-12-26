// qrlogin.ts — AcFun 扫码登录，移植自 internal/acfun/qrlogin.go。
//
// 流程与 AcFun 登录页一致，全部走 scan.acfun.cn：
//   /start       申请二维码（qrLoginToken + qrLoginSignature + PNG）
//   /scanResult  长轮询到手机扫码，返回刷新后的 qrLoginSignature
//   /acceptResult 长轮询到手机确认，Set-Cookie 下发登录态
// 宿主契约（qrStart/qrPoll）每次 qrPoll 有 30s 超时，因此这里把长轮询
// 拆成按宿主节奏进行的短长轮询；会话状态放 kv，避免 worker 池切换丢状态。

import { ACFUN, apiBase, resultError } from "./core";
import { profile } from "./api";

declare const host: {
  config(): { baseUrl: string; proxyUrl: string; direct: boolean };
  getCookieHeader(rawUrl: string): string;
  importCookie(rawCookie: string, targetUrl?: string): void;
  clearCookies(): void;
  nowMillis(): number;
  kvGet(key: string): string | undefined;
  kvSet(key: string, value: string | null | undefined): void;
  randomHex?(numBytes: number): string;
};

const QR_PATH_PREFIX = "/rest/pc-direct/qr";
const QR_START_PATH = "/start";
const QR_SCAN_PATH = "/scanResult";
const QR_ACCEPT_PATH = "/acceptResult";

const QR_SESSION_KEY = "acfun_qr_session";

// 宿主 qrPoll 的单次上下文上限是 30s，收尾还要留 profile 校验的时间。
const QR_START_TIMEOUT_MS = 15_000;
const QR_SCAN_TIMEOUT_MS = 20_000;
const QR_ACCEPT_TIMEOUT_MS = 12_000;

const QR_UA =
  "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0 Safari/537.36";

interface ActiveQRSession {
  id: string;
  token: string;
  signature: string;
  phase: "scan" | "accept";
  expiresAt: number;
}

interface QRRequestResult {
  text: string;
  setCookies: string[];
}

function sval(v: unknown): string {
  if (typeof v === "string") return v;
  if (typeof v === "number" || typeof v === "boolean") return String(v);
  return "";
}

function intOf(v: unknown): number {
  const n = Number(v);
  return Number.isFinite(n) ? Math.trunc(n) : 0;
}

function firstNonEmpty(...values: unknown[]): string {
  for (const v of values) {
    const s = sval(v);
    if (s.trim() !== "") return s;
  }
  return "";
}

function errText(e: unknown): string {
  if (!e) return "未知错误";
  if (e instanceof Error) return e.message || String(e);
  return String(e);
}

function wrapErr(prefix: string, e: unknown): Error {
  const msg = errText(e);
  if (msg.startsWith("acfun:")) return e instanceof Error ? e : new Error(msg);
  return new Error(prefix + msg);
}

function randomID(): string {
  try {
    if (typeof host.randomHex === "function") {
      const h = host.randomHex(8);
      if (h) return "acfun-qr-" + h;
    }
  } catch {
    // fall through to Math.random
  }
  return "acfun-qr-" + Math.random().toString(16).slice(2) + host.nowMillis().toString(16);
}

// 与 core.ts 的 apiBase() 一致：非默认 baseUrl（测试/代理）走配置地址；
// 默认时扫码接口按 Go 实现留在 scan.acfun.cn，别混到 www 上。
function qrBase(): string {
  const base = apiBase().replace(/\/+$/, "");
  if (base && base !== ACFUN) return base + QR_PATH_PREFIX;
  return "https://scan.acfun.cn" + QR_PATH_PREFIX;
}

function cookieHeaderValue(header: string, name: string): string {
  for (const part of String(header || "").split(";")) {
    const p = part.trim();
    const i = p.indexOf("=");
    if (i > 0 && p.slice(0, i).trim() === name) return p.slice(i + 1).trim();
  }
  return "";
}

// 响应的每条 Set-Cookie。getSetCookie 存在时优先，退化按逗号拆分并粗略并回 expires 里的逗号。
function setCookieList(headers: Headers): string[] {
  const anyHeaders = headers as unknown as { getSetCookie?: () => string[] };
  if (typeof anyHeaders.getSetCookie === "function") {
    try {
      const list = anyHeaders.getSetCookie();
      if (Array.isArray(list) && list.length > 0) return list.map((x) => String(x));
    } catch {
      // fall through to get("set-cookie")
    }
  }
  const sc = headers.get("set-cookie");
  return sc ? sc.split(/,(?=\s*[^;,=]+=[^;,]+)/) : [];
}

function collectCookies(setCookies: string[]): Record<string, string> {
  const cookies: Record<string, string> = {};
  for (const raw of setCookies) {
    const pair = String(raw || "").split(";")[0];
    const i = pair.indexOf("=");
    if (i <= 0) continue;
    const name = pair.slice(0, i).trim();
    let value = pair.slice(i + 1).trim();
    if (value.length >= 2 && value.startsWith('"') && value.endsWith('"')) {
      value = value.slice(1, -1);
    }
    if (name && value) cookies[name] = value;
  }
  return cookies;
}

function isLongPollTimeout(e: unknown): boolean {
  const name = String((e as any)?.name || "");
  const msg = errText(e).toLowerCase();
  return (
    name === "AbortError" ||
    name === "TimeoutError" ||
    msg.includes("abort") ||
    msg.includes("timeout")
  );
}

async function qrRequest(
  path: string,
  params: Array<[string, string]>,
  timeoutMs: number,
): Promise<QRRequestResult> {
  const query = params.concat([["_", String(host.nowMillis())]]);
  const qs = query
    .map(([k, v]) => encodeURIComponent(k) + "=" + encodeURIComponent(v))
    .join("&");
  const url = qrBase() + path + "?" + qs;

  const headers: Record<string, string> = {
    "User-Agent": QR_UA,
    Referer: ACFUN + "/",
    Accept: "application/json, text/plain, */*",
  };
  // 扫码接口只要设备 id：带上登录态 Cookie 会让新登录带上旧会话。
  const did =
    cookieHeaderValue(host.getCookieHeader(ACFUN) || "", "_did") ||
    cookieHeaderValue(host.getCookieHeader(qrBase()) || "", "_did");
  if (did) headers["Cookie"] = "_did=" + did;

  const ac = new AbortController();
  const timer = setTimeout(() => ac.abort(), Math.max(1000, timeoutMs));
  try {
    const resp = await fetch(url, { method: "GET", headers, signal: ac.signal });
    if (!resp.ok) {
      try {
        const body = resp.body as any;
        if (body && typeof body.cancel === "function") await body.cancel();
      } catch {
        // ignore body cleanup failure
      }
      if (resp.status === 401) throw new Error("acfun: session rejected (HTTP 401)");
      if (resp.status === 403) throw new Error("acfun: request forbidden (HTTP 403)");
      throw new Error("acfun: HTTP " + resp.status);
    }
    const text = await resp.text();
    return { text, setCookies: setCookieList(resp.headers) };
  } finally {
    clearTimeout(timer);
  }
}

type QRResultKind = "expired" | "canceled" | "other";

function classifyQRResult(result: number, msg: string): { kind: QRResultKind; error?: Error } {
  const low = msg.toLowerCase();
  if (result === 100400002 || low.includes("expired")) return { kind: "expired" };
  if (result === 100400004 || low.includes("cancel")) return { kind: "canceled" };
  return { kind: "other", error: resultError("qr login", result, msg) };
}

function validBase64Image(data: string): boolean {
  const s = String(data || "").replace(/\s+/g, "");
  if (!s) return false;
  const atobFn = (globalThis as any).atob;
  if (typeof atobFn === "function") {
    try {
      return atobFn(s).length > 0;
    } catch {
      return false;
    }
  }
  return /^[A-Za-z0-9+/]+={0,2}$/.test(s) && s.length % 4 !== 1;
}

function loadSession(): ActiveQRSession | null {
  const raw = host.kvGet(QR_SESSION_KEY);
  if (!raw) return null;
  try {
    const v = JSON.parse(raw);
    if (!v || typeof v !== "object") return null;
    const id = sval(v.id);
    const token = sval(v.token);
    const signature = sval(v.signature);
    if (!id || !token || !signature) return null;
    return {
      id,
      token,
      signature,
      phase: v.phase === "accept" ? "accept" : "scan",
      expiresAt: Number(v.expiresAt) || 0,
    };
  } catch {
    return null;
  }
}

function saveSession(s: ActiveQRSession): void {
  host.kvSet(QR_SESSION_KEY, JSON.stringify(s));
}

function clearSession(): void {
  try {
    host.kvSet(QR_SESSION_KEY, "");
  } catch {
    // ignore storage failures
  }
}

export function qrLoginAvailable(): boolean {
  return (
    typeof fetch === "function" &&
    typeof host.importCookie === "function" &&
    typeof host.kvGet === "function"
  );
}

// qrStart asks scan.acfun.cn for a new login code.
export async function qrStart(): Promise<any> {
  let raw: QRRequestResult;
  try {
    raw = await qrRequest(QR_START_PATH, [["type", "WEB_LOGIN"]], QR_START_TIMEOUT_MS);
  } catch (e) {
    throw wrapErr("acfun: qr start: ", e);
  }

  let env: any;
  try {
    env = JSON.parse(raw.text);
  } catch (e) {
    throw new Error("acfun: qr start: " + errText(e));
  }

  const result = intOf(env.result);
  if (result !== 0) {
    const classified = classifyQRResult(result, firstNonEmpty(env.error_msg, env.msg));
    if (classified.kind === "expired") throw new Error("acfun: login code expired");
    if (classified.kind === "canceled") throw new Error("acfun: login cancelled on the phone");
    throw classified.error || new Error("acfun: qr login failed");
  }

  const token = sval(env.qrLoginToken);
  const signature = sval(env.qrLoginSignature);
  const imageData = sval(env.imageData);
  if (!token || !signature || !imageData) {
    throw new Error("acfun: qr start: incomplete response");
  }
  if (!validBase64Image(imageData)) {
    throw new Error("acfun: qr start: bad image data");
  }

  const expireMs = Number(env.expireTime);
  const ttlMs = Number.isFinite(expireMs) && expireMs > 0 ? expireMs : 120_000;
  const expiresInSec = Math.max(1, Math.floor(ttlMs / 1000));
  const sessionID = randomID();
  const now = host.nowMillis();
  saveSession({
    id: sessionID,
    token,
    signature,
    phase: "scan",
    expiresAt: now + ttlMs,
  });

  // AcFun 的二维码图片里编码的就是这个地址，宿主按 qr_url 自行生成二维码。
  const qrURL = "http://scan.acfun.cn/l/" + token;
  return {
    session_id: sessionID,
    qr_url: qrURL,
    expires_in_sec: expiresInSec,
    poll_interval_sec: 1,
    hint: "打开 AcFun App，扫一扫登录",
  };
}

// qrPoll advances the scan/accept state machine one step.
export async function qrPoll(sessionId: string): Promise<any> {
  const id = sval(sessionId).trim();
  const active = loadSession();
  if (!active || active.id !== id) {
    return { status: "expired", message: "二维码已过期，请刷新" };
  }
  if (host.nowMillis() >= active.expiresAt) {
    clearSession();
    return { status: "expired", message: "二维码已过期，请刷新" };
  }

  if (active.phase === "scan") {
    let raw: QRRequestResult;
    try {
      raw = await qrRequest(
        QR_SCAN_PATH,
        [
          ["qrLoginToken", active.token],
          ["qrLoginSignature", active.signature],
        ],
        QR_SCAN_TIMEOUT_MS,
      );
    } catch (e) {
      if (isLongPollTimeout(e)) {
        return { status: "waiting", message: "等待 AcFun App 扫码…" };
      }
      throw wrapErr("acfun: qr scan: ", e);
    }

    let env: any;
    try {
      env = JSON.parse(raw.text);
    } catch (e) {
      throw new Error("acfun: qr scan: " + errText(e));
    }

    const result = intOf(env.result);
    if (result !== 0) {
      const classified = classifyQRResult(result, firstNonEmpty(env.error_msg, env.msg));
      if (classified.kind === "expired") {
        clearSession();
        return { status: "expired", message: "二维码已过期，请刷新" };
      }
      if (classified.kind === "canceled") {
        clearSession();
        return { status: "failed", message: "已在手机上取消登录，请刷新二维码" };
      }
      clearSession();
      return { status: "failed", message: errText(classified.error) };
    }

    if (sval(env.status) !== "SCANNED") {
      clearSession();
      return { status: "failed", message: 'acfun: qr scan: unexpected status "' + sval(env.status) + '"' };
    }
    const signature = sval(env.qrLoginSignature);
    if (!signature.trim()) {
      clearSession();
      return { status: "failed", message: "acfun: qr scan: missing signature" };
    }

    // 扫码后签名会刷新，acceptResult 必须带新的签名。
    active.signature = signature;
    active.phase = "accept";
    saveSession(active);
    return { status: "scanned", message: "已扫码，请在手机上确认登录" };
  }

  // accept phase: long-poll until the phone confirms, then collect Set-Cookie.
  let raw: QRRequestResult;
  try {
    raw = await qrRequest(
      QR_ACCEPT_PATH,
      [
        ["qrLoginToken", active.token],
        ["qrLoginSignature", active.signature],
      ],
      QR_ACCEPT_TIMEOUT_MS,
    );
  } catch (e) {
    if (isLongPollTimeout(e)) {
      return { status: "scanned", message: "已扫码，请在手机上确认登录" };
    }
    throw wrapErr("acfun: qr accept: ", e);
  }

  let env: any;
  try {
    env = JSON.parse(raw.text);
  } catch (e) {
    clearSession();
    return { status: "failed", message: "acfun: qr accept: " + errText(e) };
  }

  const result = intOf(env.result);
  if (result !== 0) {
    const classified = classifyQRResult(result, firstNonEmpty(env.error_msg, env.msg));
    clearSession();
    if (classified.kind === "expired") {
      return { status: "expired", message: "二维码已过期，请刷新" };
    }
    if (classified.kind === "canceled") {
      return { status: "failed", message: "已在手机上取消登录，请刷新二维码" };
    }
    return { status: "failed", message: errText(classified.error) };
  }

  if (sval(env.status) !== "ACCEPTED") {
    clearSession();
    return { status: "failed", message: 'acfun: qr accept: unexpected status "' + sval(env.status) + '"' };
  }

  const cookies = collectCookies(raw.setCookies);
  const names = Object.keys(cookies);
  if (names.length === 0) {
    clearSession();
    return { status: "failed", message: "acfun: qr accept: no session cookies in the reply" };
  }
  const rawCookie = names.map((k) => k + "=" + cookies[k]).join("; ");

  clearSession();
  // Keep the old session so a rejected login does not sign the user out.
  let previousCookie = "";
  try {
    previousCookie = host.getCookieHeader(ACFUN) || "";
  } catch {
    previousCookie = "";
  }
  try {
    host.importCookie(rawCookie, ACFUN);
  } catch (e) {
    return { status: "failed", message: "登录校验失败：" + errText(e) };
  }

  let acc: any = null;
  let profileErr: unknown = null;
  try {
    acc = await profile();
  } catch (e) {
    profileErr = e;
  }

  const accepted =
    !profileErr &&
    acc &&
    acc.signedIn &&
    String(acc.userID || "").trim() !== "";
  if (!accepted) {
    // AcFun 没接受这次登录：不留未验证的会话，并恢复登录前已有的会话。
    try {
      host.clearCookies();
      if (/(?:^|;\s*)(?:acPasstoken|acfun\.midground\.api_st)=[^;\s]+/.test(previousCookie)) {
        host.importCookie(previousCookie, ACFUN);
      }
    } catch {
      // ignore
    }
    let reason = "";
    if (profileErr) reason = errText(profileErr);
    else if (!acc || !acc.signedIn) reason = "AcFun 未接受这次登录，请重新扫码";
    else reason = "账号信息为空";
    return { status: "failed", message: "登录校验失败：" + reason };
  }

  const account = String(acc.name || acc.userID || "已登录").trim();
  return { status: "confirmed", account, message: "登录成功" };
}
