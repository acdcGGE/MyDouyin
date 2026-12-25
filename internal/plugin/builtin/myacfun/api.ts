// api.ts — AcFun Web API client for the MyAcFun plugin.
// Endpoints mirror internal/acfun/client.go: JSON REST under /rest/pc-direct,
// pageInfo/ksPlayJson embedded in /v/ac<id> HTML, JSON danmaku, cookie auth.

declare const host: {
  config(): { baseUrl: string; proxyUrl: string; direct: boolean };
  getCookieHeader(rawUrl: string): string;
  importCookie(rawCookie: string, targetUrl?: string): void;
  clearCookies(): void;
  nowMillis(): number;
};

export const ACFUN = "https://www.acfun.cn";
export const UA =
  "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0.0.0 Safari/537.36";

export function apiBase(): string {
  const b = (host.config().baseUrl || "").trim().replace(/\/+$/, "");
  if (!b || b === ACFUN) return ACFUN;
  return b;
}

// ---------- shared types ----------

export interface Video {
  id: string; // ac id (the /v/ac<id> number)
  title: string;
  cover: string;
  author: string;
  authorID: string;
  date: string;
  duration: number; // seconds
  views: string;
}

export interface Page {
  items: Video[];
  hasMore: boolean;
  page: number;
}

export interface Source {
  label: string;
  type: string;
  url: string;
}

export interface Play {
  url: string;
  quality: string;
  sources: Source[];
  title: string;
  description: string;
  cover: string;
  duration: number; // seconds
  tags: string[];
  author: string;
  authorID: string;
  authorAvatar: string;
  videoID: string; // internal id for danmaku
  channelID: string;
  channelName: string;
  commentCount: number;
  viewCount: number;
  danmakuCount: number;
  likeCount: number;
  favoriteCount: number;
  uploadTime: string;
}

export interface Danmaku {
  body: string;
  position: number; // ms
  color: number;
  mode: number;
}

export interface Comment {
  id: string;
  author: string;
  avatar: string;
  text: string;
  timeText: string;
  likeCount: number;
  replyCount: number;
  floor: number;
  replyToName?: string;
}

export interface Account {
  signedIn: boolean;
  userID: string;
  name: string;
  avatar: string;
}

// ---------- helpers ----------

function flex(v: any): string {
  if (v === null || v === undefined) return "";
  if (typeof v === "string") return v.trim();
  if (typeof v === "number" || typeof v === "boolean") return String(v);
  return "";
}

function plainText(s: string): string {
  return String(s || "").replace(/<[^>]*>/g, "").replace(/&amp;/g, "&").replace(/&lt;/g, "<").replace(/&gt;/g, ">").replace(/&quot;/g, '"').trim();
}

function cleanCover(s: string): string {
  const u = String(s || "").replace(/^https?:/, "https:").trim();
  if (!/^https?:\/\//.test(u)) return "";
  return u;
}

function countOf(v: any): number {
  const s = flex(v).replace(/,/g, "");
  if (/^\d+$/.test(s)) return parseInt(s, 10);
  const m = s.match(/(\d+(?:\.\d+)?)\s*([万千亿])/);
  if (!m) return 0;
  const mult: Record<string, number> = { 万: 10000, 千: 1000, 亿: 100000000 };
  return Math.round(parseFloat(m[1]) * (mult[m[2]] || 1));
}

function dateOfMillis(ms: number): string {
  if (!ms || ms <= 0) return "";
  const d = new Date(ms > 1e12 ? ms : ms * 1000);
  if (isNaN(d.getTime())) return "";
  return d.getFullYear() + "-" + String(d.getMonth() + 1).padStart(2, "0") + "-" + String(d.getDate()).padStart(2, "0");
}

function parseClock(s: string): number {
  const parts = String(s || "").split(":").map((x) => parseInt(x, 10) || 0);
  if (parts.length === 3) return parts[0] * 3600 + parts[1] * 60 + parts[2];
  if (parts.length === 2) return parts[0] * 60 + parts[1];
  return 0;
}

function formEncode(pairs: Array<[string, string]>): string {
  return pairs.map(([k, v]) => encodeURIComponent(k) + "=" + encodeURIComponent(v)).join("&");
}

function browserHeaders(url: string, extra?: Record<string, string>): Record<string, string> {
  const origin = new URL(url).origin;
  const h: Record<string, string> = {
    "User-Agent": UA,
    Accept: "application/json, text/plain, */*",
    Referer: ACFUN + "/",
    Origin: origin,
  };
  const ck = host.getCookieHeader(url);
  if (ck) h["Cookie"] = ck;
  if (extra) for (const k in extra) h[k] = extra[k];
  return h;
}

const FETCH_TIMEOUT_MS = 15000;

async function request(url: string, method: string, body?: string, extra?: Record<string, string>): Promise<string> {
  const headers = browserHeaders(url, extra);
  const opts: any = { method, headers, body };
  if (typeof AbortSignal !== "undefined" && typeof (AbortSignal as any).timeout === "function") {
    opts.signal = (AbortSignal as any).timeout(FETCH_TIMEOUT_MS);
  }
  const resp = await fetch(url, opts);
  if (!resp.ok) throw new Error("acfun: HTTP " + resp.status);
  return await resp.text();
}

async function getJSON(path: string, params?: Array<[string, string]>): Promise<any> {
  let url = apiBase() + path;
  if (params && params.length) url += "?" + formEncode(params);
  return JSON.parse(await request(url, "GET"));
}

async function postForm(path: string, form: Array<[string, string]>, absolute?: string): Promise<any> {
  const url = (absolute || apiBase()) + path;
  return JSON.parse(await request(url, "POST", formEncode(form), {
    "Content-Type": "application/x-www-form-urlencoded",
  }));
}

// ---------- channels / rank / feed ----------

export async function channels(): Promise<Array<{ id: string; name: string; children: Array<{ id: string; name: string }> }>> {
  const env = await getJSON("/rest/pc-direct/page/queryNavigators");
  if (env.result !== 0) throw new Error("acfun: channels failed");
  const out: Array<{ id: string; name: string; children: Array<{ id: string; name: string }> }> = [];
  for (const n of (env.data || [])) {
    const id = flex(n.cid);
    const children: Array<{ id: string; name: string }> = [];
    for (const c of (n.children || [])) {
      const kid = flex(c.cid);
      if (kid && kid !== "0") children.push({ id: kid, name: plainText(c.navName) });
    }
    if (id && id !== "0" && children.length) out.push({ id, name: plainText(n.navName), children });
  }
  return out;
}

// rankPeriod maps the plugin's short period ids to the values AcFun's rank
// endpoint expects; an unknown period falls back to the daily ranking.
function rankPeriod(period: string): string {
  const p = String(period || "").trim().toLowerCase();
  if (p === "3d" || p === "three_days") return "THREE_DAYS";
  if (p === "week") return "WEEK";
  return "DAY";
}

export async function rank(period: string, channelID: string, subChannelID: string): Promise<Page> {
  const q: Array<[string, string]> = [
    ["channelId", channelID || "0"],
    ["subChannelId", subChannelID || "0"],
    ["rankPeriod", rankPeriod(period)],
    ["rankLimit", "50"],
  ];
  const env = await getJSON("/rest/pc-direct/rank/channel", q);
  if (env.result !== 0) throw new Error("acfun: rank failed");
  const seen: Record<string, boolean> = {};
  const items: Video[] = [];
  for (const it of (env.rankList || [])) {
    const id = flex(it.dougaId);
    const title = plainText(it.contentTitle) || plainText(it.title);
    const cover = cleanCover(it.videoCover) || cleanCover(it.coverUrl);
    if (!id || !title || !cover || seen[id]) continue;
    seen[id] = true;
    items.push({
      id, title, cover,
      author: plainText(it.userName),
      authorID: flex(it.userId),
      date: dateOfMillis(it.contributeTime),
      duration: Math.round((it.duration || 0) / 1000),
      views: countOf(it.viewCount) ? String(countOf(it.viewCount)) : "",
    });
  }
  return { items, hasMore: false, page: 1 };
}

export async function channelFeed(channelID: string, page: number, sortField: string): Promise<Page> {
  const form: Array<[string, string]> = [
    ["sortField", sortField || "createTime"],
    ["channelId", channelID || "0"],
    ["page", String(Math.max(1, page))],
  ];
  const env = await postForm("/rest/pc-direct/channel/resource/query/match", form);
  if (env.result !== 0) throw new Error("acfun: channel videos failed");
  const seen: Record<string, boolean> = {};
  const items: Video[] = [];
  for (const it of (env.feed || [])) {
    const id = flex(it.dougaId);
    const title = plainText(it.title);
    const cover = cleanCover(it.coverUrl);
    if (!id || !title || !cover || seen[id]) continue;
    seen[id] = true;
    items.push({
      id, title, cover,
      author: plainText(it.user && it.user.name),
      authorID: flex(it.user && it.user.id),
      date: dateOfMillis(it.createTimeMillis),
      duration: Math.round((it.durationMillis || 0) / 1000),
      views: String(it.viewCountShow || it.viewCount || ""),
    });
  }
  return { items, hasMore: (env.total || 0) > 0 && page * 30 < env.total, page };
}

export async function search(keyword: string, page: number): Promise<Page> {
  const q: Array<[string, string]> = [["keyword", keyword], ["pCursor", String(Math.max(1, page))], ["pageSize", "30"]];
  const env = await getJSON("/rest/pc-direct/search/video", q);
  if (env.result !== 0) throw new Error("acfun: search failed");
  const seen: Record<string, boolean> = {};
  const items: Video[] = [];
  for (const it of (env.videoList || [])) {
    // contentId is the ac id of the /v/ac<id> page; videoId is the internal stream id.
    const id = flex(it.contentId) || flex(it.videoId);
    const title = plainText(it.title) || plainText(it.emTitle);
    const cover = cleanCover(it.coverUrl);
    if (!id || !title || seen[id]) continue;
    seen[id] = true;
    items.push({
      id, title, cover,
      author: plainText(it.userName),
      authorID: flex(it.userId),
      date: dateOfMillis(it.ctime),
      duration: parseClock(it.playDuration),
      views: String(it.viewCountInfo || "").replace(/次播放$/, ""),
    });
  }
  const hasMore = env.pageNum > 0 ? page < env.pageNum : items.length > 0;
  return { items, hasMore, page };
}

// ---------- pageInfo + playable stream ----------

const PAGE_INFO_PREFIXES = [
  "window.pageInfo = window.videoInfo = ",
  "window.pageInfo = window.bangumiData = ",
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
      if (depth === 0) { end = j + 1; break; }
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

function sourceRank(t: string): number {
  switch (String(t || "").toLowerCase()) {
    case "4k": case "2160p": return 6;
    case "1080p+": return 5;
    case "1080p": return 4;
    case "720p": return 3;
    case "540p": case "480p": return 2;
  }
  return 1;
}

function streamSources(ks: any): Source[] {
  const out: Source[] = [];
  const seen: Record<string, boolean> = {};
  for (const set of (ks.adaptationSet || [])) {
    for (const r of (set.representation || [])) {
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

function trimMediaURL(raw: string): string {
  const u = String(raw || "").trim();
  try {
    const p = new URL(u);
    if (p.protocol !== "https:" || !p.host) return "";
    return u;
  } catch (_) {
    return "";
  }
}

function pickStream(sources: Source[]): { url: string; quality: string } {
  for (const want of ["1080p+", "1080p", "720p", "480p"]) {
    for (const s of sources) {
      if (s.type.toLowerCase() === want && s.url) return { url: s.url, quality: s.label };
    }
  }
  if (sources.length) return { url: sources[0].url, quality: sources[0].label };
  return { url: "", quality: "" };
}

export async function play(acID: string): Promise<Play> {
  const html = await request(apiBase() + "/v/ac" + acID, "GET");
  const info = parsePageInfo(html);
  const dougaMatches = flex(info.dougaId) === acID;
  const currentMatches = flex(info.currentVideoId) === acID;
  if (!dougaMatches && !currentMatches) throw new Error("acfun: page does not match request");
  const cvi = info.currentVideoInfo || {};
  let sources: Source[] = [];
  if (cvi.ksPlayJson) {
    try {
      sources = streamSources(JSON.parse(cvi.ksPlayJson));
    } catch (_) {
      sources = [];
    }
  }
  const picked = pickStream(sources);
  return {
    url: picked.url,
    quality: picked.quality,
    sources,
    title: plainText(info.title),
    description: plainText(info.description),
    cover: cleanCover(info.coverUrl) || cleanCover(info.videoCover),
    duration: Math.round((Number(info.durationMillis) || 0) / 1000),
    tags: (info.tagList || []).map((t: any) => plainText(t.name)),
    author: plainText(info.user && info.user.name),
    authorID: String(info.user && info.user.href || "").replace(/.*\/u\//, "").replace(/\D/g, ""),
    authorAvatar: cleanCover(info.user && info.user.headUrl),
    // Danmaku keys off the internal video id, not the ac id in the page URL.
    videoID: flex(cvi.id) || flex(info.dougaId) || flex(info.currentVideoId) || acID,
    channelID: flex(info.channel && info.channel.parentId),
    channelName: plainText(info.channel && info.channel.parentName),
    commentCount: Number(info.commentCount) || 0,
    viewCount: countOf(info.viewCount),
    danmakuCount: countOf(info.danmakuCount),
    likeCount: countOf(info.likeCount),
    favoriteCount: countOf(info.stowCount),
    uploadTime: flex(info.createTime),
  };
}

// ---------- danmaku ----------

export async function danmakus(videoID: string): Promise<Danmaku[]> {
  const env = await postForm("/rest/pc-direct/new-danmaku/list", [
    ["resourceId", videoID],
    ["resourceType", "9"],
    ["enableAdvanced", "true"],
    ["pcursor", "1"],
    ["count", "500"],
  ]);
  if (env.result !== 0) throw new Error("acfun: danmaku failed");
  const out: Danmaku[] = [];
  for (const it of (env.danmakus || [])) {
    const body = String(it.body || "").trim();
    if (!body) continue;
    out.push({ body, position: Number(it.position) || 0, color: Number(it.color) || 0, mode: Number(it.mode) || 1 });
  }
  return out;
}

// ---------- comments ----------

function mapComment(c: any): Comment {
  const user = (c && c.user) || {};
  const head = (c && c.userHeadImgs) || {};
  return {
    id: flex(c && c.commentId),
    author: plainText(c && c.userName) || plainText(user.name),
    avatar: cleanCover(c && c.avatarImage) || cleanCover(head.thumbnailImageCdnUrl) || cleanCover(c && c.headUrl) || cleanCover(user.headUrl),
    text: plainText(c && c.content),
    timeText: flex(c && c.postDate) || dateOfMillis(Number(c && c.timestamp) || 0),
    likeCount: Number(c && c.likeCount) || 0,
    replyCount: Number((c && (c.subCommentCount || c.replyCount)) || 0) || 0,
    floor: Number(c && c.floor) || 0,
    replyToName: plainText(c && c.replyToUserName) || undefined,
  };
}

export async function comments(sourceID: string, sourceType: string, page: number): Promise<{ items: Comment[]; hasMore: boolean; page: number }> {
  const p = String(Math.max(1, page));
  const env = await getJSON("/rest/pc-direct/comment/list", [
    ["sourceId", sourceID],
    ["sourceType", sourceType],
    ["page", p],
    ["pCursor", p],
    ["sortType", "1"],
    ["limit", "20"],
  ]);
  if (env.result !== 0) throw new Error("acfun: " + (env.error_msg || "comments failed"));
  // AcFun returns the floor list under rootComments.
  const list = env.rootComments || env.commentList || [];
  const items: Comment[] = [];
  for (const c of list) items.push(mapComment(c));
  const totalPage = Number(env.totalPage) || 0;
  const hasMore = totalPage > 0 ? page < totalPage : (Number(env.commentCount) || 0) > page * 20;
  return { items, hasMore, page };
}

// commentReplies lists the replies under one root comment; page starts at 1.
export async function commentReplies(sourceID: string, sourceType: string, rootCommentID: string, page: number): Promise<{ items: Comment[]; hasMore: boolean; page: number }> {
  const p = String(Math.max(1, page));
  const env = await getJSON("/rest/pc-direct/comment/sublist", [
    ["sourceId", sourceID],
    ["sourceType", sourceType],
    ["rootCommentId", rootCommentID],
    ["page", p],
    ["limit", "20"],
  ]);
  if (env.result !== 0) throw new Error("acfun: " + (env.error_msg || "comment replies failed"));
  const items: Comment[] = [];
  for (const c of (env.subComments || [])) items.push(mapComment(c));
  const totalPage = Number(env.totalPage) || 0;
  return { items, hasMore: page < totalPage, page };
}

// ---------- auth / interaction ----------

export async function profile(): Promise<Account> {
  const env = await getJSON("/rest/pc-direct/user/personalInfo");
  if (env.result !== 0) return { signedIn: false, userID: "", name: "", avatar: "" };
  const info = env.info || {};
  const uinfo = env.userInfo || {};
  return {
    signedIn: true,
    userID: flex(info.userId) || flex(uinfo.userId),
    name: plainText(info.userName) || plainText(uinfo.userName) || "AcFun 账号",
    avatar: cleanCover(info.headUrl) || cleanCover(info.userImg) || cleanCover(uinfo.userImg),
  };
}

export function importCookie(raw: string): void {
  host.importCookie(raw, ACFUN);
}

export function logout(): void {
  host.clearCookies();
}

async function interactToken(): Promise<{ userID: string; token: string }> {
  const env = await postForm("/rest/web/token/get", [["sid", "acfun.midground.api"]], "https://id.app.acfun.cn");
  if (env.result !== 0 || !env["acfun.midground.api_st"]) {
    throw new Error("acfun: " + (env.error_msg || "请先登录"));
  }
  return { userID: flex(env.userId), token: env["acfun.midground.api_st"] };
}

export async function setLike(videoID: string, like: boolean): Promise<void> {
  const tok = await interactToken();
  const env = await postForm("/rest/zt/interact/" + (like ? "add" : "delete"), [
    ["objectId", videoID],
    ["objectType", "2"],
    ["userId", tok.userID],
    ["acfun.midground.api_st", tok.token],
    ["kpn", "ACFUN_APP"],
    ["kpf", "PC_WEB"],
    ["subBiz", "mainApp"],
    ["interactType", "1"],
  ], "https://kuaishouzt.com");
  if (env.result !== 1) throw new Error("acfun: " + (env.error_msg || "点赞失败"));
}

export async function setFavorite(videoID: string, favorite: boolean): Promise<void> {
  const path = favorite ? "/rest/pc-direct/favorite" : "/rest/pc-direct/unFavorite";
  const form: Array<[string, string]> = favorite
    ? [["resourceId", videoID], ["resourceType", "9"]]
    : [["resourceIds", videoID], ["resourceType", "9"]];
  const env = await postForm(path, form);
  if (env.result !== 0) throw new Error("acfun: " + (env.error_msg || "收藏失败"));
}
