// plugin.ts — MyAcFun (AcFun) TS plugin entry.
// Mirrors the full built-in MyAcFun feature set through the MyDouyin plugin
// contract: 推荐/排行榜/分区/动态/直播/剧场/文章/猴子推荐/我的, search across
// videos/articles/UP/剧场/直播, playback (videos, 剧场 series, live rooms),
// danmaku, comments + posting, interactions, user pages, QR/cookie login and
// a declarative settings page (签到, 清晰度, 投蕉, 退出).

import {
  ACFUN, UA, channels as apiChannels, rank, channelVideos, search, play,
  danmakus, comments as apiComments, commentReplies as apiCommentReplies,
  profile, importCookie as apiImportCookie, logout as apiLogout, setLike,
  setFavorite, normalizeVideoSort, encodeCommentEmotes, countOf,
} from "./api";
import type { Video, Play, Comment, Source } from "./api";
import {
  searchArticles, searchUsers, userVideos, userInfo, userDynamics,
  userFollows, articleFeed, article, userArticles, setArticleLike,
  setArticleFavorite, throwArticleBanana, follow,
} from "./api-user";
import type { Article, Profile, UserDynamic, UserBrief } from "./api-user";
import {
  history, signIn, favoriteFolders, favoriteFolderVideos,
  favoriteFolderArticles, followedShows,
  setTheaterShow, messages, followFeed,
} from "./api-mine";
import type { HistoryItem, Message, UserDynamic as MineUserDynamic } from "./api-mine";
import {
  liveRooms, followedLiveRooms, livePlay, sendLiveComment, likeLive,
  liveProfile, liveViewers, liveContributors, liveGuards, liveGifts, sendGift,
} from "./api-live";
import type { LiveRoom, LivePlay, LiveUser } from "./api-live";
import {
  theaters, theaterSeries, theaterPlay, searchTheaters, searchLive,
  rememberTheaterVideo, currentTheaterVideo, currentTheaterItem,
} from "./api-theater";
import type { Theater, TheaterEpisode, TheaterSeries } from "./api-theater";
import {
  monkeyVideos, bananaRank, emotions, throwBanana, throwTheaterBanana,
  replyComment, related,
} from "./api-extra";
import type { BananaItem } from "./api-extra";
import {
  qrStart as qrLoginStart, qrPoll as qrLoginPoll,
} from "./qrlogin";

declare const host: {
  config(): { baseUrl: string; proxyUrl: string; direct: boolean };
  kvGet(key: string): string | undefined;
  kvSet(key: string, value: string | null | undefined): void;
  getCookieHeader(rawUrl: string): string;
  importCookie(rawCookie: string, targetUrl?: string): void;
  clearCookies(): void;
  nowMillis(): number;
};

// ---------- contract types ----------

interface CatalogCard {
  id: string;
  work_id?: string;
  title: string;
  content_kind?: string;
  kind_label?: string;
  poster_url?: string;
  remarks?: string;
  description?: string;
  actors?: string[];
  genres?: string[];
  playable?: boolean;
  duration_sec?: number;
  position_sec?: number;
  avatar_url?: string;
  author_id?: string;
  time_text?: string;
  meta_items?: string[];
  images?: Array<{ url: string }>;
}

interface FeedSection {
  id: string;
  type?: string;
  title: string;
  subtitle?: string;
  more?: string;
  cards: CatalogCard[];
}

interface TagLink {
  label: string;
  action?: string;
  query?: string;
}

interface Social {
  author_id?: string;
  author_name?: string;
  author_avatar?: string;
  time_text?: string;
  tags?: string[];
  likes?: number;
  collects?: number;
  comments?: number;
  views?: number;
  liked?: boolean;
  collected?: boolean;
  following?: boolean;
  bananas?: number;
  bananaed?: boolean;
  reactions?: boolean;
}

interface WorkDetail {
  card: CatalogCard;
  description?: string;
  images?: Array<{ url: string; width?: number; height?: number }>;
  tags?: TagLink[];
  variants?: Array<{ id: string; title: string }>;
  social?: Social;
  total_episode_count?: number;
  current_episode_count?: number;
}

interface EpisodeItem {
  id: string;
  number: number;
  title: string;
  token: string;
  duration_sec?: number;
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
  is_live?: boolean;
  provider_id: string;
  label: string;
  lines: LineOption[];
  headers?: Record<string, string>;
  episode_id?: string;
  episode_token?: string;
  display_name?: string;
  duration_sec?: number;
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
  author_id?: string;
  images?: string[];
}

interface ReplyItem extends CommentItem {
  reply_to?: string;
}

// ---------- small helpers ----------

function trim(v: unknown): string {
  return v === null || v === undefined ? "" : String(v).trim();
}

function errText(e: any): string {
  if (!e) return "未知错误";
  return String(e.message || e);
}

async function attempt<T>(fn: () => Promise<T>): Promise<T | null> {
  try {
    return await fn();
  } catch (_) {
    return null;
  }
}

function hashString(s: string): string {
  let h = 2166136261;
  const str = String(s || "");
  for (let i = 0; i < str.length; i++) {
    h ^= str.charCodeAt(i);
    h = Math.imul ? Math.imul(h, 16777619) : (h * 16777619) | 0;
  }
  return (h >>> 0).toString(16).padStart(8, "0");
}

function fmtDuration(sec: number): string {
  const n = Math.max(0, Math.round(Number(sec) || 0));
  const h = Math.floor(n / 3600);
  const m = Math.floor((n % 3600) / 60);
  const s = n % 60;
  const ss = String(s).padStart(2, "0");
  if (h > 0) return h + ":" + String(m).padStart(2, "0") + ":" + ss;
  return m + ":" + ss;
}

function decodeEntities(s: string): string {
  return String(s || "")
    .replace(/&#x([0-9a-fA-F]+);/g, (_m, h) => String.fromCodePoint(parseInt(h, 16)))
    .replace(/&#(\d+);/g, (_m, d) => String.fromCodePoint(parseInt(d, 10)))
    .replace(/&nbsp;/g, " ")
    .replace(/&lt;/g, "<")
    .replace(/&gt;/g, ">")
    .replace(/&quot;/g, '"')
    .replace(/&#39;|&apos;/g, "'")
    .replace(/&amp;/g, "&");
}

function htmlToArticle(body: string): { text: string; images: string[] } {
  const images: string[] = [];
  let s = String(body || "");
  s = s.replace(/<script[\s\S]*?<\/script>/gi, "");
  s = s.replace(/<style[\s\S]*?<\/style>/gi, "");
  s = s.replace(/<img\b[^>]*>/gi, (tag) => {
    const m = tag.match(/(?:data-src|data-original|data-url|src)\s*=\s*["']([^"']+)["']/i);
    if (m) {
      const u = m[1].replace(/^http:\/\//i, "https://").trim();
      if (/^https:\/\//.test(u) && images.indexOf(u) < 0) images.push(u);
    }
    return "\n";
  });
  s = s.replace(/<br\s*\/?>/gi, "\n");
  s = s.replace(/<\/(p|div|h[1-6]|li|blockquote|section|article|tr)>/gi, "\n");
  s = s.replace(/<[^>]*>/g, "");
  s = decodeEntities(s);
  s = s.replace(/\r/g, "").replace(/[ \t]+\n/g, "\n").replace(/\n{3,}/g, "\n\n").trim();
  return { text: s, images };
}

// urlKind classifies a normal (VOD) URL so the host picks the right media
// pipeline. AcFun's ksPlayJson normally hands out HLS playlists.
function urlKind(raw: string): string {
  return /\.m3u8(\?|$)/i.test(trim(raw)) ? "m3u8" : "mp4";
}

function liveURLKind(raw: string): string {
  const u = trim(raw);
  if (/\.m3u8(\?|$)/i.test(u)) return "live_hls";
  if (/\.flv(\?|$)/i.test(u)) return "flv";
  return "live_hls";
}

function rememberVideo(innerID: string, acID: string): void {
  if (!innerID || !acID) return;
  try {
    host.kvSet("acfun:inner:" + innerID, acID);
    host.kvSet("acfun:ac2inner:" + acID, innerID);
  } catch (_) {
    // ignore storage failures
  }
}

function packToken(acID: string, innerID: string): string {
  return acID + "|" + (innerID || acID);
}

function unpackToken(token: string): { acID: string; innerID: string } {
  const i = (token || "").indexOf("|");
  if (i > 0) return { acID: token.slice(0, i), innerID: token.slice(i + 1) || token.slice(0, i) };
  return { acID: token || "", innerID: token || "" };
}

function packTheaterToken(bangumiID: string, videoID: string, mkey: string): string {
  return "theater|" + bangumiID + "|" + videoID + "|" + encodeURIComponent(mkey || "");
}

// ---------- card builders ----------

function videoCard(v: Video): CatalogCard {
  const meta: string[] = [];
  if (v.views) meta.push(/^\d+$/.test(v.views) ? v.views + " 播放" : v.views);
  if (v.duration > 0) meta.push(fmtDuration(v.duration));
  return {
    id: v.id,
    work_id: v.id,
    title: v.title || "AcFun 视频",
    content_kind: "video",
    poster_url: v.cover || undefined,
    actors: v.author ? [v.author] : [],
    remarks: v.date || undefined,
    author_id: v.authorID || undefined,
    playable: true,
    duration_sec: v.duration || undefined,
    meta_items: meta.length ? meta : undefined,
  };
}

function articleCardFrom(a: Partial<Article> & { id?: string }): CatalogCard {
  const id = trim(a.id);
  const remarks: string[] = [];
  if (a.channel) remarks.push(trim(a.channel));
  if (a.time) remarks.push(trim(a.time));
  return {
    id: "article:" + id,
    work_id: "article:" + id,
    title: trim(a.title) || "AcFun 文章",
    content_kind: "gallery",
    poster_url: cleanOrUndef(a.cover),
    description: cleanOrUndef(a.desc),
    actors: trim(a.author) ? [trim(a.author) as string] : [],
    avatar_url: cleanOrUndef(a.avatar),
    author_id: trim(a.authorID) || undefined,
    remarks: remarks.length ? remarks.join(" · ") : undefined,
    time_text: cleanOrUndef(a.time),
    genres: a.tags && a.tags.length ? a.tags.slice(0, 6) : undefined,
  };
}

function cleanOrUndef(raw: any): string | undefined {
  const s = trim(raw);
  if (!s) return undefined;
  return s.replace(/^http:\/\//i, "https://");
}

function theaterCard(t: Theater): CatalogCard {
  const id = trim(t.id);
  const remarks: string[] = [];
  if (t.status) remarks.push(trim(t.status));
  if (t.followers) remarks.push(trim(t.followers) + " 追番");
  return {
    id: "theater:" + id,
    work_id: "theater:" + id,
    title: trim(t.title) || "AcFun 剧场",
    content_kind: "video",
    poster_url: cleanOrUndef(t.cover),
    remarks: remarks.length ? remarks.join(" · ") : undefined,
    description: cleanOrUndef(t.description),
    playable: true,
  };
}

function liveKey(authorID: string): string {
  return "acfun:liveinfo:" + authorID;
}

function saveLiveInfo(r: LiveRoom): void {
  try {
    host.kvSet(liveKey(r.authorID), JSON.stringify(r));
  } catch (_) {
    // best effort
  }
}

function loadLiveInfo(authorID: string): LiveRoom | null {
  try {
    const raw = host.kvGet(liveKey(authorID));
    if (!raw) return null;
    const v = JSON.parse(raw);
    if (v && typeof v === "object") return v as LiveRoom;
  } catch (_) {
    // ignore
  }
  return null;
}

function liveCard(r: LiveRoom): CatalogCard {
  saveLiveInfo(r);
  const remarks: string[] = ["直播"];
  if (r.online) remarks.push(trim(r.online) + " 人气");
  return {
    id: "live:" + r.authorID,
    work_id: "live:" + r.authorID,
    title: trim(r.title) || trim(r.author) || "AcFun 直播",
    content_kind: "video",
    poster_url: cleanOrUndef(r.cover),
    actors: trim(r.author) ? [trim(r.author)] : [],
    author_id: trim(r.authorID) || undefined,
    remarks: remarks.join(" · "),
    playable: true,
  };
}

function userCard(u: UserBrief): CatalogCard {
  const id = trim(u.id);
  const remarks: string[] = ["UP 主"];
  if (u.fans) remarks.push(trim(u.fans) + " 粉丝");
  if (u.videos) remarks.push(trim(u.videos) + " 投稿");
  return {
    id: "user:" + id + ":videos",
    work_id: "user:" + id,
    title: trim(u.name) || "AcFun UP 主",
    content_kind: "list",
    kind_label: "UP 主",
    poster_url: cleanOrUndef(u.avatar),
    avatar_url: cleanOrUndef(u.avatar),
    description: cleanOrUndef(u.bio),
    author_id: id,
    remarks: remarks.join(" · "),
  };
}

function folderCard(f: { id: string; name: string; count?: number; private?: boolean }): CatalogCard {
  const remarks: string[] = [];
  if (f.private) remarks.push("私密");
  if (f.count !== undefined) remarks.push(String(f.count) + " 个内容");
  return {
    id: "favfolder:" + f.id,
    work_id: "favfolder:" + f.id,
    title: trim(f.name) || "收藏夹",
    content_kind: "list",
    kind_label: "收藏夹",
    remarks: remarks.length ? remarks.join(" · ") : undefined,
  };
}

function snapKey(id: string): string {
  return "acfun:snap:" + id;
}

function storeSnapshot(prefix: string, payload: any): string {
  const key = JSON.stringify(payload);
  const id = prefix + hashString(key);
  try {
    host.kvSet(snapKey(id), key);
  } catch (_) {
    // best effort
  }
  return id;
}

function loadSnapshot(id: string): any {
  try {
    const raw = host.kvGet(snapKey(id));
    if (!raw) return null;
    return JSON.parse(raw);
  } catch (_) {
    return null;
  }
}

function dynamicCard(d: UserDynamic | MineUserDynamic, fallback?: { id?: string; name?: string; avatar?: string }): CatalogCard | null {
  const author = trim((d as any).userName) || trim(fallback && fallback.name);
  const authorID = trim((d as any).userID) || trim(fallback && fallback.id);
  const avatar = cleanOrUndef((d as any).avatar) || cleanOrUndef(fallback && fallback.avatar);
  if (d.kind === 2) {
    if (!trim(d.id) || !trim(d.title)) return null;
    const card = videoCard({
      id: trim(d.id),
      title: trim(d.title),
      cover: trim(d.cover),
      author,
      authorID,
      date: trim(d.time),
      duration: Number(d.duration) || 0,
      views: "",
    });
    if (avatar) card.avatar_url = avatar;
    return card;
  }
  if (d.kind === 3) {
    if (!trim(d.id) || !trim(d.title)) return null;
    const card = articleCardFrom({
      id: trim(d.id),
      title: d.title,
      cover: d.cover,
      author,
      authorID,
      avatar: trim(avatar || ""),
      time: trim(d.time),
      channel: trim(d.channel),
      desc: trim(d.text),
    });
    return card;
  }
  if (d.kind === 10) {
    const images = Array.isArray(d.images) ? d.images.filter((u) => !!cleanOrUndef(u)) : [];
    const text = trim(d.text);
    if (!text && !images.length) return null;
    const payload = {
      title: author ? author + " 的动态" : "AcFun 动态",
      text,
      images,
      userName: author,
      userID: authorID,
      avatar: avatar || "",
      time: trim(d.time),
    };
    const id = storeSnapshot("moment:", payload);
    return {
      id,
      work_id: id,
      title: payload.title,
      content_kind: "gallery",
      poster_url: images.length ? cleanOrUndef(images[0]) : undefined,
      description: text || undefined,
      actors: author ? [author] : [],
      avatar_url: avatar || undefined,
      author_id: authorID || undefined,
      remarks: payload.time || undefined,
      time_text: payload.time || undefined,
    };
  }
  return null;
}

function historyCard(h: HistoryItem): CatalogCard | null {
  const id = trim(h.id);
  if (!id) return null;
  if (h.kind === 3) {
    return articleCardFrom({
      id,
      title: h.title,
      cover: h.cover,
      desc: "",
    });
  }
  if (h.kind === 1) {
    const remarks: string[] = ["剧场"];
    if (h.episode) remarks.push(trim(h.episode));
    if (h.played > 0) remarks.push("看到 " + fmtDuration(h.played));
    return {
      id: "theater:" + id,
      work_id: "theater:" + id,
      title: trim(h.title) || "AcFun 剧场",
      content_kind: "video",
      poster_url: cleanOrUndef(h.cover),
      remarks: remarks.join(" · "),
      playable: true,
      position_sec: h.played > 0 ? h.played : undefined,
    };
  }
  const remarks: string[] = [];
  if (h.played > 0) remarks.push("看到 " + fmtDuration(h.played));
  return {
    id,
    work_id: id,
    title: trim(h.title) || "AcFun 视频",
    content_kind: "video",
    poster_url: cleanOrUndef(h.cover),
    remarks: remarks.length ? remarks.join(" · ") : undefined,
    playable: true,
    position_sec: h.played > 0 ? h.played : undefined,
  };
}

function messageCard(m: Message): CatalogCard {
  const parts: string[] = [];
  for (const p of [trim(m.name), trim(m.intro), trim(m.text)]) {
    if (p && parts.indexOf(p) < 0) parts.push(p);
  }
  const desc = parts.join(" · ");
  const targetID = trim(m.targetID);
  if (targetID && (m.targetKind === 2 || m.targetKind === 3)) {
    const isArticle = m.targetKind === 3;
    return {
      id: isArticle ? "article:" + targetID : targetID,
      work_id: isArticle ? "article:" + targetID : targetID,
      title: trim(m.title) || trim(m.intro) || "AcFun 消息",
      content_kind: isArticle ? "gallery" : "video",
      description: desc || undefined,
      actors: trim(m.name) ? [trim(m.name)] : [],
      avatar_url: cleanOrUndef(m.avatar),
      remarks: trim(m.time) || undefined,
      time_text: trim(m.time) || undefined,
      playable: !isArticle,
    };
  }
  const payload = {
    title: trim(m.title) || "站内公告",
    text: desc || trim(m.text),
    images: [] as string[],
    userName: trim(m.name),
    userID: "",
    avatar: trim(m.avatar),
    time: trim(m.time),
  };
  const id = storeSnapshot("message:", payload);
  return {
    id,
    work_id: id,
    title: payload.title,
    content_kind: "gallery",
    description: desc || payload.text || undefined,
    actors: payload.userName ? [payload.userName] : [],
    avatar_url: cleanOrUndef(payload.avatar),
    remarks: payload.time || undefined,
    time_text: payload.time || undefined,
  };
}

function bananaCard(b: BananaItem): CatalogCard {
  const id = trim(b.id);
  const remarks: string[] = [];
  if (b.bananas > 0) remarks.push(b.bananas + " 蕉");
  if (b.views) remarks.push(trim(b.views));
  if (b.date) remarks.push(trim(b.date));
  if (b.kind === 3) {
    return {
      id: "article:" + id,
      work_id: "article:" + id,
      title: trim(b.title) || "AcFun 文章",
      content_kind: "gallery",
      poster_url: cleanOrUndef(b.cover),
      actors: trim(b.author) ? [trim(b.author)] : [],
      author_id: trim(b.authorID) || undefined,
      remarks: remarks.length ? remarks.join(" · ") : undefined,
    };
  }
  return {
    id,
    work_id: id,
    title: trim(b.title) || "AcFun 视频",
    content_kind: "video",
    poster_url: cleanOrUndef(b.cover),
    actors: trim(b.author) ? [trim(b.author)] : [],
    author_id: trim(b.authorID) || undefined,
    remarks: remarks.length ? remarks.join(" · ") : undefined,
    playable: true,
    duration_sec: b.duration > 0 ? b.duration : undefined,
  };
}

// ---------- home (推荐) ----------

interface HomeJob {
  id: string;
  title: string;
  subtitle: string;
  more: string;
  run: () => Promise<CatalogCard[]>;
}

export async function homeFeed(_cursor: string): Promise<any> {
  const jobs: HomeJob[] = [
    {
      id: "rank-day",
      title: "日榜热门",
      subtitle: "AcFun 全站日榜",
      more: "rank:day:0",
      run: async () => (await rank("day", "0", "0")).items.map(videoCard),
    },
    {
      id: "rank-3d",
      title: "三日热门",
      subtitle: "AcFun 全站三日榜",
      more: "rank:3d:0",
      run: async () => (await rank("3d", "0", "0")).items.map(videoCard),
    },
    {
      id: "rank-week",
      title: "周榜热门",
      subtitle: "AcFun 全站周榜",
      more: "rank:week:0",
      run: async () => (await rank("week", "0", "0")).items.map(videoCard),
    },
    {
      id: "channel-latest",
      title: "最新投稿",
      subtitle: "全站最新视频",
      more: "feed:all:createTime",
      run: async () => (await channelVideos("0", "0", 1, "createTime")).items.map(videoCard),
    },
    {
      id: "monkey",
      title: "猴子推荐",
      subtitle: "AcFun 每日精选",
      more: "monkey:daily",
      run: async () => (await monkeyVideos()).map(videoCard),
    },
    {
      id: "live",
      title: "正在直播",
      subtitle: "AcFun 直播",
      more: "live:all",
      run: async () => (await liveRooms()).map(liveCard),
    },
    {
      id: "theater",
      title: "剧场",
      subtitle: "番剧 · 电视剧 · 短剧",
      more: "theater:60",
      run: async () => (await theaters("60", 1)).map(theaterCard),
    },
    {
      id: "article",
      title: "文章",
      subtitle: "AcFun 文章",
      more: "article",
      run: async () => (await articleFeed("")).items.map(articleCardFrom),
    },
  ];

  const results = await Promise.all(
    jobs.map(async (job) => {
      try {
        const cards = await job.run();
        return { job, cards, err: "" };
      } catch (e) {
        return { job, cards: [] as CatalogCard[], err: errText(e) };
      }
    }),
  );

  const sections: FeedSection[] = [];
  const errs: string[] = [];
  for (const r of results) {
    if (r.cards.length) {
      sections.push({
        id: r.job.id,
        type: "grid",
        title: r.job.title,
        subtitle: r.job.subtitle,
        more: r.job.more,
        cards: r.cards.slice(0, 20),
      });
    } else if (r.err) {
      errs.push(r.err);
    }
  }
  if (!sections.length) {
    throw new Error("acfun: 首页加载失败" + (errs.length ? "：" + errs[0] : ""));
  }
  return { sections, next_cursor: "", has_more: false };
}

// ---------- catalog paging helpers ----------

function channelIDOf(filters: Record<string, string>): string {
  const raw = trim(filters.channel);
  return /^\d+$/.test(raw) ? raw : "0";
}

function periodOf(filters: Record<string, string>): string {
  const p = trim(filters.period).toLowerCase();
  if (p === "day" || p === "3d" || p === "week") return p;
  if (p === "three_days" || p === "3days") return "3d";
  return "all";
}

function sortOf(q: BrowseQuery, filters: Record<string, string>): string {
  const raw = trim(filters.sort) || trim(q.sort);
  return normalizeVideoSort(raw);
}

async function articleFeedPage(page: number): Promise<BrowsePage> {
  let cursor = "";
  if (page > 1) {
    cursor = host.kvGet("acfun:articleCursor:" + page) || "";
    if (!cursor) return { cards: [], page, has_more: false };
  }
  const pg = await articleFeed(cursor);
  const next = trim(pg.cursor);
  const more = !!next && next !== cursor;
  if (more) host.kvSet("acfun:articleCursor:" + (page + 1), next);
  return { cards: pg.items.map(articleCardFrom), page, has_more: more };
}

async function videoFeedByPeriod(period: string, channel: string, sort: string, page: number): Promise<BrowsePage> {
  if (channel === "63") return await articleFeedPage(page);
  if (period === "day" || period === "3d" || period === "week") {
    const pg = await rank(period, channel, "0");
    return { cards: pg.items.map(videoCard), page: 1, has_more: false };
  }
  const pg = await channelVideos(channel, "0", page, sort);
  return { cards: pg.items.map(videoCard), page, has_more: pg.hasMore };
}

async function dynamicPage(page: number): Promise<BrowsePage> {
  let cursor = "";
  if (page > 1) {
    cursor = host.kvGet("acfun:followCursor:" + page) || "";
    if (!cursor) return { cards: [], page, has_more: false };
  }
  const pg = await followFeed(cursor);
  const next = trim(pg.cursor);
  const more = !!next && next !== cursor;
  if (more) host.kvSet("acfun:followCursor:" + (page + 1), next);
  const cards: CatalogCard[] = [];
  for (const d of pg.items) {
    const c = dynamicCard(d);
    if (c) cards.push(c);
  }
  return { cards, page, has_more: more };
}

async function livePage(tab: string): Promise<BrowsePage> {
  const t = trim(tab).toLowerCase();
  const rooms = t === "follow" ? await followedLiveRooms() : await liveRooms();
  return { cards: rooms.map(liveCard), page: 1, has_more: false };
}

async function theaterPage(kind: string, page: number): Promise<BrowsePage> {
  const items = await theaters(kind || "60", page);
  return { cards: items.map(theaterCard), page, has_more: items.length >= 42 };
}

async function monkeyPage(tab: string, period: string, page: number): Promise<BrowsePage> {
  const t = trim(tab).toLowerCase();
  if (t === "banana" || t === "video" || t === "banana_article" || t === "article") {
    return await monkeyBananaPage(t.indexOf("article") >= 0 ? 3 : 2, period || "day");
  }
  const items = await monkeyVideos();
  return { cards: items.map(videoCard), page: 1, has_more: false };
}

async function monkeyBananaPage(kind: number, period: string): Promise<BrowsePage> {
  const apiPeriod = period === "3d" ? "THREE_DAYS" : period === "week" ? "WEEK" : "DAY";
  const items = await bananaRank(kind, apiPeriod);
  return { cards: items.filter((b) => !!trim(b.id)).map(bananaCard), page: 1, has_more: false };
}

async function messagesPage(kind: string, page: number): Promise<BrowsePage> {
  const k = trim(kind).toLowerCase() || "comments";
  const list = await messages(k);
  return { cards: list.map(messageCard), page, has_more: false };
}

async function favoriteFolderPage(folderID: string, page: number): Promise<BrowsePage> {
  const id = trim(folderID);
  if (!id) throw new Error("acfun: invalid favorite folder id");
  const rv = await attempt(() => favoriteFolderVideos(id, page));
  const ra = await attempt(() => favoriteFolderArticles(id, page));
  if (!rv && !ra) throw new Error("acfun: 收藏夹加载失败");
  const cards: CatalogCard[] = [];
  if (rv) for (const v of rv) if (!v.invalid) cards.push(videoCard(v));
  if (ra) {
    for (const a of ra) {
      if (a.invalid) continue;
      cards.push(articleCardFrom(a));
    }
  }
  const more = (rv ? rv.length >= 50 : false) || (ra ? ra.length >= 50 : false);
  return { cards, page, has_more: more };
}

async function minePage(tab: string, page: number, noticesKind: string): Promise<BrowsePage> {
  const t = trim(tab).toLowerCase();
  if (t === "dynamic" || t === "follow" || t === "feed") {
    return await dynamicPage(page);
  }
  if (t === "history" || t === "hist") {
    const pg = await history(page);
    const cards: CatalogCard[] = [];
    for (const it of pg.items) {
      const c = historyCard(it);
      if (c) cards.push(c);
    }
    return { cards, page, has_more: pg.hasMore };
  }
  if (t === "favorites" || t === "fav" || t === "favfolders" || t === "folders" || t === "folder") {
    // 我的收藏 and 收藏夹 are one page: every folder is a card and the
    // default (first) folder's videos and articles are listed inline.
    const folders = await favoriteFolders();
    const cards: CatalogCard[] = folders.map(folderCard);
    if (folders.length) {
      const rv = await attempt(() => favoriteFolderVideos(folders[0].id, 1));
      const ra = await attempt(() => favoriteFolderArticles(folders[0].id, 1));
      if (!rv && !ra) throw new Error("acfun: 加载我的收藏失败");
      if (rv) {
        for (const v of rv) if (!v.invalid) cards.push(videoCard(v));
      }
      if (ra) {
        for (const a of ra) {
          if (a.invalid) continue;
          cards.push(articleCardFrom(a));
        }
      }
    }
    return { cards, page, has_more: false };
  }
  if (t === "shows" || t === "show" || t === "theater") {
    const list = await followedShows();
    return { cards: list.map(theaterCard), page, has_more: false };
  }
  if (t === "notices" || t === "notice" || t === "messages" || t === "message") {
    return await messagesPage(noticesKind || "comments", page);
  }
  // unknown tab falls back to 关注动态
  return await minePage("dynamic", page, noticesKind);
}

async function userPage(userID: string, tab: string, page: number): Promise<BrowsePage> {
  const id = trim(userID);
  if (!/^\d+$/.test(id)) throw new Error("acfun: invalid user id");
  let t = trim(tab).toLowerCase();
  if (t === "fans" || t === "followers") t = "followed";
  if (t !== "articles" && t !== "dynamics" && t !== "following" && t !== "followed") t = "videos";

  if (t === "videos") {
    const [pg, info] = await Promise.all([
      userVideos(id, page),
      attempt(() => userInfo(id)),
    ]);
    const cards = pg.items.map((v) => {
      const c = videoCard({
        ...v,
        author: v.author || (info ? info.name : ""),
        authorID: v.authorID || id,
      });
      if (info && info.avatar) c.avatar_url = info.avatar;
      return c;
    });
    return { cards, page, has_more: pg.hasMore };
  }
  if (t === "articles") {
    const list = await userArticles(id);
    const info = await attempt(() => userInfo(id));
    const cards = list.map((a) => {
      const c = articleCardFrom({
        ...a,
        author: a.author || (info ? info.name : ""),
        authorID: a.authorID || id,
        avatar: a.avatar || (info ? info.avatar : ""),
      });
      return c;
    });
    return { cards, page, has_more: false };
  }
  if (t === "dynamics") {
    let cursor = "";
    if (page > 1) {
      cursor = host.kvGet("acfun:userDynCursor:" + id + ":" + page) || "";
      if (!cursor) return { cards: [], page, has_more: false };
    }
    const [pg, info] = await Promise.all([
      userDynamics(id, cursor),
      attempt(() => userInfo(id)),
    ]);
    const next = trim(pg.cursor);
    const more = !!next && next !== cursor;
    if (more) host.kvSet("acfun:userDynCursor:" + id + ":" + (page + 1), next);
    const cards: CatalogCard[] = [];
    for (const d of pg.items) {
      const c = dynamicCard(d, { id, name: info ? info.name : "", avatar: info ? info.avatar : "" });
      if (c) cards.push(c);
    }
    return { cards, page, has_more: more };
  }
  // following / followed
  const list = await userFollows(id, t, page);
  return { cards: list.map(userCard), page, has_more: list.length >= 10 };
}

// ---------- browseCatalog / search ----------

async function searchAll(keyword: string, page: number): Promise<BrowsePage> {
  const [vpg, apg, upg, tarr, larr] = await Promise.all([
    attempt(() => search(keyword, page)),
    attempt(() => searchArticles(keyword, page)),
    attempt(() => searchUsers(keyword, page)),
    page === 1 ? attempt(() => searchTheaters(keyword)) : Promise.resolve(null),
    page === 1 ? attempt(() => searchLive(keyword)) : Promise.resolve(null),
  ]);
  if (!vpg && !apg && !upg && !tarr && !larr) {
    throw new Error("acfun: 搜索失败");
  }
  const cards: CatalogCard[] = [];
  let hasMore = false;
  if (vpg) {
    cards.push(...vpg.items.map(videoCard));
    if (vpg.hasMore) hasMore = true;
  }
  if (apg) {
    cards.push(...apg.items.map(articleCardFrom));
    if (apg.hasMore) hasMore = true;
  }
  if (upg) {
    cards.push(...upg.items.map(userCard));
    if (upg.hasMore) hasMore = true;
  }
  if (tarr) cards.push(...tarr.map(theaterCard));
  if (larr) cards.push(...larr.map(liveCard));
  return { cards, page, has_more: hasMore };
}

async function browseList(list: string, page: number): Promise<BrowsePage> {
  const parts = list.split(":");
  const head = (parts[0] || "").trim().toLowerCase();
  switch (head) {
    case "rank": {
      const period = (parts[1] || "day").trim().toLowerCase();
      const channel = (parts[2] || "0").trim();
      return await videoFeedByPeriod(period, /^\d+$/.test(channel) ? channel : "0", "createTime", page);
    }
    case "channel": {
      const channel = (parts[1] || "0").trim();
      const sort = normalizeVideoSort(parts[2] || "createTime");
      return await videoFeedByPeriod("all", /^\d+$/.test(channel) ? channel : "0", sort, page);
    }
    case "feed":
    case "videos": {
      const rawCh = (parts[1] || "0").trim().toLowerCase();
      const channel = !rawCh || rawCh === "all" ? "0" : rawCh;
      const sort = normalizeVideoSort(parts[2] || "createTime");
      return await videoFeedByPeriod("all", /^\d+$/.test(channel) ? channel : "0", sort, page);
    }
    case "dynamic":
      return await dynamicPage(page);
    case "live":
      return await livePage(parts[1] || "all");
    case "theater":
      return await theaterPage(parts[1] || "60", page);
    case "article":
      return await articleFeedPage(page);
    case "monkey":
      return await monkeyPage(parts[1] || "daily", parts[2] || "day", page);
    case "banana":
      return await monkeyBananaPage(parts[1] === "article" ? 3 : 2, parts[2] || "day");
    case "mine":
      return await minePage(parts[1] || "dynamic", page, parts[2] || "comments");
    case "user": {
      if (parts.length < 2 || !parts[1]) return { cards: [], page, has_more: false };
      return await userPage(parts[1], parts.slice(2).join(":") || "videos", page);
    }
    case "related": {
      let wid = parts.slice(1).join(":").trim();
      if (wid.indexOf("video|") === 0) wid = wid.split("|")[1] || "";
      if (!/^\d+$/.test(wid)) return { cards: [], page, has_more: false };
      const vids = await related(wid);
      return { cards: vids.slice(0, 20).map(videoCard), page, has_more: false };
    }
    case "favfolder":
      return await favoriteFolderPage(parts.slice(1).join(":"), page);
    case "messages":
      return await messagesPage(parts[1] || "comments", page);
    default:
      throw new Error("acfun: 未知列表 " + list);
  }
}

export async function browseCatalog(q: BrowseQuery): Promise<BrowsePage> {
  const page = Math.max(1, Number(q && q.page) || 1);
  const filters = (q && q.filters) || {};
  const query = trim(q && q.query);
  if (query) return await searchAll(query, page);

  const list = trim(filters.list);
  if (list) return await browseList(list, page);

  let kind = trim(q && q.kind).toLowerCase();
  if (!kind) kind = trim(filters.kind).toLowerCase() || "all";
  if (kind === "home" || kind === "video" || kind === "feed" || kind === "catalog") kind = "all";

  const period = periodOf(filters);
  const channel = channelIDOf(filters);
  const sort = sortOf(q, filters);
  const tab = trim(filters.tab);

  switch (kind) {
    case "all":
      return await videoFeedByPeriod(period === "all" ? "all" : period, channel, sort, page);
    case "rank":
    case "channel":
      return await videoFeedByPeriod(period, channel, sort, page);
    case "dynamic":
      return await dynamicPage(page);
    case "live":
      return await livePage(trim(filters.liveTab) || tab || "all");
    case "live_follow":
      return await livePage("follow");
    case "theater":
      return await theaterPage(trim(filters.theaterKind) || trim(filters.kind) || "60", page);
    case "article":
      return await articleFeedPage(page);
    case "monkey":
      return await monkeyPage(trim(filters.monkeyTab) || tab || "daily", trim(filters.period) || "day", page);
    case "monkey_banana":
      return await monkeyBananaPage(2, trim(filters.period) || "day");
    case "monkey_banana_article":
      return await monkeyBananaPage(3, trim(filters.period) || "day");
    case "mine":
      return await minePage(trim(filters.mineTab) || tab || "dynamic", page, trim(filters.noticesKind));
    case "mine_dynamic":
      return await minePage("dynamic", page, trim(filters.noticesKind));
    case "mine_history":
      return await minePage("history", page, trim(filters.noticesKind));
    case "mine_favorites":
      return await minePage("favorites", page, trim(filters.noticesKind));
    case "mine_favfolders":
      return await minePage("favorites", page, trim(filters.noticesKind));
    case "mine_shows":
      return await minePage("shows", page, trim(filters.noticesKind));
    case "mine_notices":
      return await minePage("notices", page, trim(filters.noticesKind));
    default:
      return await videoFeedByPeriod(period, channel, sort, page);
  }
}

export async function suggest(prefix: string): Promise<any[]> {
  const k = trim(prefix);
  if (!k) return [];
  try {
    const pg = await search(k, 1);
    return pg.items.slice(0, 8).map((v) => ({
      label: v.title,
      subtitle: v.author,
      variant_id: v.id,
      playable: true,
    }));
  } catch (_) {
    return [];
  }
}

// ---------- detail ----------

function detailCard(acID: string, p: Play): CatalogCard {
  const meta: string[] = [];
  if (p.viewCount > 0) meta.push(String(p.viewCount) + " 播放");
  if (p.danmakuCount > 0) meta.push(p.danmakuCount + " 弹幕");
  return {
    id: acID,
    work_id: acID,
    title: p.title || "AcFun 视频",
    content_kind: "video",
    poster_url: p.cover || undefined,
    description: p.description || undefined,
    actors: p.author ? [p.author] : [],
    avatar_url: p.authorAvatar || undefined,
    author_id: p.authorID || undefined,
    remarks: p.uploadTime || undefined,
    time_text: p.uploadTime || undefined,
    playable: true,
    duration_sec: p.duration || undefined,
    meta_items: meta.length ? meta : undefined,
  };
}

function snapshotDetail(id: string): WorkDetail {
  const snap = loadSnapshot(id);
  if (!snap) throw new Error("acfun: 内容已过期，请刷新列表");
  const images = Array.isArray(snap.images) ? snap.images : [];
  const text = trim(snap.text);
  const card: CatalogCard = {
    id,
    work_id: id,
    title: trim(snap.title) || "AcFun 动态",
    content_kind: "gallery",
    poster_url: images.length ? cleanOrUndef(images[0]) : undefined,
    description: text || undefined,
    actors: trim(snap.userName) ? [trim(snap.userName)] : [],
    avatar_url: cleanOrUndef(snap.avatar),
    author_id: trim(snap.userID) || undefined,
    remarks: trim(snap.time) || undefined,
    time_text: trim(snap.time) || undefined,
  };
  return {
    card,
    description: text || undefined,
    images: images.map((url: string) => ({ url })),
    social: {
      author_id: trim(snap.userID) || undefined,
      author_name: trim(snap.userName) || undefined,
      author_avatar: trim(snap.avatar) || undefined,
      time_text: trim(snap.time) || undefined,
    },
  };
}

async function articleDetail(articleID: string): Promise<WorkDetail> {
  const a = await article(articleID);
  const parsed = htmlToArticle(a.body || "");
  const descParts: string[] = [];
  if (trim(a.desc)) descParts.push(trim(a.desc));
  if (parsed.text && (!trim(a.desc) || parsed.text.indexOf(trim(a.desc)) < 0)) {
    descParts.push(parsed.text);
  }
  const description = descParts.join("\n\n");
  const imageURLs: string[] = [];
  for (const u of parsed.images) if (imageURLs.indexOf(u) < 0) imageURLs.push(u);
  if (!imageURLs.length && cleanOrUndef(a.cover)) imageURLs.push(cleanOrUndef(a.cover) as string);
  const card = articleCardFrom({
    ...a,
    desc: description || a.desc,
  });
  const tags: TagLink[] = (a.tags || []).map((t) => ({ label: t, action: "search", query: t }));
  return {
    card,
    description: description || undefined,
    images: imageURLs.map((url) => ({ url })),
    tags: tags.length ? tags : undefined,
    social: {
      author_id: trim(a.authorID) || undefined,
      author_name: trim(a.author) || undefined,
      author_avatar: trim(a.avatar) || undefined,
      time_text: trim(a.time) || undefined,
      tags: a.tags && a.tags.length ? a.tags : undefined,
      likes: a.likeCount || undefined,
      collects: a.stowCount || undefined,
      comments: countOf(a.comments) || undefined,
      bananas: a.bananaCount || undefined,
      bananaed: a.bananaed || undefined,
      liked: a.liked || undefined,
      collected: a.favorited || undefined,
      following: a.authorFollowing || undefined,
      reactions: true,
    },
  };
}

async function theaterDetail(bangumiID: string): Promise<WorkDetail> {
  const s = await theaterSeries(bangumiID);
  const card: CatalogCard = {
    id: "theater:" + bangumiID,
    work_id: "theater:" + bangumiID,
    title: s.title || "AcFun 剧场",
    content_kind: "video",
    poster_url: cleanOrUndef(s.cover),
    description: trim(s.intro) || undefined,
    playable: true,
    remarks: s.episodes.length ? "全 " + s.episodes.length + " 集" : undefined,
    meta_items: s.episodes.length ? ["全 " + s.episodes.length + " 集"] : undefined,
  };
  return {
    card,
    description: trim(s.intro) || undefined,
    total_episode_count: s.episodes.length || undefined,
    social: {
      likes: s.likes || undefined,
      bananas: s.bananas || undefined,
      liked: s.liked || undefined,
      bananaed: s.bananaed || undefined,
      collected: s.collected || undefined,
      reactions: true,
    },
  };
}

async function liveDetail(authorID: string): Promise<WorkDetail> {
  const info = loadLiveInfo(authorID);
  let name = info ? trim(info.author) : "";
  let avatar = "";
  // The cached room card has no avatar, so ask the host profile even when the
  // name is known.
  const prof = await attempt(() => liveProfile(authorID));
  if (prof) {
    if (!name) name = trim(prof.name);
    avatar = trim(prof.avatar);
  }
  const title = (info && trim(info.title)) || (name ? name + " 的直播间" : "AcFun 直播");
  const remarks: string[] = ["直播"];
  if (info && trim(info.online)) remarks.push(trim(info.online) + " 人气");
  const card: CatalogCard = {
    id: "live:" + authorID,
    work_id: "live:" + authorID,
    title,
    content_kind: "video",
    poster_url: info ? cleanOrUndef(info.cover) : undefined,
    description: remarks.join(" · "),
    actors: name ? [name] : [],
    avatar_url: cleanOrUndef(avatar),
    author_id: authorID,
    remarks: remarks.join(" · "),
    playable: true,
  };
  return {
    card,
    description: card.description,
    social: {
      author_id: authorID,
      author_name: name || undefined,
      author_avatar: avatar || undefined,
      following: !!(prof && prof.following),
    },
  };
}

export async function detail(variantID: string): Promise<WorkDetail> {
  const v = trim(variantID);
  if (v.indexOf("article:") === 0) {
    return await articleDetail(v.slice(8));
  }
  if (v.indexOf("theater:") === 0 || v.indexOf("bangumi:") === 0) {
    const id = v.slice(v.indexOf(":") + 1);
    return await theaterDetail(id);
  }
  if (v.indexOf("live:") === 0) {
    return await liveDetail(v.slice(5));
  }
  if (v.indexOf("moment:") === 0 || v.indexOf("message:") === 0) {
    return snapshotDetail(v);
  }
  if (v.indexOf("video|") === 0) {
    const acID = v.split("|")[1] || "";
    return await videoDetail(acID);
  }
  if (v.indexOf("user:") === 0) {
    const id = v.slice(5).split(":")[0];
    const info = await userInfo(id);
    return {
      card: {
        id: "user:" + id + ":videos",
        work_id: "user:" + id,
        title: info.name || "AcFun UP 主",
        content_kind: "list",
        kind_label: "UP 主",
        poster_url: cleanOrUndef(info.avatar),
        avatar_url: cleanOrUndef(info.avatar),
        description: info.bio || undefined,
        author_id: id,
      },
    };
  }
  return await videoDetail(v);
}

async function videoDetail(acID: string): Promise<WorkDetail> {
  const p = await play(acID);
  rememberVideo(p.videoID, acID);
  const tags: TagLink[] = p.tags.map((t) => ({ label: t, action: "search", query: t }));
  return {
    card: detailCard(acID, p),
    description: p.description || undefined,
    tags: tags.length ? tags : undefined,
    social: {
      author_id: p.authorID || undefined,
      author_name: p.author || undefined,
      author_avatar: p.authorAvatar || undefined,
      time_text: p.uploadTime || undefined,
      likes: p.likeCount || undefined,
      collects: p.favoriteCount || undefined,
      comments: p.commentCount || undefined,
      views: p.viewCount || undefined,
      liked: p.liked || undefined,
      collected: p.collected || undefined,
      following: p.authorFollowing || undefined,
      bananas: p.bananaCount || undefined,
      bananaed: p.bananaed || undefined,
      reactions: true,
    },
  };
}

// ---------- episodes / playback ----------

export async function episodes(variantID: string, offset: number, limit: number): Promise<any> {
  const v = trim(variantID);
  const off = Math.max(0, Number(offset) || 0);
  const lim = Math.max(1, Number(limit) || 1000);

  if (v.indexOf("theater:") === 0 || v.indexOf("bangumi:") === 0) {
    const bid = v.slice(v.indexOf(":") + 1);
    const s = await theaterSeries(bid);
    const all = s.episodes.map((ep, i) => ({
      id: ep.videoID,
      number: ep.number || i + 1,
      title: ep.title || ep.name || "第 " + (i + 1) + " 集",
      token: packTheaterToken(bid, ep.videoID, ep.mkey || s.mkey),
    }));
    const slice = all.slice(off, off + lim);
    return {
      episodes: slice,
      offset: off,
      limit: lim,
      total_count: all.length,
      has_more: off + slice.length < all.length,
    };
  }
  if (v.indexOf("live:") === 0) {
    const id = v.slice(5);
    const ep: EpisodeItem = { id: "live:" + id, number: 1, title: "直播", token: "live|" + id };
    return off === 0
      ? { episodes: [ep], offset: 0, limit: 1, total_count: 1, has_more: false }
      : { episodes: [], offset: off, limit: lim, total_count: 1, has_more: false };
  }
  if (v.indexOf("article:") === 0 || v.indexOf("moment:") === 0 || v.indexOf("message:") === 0) {
    return { episodes: [], offset: off, limit: lim, total_count: 0, has_more: false };
  }
  const acID = v.indexOf("video|") === 0 ? v.split("|")[1] || "" : v;
  const p = await play(acID);
  rememberVideo(p.videoID, acID);
  const ep: EpisodeItem = {
    id: p.videoID,
    number: 1,
    title: p.title || "正片",
    token: packToken(acID, p.videoID),
    duration_sec: p.duration || undefined,
  };
  return off === 0
    ? { episodes: [ep], offset: 0, limit: 1, total_count: 1, has_more: false }
    : { episodes: [], offset: off, limit: lim, total_count: 1, has_more: false };
}

export async function allEpisodes(variantID: string): Promise<EpisodeItem[]> {
  const v = trim(variantID);
  if (v.indexOf("theater:") === 0 || v.indexOf("bangumi:") === 0) {
    const bid = v.slice(v.indexOf(":") + 1);
    const s = await theaterSeries(bid);
    return s.episodes.map((ep, i) => ({
      id: ep.videoID,
      number: ep.number || i + 1,
      title: ep.title || ep.name || "第 " + (i + 1) + " 集",
      token: packTheaterToken(bid, ep.videoID, ep.mkey || s.mkey),
    }));
  }
  const pg = await episodes(v, 0, 1);
  return pg.episodes || [];
}

interface TokenParts {
  kind: "video" | "theater" | "live";
  token: string;
  acID?: string;
  innerID?: string;
  bangumiID?: string;
  videoID?: string;
  mkey?: string;
  authorID?: string;
}

function parseToken(token: string): TokenParts {
  const t = trim(token);
  if (t.indexOf("theater|") === 0) {
    const parts = t.split("|");
    let mkey = parts[3] || "";
    try {
      mkey = decodeURIComponent(mkey);
    } catch (_) {
      // keep raw
    }
    return { kind: "theater", token: t, bangumiID: parts[1] || "", videoID: parts[2] || "", mkey };
  }
  if (t.indexOf("live|") === 0) {
    return { kind: "live", token: t, authorID: t.slice(5) };
  }
  if (t.indexOf("video|") === 0) {
    const acID = t.split("|")[1] || "";
    const inner = t.split("|")[2] || acID;
    return { kind: "video", token: t, acID, innerID: inner };
  }
  const { acID, innerID } = unpackToken(t);
  return { kind: "video", token: t, acID, innerID };
}

function linesFromSources(sources: Source[], kindFn: (u: string) => string): LineOption[] {
  return sources.map((s, i) => ({
    id: String(i),
    provider_id: String(i),
    label: s.label || "线路 " + (i + 1),
    url: s.url,
    url_kind: kindFn(s.url),
  }));
}

function qualityOrder(): string[] {
  let pref = "auto";
  try {
    pref = trim(host.kvGet("acfun:quality")) || "auto";
  } catch (_) {
    pref = "auto";
  }
  const order: string[] = [];
  if (pref && pref !== "auto") order.push(pref);
  for (const q of ["1080p+", "1080p", "720p", "480p", "4k"]) {
    if (order.indexOf(q) < 0) order.push(q);
  }
  return order;
}

function matchesQuality(line: LineOption, want: string): boolean {
  const w = want.toLowerCase();
  const lbl = (line.label || "").toLowerCase();
  if (lbl === w) return true;
  if (w === "4k") return lbl.indexOf("4k") >= 0 || lbl.indexOf("2160") >= 0;
  if (w === "1080p+" && lbl.indexOf("1080p+") < 0) return false;
  return lbl.indexOf(w) >= 0;
}

function chooseLine(lines: LineOption[], preferredProviderID: string): LineOption | null {
  const pref = trim(preferredProviderID);
  if (pref) {
    for (const l of lines) {
      if (l.provider_id === pref || l.id === pref) return l;
    }
  }
  for (const want of qualityOrder()) {
    for (const l of lines) {
      if (matchesQuality(l, want)) return l;
    }
  }
  return lines.length ? lines[0] : null;
}

export async function resolveEpisode(episodeToken: string): Promise<any> {
  const parts = parseToken(episodeToken);
  if (parts.kind === "theater") {
    const bid = parts.bangumiID || "";
    const vid = parts.videoID || "";
    rememberTheaterVideo(bid, vid);
    const p = await theaterPlay(vid, bid, parts.mkey || "");
    const lines = linesFromSources(p.sources, urlKind);
    let displayName = p.title || "AcFun 剧场";
    let number = 1;
    let prev = "";
    let next = "";
    const series = await attempt(() => theaterSeries(bid));
    if (series) {
      const idx = series.episodes.findIndex((ep) => ep.videoID === vid);
      if (idx >= 0) {
        number = idx + 1;
        const ep = series.episodes[idx];
        rememberTheaterVideo(bid, vid, ep.itemID);
        const epTitle = ep.title || ep.name || "";
        displayName = series.title + (epTitle ? " · " + epTitle : "");
        if (idx > 0) {
          const pe = series.episodes[idx - 1];
          prev = packTheaterToken(bid, pe.videoID, pe.mkey || series.mkey);
        }
        if (idx + 1 < series.episodes.length) {
          const ne = series.episodes[idx + 1];
          next = packTheaterToken(bid, ne.videoID, ne.mkey || series.mkey);
        }
      } else if (series.title) {
        displayName = series.title;
      }
    }
    return {
      episode_id: vid,
      episode_token: episodeToken,
      display_name: displayName,
      episode_number: number,
      prev_episode_token: prev,
      next_episode_token: next,
      lines,
    };
  }
  if (parts.kind === "live") {
    const aid = parts.authorID || "";
    const p = await livePlay(aid);
    const lines = linesFromSources(p.sources, liveURLKind);
    const info = loadLiveInfo(aid);
    return {
      episode_id: aid,
      episode_token: episodeToken,
      display_name: (info && trim(info.title)) || "AcFun 直播",
      episode_number: 1,
      lines,
    };
  }
  const acID = parts.acID || "";
  const p = await play(acID);
  rememberVideo(p.videoID, acID);
  const lines = linesFromSources(p.sources, urlKind);
  return {
    episode_id: p.videoID || parts.innerID || acID,
    episode_token: episodeToken,
    display_name: p.title || "AcFun 视频",
    episode_number: 1,
    lines,
  };
}

export async function resolvePlayable(episodeToken: string, preferredProviderID: string): Promise<ResolvedStream> {
  const parts = parseToken(episodeToken);
  if (parts.kind === "live") {
    const aid = parts.authorID || "";
    const p: LivePlay = await livePlay(aid);
    const lines = linesFromSources(p.sources, liveURLKind);
    const chosen = chooseLine(lines, preferredProviderID);
    const url = chosen ? chosen.url : p.url;
    if (!url) throw new Error("acfun: no live stream");
    const info = loadLiveInfo(aid);
    return {
      stream_url: url,
      url_kind: liveURLKind(url),
      is_live: true,
      provider_id: chosen ? chosen.provider_id : "",
      label: chosen ? chosen.label : p.quality,
      lines,
      headers: { Referer: ACFUN + "/", "User-Agent": UA },
      episode_id: aid,
      episode_token: episodeToken,
      display_name: (info && trim(info.title)) || "AcFun 直播",
    };
  }
  if (parts.kind === "theater") {
    const bid = parts.bangumiID || "";
    const vid = parts.videoID || "";
    rememberTheaterVideo(bid, vid);
    const p = await theaterPlay(vid, bid, parts.mkey || "");
    const lines = linesFromSources(p.sources, urlKind);
    const chosen = chooseLine(lines, preferredProviderID);
    const url = chosen ? chosen.url : p.url;
    if (!url) throw new Error("acfun: no playable stream");
    return {
      stream_url: url,
      url_kind: urlKind(url),
      provider_id: chosen ? chosen.provider_id : "",
      label: chosen ? chosen.label : p.quality,
      lines,
      headers: { Referer: ACFUN + "/", "User-Agent": UA },
      episode_id: vid,
      episode_token: episodeToken,
      display_name: p.title || "AcFun 剧场",
    };
  }
  const acID = parts.acID || "";
  const p = await play(acID);
  rememberVideo(p.videoID, acID);
  const lines = linesFromSources(p.sources, urlKind);
  const chosen = chooseLine(lines, preferredProviderID);
  const url = chosen ? chosen.url : p.url;
  if (!url) throw new Error("acfun: no playable stream");
  const innerID = p.videoID || parts.innerID || acID;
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
    duration_sec: p.duration || undefined,
  };
}

// ---------- danmaku ----------

export async function danmaku(episodeID: string, emitBatch: (batch: DanmakuItem[]) => boolean | void, _work: any): Promise<DanmakuItem[]> {
  const id = trim(episodeID);
  if (!id) return [];
  // Live chat is a live push feed; the host streams it into the live room's
  // 弹幕 rail (plugin_live_chat.go), so the paged danmaku hook stays empty.
  if (id.indexOf("live:") === 0) return [];
  const list = await danmakus(id);
  const items: DanmakuItem[] = list.map((d) => ({
    time_ms: d.position,
    text: d.body,
    color: d.color,
    mode: d.mode,
  }));
  if (emitBatch && items.length) {
    for (let i = 0; i < items.length; i += 200) {
      if (emitBatch(items.slice(i, i + 200)) === false) break;
    }
    return [];
  }
  return items;
}

// ---------- comments ----------

interface CommentSource {
  kind: "video" | "article" | "theater" | "live" | "none";
  id: string;
  sourceType: string;
}

function commentSourceFor(workID: string): CommentSource {
  const w = trim(workID);
  if (w.indexOf("article:") === 0) {
    return { kind: "article", id: w.slice(8), sourceType: "3" };
  }
  if (w.indexOf("theater:") === 0 || w.indexOf("bangumi:") === 0) {
    return { kind: "theater", id: w.slice(w.indexOf(":") + 1), sourceType: "2" };
  }
  if (w.indexOf("live:") === 0) {
    return { kind: "live", id: w.slice(5), sourceType: "" };
  }
  if (w.indexOf("moment:") === 0 || w.indexOf("message:") === 0 || w.indexOf("user:") === 0) {
    return { kind: "none", id: w, sourceType: "" };
  }
  if (w.indexOf("theater|") === 0) {
    const parts = w.split("|");
    return { kind: "theater", id: parts[1] || "", sourceType: "2" };
  }
  if (w.indexOf("live|") === 0) {
    return { kind: "live", id: w.slice(5), sourceType: "" };
  }
  if (w.indexOf("video|") === 0) {
    const parts = w.split("|");
    return { kind: "video", id: parts[1] || "", sourceType: "3" };
  }
  // w is normally the ac id. Only translate it when it is not a known ac id,
  // since "acfun:inner:<id>" maps inner ids to ac ids.
  if (host.kvGet("acfun:ac2inner:" + w)) {
    return { kind: "video", id: w, sourceType: "3" };
  }
  const mapped = host.kvGet("acfun:inner:" + w) || "";
  return { kind: "video", id: mapped || w, sourceType: "3" };
}

function commentItem(c: Comment): CommentItem {
  const item: CommentItem = {
    id: c.id,
    author: c.author,
    avatar: c.avatar || undefined,
    text: c.text,
    time_text: c.timeText || undefined,
    like_count: c.likeCount || 0,
    reply_count: c.replyCount || 0,
    author_id: c.userId || undefined,
  };
  if (c.images && c.images.length) item.images = c.images;
  return item;
}

export async function comments(workID: string, cursor: string, rootCommentID: string, replyCursor: string): Promise<any> {
  const src = commentSourceFor(workID);
  if (src.kind === "live" || src.kind === "none") {
    return {
      comments: [],
      cursor: "",
      has_more: false,
      root_id: rootCommentID || undefined,
      replies: [],
      reply_cursor: "",
      reply_has_more: false,
    };
  }
  if (rootCommentID) {
    const page = Math.max(1, parseInt(replyCursor || "1", 10) || 1);
    const result = await apiCommentReplies(src.id, src.sourceType, rootCommentID, page);
    const replies: ReplyItem[] = result.items.map((c) => {
      const item: ReplyItem = commentItem(c);
      if (c.replyToName) item.reply_to = c.replyToName;
      return item;
    });
    return {
      comments: [],
      root_id: rootCommentID,
      replies,
      reply_cursor: result.hasMore ? String(page + 1) : "",
      reply_has_more: result.hasMore,
    };
  }
  const page = Math.max(1, parseInt(cursor || "1", 10) || 1);
  const result = await apiComments(src.id, src.sourceType, page);
  const items: CommentItem[] = result.items.map(commentItem);
  return {
    comments: items,
    cursor: result.hasMore ? String(page + 1) : "",
    has_more: result.hasMore,
  };
}

export async function postComment(workID: string, text: string, targetCommentID: string): Promise<CommentItem> {
  const src = commentSourceFor(workID);
  const display = trim(text);
  if (!display) throw new Error("acfun: empty comment");
  const content = encodeCommentEmotes(display);
  if (src.kind === "live") {
    await sendLiveComment(src.id, content);
  } else if (src.kind === "none") {
    throw new Error("acfun: 该内容不支持评论");
  } else {
    await replyComment(src.id, src.sourceType, content, targetCommentID || 0);
  }
  let author = "我";
  let avatar = "";
  const acc = await attempt(() => profile());
  if (acc && acc.signedIn) {
    if (acc.name) author = acc.name;
    if (acc.avatar) avatar = acc.avatar;
  }
  return {
    id: "",
    author,
    avatar: avatar || undefined,
    text: display,
    time_text: "刚刚",
  };
}

// ---------- interactions ----------

export async function interact(workID: string, action: string, on: boolean): Promise<void> {
  const w = trim(workID);
  const act = trim(action).toLowerCase();
  if (w.indexOf("user:") === 0 || w.indexOf("author:") === 0) {
    const rest = w.slice(w.indexOf(":") + 1);
    const id = rest.split(":")[0];
    if (act === "follow" && /^\d+$/.test(id)) {
      await follow(id, on);
      return;
    }
    if (act === "like" || act === "collect") return;
    return;
  }
  if (w.indexOf("article:") === 0) {
    const id = w.slice(8);
    if (act === "like") await setArticleLike(id, on);
    else if (act === "collect") await setArticleFavorite(id, on);
    else if ((act === "banana" || act === "encourage") && on) await throwArticleBanana(id, 1);
    return;
  }
  if (w.indexOf("theater:") === 0 || w.indexOf("bangumi:") === 0) {
    const id = w.slice(w.indexOf(":") + 1);
    if (act === "collect" || act === "follow") {
      await setTheaterShow(id, on);
      return;
    }
    if (act === "like" || ((act === "banana" || act === "encourage") && on)) {
      // Likes and bananas land on the episode playing, keyed by its itemId
      // (the web theater page's acNum) rather than its videoId; the counters
      // shown are the series' own from the bangumi page.
      let vid = currentTheaterVideo(id);
      let itemID = currentTheaterItem(id);
      if (!vid || !itemID) {
        const s = await theaterSeries(id);
        let ep = vid ? s.episodes.find((e) => e.videoID === vid) : undefined;
        if (!ep && !vid) ep = s.episodes.length ? s.episodes[0] : undefined;
        if (ep) {
          vid = ep.videoID;
          itemID = ep.itemID;
          rememberTheaterVideo(id, vid, itemID);
        }
      }
      if (!vid) throw new Error("acfun: no theater episode");
      if (act === "like") await setLike(itemID || vid, on);
      else {
        if (!itemID) throw new Error("acfun: no theater episode id");
        await throwTheaterBanana(itemID, 1);
      }
    }
    return;
  }
  if (w.indexOf("live:") === 0) {
    const id = w.slice(5);
    if (act === "like" && on) await likeLive(id, 1);
    else if (act === "follow") await follow(id, on);
    return;
  }
  if (w.indexOf("moment:") === 0 || w.indexOf("message:") === 0) return;
  const acID = host.kvGet("acfun:ac2inner:" + w) ? w : host.kvGet("acfun:inner:" + w) || w;
  if (!/^\d+$/.test(acID)) return;
  if (act === "like") await setLike(acID, on);
  else if (act === "collect") await setFavorite(acID, on);
  else if ((act === "banana" || act === "encourage") && on) await throwBanana(acID, 1);
}

// ---------- live side ----------

function liveUserOut(u: LiveUser): any {
  return {
    id: u.id,
    name: u.name,
    avatar: u.avatar || undefined,
    note: u.note || undefined,
    medal_club: u.medalClub || undefined,
    medal_level: u.medalLevel || undefined,
    friendship: u.friendship || undefined,
  };
}

// liveSide feeds the live room's side rail lists: viewers, contributors,
// guards and gifts.
export async function liveSide(workID: string, tab: string): Promise<any> {
  const w = trim(workID);
  if (w.indexOf("live:") !== 0) throw new Error("acfun: 非直播间");
  const id = w.slice(5);
  const t = trim(tab).toLowerCase();
  if (t === "viewers") return { users: (await liveViewers(id)).map(liveUserOut) };
  if (t === "contributors") return { users: (await liveContributors(id)).map(liveUserOut) };
  if (t === "guards") return { users: (await liveGuards(id)).map(liveUserOut) };
  if (t === "gifts") {
    return {
      gifts: (await liveGifts(id)).map((g) => ({
        id: g.id,
        name: g.name,
        pic: g.pic || undefined,
        price: g.price || undefined,
      })),
    };
  }
  return {};
}

export async function sendLiveGift(workID: string, giftID: number, count: number): Promise<void> {
  const w = trim(workID);
  if (w.indexOf("live:") !== 0) throw new Error("acfun: 非直播间");
  const id = w.slice(5);
  const gid = Number(giftID) || 0;
  if (gid <= 0) throw new Error("acfun: invalid gift id");
  await sendGift(id, gid, Number(count) || 1);
}

// ---------- users / emojis / auth ----------

export async function userProfile(userID: string): Promise<any> {
  let id = trim(userID);
  if (id.indexOf("user:") === 0) id = id.slice(5).split(":")[0];
  const p: Profile = await userInfo(id);
  const fans = countOf(p.fans);
  const follows = countOf(p.following);
  return {
    id: p.id || id,
    name: p.name || "AcFun UP 主",
    avatar: p.avatar || undefined,
    desc: p.bio || undefined,
    location: p.ipLocation || undefined,
    fans: fans || undefined,
    follows: follows || undefined,
  };
}

export async function emojis(): Promise<Record<string, string>> {
  try {
    return await emotions();
  } catch (_) {
    return {};
  }
}

export async function authStatus(): Promise<any> {
  const a = await profile();
  return {
    signed_in: a.signedIn,
    user_id: a.userID,
    nickname: a.name,
    avatar: a.avatar,
  };
}

export function importCookie(raw: string): void {
  apiImportCookie(raw);
}

export function logout(): void {
  apiLogout();
}

// ---------- QR login ----------

export async function qrStart(): Promise<any> {
  return await qrLoginStart();
}

export async function qrPoll(sessionId: string): Promise<any> {
  return await qrLoginPoll(sessionId);
}

// ---------- declarative settings ----------

function kvStr(key: string, fallback: string): string {
  try {
    const v = host.kvGet(key);
    return v === undefined || v === null ? fallback : String(v);
  } catch (_) {
    return fallback;
  }
}

function kvPut(key: string, value: string): void {
  try {
    host.kvSet(key, value);
  } catch (_) {
    // best effort
  }
}

export async function settingsSchema(): Promise<any> {
  const acc = await attempt(() => profile());
  const signedIn = !!(acc && acc.signedIn);
  const who = signedIn && acc ? (acc.name || acc.userID) : "";
  let status = "访客模式（可浏览、搜索、播放；登录后可评论、互动、动态、收藏）";
  let tone = "muted";
  if (signedIn) {
    status = "已登录：" + who;
    if (acc && acc.bananas !== undefined) status += " · 香蕉 " + acc.bananas;
    if (acc && acc.checkedIn) status += " · 今日已签到";
    tone = "ok";
  }
  const quality = kvStr("acfun:quality", "auto");
  const target = kvStr("acfun:banana_target", "");
  const count = kvStr("acfun:banana_count", "5");
  return {
    title: "AcFun 插件版设置",
    status,
    status_tone: tone,
    sections: [
      {
        id: "account",
        title: "账号与签到",
        description: signedIn
          ? "已通过 Cookie 或扫码登录，可签到、评论、点赞、收藏、投蕉、关注与查看动态/收藏/历史/消息。"
          : "在右上角「登录」里可扫码登录或导入 Cookie；访客也可以浏览、搜索和观看。",
        fields: [
          {
            key: "sign_in",
            kind: "button",
            label: "每日签到",
            description: signedIn
              ? (acc && acc.checkedIn ? "今天已经签到过了" : "领取今日香蕉奖励")
              : "需要先登录",
            button_label: "立即签到",
            action_id: "sign_in",
          },
          {
            key: "logout_action",
            kind: "button",
            label: "退出登录",
            description: "清除已保存的 AcFun 登录 Cookie",
            button_label: "退出登录",
            action_id: "logout",
          },
        ],
      },
      {
        id: "playback",
        title: "播放偏好",
        description: "自动会优先 1080P，其次 720P / 480P，避免默认 4K 卡顿；剧场与直播共用该偏好。",
        fields: [
          {
            key: "quality",
            kind: "select",
            label: "默认清晰度",
            description: "选择线路时的优先清晰度",
            value: quality,
            action_id: "quality",
            options: [
              { value: "auto", label: "自动（1080P 优先）" },
              { value: "1080p", label: "1080P" },
              { value: "720p", label: "720P" },
              { value: "480p", label: "480P" },
              { value: "4k", label: "4K" },
            ],
          },
        ],
      },
      {
        id: "interact",
        title: "投蕉",
        description: "给指定视频或文章投蕉（每次 1-5 根）。文章 ID 可加 article: 前缀。",
        fields: [
          {
            key: "banana_target",
            kind: "text",
            label: "目标 ac 号 / 文章 ID",
            placeholder: "例如 12345678 或 article:12345678",
            value: target,
            action_id: "banana_target",
            button_label: "保存",
          },
          {
            key: "banana_count",
            kind: "text",
            label: "每次投蕉数量（1-5）",
            placeholder: "5",
            value: count,
            action_id: "banana_count",
            button_label: "保存",
          },
          {
            key: "throw_banana",
            kind: "button",
            label: "投蕉",
            description: "给上面的视频或文章投蕉",
            button_label: "投蕉",
            action_id: "throw_banana",
          },
        ],
      },
      {
        id: "maintenance",
        title: "内容刷新",
        description: "清理分页游标并重新加载当前频道内容。",
        fields: [
          {
            key: "refresh",
            kind: "button",
            label: "刷新内容",
            description: "重新拉取推荐、目录与列表",
            button_label: "刷新",
            action_id: "refresh",
          },
        ],
      },
    ],
  };
}

export async function callAction(actionID: string, payload?: Record<string, string>): Promise<any> {
  const p = payload || {};
  const act = (trim(actionID) || trim(p.key)).toLowerCase();
  const val = trim(p.value);

  if (act === "quality") {
    const q = val || "auto";
    kvPut("acfun:quality", q);
    return { message: "默认清晰度已设置为：" + q, reload: false, schema: await settingsSchema() };
  }
  if (act === "banana_target") {
    kvPut("acfun:banana_target", val);
    return { message: val ? "已保存投蕉目标：" + val : "已清除投蕉目标", reload: false, schema: await settingsSchema() };
  }
  if (act === "banana_count") {
    const n = Math.max(1, Math.min(5, parseInt(val || "5", 10) || 5));
    kvPut("acfun:banana_count", String(n));
    return { message: "每次投蕉数量已设置为：" + n, reload: false, schema: await settingsSchema() };
  }
  if (act === "sign_in") {
    await signIn();
    return { message: "签到成功，已领取今日香蕉", reload: false, schema: await settingsSchema() };
  }
  if (act === "logout") {
    apiLogout();
    return { message: "已退出登录并清除 Cookie", reload: true, schema: await settingsSchema() };
  }
  if (act === "throw_banana") {
    const rawTarget = trim(p.banana_target) || kvStr("acfun:banana_target", "");
    if (!rawTarget) throw new Error("acfun: 请先填写目标视频 ac 号或文章 ID");
    const rawCount = parseInt(trim(p.banana_count) || kvStr("acfun:banana_count", "5"), 10) || 5;
    const n = Math.max(1, Math.min(5, rawCount));
    let got = n;
    if (rawTarget.indexOf("article:") === 0) {
      got = await throwArticleBanana(rawTarget.slice(8), n);
    } else {
      const acID = rawTarget.replace(/^(video|ac):/, "");
      got = await throwBanana(acID, n);
    }
    return { message: "投蕉成功，已投出 " + got + " 根香蕉", reload: false, schema: await settingsSchema() };
  }
  if (act === "refresh") {
    return { message: "已刷新内容", reload: true, schema: await settingsSchema() };
  }
  throw new Error("acfun: 未知设置操作：" + (actionID || p.key || ""));
}
