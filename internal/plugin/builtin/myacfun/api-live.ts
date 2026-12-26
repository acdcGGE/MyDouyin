// api-live.ts — AcFun live rooms, pull addresses, gifts, likes and chat for
// the MyAcFun plugin (ported from internal/acfun/client.go).
// Feature modules: api.ts, api-user.ts, api-mine.ts, api-live.ts, api-theater.ts.

import {
  ACFUN, UA, LIVE_ORIGIN, apiBase, flex, plainText, cleanCover, formEncode,
  request, getJSON, postForm, extractJSONObject, trimMediaURL,
} from "./core";
import type { Play, Source } from "./api";

declare const host: {
  getCookieHeader(rawUrl: string): string;
  kvGet?(key: string): string | undefined;
  kvSet?(key: string, value: string | null | undefined): void;
};

// ---------- types ----------

// LiveRoom is one room listed on AcFun's live homepage or among follows.
export interface LiveRoom {
  id: string;
  title: string;
  cover: string;
  author: string;
  online: string;
  authorID: string;
}

// LiveGift is one gift a live room offers.
export interface LiveGift {
  id: number;
  name: string;
  pic: string;
  price: number;
}

// LiveUser is one entry of a live room's audience, contributor or guard list.
export interface LiveUser {
  id: string;
  name: string;
  avatar: string;
  note: string;
  medalClub: string;
  medalLevel: number;
  friendship: number;
}

// LiveProfile is a room host's public profile.
export interface LiveProfile {
  name: string;
  avatar: string;
  fans: string;
  following: boolean;
}

// LiveSource carries the rendition bitrate beside the shared Source fields.
export interface LiveSource extends Source {
  bitrate: number;
}

// LivePlay is a resolved live pull address.
export interface LivePlay extends Play {
  isLive: true;
}

// ---------- local helpers ----------

const VIDEO_ID_RE = /^[0-9]{1,20}$/;
const MAX_GIFT_BATCH = 100;

function stripQuery(s: string): string {
  const str = String(s || "");
  const i = str.indexOf("?");
  return i >= 0 ? str.slice(0, i) : str;
}

// cookieJar collects the session cookies across the AcFun origins the live
// endpoints span (www, live and any configured mirror).
function cookieJar(): Record<string, string> {
  const jar: Record<string, string> = {};
  const urls = [ACFUN + "/", LIVE_ORIGIN + "/", liveOrigin() + "/", apiBase() + "/"];
  for (const u of urls) {
    let raw = "";
    try {
      raw = host.getCookieHeader(u) || "";
    } catch (_) {
      raw = "";
    }
    for (const part of raw.split(";")) {
      const i = part.indexOf("=");
      if (i <= 0) continue;
      const k = part.slice(0, i).trim();
      if (!k) continue;
      jar[k] = part.slice(i + 1).trim();
    }
  }
  return jar;
}

// extOrigin keeps live/token/kuaishou requests on the configured base when
// it is overridden (tests/mirrors), and on their real hosts otherwise.
function extOrigin(def: string): string {
  const b = apiBase().replace(/\/+$/, "");
  if (b && b !== ACFUN) return b;
  return def;
}

function liveOrigin(): string {
  return extOrigin(LIVE_ORIGIN);
}

function idOrigin(): string {
  return extOrigin("https://id.app.acfun.cn");
}

function ksOrigin(): string {
  return extOrigin("https://api.kuaishouzt.com");
}

// cookieHeaderWith is the session's cookies plus did, which live's start and
// social calls require alongside the session (Go's cookieHeaderWith).
export function cookieHeaderWith(did: string): string {
  const jar = cookieJar();
  if (did) jar["_did"] = did;
  return Object.keys(jar)
    .map((k) => k + "=" + jar[k])
    .join("; ");
}

function cookieDid(): string {
  return cookieJar()["_did"] || "";
}

// newLiveDid mirrors newLiveDID: "web_" + 16 random bytes as lowercase hex.
export function newLiveDid(): string {
  const bytes = new Uint8Array(16);
  const g: any = typeof globalThis !== "undefined" ? globalThis : {};
  if (g.crypto && typeof g.crypto.getRandomValues === "function") {
    g.crypto.getRandomValues(bytes);
  } else {
    let seed = Date.now();
    for (let i = 0; i < 16; i++) {
      seed = (seed * 1103515245 + 12345) % 0x80000000;
      bytes[i] = (Math.floor(Math.random() * 256) ^ (seed & 0xff)) & 0xff;
    }
  }
  let hex = "";
  for (let i = 0; i < bytes.length; i++) hex += bytes[i].toString(16).padStart(2, "0");
  return "web_" + hex;
}

// liveDid resolves the _did device id live calls carry: the session's _did
// cookie first, then a persisted id (kv), otherwise a fresh one.
export function liveDid(): string {
  const fromCookie = cookieDid();
  if (fromCookie) return fromCookie;
  const kvGet = host.kvGet;
  if (typeof kvGet === "function") {
    try {
      const saved = flex(kvGet.call(host, "acfun:live_did"));
      if (saved) return saved;
    } catch (_) {
      // fall through to generating a fresh id
    }
  }
  const did = newLiveDid();
  const kvSet = host.kvSet;
  if (typeof kvSet === "function") {
    try {
      kvSet.call(host, "acfun:live_did", did);
    } catch (_) {
      // persistence is best-effort
    }
  }
  return did;
}

// jsonObjectAfter finds marker and parses the JSON object that follows it
// (Go's jsonObjectAfter).
function jsonObjectAfter(data: string, marker: string): any {
  const i = data.indexOf(marker);
  if (i < 0) throw new Error("acfun: data not found");
  const j = data.indexOf("{", i);
  if (j < 0) throw new Error("acfun: data not found");
  try {
    return extractJSONObject(data, j);
  } catch (_) {
    throw new Error("acfun: bad json");
  }
}

// livePost posts a form to a live endpoint, sending the Origin/Referer/Cookie
// headers the live services expect, and returns the parsed JSON body.
async function livePost(
  endpoint: string,
  query: Array<[string, string]> | null,
  form: Array<[string, string]>,
  did: string,
): Promise<any> {
  let url = endpoint;
  if (query && query.length) url += "?" + formEncode(query);
  const text = await request(url, "POST", formEncode(form), {
    "User-Agent": UA,
    Accept: "application/json, text/plain, */*",
    "Content-Type": "application/x-www-form-urlencoded",
    Origin: LIVE_ORIGIN,
    Referer: LIVE_ORIGIN + "/",
    Cookie: cookieHeaderWith(did),
  });
  try {
    return JSON.parse(text);
  } catch (_) {
    throw new Error("acfun: live: bad json");
  }
}

// liveToken signs in anonymously: startPlay needs a token bound to the same
// device id, and a visitor is enough to watch.
async function liveToken(did: string): Promise<{ userID: string; tokenName: string; token: string }> {
  const tok =
    (await livePost(
      idOrigin() + "/rest/app/visitor/login",
      null,
      [["sid", "acfun.api.visitor"]],
      did,
    )) || {};
  const result = tok.result == null ? 0 : Number(tok.result);
  const userID = flex(tok.userId);
  const token = flex(tok["acfun.api.visitor_st"]);
  if (result !== 0 || !token || !userID) {
    throw new Error("acfun: live token result " + result);
  }
  return { userID, tokenName: "acfun.api.visitor_st", token };
}

// signedLiveToken is the session's live token; unlike liveToken it does not
// settle for an anonymous visitor.
async function signedLiveToken(did: string): Promise<{ userID: string; tokenName: string; token: string }> {
  const tok =
    (await livePost(
      idOrigin() + "/rest/web/token/get",
      null,
      [["sid", "acfun.midground.api"]],
      did,
    )) || {};
  const result = tok.result == null ? 0 : Number(tok.result);
  const userID = flex(tok.userId);
  const token = flex(tok["acfun.midground.api_st"]);
  if (result !== 0 || !token || !userID) {
    const msg = flex(tok.error_msg) || "请先登录";
    throw new Error("acfun: " + msg);
  }
  return { userID, tokenName: "acfun.midground.api_st", token };
}

interface LiveSession {
  userID: string;
  liveID: string;
  query: Array<[string, string]>;
  did: string;
}

// openLiveSession opens a startPlay with the signed-in token tok and yields
// the liveId and query the audience endpoints want.
async function openLiveSession(
  authorID: string,
  tok: { userID: string; tokenName: string; token: string },
  did: string,
): Promise<LiveSession> {
  const query: Array<[string, string]> = [
    ["subBiz", "mainApp"],
    ["kpn", "ACFUN_APP"],
    ["kpf", "PC_WEB"],
    ["userId", tok.userID],
    ["did", did],
    [tok.tokenName, tok.token],
  ];
  const sp =
    (await livePost(
      ksOrigin() + "/rest/zt/live/web/startPlay",
      query,
      [
        ["authorId", authorID],
        ["pullStreamType", "FLV"],
      ],
      did,
    )) || {};
  const result = sp.result == null ? 0 : Number(sp.result);
  const liveID = flex(sp.data && sp.data.liveId);
  if (result !== 1 || !liveID) {
    const msg = flex(sp.error_msg) || "直播会话建立失败";
    throw new Error("acfun: " + msg);
  }
  return { userID: tok.userID, liveID, query, did };
}

// liveSession signs in and opens a startPlay, yielding the liveId and query
// the signed-in audience endpoints want.
async function liveSession(authorID: string): Promise<LiveSession> {
  authorID = String(authorID || "").trim();
  if (!VIDEO_ID_RE.test(authorID)) throw new Error("acfun: invalid live author id");
  const did = liveDid();
  const tok = await signedLiveToken(did);
  return await openLiveSession(authorID, tok, did);
}

// liveReadSession opens a startPlay for a public audience list: it uses the
// session's live token when signed in and falls back to a visitor token.
async function liveReadSession(authorID: string): Promise<LiveSession> {
  authorID = String(authorID || "").trim();
  if (!VIDEO_ID_RE.test(authorID)) throw new Error("acfun: invalid live author id");
  const did = liveDid();
  let tok: { userID: string; tokenName: string; token: string };
  try {
    tok = await signedLiveToken(did);
  } catch (_) {
    tok = await liveToken(did);
  }
  return await openLiveSession(authorID, tok, did);
}

// liveActionResult posts a live audience action and checks its result code.
async function liveActionResult(
  endpoint: string,
  query: Array<[string, string]>,
  body: Array<[string, string]>,
  did: string,
  want: number,
  fallback: string,
): Promise<void> {
  const env = (await livePost(endpoint, query, body, did)) || {};
  const result = env.result == null ? 0 : Number(env.result);
  if (result !== want) {
    const msg = flex(env.error_msg) || fallback;
    throw new Error("acfun: " + msg);
  }
}

// ---------- rooms / catalog ----------

// liveRooms reads the rooms listed on AcFun's live homepage.
export async function liveRooms(): Promise<LiveRoom[]> {
  const raw = await request(liveOrigin() + "/", "GET");
  const state = jsonObjectAfter(raw, "__INITIAL_STATE__");
  const out: LiveRoom[] = [];
  for (const it of (state && state.liveList) || []) {
    const id = flex(it.liveId);
    const titleRaw = flex(it.title);
    if (!id || !titleRaw) continue;
    const covers = Array.isArray(it.coverUrls) ? it.coverUrls : [];
    const cover = covers.length ? cleanCover(flex(covers[0])) : "";
    out.push({
      id,
      title: plainText(titleRaw),
      cover,
      author: plainText(it.user && it.user.name),
      online: flex(it.formatOnlineCount),
      authorID: flex(it.authorId),
    });
  }
  return out;
}

// followedLiveRooms lists the hosts the account follows who are streaming now.
export async function followedLiveRooms(): Promise<LiveRoom[]> {
  const did = cookieDid();
  const extra: Record<string, string> = {};
  if (did) extra["udid"] = did;
  const env = await postForm("/rest/pc-direct/live/followLiveUsers", [], apiBase(), extra);
  const result = env && env.result != null ? Number(env.result) : 0;
  if (result !== 0) {
    const msg = flex(env && env.error_msg) || "加载关注直播失败";
    throw new Error("acfun: " + msg);
  }
  const out: LiveRoom[] = [];
  for (const it of (env && env.liveUsers) || []) {
    const id = flex(it.liveId);
    const titleRaw = flex(it.title);
    if (!id || !titleRaw) continue;
    const covers = Array.isArray(it.coverUrls) ? it.coverUrls : [];
    const cover = covers.length ? cleanCover(flex(covers[0])) : "";
    const authorID = flex(it.authorId) || flex(it.href);
    out.push({
      id,
      title: plainText(titleRaw),
      cover,
      author: plainText(it.user && it.user.name),
      online: flex(it.formatOnlineCount),
      authorID,
    });
  }
  return out;
}

// livePlay resolves a live room's pull address. AcFun's rooms are Kuaishou
// streams: an anonymous visitor token gates startPlay, whose manifest lists
// FLV renditions; the media proxy serves those as HLS to the in-app player.
export async function livePlay(authorID: string): Promise<LivePlay> {
  authorID = String(authorID || "").trim();
  if (!VIDEO_ID_RE.test(authorID)) throw new Error("acfun: invalid live author id");
  const did = newLiveDid();
  const tok = await liveToken(did);
  const query: Array<[string, string]> = [
    ["subBiz", "mainApp"],
    ["kpn", "ACFUN_APP"],
    ["kpf", "PC_WEB"],
    ["userId", tok.userID],
    ["did", did],
    [tok.tokenName, tok.token],
  ];
  const sp =
    (await livePost(
      ksOrigin() + "/rest/zt/live/web/startPlay",
      query,
      [
        ["authorId", authorID],
        ["pullStreamType", "FLV"],
      ],
      did,
    )) || {};
  const result = sp.result == null ? 0 : Number(sp.result);
  if (result !== 1) {
    if (result === 129004) throw new Error("acfun: 主播已下播");
    const msg = flex(sp.error_msg) || "直播地址解析失败";
    throw new Error("acfun: " + msg + " (" + result + ")");
  }
  let manifest: any;
  try {
    manifest = JSON.parse(flex(sp.data && sp.data.videoPlayRes));
  } catch (_) {
    throw new Error("acfun: invalid live play manifest");
  }
  const sources: LiveSource[] = [];
  let bestUrl = "";
  let bestBitrate = -1;
  let bestDefault = false;
  let bestLabel = "";
  for (const m of (manifest && manifest.liveAdaptiveManifest) || []) {
    const reps = (m && m.adaptationSet && m.adaptationSet.representation) || [];
    for (const r of reps) {
      const u = trimMediaURL(r && r.url);
      if (!u) continue;
      const bitrate = Number(r.bitrate) || 0;
      const isDefault = r.defaultSelect === true;
      let label = flex(r.name);
      if (!label) {
        label = bitrate > 0 ? Math.trunc(bitrate / 1000) + "K" : "默认";
      }
      sources.push({ label, type: "", url: u, bitrate });
      const better =
        bestUrl === "" ||
        (isDefault && !bestDefault) ||
        (isDefault === bestDefault && bitrate > bestBitrate);
      if (better) {
        bestUrl = u;
        bestBitrate = bitrate;
        bestDefault = isDefault;
        bestLabel = label;
      }
    }
  }
  if (!bestUrl) throw new Error("acfun: no live address");
  sources.sort((a, b) => b.bitrate - a.bitrate);
  return {
    url: bestUrl,
    quality: bestLabel,
    sources,
    title: "",
    description: "",
    cover: "",
    duration: 0,
    tags: [],
    author: "",
    authorID,
    authorAvatar: "",
    videoID: "",
    channelID: "",
    channelName: "",
    commentCount: 0,
    viewCount: 0,
    danmakuCount: 0,
    likeCount: 0,
    favoriteCount: 0,
    uploadTime: "",
    isLive: true,
  };
}

// ---------- interaction ----------

// sendLiveComment posts a chat line into a live room. It signs in with the
// session, opens a short-lived startPlay under that identity, and speaks there.
export async function sendLiveComment(authorID: string, content: string): Promise<void> {
  content = String(content || "").trim();
  if (!content) throw new Error("acfun: empty comment");
  const s = await liveSession(authorID);
  return liveActionResult(
    ksOrigin() + "/rest/zt/live/web/audience/action/comment",
    s.query,
    [
      ["visitorId", s.userID],
      ["liveId", s.liveID],
      ["content", content],
    ],
    s.did,
    1,
    "发送失败",
  );
}

// likeLive sends a like burst to the room.
export async function likeLive(authorID: string, count: number): Promise<void> {
  let n = Math.trunc(Number(count));
  if (!(n > 0)) n = 1;
  const s = await liveSession(authorID);
  return liveActionResult(
    ksOrigin() + "/rest/zt/live/web/audience/action/like",
    s.query,
    [
      ["visitorId", s.userID],
      ["liveId", s.liveID],
      ["count", String(n)],
      ["durationMs", "800"],
    ],
    s.did,
    1,
    "点赞失败",
  );
}

// liveGifts lists the gifts the room offers.
export async function liveGifts(authorID: string): Promise<LiveGift[]> {
  const s = await liveReadSession(authorID);
  const env =
    (await livePost(
      ksOrigin() + "/rest/zt/live/web/gift/list",
      s.query,
      [
        ["visitorId", s.userID],
        ["liveId", s.liveID],
        ["giftListHash", ""],
      ],
      s.did,
    )) || {};
  const result = env.result == null ? 0 : Number(env.result);
  if (result !== 1) {
    const msg = flex(env.error_msg) || "礼物列表加载失败";
    throw new Error("acfun: " + msg);
  }
  const list = (env.data && env.data.giftList) || [];
  const gifts: LiveGift[] = [];
  for (const g of list) {
    const small = Array.isArray(g.smallPngPicList) ? g.smallPngPicList : [];
    const png = Array.isArray(g.pngPicList) ? g.pngPicList : [];
    let pic = "";
    if (small.length) pic = flex(small[0] && small[0].url);
    else if (png.length) pic = flex(png[0] && png[0].url);
    gifts.push({
      id: Number(flex(g.giftId)) || 0,
      name: flex(g.giftName),
      pic,
      price: Number(flex(g.giftPrice)) || 0,
    });
  }
  return gifts;
}

function liveUserFromJSON(u: any): LiveUser {
  const av = Array.isArray(u && u.avatar) && u.avatar.length ? u.avatar[0] : u && u.avatar;
  let avatar = "";
  if (typeof av === "string") avatar = cleanCover(av);
  else if (av && typeof av === "object") avatar = cleanCover(flex(av.url));
  return {
    id: flex(u && u.userId),
    name: plainText(flex(u && u.nickname)),
    avatar,
    note: flex(u && u.displaySendAmount),
    medalClub: "",
    medalLevel: 0,
    friendship: 0,
  };
}

function liveUsersFromEnv(env: any, fallback: string): LiveUser[] {
  const result = env && env.result != null ? Number(env.result) : 0;
  if (result !== 1) throw new Error("acfun: " + (flex(env && env.error_msg) || fallback));
  const out: LiveUser[] = [];
  for (const it of (env && env.data && env.data.list) || []) {
    const u = liveUserFromJSON(it);
    if (u.id || u.name) out.push(u);
  }
  return out;
}

// liveViewers lists the room's top 50 online viewers.
export async function liveViewers(authorID: string): Promise<LiveUser[]> {
  const s = await liveReadSession(authorID);
  const env =
    (await livePost(
      ksOrigin() + "/rest/zt/live/web/watchingList",
      s.query,
      [
        ["visitorId", s.userID],
        ["liveId", s.liveID],
      ],
      s.did,
    )) || {};
  return liveUsersFromEnv(env, "在线观众加载失败");
}

// liveContributors lists the hosts's top 50 gift contributors in the last
// seven days (getBillboard).
export async function liveContributors(authorID: string): Promise<LiveUser[]> {
  const s = await liveReadSession(authorID);
  const env =
    (await livePost(
      ksOrigin() + "/rest/zt/live/billboard",
      s.query,
      [["authorId", authorID]],
      s.did,
    )) || {};
  return liveUsersFromEnv(env, "贡献榜加载失败");
}

// liveGuards lists the host's guard fan-club rank by friendship degree.
export async function liveGuards(authorID: string): Promise<LiveUser[]> {
  authorID = String(authorID || "").trim();
  if (!VIDEO_ID_RE.test(authorID)) throw new Error("acfun: invalid live author id");
  const raw = await request(
    liveOrigin() + "/rest/pc-direct/fansClub/friendshipDegreeRankInfo?uperId=" + encodeURIComponent(authorID),
    "GET",
  );
  let env: any;
  try {
    env = JSON.parse(raw);
  } catch (_) {
    throw new Error("acfun: bad json");
  }
  const result = env && env.result != null ? Number(env.result) : 0;
  if (result !== 0) {
    throw new Error("acfun: " + (flex(env && env.error_msg) || "守护榜加载失败"));
  }
  const out: LiveUser[] = [];
  for (const it of (env && env.friendshipDegreeRank) || []) {
    const info = (it && it.userInfo) || {};
    const u: LiveUser = {
      id: flex(it && it.userId),
      name: plainText(flex(info.name)),
      avatar: cleanCover(flex(info.headUrl)),
      note: "",
      medalClub: "",
      medalLevel: Number(flex(it && it.medalLevel)) || 0,
      friendship: Number(flex(it && it.friendshipDegree)) || 0,
    };
    if (u.id || u.name) out.push(u);
  }
  return out;
}

// sendGift sends giftID batch times into the room.
export async function sendGift(authorID: string, giftID: number, batch: number): Promise<void> {
  let b = Math.trunc(Number(batch));
  if (!(b > 0)) b = 1;
  if (b > MAX_GIFT_BATCH) b = MAX_GIFT_BATCH;
  const s = await liveSession(authorID);
  return liveActionResult(
    ksOrigin() + "/rest/zt/live/web/gift/send",
    s.query,
    [
      ["visitorId", s.userID],
      ["liveId", s.liveID],
      ["giftId", String(giftID)],
      ["batchSize", String(b)],
      ["comboKey", newLiveDid()],
    ],
    s.did,
    1,
    "送礼失败",
  );
}

// ---------- host profile / section ----------

// liveProfile reads a room host's public profile from the PC site.
export async function liveProfile(userID: string): Promise<LiveProfile> {
  userID = String(userID || "").trim();
  if (!userID) throw new Error("acfun: empty user id");
  const env = await getJSON("/rest/pc-direct/user/userInfo", [["userId", userID]]);
  const result = env && env.result != null ? Number(env.result) : 0;
  if (result !== 0) throw new Error("acfun: 主播信息加载失败");
  const p = (env && env.profile) || {};
  return {
    name: plainText(p.name),
    avatar: stripQuery(flex(p.headUrl)),
    fans: flex(p.followed),
    following: p.isFollowing === true,
  };
}

// liveCategory reads a room's section, e.g. "游戏直播 · 主机单机".
export async function liveCategory(authorID: string): Promise<string> {
  authorID = String(authorID || "").trim();
  if (!VIDEO_ID_RE.test(authorID)) throw new Error("acfun: invalid live author id");
  const raw = await request(liveOrigin() + "/live/" + authorID, "GET");
  const state = jsonObjectAfter(raw, "__INITIAL_STATE__");
  const t = (state && state.liveInfo && state.liveInfo.type) || {};
  const category = plainText(t.categoryName);
  const name = plainText(t.name);
  if (category && name && category !== name) return category + " · " + name;
  if (name) return name;
  if (category) return category;
  throw new Error("acfun: 直播分区未知");
}
