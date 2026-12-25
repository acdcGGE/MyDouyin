// plugin.ts — MyAcFun (AcFun) plugin entry.
// Implements the MyDouyin plugin contract on top of api.ts. Capabilities:
// home/catalog/detail/search/suggest/danmaku/comments/interact/cookie_auth/web_login.

import {
  ACFUN, UA, channels, rank, channelFeed, search, play, danmakus,
  comments as apiComments, commentReplies as apiCommentReplies, profile,
  importCookie as apiImportCookie, logout as apiLogout, setLike, setFavorite,
} from "./api";
import type { Video, Play, Comment } from "./api";

declare const host: {
  config(): { baseUrl: string; proxyUrl: string; direct: boolean };
  kvGet(key: string): string | undefined;
  kvSet(key: string, value: string | null | undefined): void;
  getCookieHeader(rawUrl: string): string;
  importCookie(rawCookie: string, targetUrl?: string): void;
  clearCookies(): void;
};

// ---------- contract types ----------

interface CatalogCard {
  id: string;
  work_id?: string;
  title: string;
  content_kind?: string;
  poster_url?: string;
  remarks?: string;
  description?: string;
  actors?: string[];
  playable?: boolean;
  duration_sec?: number;
  avatar_url?: string;
  author_id?: string;
  meta_items?: string[];
}

interface FeedSection {
  id: string;
  type?: string;
  title: string;
  subtitle?: string;
  more?: string;
  cards: CatalogCard[];
}

interface WorkDetail {
  card: CatalogCard;
  description?: string;
  tags?: Array<{ label: string; action?: string; query?: string }>;
  variants?: Array<{ id: string; title: string }>;
}

interface EpisodeItem {
  id: string;
  number: number;
  title: string;
  token: string;
}

interface LineOption {
  id: string;
  provider_id: string;
  label: string;
  url: string;
  url_kind: string;
}

interface ResolvedStream {
  stream_url: string;
  url_kind: string;
  provider_id: string;
  label: string;
  lines: LineOption[];
  headers?: Record<string, string>;
}

interface BrowseQuery {
  query?: string;
  kind?: string;
  sort?: string;
  page?: number;
  limit?: number;
  filters?: Record<string, string>;
}

interface BrowsePage {
  cards: CatalogCard[];
  page: number;
  has_more: boolean;
}

interface DanmakuItem {
  time_ms: number;
  text: string;
  color: number;
  mode: number;
}

interface CommentItem {
  id: string;
  author: string;
  avatar?: string;
  text: string;
  time_text?: string;
  like_count?: number;
  reply_count?: number;
}

// ---------- helpers ----------

// episodeToken carries both the ac id (to load /v/ac<id>) and the internal
// video id (which AcFun's danmaku API keys off). EpisodeItem.ID is the
// internal id so core passes it straight to the danmaku hook.
function packToken(acID: string, innerID: string): string {
  return acID + "|" + (innerID || acID);
}

function unpackToken(token: string): { acID: string; innerID: string } {
  const i = (token || "").indexOf("|");
  if (i > 0) return { acID: token.slice(0, i), innerID: token.slice(i + 1) || token.slice(0, i) };
  return { acID: token || "", innerID: token || "" };
}

function cardOf(v: Video): CatalogCard {
  return {
    id: v.id,
    work_id: v.id,
    title: v.title,
    content_kind: "video",
    poster_url: v.cover,
    actors: v.author ? [v.author] : [],
    remarks: v.date || undefined,
    meta_items: [v.views, v.duration ? Math.floor(v.duration / 60) + " 分钟" : ""].filter((x) => !!x),
    playable: true,
    duration_sec: v.duration,
    author_id: v.authorID || undefined,
  };
}

function detailCard(acID: string, p: Play): CatalogCard {
  return {
    id: acID,
    work_id: acID,
    title: p.title,
    content_kind: "video",
    poster_url: p.cover,
    description: p.description,
    actors: p.author ? [p.author] : [],
    remarks: p.uploadTime || undefined,
    playable: true,
    duration_sec: p.duration,
    avatar_url: p.authorAvatar || undefined,
    author_id: p.authorID || undefined,
  };
}

function errText(e: any): string {
  if (!e) return "未知错误";
  return String(e.message || e);
}

// urlKind classifies a playable URL so the host picks the right media pipeline.
// AcFun's ksPlayJson normally hands out HLS playlists (often with a query).
function urlKind(raw: string): string {
  return /\.m3u8(\?|$)/i.test(String(raw || "").trim()) ? "m3u8" : "mp4";
}

const PERIODS: Array<{ id: string; title: string }> = [
  { id: "day", title: "日榜" },
  { id: "3d", title: "三日榜" },
  { id: "week", title: "周榜" },
];

// ---------- home ----------

let cachedChannels: Array<{ id: string; name: string; children: Array<{ id: string; name: string }> }> | null = null;

async function allChannels() {
  if (!cachedChannels) {
    try { cachedChannels = await channels(); }
    catch (_) { cachedChannels = []; }
  }
  return cachedChannels;
}

interface LoadedPage {
  items: Video[];
  err: string;
}

async function loadPage(fn: () => Promise<{ items: Video[] }>): Promise<LoadedPage> {
  try {
    const pg = await fn();
    return { items: pg.items, err: "" };
  } catch (e) {
    return { items: [], err: errText(e) };
  }
}

export async function homeFeed(_cursor: string): Promise<any> {
  const sections: FeedSection[] = [];
  const chans = await allChannels();
  const firstChan = chans.length ? chans[0] : null;
  const jobs: Array<Promise<LoadedPage>> = PERIODS.map((p) => loadPage(() => rank(p.id, "0", "0")));
  jobs.push(
    firstChan
      ? loadPage(() => channelFeed(firstChan.children[0].id, 1, "createTime"))
      : Promise.resolve({ items: [], err: "" }),
  );
  const results = await Promise.all(jobs);
  let ok = 0;
  const errs: string[] = [];
  for (let i = 0; i < PERIODS.length; i++) {
    const r = results[i];
    if (r.items.length) {
      ok++;
      sections.push({
        id: "rank-" + PERIODS[i].id,
        type: "grid",
        title: PERIODS[i].title,
        subtitle: "AcFun 全站榜单",
        more: "rank",
        cards: r.items.map(cardOf),
      });
    } else if (r.err) {
      errs.push(r.err);
    }
  }
  const feed = results[PERIODS.length];
  if (feed.items.length) {
    ok++;
    sections.push({
      id: "channel-latest",
      type: "grid",
      title: firstChan ? firstChan.children[0].name : "最新投稿",
      subtitle: "AcFun 分区投稿",
      more: "channel",
      cards: feed.items.map(cardOf),
    });
  } else if (feed.err) {
    errs.push(feed.err);
  }
  if (!ok) throw new Error("acfun: 首页加载失败" + (errs.length ? "：" + errs[0] : ""));
  return { sections, next_cursor: "", has_more: false };
}

// ---------- catalog / search ----------

export async function browseCatalog(q: BrowseQuery): Promise<BrowsePage> {
  const page = Math.max(1, q.page || 1);
  const query = (q.query || "").trim();
  if (query) {
    const pg = await search(query, page);
    return { cards: pg.items.map(cardOf), page, has_more: pg.hasMore };
  }
  const filters = q.filters || {};
  // A home section's 查看全部 opens its "more" list via filters.list.
  const kind = q.kind || filters.list || "";
  if (kind === "rank") {
    const period = filters.period || q.sort || "day";
    const pg = await rank(period, filters.channel || "0", filters.subChannel || "0");
    return { cards: pg.items.map(cardOf), page: 1, has_more: false };
  }
  if (kind === "channel") {
    const chans = await allChannels();
    let cid = filters.channel || "";
    if (!cid && chans.length) cid = chans[0].children[0].id;
    const pg = await channelFeed(cid, page, filters.sort || "createTime");
    return { cards: pg.items.map(cardOf), page, has_more: pg.hasMore };
  }
  const pg = await rank("day", "0", "0");
  return { cards: pg.items.map(cardOf), page: 1, has_more: false };
}

export async function suggest(prefix: string): Promise<any[]> {
  const k = (prefix || "").trim();
  if (!k) return [];
  try {
    const pg = await search(k, 1);
    return pg.items.slice(0, 8).map((v) => ({ label: v.title, subtitle: v.author, variant_id: v.id, playable: true }));
  } catch (_) {
    return [];
  }
}

// ---------- detail / playback ----------

export async function detail(variantID: string): Promise<WorkDetail> {
  const acID = (variantID || "").trim();
  const p = await play(acID);
  host.kvSet("acfun:inner:" + p.videoID, acID);
  return {
    card: detailCard(acID, p),
    description: p.description,
    tags: p.tags.map((t) => ({ label: t, action: "search", query: t })),
  };
}

export async function episodes(variantID: string, _offset: number, _limit: number): Promise<any> {
  const acID = (variantID || "").trim();
  const p = await play(acID);
  host.kvSet("acfun:inner:" + p.videoID, acID);
  return {
    episodes: [{
      id: p.videoID,
      number: 1,
      title: p.title,
      token: packToken(acID, p.videoID),
      duration_sec: p.duration,
    }],
    offset: 0,
    limit: 1,
    total_count: 1,
    has_more: false,
  };
}

export async function resolveEpisode(episodeToken: string): Promise<any> {
  const { acID, innerID } = unpackToken(episodeToken);
  const p = await play(acID);
  const lines: LineOption[] = p.sources.map((s, i) => ({
    id: String(i),
    provider_id: String(i),
    label: s.label,
    url: s.url,
    url_kind: urlKind(s.url),
  }));
  return {
    episode_id: innerID,
    episode_token: episodeToken,
    display_name: p.title,
    episode_number: 1,
    lines,
  };
}

export async function resolvePlayable(episodeToken: string, preferredProviderID: string): Promise<ResolvedStream> {
  const { acID, innerID } = unpackToken(episodeToken);
  const p = await play(acID);
  const lines: LineOption[] = p.sources.map((s, i) => ({
    id: String(i),
    provider_id: String(i),
    label: s.label,
    url: s.url,
    url_kind: urlKind(s.url),
  }));
  let chosen: LineOption | null = null;
  if (preferredProviderID) {
    for (const l of lines) if (l.provider_id === preferredProviderID) chosen = l;
  }
  // Prefer 1080p like the built-in client did, avoiding 4K unless it is all
  // the page offers; lines are already ordered sharpest first.
  if (!chosen) {
    for (const want of ["1080p+", "1080p", "720p", "480p"]) {
      for (const l of lines) {
        if (l.label.toLowerCase() === want) { chosen = l; break; }
      }
      if (chosen) break;
    }
  }
  if (!chosen && lines.length) chosen = lines[0];
  const url = chosen ? chosen.url : p.url;
  if (!url) throw new Error("acfun: no playable stream");
  return {
    stream_url: url,
    url_kind: urlKind(url),
    provider_id: chosen ? chosen.provider_id : "",
    label: chosen ? chosen.label : p.quality,
    lines,
    headers: { Referer: ACFUN + "/", "User-Agent": UA },
    episode_id: innerID,
    episode_token: episodeToken,
    display_name: p.title,
  };
}

// ---------- danmaku / comments / interact ----------

export async function danmaku(episodeID: string, emitBatch: (batch: DanmakuItem[]) => boolean | void, _work: any): Promise<DanmakuItem[]> {
  // episodeID is the internal video id from EpisodeItem.ID.
  const list = await danmakus(episodeID);
  const items: DanmakuItem[] = list.map((d) => ({ time_ms: d.position, text: d.body, color: d.color, mode: d.mode }));
  if (emitBatch && items.length) {
    for (let i = 0; i < items.length; i += 200) {
      if (emitBatch(items.slice(i, i + 200)) === false) break;
    }
    return [];
  }
  return items;
}

function commentItem(c: Comment): CommentItem {
  return {
    id: c.id,
    author: c.author,
    avatar: c.avatar,
    text: c.text,
    time_text: c.timeText,
    like_count: c.likeCount,
    reply_count: c.replyCount,
  };
}

export async function comments(workID: string, cursor: string, rootCommentID: string, replyCursor: string): Promise<any> {
  // workID is usually the ac id; fall back through the inner→ac map for episode ids.
  const acID = host.kvGet("acfun:inner:" + workID) || workID;
  if (rootCommentID) {
    const page = Math.max(1, parseInt(replyCursor || "1", 10) || 1);
    const result = await apiCommentReplies(acID, "3", rootCommentID, page);
    const replies = result.items.map((c) => ({
      ...commentItem(c),
      reply_to: c.replyToName || undefined,
    }));
    return {
      comments: [],
      root_id: rootCommentID,
      replies,
      reply_cursor: result.hasMore ? String(page + 1) : "",
      reply_has_more: result.hasMore,
    };
  }
  const page = Math.max(1, parseInt(cursor || "1", 10) || 1);
  // AcFun comments on standalone videos use sourceType "3" keyed by the ac id.
  const result = await apiComments(acID, "3", page);
  const items: CommentItem[] = result.items.map(commentItem);
  return { comments: items, cursor: result.hasMore ? String(page + 1) : "", has_more: result.hasMore };
}

export async function interact(workID: string, action: string, on: boolean): Promise<void> {
  const acID = host.kvGet("acfun:inner:" + workID) || workID;
  if (action === "like") await setLike(acID, on);
  else if (action === "collect") await setFavorite(acID, on);
}

// ---------- auth ----------

export async function authStatus(): Promise<any> {
  const a = await profile();
  return { signed_in: a.signedIn, user_id: a.userID, nickname: a.name, avatar: a.avatar };
}

export function importCookie(raw: string): void {
  apiImportCookie(raw);
}

export function logout(): void {
  apiLogout();
}
