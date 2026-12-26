// api.ts — AcFun Web API client core for the MyAcFun plugin.
// Endpoints mirror internal/acfun/client.go: JSON REST under /rest/pc-direct,
// pageInfo/ksPlayJson embedded in /v/ac<id> HTML, JSON danmaku, cookie auth.
// Feature modules: api-user.ts, api-mine.ts, api-live.ts, api-theater.ts.

import {
  ACFUN, UA, LIVE_ORIGIN, apiBase, externalOrigin, flex, plainText, cleanCover, countOf,
  dateOfMillis, parseClock, formEncode, browserHeaders, request, getJSON,
  postForm, resultError, extractJSONObject, parsePageInfo, streamSources,
  pickStream, trimMediaURL,
} from "./core";
import type { Source } from "./core";

export {
  ACFUN, UA, LIVE_ORIGIN, apiBase, externalOrigin, flex, plainText, cleanCover, countOf,
  dateOfMillis, parseClock, formEncode, browserHeaders, request, getJSON,
  postForm, getText, resultError, extractJSONObject, parsePageInfo,
  streamSources, pickStream, trimMediaURL,
} from "./core";
export type { Source } from "./core";

declare const host: {
  config(): { baseUrl: string; proxyUrl: string; direct: boolean };
  getCookieHeader(rawUrl: string): string;
  importCookie(rawCookie: string, targetUrl?: string): void;
  clearCookies(): void;
  nowMillis(): number;
};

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
  authorFans?: string;
  authorFollowing?: boolean;
  bananaCount?: number;
  liked?: boolean;
  collected?: boolean;
  bananaed?: boolean;
  isBangumi?: boolean;
  bangumiID?: string;
  mkey?: string;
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
  userId?: string;
  images?: string[];
}

export interface Account {
  signedIn: boolean;
  userID: string;
  name: string;
  avatar: string;
  checkedIn?: boolean;
  bananas?: number;
}

// ---------- channels / rank / feed ----------

export async function channels(): Promise<Array<{ id: string; name: string; children: Array<{ id: string; name: string }> }>> {
  const env = await getJSON("/rest/pc-direct/page/queryNavigators");
  if (env.result !== 0) throw new Error("acfun: channels failed");
  const out: Array<{ id: string; name: string; children: Array<{ id: string; name: string }> }> = [];
  for (const n of env.data || []) {
    const id = flex(n.cid);
    const children: Array<{ id: string; name: string }> = [];
    for (const c of n.children || []) {
      const kid = flex(c.cid);
      if (kid && kid !== "0") children.push({ id: kid, name: plainText(c.navName) });
    }
    if (id && id !== "0" && children.length) out.push({ id, name: plainText(n.navName), children });
  }
  return out;
}

// rankPeriod maps the plugin's short period ids to the values AcFun's rank
// endpoint expects; an unknown period falls back to the daily ranking.
export function rankPeriod(period: string): string {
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
  for (const it of env.rankList || []) {
    const video = mapRankVideo(it);
    if (!video || seen[video.id]) continue;
    seen[video.id] = true;
    items.push(video);
  }
  return { items, hasMore: false, page: 1 };
}

export function mapRankVideo(it: any): Video | null {
  const id = flex(it.dougaId);
  const title = plainText(it.contentTitle) || plainText(it.title);
  const cover = cleanCover(it.videoCover) || cleanCover(it.coverUrl);
  if (!id || !title || !cover) return null;
  return {
    id, title, cover,
    author: plainText(it.userName),
    authorID: flex(it.userId),
    date: dateOfMillis(it.contributeTime),
    duration: Math.round((it.duration || 0) / 1000),
    views: countOf(it.viewCount) ? String(countOf(it.viewCount)) : "",
  };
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
  for (const it of env.feed || []) {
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
  for (const it of env.videoList || []) {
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
  const hasMore = env.pageNum > 0 ? page < env.pageNum : items.length >= 30;
  return { items, hasMore, page };
}

// ---------- pageInfo + playable stream ----------

export async function play(acID: string): Promise<Play> {
  acID = String(acID || "").trim();
  if (!/^[0-9]{1,20}$/.test(acID)) throw new Error("acfun: invalid video id");
  const html = await request(apiBase() + "/v/ac" + acID, "GET", undefined, undefined, true);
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
    authorID: String((info.user && info.user.href) || "").replace(/.*\/u\//, "").replace(/\D/g, ""),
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
    bananaCount: countOf(info.bananaCount),
    uploadTime: flex(info.createTime),
    authorFans: flex(info.user && info.user.fanCount).trim(),
    authorFollowing: !!(info.user && info.user.isFollowing),
    liked: !!info.isLike,
    collected: !!info.isFavorite,
    bananaed: !!info.isThrowBanana,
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
  for (const it of env.danmakus || []) {
    const body = String(it.body || "").trim();
    if (!body) continue;
    out.push({ body, position: Number(it.position) || 0, color: Number(it.color) || 0, mode: Number(it.mode) || 1 });
  }
  return out;
}

// ---------- comments ----------

// parseCommentContent turns AcFun comment UBB into what the host renders:
// [img]...[/img] / <img> pictures move to images, [emot=acfun,id/] becomes
// [id] (the key the plugin's emoji map uses), and styling tags are dropped.
export function parseCommentContent(raw: any): { text: string; images: string[] } {
  let s = String(raw === null || raw === undefined ? "" : raw);
  const images: string[] = [];
  const addImage = (u: string) => {
    const url = cleanCover(String(u || "").replace(/&amp;/g, "&"));
    if (url && images.indexOf(url) < 0) images.push(url);
  };
  s = s.replace(/<br\s*\/?>/gi, "\n");
  s = s.replace(/\[img(?:=[^\]]*)?\]\s*([^\[\s]+)\s*\[\/img\]/gi, (_m, u) => {
    addImage(u);
    return "";
  });
  s = s.replace(/<img\b[^>]*\bsrc=["']([^"']+)["'][^>]*>/gi, (_m, u) => {
    addImage(u);
    return "";
  });
  s = s.replace(/\[emot=([A-Za-z0-9_-]+),([A-Za-z0-9]+)\/\]/gi, (m, pack, id) => {
    return String(pack).toLowerCase() === "acfun" ? "[" + String(id) + "]" : m;
  });
  s = s.replace(/\[at\s+uid=([0-9]+)\]([\s\S]*?)\[\/at\]/gi, (_m, _uid, name) => {
    const n = String(name || "").trim().replace(/^@/, "");
    return n ? "@" + n : "";
  });
  s = s.replace(/\[url=[^\]]*\]([\s\S]*?)\[\/url\]/gi, "$1");
  s = s.replace(/\[\/?(?:font|size|color|b|i|u|s)(?:=[^\]]*)?\]/gi, "");
  s = s.replace(/\uFFFC/g, "");
  return { text: plainText(s), images };
}

// encodeCommentEmotes turns the [id] keys the composer inserts back into the
// [emot=acfun,id/] UBB AcFun stores.
export function encodeCommentEmotes(text: string): string {
  return String(text || "").replace(/\[(\d{1,7})\]/g, "[emot=acfun,$1/]");
}

export function mapComment(c: any): Comment {
  const user = (c && c.user) || {};
  const head = (c && c.userHeadImgs) || {};
  const body = parseCommentContent(c && c.content);
  const out: Comment = {
    id: flex(c && c.commentId),
    author: plainText(c && c.userName) || plainText(user.name),
    avatar: cleanCover(c && c.avatarImage) || cleanCover(head.thumbnailImageCdnUrl) || cleanCover(c && c.headUrl) || cleanCover(user.headUrl),
    text: body.text,
    timeText: flex(c && c.postDate) || dateOfMillis(Number(c && c.timestamp) || 0),
    likeCount: Number(c && c.likeCount) || 0,
    replyCount: Number((c && (c.subCommentCount || c.replyCount)) || 0) || 0,
    floor: Number(c && c.floor) || 0,
    replyToName: plainText(c && c.replyToUserName) || undefined,
    userId: flex(c && c.userId),
  };
  if (body.images.length) out.images = body.images;
  return out;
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
  for (const c of env.subComments || []) items.push(mapComment(c));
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
    checkedIn: !!info.signIn,
    bananas: countOf(info.banana),
  };
}

export function importCookie(raw: string): void {
  host.importCookie(raw, ACFUN);
}

export function logout(): void {
  host.clearCookies();
}

export async function interactToken(): Promise<{ userID: string; token: string }> {
  const env = await postForm("/rest/web/token/get", [["sid", "acfun.midground.api"]], externalOrigin("https://id.app.acfun.cn"));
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
  ], externalOrigin("https://kuaishouzt.com"));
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

// ---------- partition videos / site-wide 全部 feed ----------

export const VideoSortNewest = "createTime";
export const VideoSortViews = "viewCount";
export const VideoSortComments = "commentCount";
export const VideoSortDanmaku = "danmakuCount";

export function normalizeVideoSort(sort: string): string {
  const s = String(sort || "").trim();
  if (s === VideoSortViews || s === VideoSortComments || s === VideoSortDanmaku) return s;
  return VideoSortNewest;
}

interface ChannelVideo {
  video: Video;
  created: number;
  views: number;
  comments: number;
  danmaku: number;
}

async function channelFeedItems(channelID: string, page: number, sortField: string): Promise<{ items: ChannelVideo[]; hasMore: boolean }> {
  const form: Array<[string, string]> = [
    ["sortField", normalizeVideoSort(sortField)],
    ["channelId", channelID],
    ["page", String(Math.max(1, page))],
  ];
  const env = await postForm("/rest/pc-direct/channel/resource/query/match", form);
  if (env.result !== 0) throw new Error("acfun: channel videos failed");
  const seen: Record<string, boolean> = {};
  const items: ChannelVideo[] = [];
  for (const it of env.feed || []) {
    const id = flex(it.dougaId);
    const title = plainText(it.title);
    const cover = cleanCover(it.coverUrl);
    if (!/^\d+$/.test(id) || !title || !cover || seen[id]) continue;
    seen[id] = true;
    const viewCount = Number(it.viewCount) || 0;
    items.push({
      video: {
        id, title, cover,
        author: plainText(it.user && it.user.name),
        authorID: flex(it.user && it.user.id),
        date: dateOfMillis(it.createTimeMillis),
        duration: Math.round((it.durationMillis || 0) / 1000),
        views: String(it.viewCountShow || "") || String(viewCount),
      },
      created: Number(it.createTimeMillis) || 0,
      views: viewCount,
      comments: Number(it.commentCount) || 0,
      danmaku: Number(it.danmakuCount) || 0,
    });
  }
  return { items, hasMore: (env.total || 0) > 0 && page * 30 < env.total };
}

function sortChannelVideos(all: ChannelVideo[], order: string): ChannelVideo[] {
  const metric = (v: ChannelVideo): number => {
    if (order === VideoSortViews) return v.views;
    if (order === VideoSortComments) return v.comments;
    if (order === VideoSortDanmaku) return v.danmaku;
    return 0;
  };
  return all.slice().sort((a, b) => {
    if (order !== VideoSortNewest) {
      const d = metric(b) - metric(a);
      if (d !== 0) return d;
    }
    if (a.created !== b.created) return b.created - a.created;
    return a.video.id < b.video.id ? -1 : a.video.id > b.video.id ? 1 : 0;
  });
}

async function allVideos(page: number, sort: string): Promise<Page> {
  sort = normalizeVideoSort(sort);
  const chans = await channels();
  const ids: string[] = [];
  for (const ch of chans) if (ch.id && ch.id !== "0" && /^\d+$/.test(ch.id)) ids.push(ch.id);
  if (!ids.length) throw new Error("acfun: no channels");
  if (page < 1) page = 1;
  if (page > 100) throw new Error("acfun: page too deep");
  const jobs: Array<{ id: string; p: number }> = [];
  for (let p = 1; p <= page; p++) for (const id of ids) jobs.push({ id, p });
  const results: Array<{ items: ChannelVideo[]; hasMore: boolean } | null> = new Array(jobs.length).fill(null);
  let failed = 0;
  let next = 0;
  const worker = async () => {
    while (next < jobs.length) {
      const idx = next++;
      const job = jobs[idx];
      try {
        results[idx] = await channelFeedItems(job.id, job.p, sort);
      } catch (_) {
        failed++;
        results[idx] = null;
      }
    }
  };
  const workers: Array<Promise<void>> = [];
  for (let w = 0; w < Math.min(6, jobs.length); w++) workers.push(worker());
  await Promise.all(workers);
  if (failed === jobs.length) throw new Error("acfun: all videos failed");
  const seen: Record<string, boolean> = {};
  let all: ChannelVideo[] = [];
  for (const r of results) {
    if (!r) continue;
    for (const it of r.items) {
      if (seen[it.video.id]) continue;
      seen[it.video.id] = true;
      all.push(it);
    }
  }
  all = sortChannelVideos(all, sort);
  const start = Math.min((page - 1) * 30, all.length);
  const end = Math.min(start + 30, all.length);
  return { items: all.slice(start, end).map((it) => it.video), hasMore: end < all.length, page };
}

export async function channelVideos(channelID: string, subChannelID: string, page: number, sort: string): Promise<Page> {
  sort = normalizeVideoSort(sort);
  let cid = String(channelID || "").trim();
  if (!/^\d+$/.test(cid)) cid = "0";
  let sub = String(subChannelID || "").trim();
  if (!/^\d+$/.test(sub)) sub = "0";
  if (page < 1) page = 1;
  if (cid === "0") return await allVideos(page, sort);
  // Sub-sections are channels of their own: the feed filters by passing the
  // sub-section id as channelId (a separate subChannelId is ignored).
  const feedChannel = sub !== "0" ? sub : cid;
  const r = await channelFeedItems(feedChannel, page, sort);
  return { items: r.items.map((it) => it.video), hasMore: r.hasMore, page };
}
