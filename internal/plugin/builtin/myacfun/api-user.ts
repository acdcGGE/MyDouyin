// api-user.ts — AcFun user space, article, dynamics and follow endpoints for
// the MyAcFun plugin (ported from internal/acfun/client.go).

import {
  apiBase, externalOrigin, flex, plainText, cleanCover, countOf, dateOfMillis, parseClock,
  formEncode, request, getJSON, postForm,
} from "./core";
import type { Video, Page } from "./api";

// ---------- types ----------

export interface Article {
  id: string;
  title: string;
  cover: string;
  author: string;
  authorID: string;
  avatar: string;
  time: string;
  channel: string;
  desc: string;
  views: string;
  comments: string;
  tags: string[];
  body: string;
  authorFollowing: boolean;
  authorFans: string;
  authorFollowCount: string;
  authorPosts: string;
  likeCount: number;
  stowCount: number;
  bananaCount: number;
  liked: boolean;
  favorited: boolean;
  bananaed: boolean;
  invalid?: boolean;
}

export interface UserBrief {
  id: string;
  name: string;
  avatar: string;
  bio: string;
  following: string;
  fans: string;
  videos: string;
}

export interface Profile {
  id: string;
  name: string;
  avatar: string;
  fans: string;
  following: string;
  bio: string;
  ipLocation: string;
}

export interface UserDynamic {
  kind: number; // 2 视频, 3 文章, 10 动态
  id: string;
  title: string;
  text: string;
  body: string;
  channel: string;
  cover: string;
  images: string[];
  time: string;
  duration: number; // seconds
  userID: string;
  userName: string;
  avatar: string;
}

export interface ArticlePage {
  items: Article[];
  hasMore: boolean;
  page: number;
}

export interface UserPage {
  items: UserBrief[];
  hasMore: boolean;
  page: number;
}

export interface DynamicPage {
  items: UserDynamic[];
  cursor: string;
}

export interface ArticleFeedPage {
  items: Article[];
  cursor: string;
}

// ---------- local helpers ----------

const VIDEO_ID_RE = /^[0-9]{1,20}$/;
const FETCH_STREAM_MARKER = "/*<!-- fetch-stream -->*/";
const MAX_BANANAS_PER_THROW = 5;

function firstNonEmpty(...values: any[]): string {
  for (const v of values) {
    if (v === null || v === undefined) continue;
    const s = String(v);
    if (s.trim() !== "") return s;
  }
  return "";
}

function unescapeHTML(s: string): string {
  return String(s || "")
    .replace(/&#x([0-9a-fA-F]+);/g, (_m, h) => String.fromCodePoint(parseInt(h, 16)))
    .replace(/&#(\d+);/g, (_m, d) => String.fromCodePoint(parseInt(d, 10)))
    .replace(/&amp;/g, "&")
    .replace(/&lt;/g, "<")
    .replace(/&gt;/g, ">")
    .replace(/&quot;/g, '"')
    .replace(/&#39;/g, "'")
    .replace(/&apos;/g, "'")
    .replace(/&nbsp;/g, " ");
}

function collapseSpaces(s: string): string {
  return String(s || "").split(/\s+/).filter(Boolean).join(" ");
}

function firstGroup(re: RegExp, s: string): string {
  const m = String(s || "").match(re);
  if (m && m.length > 1) return m[1].trim();
  return "";
}

function extractObjectAt(text: string, start: number): number {
  let depth = 0;
  let inString = false;
  let escaped = false;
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
      if (depth === 0) return j + 1;
    }
  }
  return -1;
}

// bigPipeJSON reads an ajaxpipe pagelet response, cutting the trailing
// fetch-stream marker before JSON.parse.
async function bigPipeJSON(path: string, params?: Array<[string, string]>): Promise<any> {
  let url = apiBase() + path;
  if (params && params.length) {
    url += (url.indexOf("?") >= 0 ? "&" : "?") + formEncode(params);
  }
  let raw = await request(url, "GET");
  const i = raw.indexOf(FETCH_STREAM_MARKER);
  if (i >= 0) raw = raw.slice(0, i);
  return JSON.parse(raw);
}

async function interactToken(): Promise<{ userID: string; token: string }> {
  const env = await postForm(
    "/rest/web/token/get",
    [["sid", "acfun.midground.api"]],
    externalOrigin("https://id.app.acfun.cn"),
  );
  if (env.result !== 0 || !String(env["acfun.midground.api_st"] || "").trim()) {
    throw new Error("acfun: " + (env.error_msg || "请先登录"));
  }
  return { userID: flex(env.userId), token: env["acfun.midground.api_st"] };
}

function parseWatchCount(s: string): string {
  const mark = "观看";
  const i = String(s || "").indexOf(mark);
  if (i < 0) return "";
  let rest = String(s).slice(i + mark.length).trim();
  let j = -1;
  for (let k = 0; k < rest.length; k++) {
    const ch = rest.charAt(k);
    if (ch === " " || ch === "•") {
      j = k;
      break;
    }
  }
  if (j > 0) rest = rest.slice(0, j);
  return rest.trim();
}

// ---------- search ----------

// searchArticles finds articles by keyword; page starts at 1.
export async function searchArticles(keyword: string, page: number): Promise<ArticlePage> {
  keyword = String(keyword || "").trim();
  if (keyword === "") throw new Error("acfun: empty keyword");
  if (page < 1) page = 1;
  const q: Array<[string, string]> = [
    ["keyword", keyword],
    ["pageNum", String(page)],
    ["pageSize", "20"],
    ["pCursor", String(page)],
  ];
  const env = await getJSON("/rest/pc-direct/search/article", q);
  if (env.result !== 0) {
    const msg = firstNonEmpty(env.error_msg, env.msg, "加载文章搜索结果失败");
    throw new Error("acfun: " + msg);
  }
  const items: Article[] = [];
  for (const it of env.articleList || []) {
    items.push({
      id: flex(it.contentId),
      title: plainText(it.title),
      cover: "",
      author: plainText(it.userName),
      authorID: flex(it.userId),
      avatar: String(it.userImg || ""),
      time: dateOfMillis(it.ctime),
      channel: String(it.channelName || ""),
      desc: "",
      views: String(it.viewCountInfo || ""),
      comments: String(it.commentCountInfo || ""),
      tags: [],
      body: "",
      authorFollowing: false,
      authorFans: "",
      authorFollowCount: "",
      authorPosts: "",
      likeCount: 0,
      stowCount: 0,
      bananaCount: 0,
      liked: false,
      favorited: false,
      bananaed: false,
    });
  }
  const hasMore = page * 20 < (Number(env.totalNum) || 0);
  return { items, hasMore, page };
}

// searchUsers lists the UP主 matching keyword, twenty per page.
export async function searchUsers(keyword: string, page: number): Promise<UserPage> {
  keyword = String(keyword || "").trim();
  if (keyword === "") throw new Error("acfun: empty keyword");
  if (page < 1) page = 1;
  const pageSize = 20;
  const q: Array<[string, string]> = [
    ["keyword", keyword],
    ["pageNum", String(page)],
    ["pageSize", String(pageSize)],
  ];
  const env = await getJSON("/rest/pc-direct/search/user", q);
  if (env.result !== 0) {
    throw new Error(
      "acfun: user search: " +
        (String(env.error_msg || "").trim() || "request refused") +
        " (result " + env.result + ")",
    );
  }
  const items: UserBrief[] = [];
  for (const u of env.userList || []) {
    const id = flex(u.userId);
    const name = plainText(u.userName);
    if (!VIDEO_ID_RE.test(id) || name === "") continue;
    items.push({
      id,
      name,
      avatar: cleanCover(u.userImg),
      bio: plainText(u.signature),
      following: "",
      fans: firstNonEmpty(u.fansCountStr, flex(u.fansCount)),
      videos: firstNonEmpty(u.pubDougaCount, u.contentCountStr),
    });
  }
  const hasMore = page * pageSize < (Number(env.totalNum) || 0);
  return { items, hasMore, page };
}

// ---------- user space ----------

function parseUserVideos(html: string): Video[] {
  const out: Video[] = [];
  const seen: Record<string, boolean> = {};
  const re = /<a href="\/v\/ac(\d+)"[^>]*class="ac-space-video[^"]*"[^>]*>([\s\S]*?)<\/a>/g;
  let m: RegExpExecArray | null;
  while ((m = re.exec(html)) !== null) {
    const id = m[1];
    const block = m[2];
    if (seen[id]) continue;
    let title = "";
    let cover = "";
    let views = "";
    const t = block.match(/<p class="title[^"]*" title="([^"]*)"/);
    if (t) title = plainText(unescapeHTML(t[1]));
    const c = block.match(/<img[^>]+src="([^"]+)"/);
    if (c) cover = cleanCover(unescapeHTML(c[1]));
    const s = block.match(/<p class="play-info">([^<]*)<\/p>/);
    if (s) views = parseWatchCount(s[1]);
    let date = "";
    const d = block.match(/<p class="date">([^<]*)<\/p>/);
    if (d) date = d[1].trim().replace(/\//g, "-");
    if (!VIDEO_ID_RE.test(id) || title === "" || cover === "") continue;
    seen[id] = true;
    out.push({ id, title, cover, author: "", authorID: "", date, duration: 0, views });
  }
  return out;
}

// userVideos lists a user's videos, newest first; page starts at 1.
export async function userVideos(userID: string, page: number): Promise<Page> {
  userID = String(userID || "").trim();
  if (!VIDEO_ID_RE.test(userID)) throw new Error("acfun: invalid user id");
  if (page < 1) page = 1;
  const q: Array<[string, string]> = [
    ["quickViewId", "ac-space-video-list"],
    ["reqID", "1"],
    ["ajaxpipe", "1"],
    ["type", "video"],
    ["order", "newest"],
    ["page", String(page)],
    ["pageSize", "20"],
  ];
  const env = await bigPipeJSON("/u/" + userID, q);
  const items = parseUserVideos(String(env.html || ""));
  return { items, hasMore: items.length >= 20, page };
}

// userInfo reads a user's space header: nickname, avatar, counts and bio.
export async function userInfo(userID: string): Promise<Profile> {
  userID = String(userID || "").trim();
  if (!VIDEO_ID_RE.test(userID)) throw new Error("acfun: invalid user id");
  const env = await getJSON("/rest/pc-direct/user/userInfo", [["userId", userID]]);
  if (env.result !== 0) throw new Error("acfun: user info failed");
  const p = env.profile || {};
  return {
    id: flex(p.userId),
    name: plainText(p.name),
    avatar: cleanCover(p.headUrl),
    fans: flex(p.followed),
    following: flex(p.following),
    bio: flex(p.signature),
    ipLocation: flex(p.ipLocation),
  };
}

// userDynamics lists a UP's 动态, one page at a time; cursor is "" for the
// first page and the previous reply's cursor after that.
export async function userDynamics(userID: string, cursor: string): Promise<DynamicPage> {
  userID = String(userID || "").trim();
  if (!VIDEO_ID_RE.test(userID)) throw new Error("acfun: invalid user id");
  const env = await getJSON("/u/" + userID + "/dynamics", [["pcursor", cursor || ""]]);
  if (env.result !== 0) throw new Error("acfun: dynamics failed");
  const out: UserDynamic[] = [];
  for (const it of env.feedList || []) {
    const kind = Number(it.resourceType) || 0;
    const d: UserDynamic = {
      kind,
      id: "",
      title: "",
      text: "",
      body: "",
      channel: "",
      cover: "",
      images: [],
      time: flex(it.time),
      duration: 0,
      userID: "",
      userName: "",
      avatar: "",
    };
    if (kind === 2) {
      d.id = firstGroup(/[?&]ac=([0-9]+)/, String(it.shareUrl || ""));
      d.title = plainText(it.caption);
      d.cover = cleanCover(it.coverUrl);
      d.duration = parseClock(it.playDuration);
      if (!VIDEO_ID_RE.test(d.id) || d.title === "") continue;
    } else if (kind === 3) {
      d.id = firstGroup(/\/a\/ac([0-9]+)/, String(it.shareUrl || ""));
      if (d.id === "") {
        // Article shares come as /v/?ac=<id> like videos do.
        d.id = firstGroup(/[?&]ac=([0-9]+)/, String(it.shareUrl || ""));
      }
      d.title = plainText(it.articleTitle);
      d.text = plainText(it.description);
      d.body = String(it.articleBody || "");
      d.channel = plainText(it.channel && it.channel.name);
      d.cover = cleanCover(it.coverUrl);
      if (d.title === "") continue;
    } else if (kind === 10) {
      // text keeps the UBB ([img], [at], [emot]) the feed renders inline;
      // replaceUbbText is its flattened form.
      const moment = it.moment || {};
      d.text = plainText(firstNonEmpty(moment.text, moment.replaceUbbText));
      for (const img of moment.imgs || []) {
        const src = cleanCover(firstNonEmpty(img && img.originUrl, img && img.url));
        if (src !== "") d.images.push(src);
      }
      if (d.images.length > 4) d.images = d.images.slice(0, 4);
      d.cover = cleanCover(it.coverUrl);
      if (d.text === "" && d.images.length === 0) continue;
    } else {
      // 番剧 and other resource kinds have no surface in this app.
      continue;
    }
    out.push(d);
  }
  return { items: out, cursor: flex(env.pcursor) };
}

// userFollows lists who userID follows (kind "following") or its 粉丝
// ("followed"), ten per page, as the space page renders them.
export async function userFollows(userID: string, kind: string, page: number): Promise<UserBrief[]> {
  userID = String(userID || "").trim();
  if (!VIDEO_ID_RE.test(userID)) throw new Error("acfun: invalid user id");
  let kn = String(kind || "").trim();
  let quick = "ac-space-following-user-list";
  if (kn === "followed") {
    quick = "ac-space-followed-user-list";
  } else {
    kn = "following";
  }
  if (page < 1) page = 1;
  const q: Array<[string, string]> = [
    ["quickViewId", quick],
    ["ajaxpipe", "1"],
    ["reqID", "1"],
    ["type", kn],
    ["page", String(page)],
    ["pageSize", "10"],
  ];
  const env = await bigPipeJSON("/u/" + userID, q);
  const html = String(env.html || "");
  const out: UserBrief[] = [];
  // "#following" vs "#followed": the widget HTML has one <li> per user.
  const blockRe = /<li>([\s\S]*?)<\/li>/g;
  let m: RegExpExecArray | null;
  while ((m = blockRe.exec(html)) !== null) {
    const block = m[1];
    const am = block.match(/<a href="\/u\/([0-9]+)"[^>]*class="name">\s*<img src="([^"]+)"/);
    if (!am) continue;
    const nameMatch = block.match(/<a href="\/u\/[0-9]+"[^>]*class="name">([^<]+)<\/a>/);
    const nameRaw = nameMatch ? nameMatch[1] : "";
    const descMatch = block.match(/<p class="desc">([\s\S]*?)<\/p>/);
    const descRaw = descMatch ? descMatch[1] : "";
    const b: UserBrief = {
      id: am[1],
      avatar: cleanCover(unescapeHTML(am[2])),
      name: plainText(unescapeHTML(nameRaw)),
      bio: collapseSpaces(plainText(unescapeHTML(descRaw))),
      following: "",
      fans: "",
      videos: "",
    };
    const countRe = /(关注|粉丝|投稿)<span class="nums">([^<]*)<\/span>/g;
    let cm: RegExpExecArray | null;
    while ((cm = countRe.exec(block)) !== null) {
      switch (cm[1]) {
        case "关注":
          b.following = cm[2].trim();
          break;
        case "粉丝":
          b.fans = cm[2].trim();
          break;
        case "投稿":
          b.videos = cm[2].trim();
          break;
      }
    }
    if (!VIDEO_ID_RE.test(b.id) || b.name === "") continue;
    out.push(b);
  }
  return out;
}

// ---------- articles ----------

function emptyArticle(): Article {
  return {
    id: "",
    title: "",
    cover: "",
    author: "",
    authorID: "",
    avatar: "",
    time: "",
    channel: "",
    desc: "",
    views: "",
    comments: "",
    tags: [],
    body: "",
    authorFollowing: false,
    authorFans: "",
    authorFollowCount: "",
    authorPosts: "",
    likeCount: 0,
    stowCount: 0,
    bananaCount: 0,
    liked: false,
    favorited: false,
    bananaed: false,
  };
}

// articleFeed lists the 文章 channel's newest entries, twenty at a time;
// cursor is "" for the first page and the previous reply's cursor after that.
export async function articleFeed(cursor: string): Promise<ArticleFeedPage> {
  if (String(cursor || "").trim() === "") cursor = "first_page";
  const env = await postForm("/rest/pc-direct/article/feed", [
    ["cursor", cursor],
    ["limit", "20"],
    ["sortType", "lastCommentTime"],
  ]);
  if (env.result !== 0) throw new Error("acfun: article feed failed");
  const out: Article[] = [];
  for (const it of env.data || []) {
    const a = emptyArticle();
    const aid = it.articleId;
    a.id = String(typeof aid === "number" ? aid : Number(aid) || 0);
    a.title = plainText(it.title);
    a.cover = cleanCover(it.coverImgInfo && it.coverImgInfo.thumbnailImageCdnUrl);
    a.author = plainText(it.userName);
    const uid = it.userId;
    a.authorID = String(typeof uid === "number" ? uid : Number(uid) || 0);
    a.channel = plainText(it.realmName);
    a.desc = plainText(it.description);
    a.views = flex(it.formatViewCount);
    a.comments = flex(it.formatCommentCount);
    if (Number(it.createTime) > 0) a.time = dateOfMillis(Number(it.createTime));
    if (!VIDEO_ID_RE.test(a.id) || a.title === "") continue;
    out.push(a);
  }
  return { items: out, cursor: flex(env.cursor) };
}

function articleFromJSON(env: any, articleID: string): Article {
  const user = env.user || {};
  const a = emptyArticle();
  a.id = firstNonEmpty(env.articleId, articleID);
  a.title = plainText(env.title);
  a.cover = cleanCover(env.coverUrl);
  a.author = plainText(user.name);
  a.authorID = String(user.id || "");
  a.avatar = cleanCover(firstNonEmpty(user.headUrl, user.avatarImage));
  a.time = flex(env.createTime);
  a.channel = plainText(firstNonEmpty(env.channel && env.channel.name, env.realm && env.realm.realmName));
  a.desc = plainText(env.description);
  a.views = flex(env.formatViewCount);
  a.comments = flex(env.formatCommentCount);
  a.authorFollowing = !!user.isFollowing;
  a.authorFans = flex(user.fanCountValue);
  a.authorFollowCount = flex(user.followingCountValue);
  a.authorPosts = flex(user.contributeCountValue);
  a.likeCount = countOf(env.likeCount);
  a.stowCount = countOf(env.stowCount);
  a.bananaCount = countOf(env.bananaCount);
  a.liked = !!env.isLike;
  a.favorited = !!env.isFavorite;
  a.bananaed = !!env.isThrowBanana;
  for (const t of env.tagList || []) {
    const n = plainText(t && t.name);
    if (n !== "") a.tags.push(n);
  }
  const parts: string[] = [];
  for (const p of env.parts || []) {
    const s = String((p && p.content) || "").trim();
    if (s !== "") parts.push(s);
  }
  a.body = parts.join("\n");
  return a;
}

function articleChannelName(ch: any): string {
  if (ch === null || ch === undefined) return "";
  if (Array.isArray(ch)) {
    if (!ch.length) return "";
    return firstNonEmpty(ch[0] && ch[0].name, ch[0] && ch[0].parentName);
  }
  if (typeof ch === "object") {
    return firstNonEmpty(ch.name, ch.parentName);
  }
  return "";
}

// authorIDFromHref extracts the numeric uid from the various href shapes
// AcFun returns: "/u/123", a full URL ending in /u/123, or a bare "123".
function authorIDFromHref(href: string): string {
  href = String(href || "").trim();
  const i = href.lastIndexOf("/u/");
  if (i >= 0) href = href.slice(i + 3);
  href = href.replace(/^\/+|\/+$/g, "");
  const q = href.search(/[?#]/);
  if (q >= 0) href = href.slice(0, q);
  return href;
}

// article reads one 文章's title, author, tags and HTML body.
export async function article(articleID: string): Promise<Article> {
  articleID = String(articleID || "").trim();
  if (!VIDEO_ID_RE.test(articleID)) throw new Error("acfun: invalid article id");
  try {
    const env = await getJSON("/rest/pc-direct/article/info", [["articleId", articleID]]);
    if (env && env.result === 0) return articleFromJSON(env, articleID);
  } catch (_) {
    // Fall through to the SSR fallback below.
  }
  // Fallback: scrape the SSR /a/ac{id} page. AcFun's article/info JSON
  // endpoint has been flaky since the 快手 migration.
  return await articleFromSSR(articleID);
}

// articleFromSSR scrapes /a/ac{id} and extracts the embedded
// articleInfo = {...} JSON block when the JSON API is down.
async function articleFromSSR(articleID: string): Promise<Article> {
  let html: string;
  try {
    html = await request(apiBase() + "/a/ac" + articleID, "GET");
  } catch (e: any) {
    throw new Error("acfun: article " + articleID + ": " + (e && e.message ? e.message : String(e)));
  }
  const prefix = "articleInfo = ";
  let start = html.indexOf(prefix);
  if (start < 0) throw new Error("acfun: no article data on page");
  start += prefix.length;
  const end = extractObjectAt(html, start);
  if (end < 0) throw new Error("acfun: truncated article data");
  let info: any;
  try {
    info = JSON.parse(html.slice(start, end));
  } catch (e: any) {
    throw e;
  }
  const user = info.user || {};
  const a = emptyArticle();
  const aid = info.articleId;
  a.id = String(typeof aid === "number" ? aid : Number(aid) || 0);
  a.title = plainText(info.title);
  a.cover = cleanCover(info.coverUrl);
  a.author = plainText(user.name);
  a.authorID = authorIDFromHref(user.href);
  a.avatar = cleanCover(firstNonEmpty(user.headUrl, user.avatarImage));
  a.time = flex(info.createTime);
  a.channel = plainText(articleChannelName(info.channel));
  a.desc = plainText(info.description);
  a.views = flex(info.formatViewCount);
  a.comments = flex(info.formatCommentCount);
  a.likeCount = Number(info.likeCount) || 0;
  a.stowCount = Number(info.stowCount) || 0;
  a.bananaCount = Number(info.bananaCount) || 0;
  const parts: string[] = [];
  for (const p of info.parts || []) {
    const s = String((p && p.content) || "").trim();
    if (s !== "") parts.push(s);
  }
  a.body = parts.join("\n");
  return a;
}

// userArticles lists the articles a UP published, newest first, as the article
// page's 最新投稿 rail shows them.
export async function userArticles(userID: string): Promise<Article[]> {
  userID = String(userID || "").trim();
  if (!VIDEO_ID_RE.test(userID)) throw new Error("acfun: invalid user id");
  const q: Array<[string, string]> = [
    ["quickViewId", "ac-space-article-list"],
    ["reqID", "1"],
    ["ajaxpipe", "1"],
    ["type", "article"],
    ["order", "newest"],
    ["page", "1"],
    ["pageSize", "12"],
  ];
  const env = await bigPipeJSON("/u/" + userID, q);
  const html = String(env.html || "");
  const out: Article[] = [];
  const articleRe = /<article class="ac-space-article[^"]*"[^>]*>([\s\S]*?)<\/article>/g;
  let m: RegExpExecArray | null;
  while ((m = articleRe.exec(html)) !== null) {
    const block = m[1];
    const lm = block.match(/<a class="title line" href="\/a\/ac(\d+)"[^>]*title="([^"]*)"/);
    if (!lm) continue;
    const a = emptyArticle();
    a.id = lm[1];
    a.title = plainText(unescapeHTML(lm[2]));
    a.author = userID;
    const im = block.match(/发布于\s*([^<]*?)\s*\/\s*([0-9]*)\s*条评论\s*\/\s*([0-9]*)\s*人围观/);
    if (im) {
      a.time = im[1].trim().replace(/\//g, "-");
      a.comments = im[2].trim();
      a.views = im[3].trim();
    }
    if (!VIDEO_ID_RE.test(a.id) || a.title === "") continue;
    out.push(a);
  }
  return out;
}

// setArticleLike likes or unlikes an article.
export async function setArticleLike(articleID: string, like: boolean): Promise<void> {
  articleID = String(articleID || "").trim();
  if (!VIDEO_ID_RE.test(articleID)) throw new Error("acfun: invalid article id");
  const tok = await interactToken();
  const action = like ? "add" : "delete";
  const env = await postForm(
    "/rest/zt/interact/" + action,
    [
      ["objectId", articleID],
      ["objectType", "3"],
      ["userId", tok.userID],
      ["acfun.midground.api_st", tok.token],
      ["kpn", "ACFUN_APP"],
      ["kpf", "PC_WEB"],
      ["subBiz", "mainApp"],
      ["interactType", "1"],
    ],
    externalOrigin("https://kuaishouzt.com"),
  );
  if (env.result !== 1) {
    throw new Error("acfun: " + (env.error_msg || "点赞失败"));
  }
}

// setArticleFavorite adds an article to, or removes it from, the favorites.
export async function setArticleFavorite(articleID: string, favorite: boolean): Promise<void> {
  articleID = String(articleID || "").trim();
  if (!VIDEO_ID_RE.test(articleID)) throw new Error("acfun: invalid article id");
  const path = favorite ? "/rest/pc-direct/favorite" : "/rest/pc-direct/unFavorite";
  const form: Array<[string, string]> = favorite
    ? [["resourceId", articleID], ["resourceType", "3"]]
    : [["resourceIds", articleID], ["resourceType", "3"]];
  const env = await postForm(path, form);
  if (env.result !== 0) {
    throw new Error("acfun: " + (env.error_msg || "收藏失败"));
  }
}

// throwArticleBanana feeds count bananas to an article.
export async function throwArticleBanana(articleID: string, count: number): Promise<number> {
  articleID = String(articleID || "").trim();
  if (!VIDEO_ID_RE.test(articleID)) throw new Error("acfun: invalid article id");
  if (count <= 0) count = 1;
  if (count > MAX_BANANAS_PER_THROW) count = MAX_BANANAS_PER_THROW;
  const env = await postForm("/rest/pc-direct/banana/throwBanana", [
    ["resourceId", articleID],
    ["count", String(count)],
    ["resourceType", "3"],
  ]);
  if (env.result !== 0) {
    throw new Error("acfun: " + (env.error_msg || "投蕉失败"));
  }
  let n = Number(env.extData && env.extData.bananaRealCount) || 0;
  if (n <= 0) n = count;
  return n;
}

// follow follows or unfollows a user; AcFun's action is 1 for follow, 2 for
// unfollow. It needs the signed-in session cookies.
export async function follow(userID: string, follow: boolean): Promise<void> {
  userID = String(userID || "").trim();
  if (!VIDEO_ID_RE.test(userID)) throw new Error("acfun: invalid user id");
  const action = follow ? "1" : "2";
  const env = await postForm("/rest/pc-direct/relation/follow", [
    ["toUserId", userID],
    ["action", action],
  ]);
  if (env.result !== 0) {
    throw new Error("acfun: " + (env.error_msg || "关注失败"));
  }
}
