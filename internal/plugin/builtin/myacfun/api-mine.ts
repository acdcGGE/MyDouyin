// api-mine.ts — signed-in "我的" AcFun endpoints: 观看历史, 签到, 收藏夹,
// 追剧, 未读消息, 消息中心 and 关注动态. Ported from internal/acfun/client.go.
// Feature modules: api.ts, api-user.ts, api-live.ts, api-theater.ts.

import {
  ACFUN, apiBase, flex, plainText, cleanCover, countOf, parseClock, getJSON, postForm,
  getText, resultError,
} from "./core";
import type { Video } from "./api";

// ---------- shared helpers / types ----------

const VIDEO_ID_RE = /^[0-9]{1,20}$/;
const AC_SHARE_ID_RE = /[?&]ac=([0-9]+)/;
const AC_ARTICLE_ID_RE = /\/a\/ac([0-9]+)/;
const FETCH_STREAM_MARKER = "/*<!-- fetch-stream -->*/";

const HTML_ENTITIES: Record<string, string> = {
  amp: "&",
  lt: "<",
  gt: ">",
  quot: '"',
  apos: "'",
  nbsp: " ",
};

// unescapeHTML decodes the HTML entities Go's html.UnescapeString handles,
// in a single pass so "&amp;lt;" does not become "<".
function unescapeHTML(s: string): string {
  return String(s || "").replace(/&(#x?[0-9a-fA-F]+|[a-zA-Z][a-zA-Z0-9]+);/g, (all, body: string) => {
    if (body.charAt(0) === "#") {
      const hex = body.charAt(1) === "x" || body.charAt(1) === "X";
      const code = parseInt(body.slice(hex ? 2 : 1), hex ? 16 : 10);
      if (!isFinite(code) || code <= 0 || code > 0x10ffff) return all;
      try {
        return String.fromCodePoint(code);
      } catch (_) {
        return all;
      }
    }
    const v = HTML_ENTITIES[body.toLowerCase()];
    return v !== undefined ? v : all;
  });
}

function firstGroup(re: RegExp, s: string): string {
  const m = re.exec(String(s || ""));
  return m && m[1] !== undefined ? m[1] : "";
}

// allGroups collects every global-regex match's capture groups.
function allGroups(re: RegExp, s: string): string[][] {
  const out: string[][] = [];
  const str = String(s || "");
  re.lastIndex = 0;
  let m: RegExpExecArray | null;
  while ((m = re.exec(str)) !== null) {
    const g: string[] = [];
    for (let i = 1; i < m.length; i++) g.push(m[i] === undefined ? "" : m[i]);
    out.push(g);
    if (m[0] === "") re.lastIndex++;
  }
  re.lastIndex = 0;
  return out;
}

function trimBookQuotes(s: string): string {
  return String(s || "").replace(/^[《》]+/, "").replace(/[《》]+$/, "");
}

function boolFlag(v: any): boolean | undefined {
  if (v === undefined || v === null) return undefined;
  if (typeof v === "boolean") return v;
  if (typeof v === "number") return v !== 0;
  const s = String(v).trim().toLowerCase();
  if (s === "") return undefined;
  if (s === "true" || s === "1") return true;
  if (s === "false" || s === "0") return false;
  return Boolean(v);
}

// signedInError turns a result != 0 reply on a signed-in endpoint into an
// error, using AcFun's own message when given and otherwise making it clear
// the session needs a login.
function signedInError(what: string, env: any): Error {
  const e = env || {};
  const msg = flex(e.error_msg) || flex(e.msg);
  if (msg) return resultError(what, e.result, msg);
  return new Error("acfun: " + what + ": 请先登录 (result " + e.result + ")");
}

// ---------- 观看历史 ----------

export interface HistoryItem {
  kind: number; // 1 剧场, 2 视频, 3 文章
  id: string; // resourceId: video/article id, or 剧场 bangumi id
  videoID: string; // episode/video the history points at
  title: string;
  episode: string; // e.g. "01" for a 剧场 episode
  cover: string;
  played: number; // seconds watched
  browsed: number; // browse time, Unix milliseconds
}

export interface HistoryPage {
  items: HistoryItem[];
  hasMore: boolean;
}

export async function history(page: number): Promise<HistoryPage> {
  const p = Math.max(1, Math.floor(page) || 1);
  const pageSize = 30;
  const env = await postForm("/rest/pc-direct/browse/history/list", [
    ["pageNo", String(p)],
    ["pageSize", String(pageSize)],
    ["resourceTypes", ""],
  ]);
  if (env.result !== 0) {
    const msg = flex(env.error_msg);
    if (msg) throw new Error("acfun: " + msg);
    throw new Error("acfun: 加载观看历史失败 (请先登录, result " + env.result + ")");
  }
  const items: HistoryItem[] = [];
  for (const h of env.histories || []) {
    if (h.disable) continue;
    const id = flex(h.resourceId);
    if (id === "" || id === "0") continue;
    items.push({
      kind: Number(h.resourceType) || 0,
      id,
      videoID: flex(h.videoId),
      title: unescapeHTML(flex(h.title)),
      episode: unescapeHTML(flex(h.bangumiItemTitle)),
      cover: cleanCover(flex(h.cover)),
      played: Number(h.playedSeconds) || 0,
      browsed: countOf(h.browseTime),
    });
  }
  const hasMore = p * pageSize < countOf(env.totalCount);
  return { items, hasMore };
}

// ---------- 签到 ----------

export async function signIn(): Promise<void> {
  const env = await postForm("/rest/pc-direct/user/signIn", []);
  if (env.result !== 0) {
    const msg = flex(env.error_msg) || flex(env.msg) || "签到失败 (请先登录)";
    throw new Error("acfun: " + msg);
  }
}

// ---------- 收藏夹 ----------

export interface FavoriteFolder {
  id: string;
  name: string;
  count: number;
  private?: boolean;
}

// 收藏的视频 entry. Invalid marks a video AcFun no longer serves.
export interface FavoriteVideo extends Video {
  invalid: boolean;
}

export interface FavoriteArticle {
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
  invalid: boolean;
}

// favoriteFolders lists the account's 收藏夹 (folderId, name, count, private).
export async function favoriteFolders(): Promise<FavoriteFolder[]> {
  const env = await postForm("/rest/pc-direct/favorite/folder/list", []);
  if (env.result !== 0) throw signedInError("favorite folders", env);
  const out: FavoriteFolder[] = [];
  for (const f of env.dataList || []) {
    const id = flex(f && f.folderId);
    if (id === "") continue;
    const rawCount =
      f.count !== undefined && f.count !== null
        ? f.count
        : f.resourceCount !== undefined && f.resourceCount !== null
          ? f.resourceCount
          : f.total !== undefined && f.total !== null
            ? f.total
            : 0;
    const privRaw =
      f.private !== undefined
        ? f.private
        : f.isPrivate !== undefined
          ? f.isPrivate
          : f.privacy;
    const priv = boolFlag(privRaw);
    const folder: FavoriteFolder = {
      id,
      name: unescapeHTML(flex(f.name)),
      count: countOf(rawCount),
    };
    if (priv !== undefined) folder.private = priv;
    out.push(folder);
  }
  return out;
}

// favoriteFolderVideos lists the videos inside one 收藏夹; page starts at 1.
export async function favoriteFolderVideos(folderID: string, page = 1): Promise<FavoriteVideo[]> {
  const p = Math.max(1, Math.floor(page) || 1);
  const env = await postForm("/rest/pc-direct/favorite/resource/dougaList", [
    ["folderId", flex(folderID)],
    ["page", String(p)],
    ["perpage", "50"],
  ]);
  if (env.result !== 0) throw signedInError("favorite videos", env);
  const out: FavoriteVideo[] = [];
  for (const it of env.favoriteList || []) {
    const id = flex(it.contentId);
    if (!VIDEO_ID_RE.test(id)) continue;
    out.push({
      id,
      title: unescapeHTML(flex(it.contentTitle)),
      cover: cleanCover(flex(it.contentImg)),
      author: unescapeHTML(flex(it.userName)),
      authorID: "",
      date: "",
      duration: Math.round(countOf(it.duration) / 1000),
      views: flex(it.views),
      // AcFun keeps deleted videos in the folder with status 1.
      invalid: (Number(it.status) || 0) !== 0 || flex(it.contentTitle) === "",
    });
  }
  return out;
}

// favoriteFolderArticles lists the articles inside one 收藏夹; page starts at 1.
export async function favoriteFolderArticles(folderID: string, page = 1): Promise<FavoriteArticle[]> {
  const p = Math.max(1, Math.floor(page) || 1);
  const env = await postForm("/rest/pc-direct/favorite/articleList", [
    ["folderId", flex(folderID)],
    ["page", String(p)],
    ["perpage", "50"],
  ]);
  if (env.result !== 0) throw signedInError("favorite articles", env);
  const out: FavoriteArticle[] = [];
  for (const it of env.favoriteList || []) {
    const id = flex(it.contentId);
    if (!VIDEO_ID_RE.test(id)) continue;
    out.push({
      id,
      title: unescapeHTML(flex(it.contentTitle)),
      cover: cleanCover(flex(it.contentImg)),
      author: unescapeHTML(flex(it.userName)),
      authorID: flex(it.userId),
      avatar: "",
      time: "",
      channel: flex(it.channelInfo && it.channelInfo.channelName),
      desc: "",
      views: flex(it.views),
      comments: flex(it.comments),
      tags: [],
      body: "",
      // status 1 marks a deleted article, as with the videos.
      invalid: (Number(it.status) || 0) !== 0 || flex(it.contentTitle) === "",
    });
  }
  return out;
}

// favorites lists the videos in the account's first 收藏夹.
export async function favorites(): Promise<FavoriteVideo[]> {
  const folders = await favoriteFolders();
  if (!folders.length) return [];
  return await favoriteFolderVideos(folders[0].id, 1);
}

// favoriteArticles lists the articles in the account's first 收藏夹.
export async function favoriteArticles(): Promise<FavoriteArticle[]> {
  const folders = await favoriteFolders();
  if (!folders.length) return [];
  return await favoriteFolderArticles(folders[0].id, 1);
}

// ---------- 追剧 ----------

export interface Theater {
  id: string;
  title: string;
  cover: string;
  status: string;
  followers: string;
}

// followedShows lists the series the account follows (追剧), newest first.
export async function followedShows(): Promise<Theater[]> {
  const env = await postForm("/rest/pc-direct/favorite/bangumiList", [
    ["page", "1"],
    ["perpage", "50"],
  ]);
  if (env.result !== 0) throw signedInError("favorite bangumi", env);
  const out: Theater[] = [];
  for (const it of env.favoriteList || []) {
    const id = flex(it.bangumiId);
    const title = unescapeHTML(flex(it.bangumiTitle));
    if (!VIDEO_ID_RE.test(id) || flex(it.bangumiTitle) === "") continue;
    out.push({
      id,
      title,
      cover: cleanCover(flex(it.coverImage)),
      status: flex(it.lastUpdateItemName),
      followers: flex(it.stows),
    });
  }
  return out;
}

// setTheaterShow follows (追剧) or unfollows a 剧场 series. AcFun stores it as
// favorite resourceType 1, keyed by the bangumi id.
export async function setTheaterShow(bangumiID: string, on: boolean): Promise<void> {
  const id = flex(bangumiID);
  if (id === "") throw new Error("acfun: invalid bangumi id");
  const env = on
    ? await postForm("/rest/pc-direct/favorite", [
        ["resourceId", id],
        ["resourceType", "1"],
      ])
    : await postForm("/rest/pc-direct/unFavorite", [
        ["resourceIds", id],
        ["resourceType", "1"],
      ]);
  if (env.result !== 0) {
    const msg = flex(env.error_msg) || "追剧失败 (请先登录)";
    throw new Error("acfun: " + msg);
  }
}

// ---------- 未读 / 消息中心 ----------

export interface Notice {
  comments: number; // 评论
  contents: number; // 内容通知
  mentions: number; // @我的
  likes: number; // 评论点赞
  reacts: number; // 动态互动
  gifts: number; // 礼物
  system: number; // 系统通知
}

export type Notices = Notice;

// unread reads the account's unread message counts.
export async function unread(): Promise<Notice> {
  const env = await getJSON("/rest/pc-direct/clock/r");
  if (env.result !== 0) throw signedInError("unread", env);
  const n = env.unReadCount || {};
  return {
    comments: Number(n.new_comment) || 0,
    contents: Number(n.new_content_notify) || 0,
    mentions: Number(n.at_notify) || 0,
    likes: Number(n.new_comment_like) || 0,
    reacts: Number(n.new_reaction) || 0,
    gifts: Number(n.new_gift) || 0,
    system: Number(n.new_system_notify) || 0,
  };
}

export const MessageComments = 0; // 评论了我的投稿
export const MessageMentions = 1; // @我的
export const MessageLikes = 2; // 赞
export const MessageNotices = 3; // 站内公告

export interface Message {
  name: string;
  avatar: string;
  time: string;
  intro: string; // e.g. 评论了你的视频《…》
  text: string; // the comment, @ or notice body
  title: string; // the video or article title
  targetID: string; // ac id of that video or article
  targetKind: number; // 2 视频, 3 文章, 0 none
  commentID: number; // replyToCommentId, 0 when not replyable
}

const MSG_COMMENT_BLOCK_RE = /<ul class="comment-item">([\s\S]*?)<\/ul>/g;
const MSG_LIKE_BLOCK_RE = /<ul class="like-item">([\s\S]*?)<\/ul>/g;
const MSG_NOTICE_BLOCK_RE = /<div class="main-block-msg-item">([\s\S]*?)(?:<div class="main-block-msg-item">|$)/g;
const MSG_AVATAR_RE = /<img class="avatar" src="([^"]+)"/;
const MSG_NAME_RE = /<a class="name"[^>]*>([^<]*)<\/a>/;
const MSG_TIME_RE = /<span class="time">([^<]*)<\/span>/;
const MSG_INTRO_RE = /<div class="intro">([\s\S]*?)<\/div>/;
const MSG_INTRO_TITLE_RE = /<div class="intro">[\s\S]*?<a[^>]*>([\s\S]*?)<\/a>/;
const MSG_INNER_RE = /<div class="inner"[^>]*>([\s\S]*?)<\/div>/;
const MSG_REPLY_HREF_RE = /<a class="msg-reply" href="([^"]+)"/;
const MSG_LIKED_HREF_RE = /<a class="replied" href="([^"]+)"/;
const MSG_LIKE_INTRO_RE = /<a class="name"[^>]*>[^<]*<\/a>\s*<span>([^<]*)<\/span>/;
const MSG_TARGET_RE = /\/\/www\.acfun\.cn\/([va])\/ac(\d+)/;
const MSG_NCID_RE = /#ncid=(\d+)/;
const MSG_NOTICE_TIME_RE = /<div class="msg-item-time">([^<]*)<\/div>/;
const MSG_NOTICE_TEXT_RE = /<div>\s*([\s\S]*?)\s*<\/div>/g;

// messageTarget reads the video (2) or article (3) an href points at.
function messageTarget(href: string): { id: string; kind: number } {
  const m = MSG_TARGET_RE.exec(String(href || ""));
  if (!m) return { id: "", kind: 0 };
  return { id: m[2], kind: m[1] === "a" ? 3 : 2 };
}

// parseCommentMessages reads 评论 / @我的 blocks.
function parseCommentMessages(page: string): Message[] {
  const out: Message[] = [];
  for (const m of allGroups(MSG_COMMENT_BLOCK_RE, page)) {
    const block = m[0];
    const msg: Message = {
      name: unescapeHTML(firstGroup(MSG_NAME_RE, block)),
      avatar: unescapeHTML(firstGroup(MSG_AVATAR_RE, block)),
      time: firstGroup(MSG_TIME_RE, block),
      intro: plainText(unescapeHTML(firstGroup(MSG_INTRO_RE, block))),
      text: plainText(unescapeHTML(firstGroup(MSG_INNER_RE, block))),
      title: plainText(unescapeHTML(firstGroup(MSG_INTRO_TITLE_RE, block))),
      targetID: "",
      targetKind: 0,
      commentID: 0,
    };
    msg.title = trimBookQuotes(msg.title);
    const href = firstGroup(MSG_REPLY_HREF_RE, block);
    if (href !== "") {
      const target = messageTarget(href);
      msg.targetID = target.id;
      msg.targetKind = target.kind;
      msg.commentID = parseInt(firstGroup(MSG_NCID_RE, href), 10) || 0;
    }
    if (msg.name === "" && msg.text === "") continue;
    out.push(msg);
  }
  return out;
}

// parseLikeMessages reads the 赞 blocks; they carry no comment to reply to.
function parseLikeMessages(page: string): Message[] {
  const out: Message[] = [];
  for (const m of allGroups(MSG_LIKE_BLOCK_RE, page)) {
    const block = m[0];
    const msg: Message = {
      name: unescapeHTML(firstGroup(MSG_NAME_RE, block)),
      avatar: unescapeHTML(firstGroup(MSG_AVATAR_RE, block)),
      time: firstGroup(MSG_TIME_RE, block),
      intro: plainText(unescapeHTML(firstGroup(MSG_LIKE_INTRO_RE, block))),
      text: "",
      title: plainText(unescapeHTML(firstGroup(MSG_INNER_RE, block))),
      targetID: "",
      targetKind: 0,
      commentID: 0,
    };
    msg.title = trimBookQuotes(msg.title);
    const href = firstGroup(MSG_LIKED_HREF_RE, block);
    if (href !== "") {
      const target = messageTarget(href);
      msg.targetID = target.id;
      msg.targetKind = target.kind;
    }
    if (msg.name === "") continue;
    out.push(msg);
  }
  return out;
}

// parseNoticeMessages reads the 站内公告 blocks.
function parseNoticeMessages(page: string): Message[] {
  const out: Message[] = [];
  for (const m of allGroups(MSG_NOTICE_BLOCK_RE, page)) {
    const block = m[0];
    const parts = allGroups(MSG_NOTICE_TEXT_RE, block);
    const msg: Message = {
      name: "",
      avatar: "",
      time: firstGroup(MSG_NOTICE_TIME_RE, block),
      intro: "",
      text: "",
      title: "",
      targetID: "",
      targetKind: 0,
      commentID: 0,
    };
    if (parts.length > 0) msg.title = plainText(unescapeHTML(parts[0][0]));
    if (parts.length > 1) msg.text = plainText(unescapeHTML(parts[1][0]));
    if (msg.title === "" && msg.text === "") continue;
    out.push(msg);
  }
  return out;
}

function normalizeMessageKind(kind: number | string): number {
  if (typeof kind === "string") {
    const k = kind.trim().toLowerCase();
    if (k === "mentions" || k === "mention" || k === "at") return MessageMentions;
    if (k === "likes" || k === "like") return MessageLikes;
    if (k === "notices" || k === "notice" || k === "sysmsg") return MessageNotices;
    if (k === "comments" || k === "comment") return MessageComments;
    const n = parseInt(k, 10);
    return isNaN(n) ? MessageComments : n;
  }
  return Number(kind) || 0;
}

// messages reads one list of the message center. AcFun renders these lists
// server-side behind the ajaxpipe fragment API.
export async function messages(kind: number | string): Promise<Message[]> {
  const k = normalizeMessageKind(kind);
  const configured = apiBase().replace(/\/+$/, "");
  const origin = configured && configured !== ACFUN ? configured : "https://message.acfun.cn";
  let base = origin + "/";
  if (k === MessageMentions) base = origin + "/atmine";
  else if (k === MessageLikes) base = origin + "/like";
  else if (k === MessageNotices) base = origin + "/sysmsg";
  let raw = await getText(base + "?ajaxpipe=1&quickViewId=upCollageMain");
  const i = raw.indexOf(FETCH_STREAM_MARKER);
  if (i >= 0) raw = raw.slice(0, i);
  let env: any;
  try {
    env = JSON.parse(raw);
  } catch (_) {
    throw new Error("acfun: message list unreadable");
  }
  const html = String((env && env.html) || "");
  if (k === MessageLikes) return parseLikeMessages(html);
  if (k === MessageNotices) return parseNoticeMessages(html);
  return parseCommentMessages(html);
}

// ---------- 关注动态 ----------

export interface UserDynamic {
  kind: number; // 2 视频, 3 文章, 10 动态
  id: string;
  title: string;
  text: string;
  body: string; // an article's HTML body
  channel: string;
  cover: string;
  images: string[];
  time: string;
  duration: number; // seconds
  // The author's fields come from the 关注动态 feed, which mixes UPs.
  userID: string;
  userName: string;
  avatar: string;
}

export interface FollowFeedPage {
  items: UserDynamic[];
  cursor: string;
}

function mapFeedList(feedList: any[], includeUser: boolean): UserDynamic[] {
  const out: UserDynamic[] = [];
  for (const it of feedList || []) {
    const rt = Number(it.resourceType) || 0;
    const d: UserDynamic = {
      kind: rt,
      id: "",
      title: "",
      text: "",
      body: "",
      channel: "",
      cover: "",
      images: [],
      time: flex(it.time),
      duration: 0,
      userID: includeUser ? flex(it.userInfo && it.userInfo.href) : "",
      userName: includeUser ? plainText(flex(it.userInfo && it.userInfo.name)) : "",
      avatar: includeUser ? cleanCover(flex(it.userInfo && it.userInfo.headUrl)) : "",
    };
    switch (rt) {
      case 2:
        d.id = firstGroup(AC_SHARE_ID_RE, flex(it.shareUrl));
        d.title = plainText(flex(it.caption));
        d.cover = cleanCover(flex(it.coverUrl));
        d.duration = parseClock(flex(it.playDuration));
        if (!VIDEO_ID_RE.test(d.id) || d.title === "") continue;
        break;
      case 3:
        d.id = firstGroup(AC_ARTICLE_ID_RE, flex(it.shareUrl));
        if (d.id === "") {
          // Article shares come as /v/?ac=<id> like videos do.
          d.id = firstGroup(AC_SHARE_ID_RE, flex(it.shareUrl));
        }
        d.title = plainText(flex(it.articleTitle));
        d.text = plainText(flex(it.description));
        d.body = flex(it.articleBody);
        d.channel = plainText(flex(it.channel && it.channel.name));
        d.cover = cleanCover(flex(it.coverUrl));
        if (d.title === "") continue;
        break;
      case 10: {
        // text keeps the UBB ([img], [at], [emot]) the feed renders inline;
        // replaceUbbText is its flattened form.
        const moment = it.moment || {};
        d.text = plainText(flex(moment.text) || flex(moment.replaceUbbText));
        for (const img of moment.imgs || []) {
          const src = cleanCover(flex(img && img.originUrl) || flex(img && img.url));
          if (src !== "") d.images.push(src);
        }
        if (d.images.length > 4) d.images = d.images.slice(0, 4);
        d.cover = cleanCover(flex(it.coverUrl));
        if (d.text === "" && d.images.length === 0) continue;
        break;
      }
      default:
        // 番剧 and other resource kinds have no surface in this app.
        continue;
    }
    out.push(d);
  }
  return out;
}

// followFeed is the signed-in user's 关注动态: the newest videos, articles
// and moments from the UPs they follow, newest first.
export async function followFeed(cursor: string): Promise<FollowFeedPage> {
  const env = await getJSON("/rest/pc-direct/feed/followFeedV2", [
    ["pcursor", cursor || ""],
    ["count", "20"],
    ["resourceTypes", "0"],
  ]);
  if (env.result !== 0) throw signedInError("followed feed", env);
  return {
    items: mapFeedList(env.feedList || [], true),
    cursor: flex(env.pcursor),
  };
}
