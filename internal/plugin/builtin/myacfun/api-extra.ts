// api-extra.ts — AcFun recommendation, duration, 猴子推荐, 香蕉榜, emoticon
// and write/interaction endpoints for the MyAcFun plugin (ported from
// internal/acfun/client.go).

import {
  apiBase, flex, plainText, cleanCover, countOf, dateOfMillis, parseClock,
  formEncode, request, getJSON, postForm, parsePageInfo,
} from "./core";
import type { Video } from "./api";

// ---------- types ----------

export interface BananaItem {
  kind: number; // 2 视频, 3 文章
  id: string;
  title: string;
  cover: string;
  author: string;
  authorID: string;
  views: string;
  bananas: number;
  duration: number; // seconds
  date: string;
}

export interface DanmakuPost {
  acID?: string;
  acid?: string;
  resourceId?: string;
  videoID?: string;
  channelID?: string;
  channelName?: string;
  body: string;
  positionMS?: number;
  position?: number;
  color?: number;
  mode?: number;
  size?: number;
}

// ---------- local helpers ----------

const VIDEO_ID_RE = /^[0-9]{1,20}$/;
const FETCH_STREAM_MARKER = "/*<!-- fetch-stream -->*/";
const MAX_BANANAS_PER_THROW = 5;
const MAX_COMMENT_RUNES = 1000;
const MAX_DANMAKU_RUNES = 100;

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

function firstGroup(re: RegExp, s: string): string {
  const m = String(s || "").match(re);
  if (m && m.length > 1) return m[1].trim();
  return "";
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

function formatCount(n: number): string {
  if (n >= 100000000) return (n / 100000000).toFixed(1) + "亿";
  if (n >= 10000) return (n / 10000).toFixed(1) + "万";
  if (n > 0) return String(n);
  return "";
}

// bigPipeJSON reads an ajaxpipe response, cutting the trailing fetch-stream
// marker before JSON.parse.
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

// ---------- related / duration ----------

// related lists the videos AcFun recommends beside videoID, as its video page
// shows them (server-rendered into a BigPipe pagelet's noscript list).
export async function related(videoID: string): Promise<Video[]> {
  videoID = String(videoID || "").trim();
  if (!VIDEO_ID_RE.test(videoID)) throw new Error("acfun: invalid video id");
  const env = await bigPipeJSON("/v/ac" + videoID, [
    ["quickViewId", "pagelet_newrecommend"],
    ["reqID", "1"],
    ["ajaxpipe", "1"],
  ]);
  const html = String((env && env.html) || "");
  const open = '<noscript id="recommendList">';
  const i = html.indexOf(open);
  if (i < 0) throw new Error("acfun: no recommendations");
  const body = html.slice(i + open.length);
  const j = body.indexOf("</noscript>");
  if (j < 0) throw new Error("acfun: truncated recommendations");
  let list: any;
  try {
    list = JSON.parse(body.slice(0, j));
  } catch (e: any) {
    throw new Error("acfun: recommendations unreadable" + (e && e.message ? ": " + e.message : ""));
  }
  if (!Array.isArray(list)) throw new Error("acfun: recommendations unreadable");
  const seen: Record<string, boolean> = {};
  seen[videoID] = true;
  const out: Video[] = [];
  for (const it of list) {
    const v = (it && it.dougaFeedView) || {};
    const id = flex(v.dougaId).trim();
    const title = plainText(v.caption);
    const cover = cleanCover(v.coverUrl);
    if (!VIDEO_ID_RE.test(id) || title === "" || cover === "" || seen[id]) continue;
    seen[id] = true;
    const ms = Number(v.durationMillis) || 0;
    const duration = ms === 0 ? parseClock(flex(v.playDuration)) : Math.round(ms / 1000);
    out.push({
      id,
      title,
      cover,
      author: plainText(v.user && v.user.name),
      authorID: "",
      date: "",
      duration,
      views: flex(v.displayPlayCount).trim(),
    });
  }
  return out;
}

// videoDuration reads a video's running time in seconds off its page.
export async function videoDuration(videoID: string): Promise<number> {
  videoID = String(videoID || "").trim();
  if (!VIDEO_ID_RE.test(videoID)) throw new Error("acfun: invalid video id");
  const html = await request(apiBase() + "/v/ac" + videoID, "GET");
  const info = parsePageInfo(html);
  const ms = Number(info && info.durationMillis) || 0;
  if (ms <= 0) throw new Error("acfun: no duration");
  return Math.round(ms / 1000);
}

// ---------- monkey / banana rank ----------

const MONKEY_ID_RE = /data-mediaid="(\d+)"/;
const MONKEY_TITLE_RE = /data-title="([^"]*)"/;
const MONKEY_COVER_RE = /<img src="([^"]+)"/;
const MONKEY_AUTHOR_RE = /class="monkey-up-name[^"]*"[^>]*title="([^"]*)"/;
const MONKEY_TIME_RE = /<span class="video-time">([^<]*)<\/span>/;
const MONKEY_CLICK_RE = /点击:([0-9.万]+)/;

// monkeyVideos reads the 猴子推荐 picks off AcFun's homepage.
export async function monkeyVideos(): Promise<Video[]> {
  const raw = await request(apiBase() + "/", "GET");
  let s = raw.replace(/\\"/g, '"').replace(/\\\//g, "/");
  const parts = s.split('<div class="monkey-video log-item"');
  const out: Video[] = [];
  for (const part of parts.slice(1)) {
    const id = firstGroup(MONKEY_ID_RE, part);
    const title = unescapeHTML(firstGroup(MONKEY_TITLE_RE, part));
    const cover = cleanCover(unescapeHTML(firstGroup(MONKEY_COVER_RE, part)));
    const author = unescapeHTML(firstGroup(MONKEY_AUTHOR_RE, part));
    if (!VIDEO_ID_RE.test(id) || title === "" || cover === "") continue;
    out.push({
      id,
      title,
      cover,
      author,
      authorID: "",
      date: "",
      duration: parseClock(firstGroup(MONKEY_TIME_RE, part)),
      views: parseWatchCount(firstGroup(MONKEY_CLICK_RE, part)),
    });
  }
  return out;
}

// bananaRank lists the 香蕉榜 of a period. kind 3 reads the 文章 channel's
// rank list (channelId 63) instead of the video banana rank.
export async function bananaRank(kind: number, period: string): Promise<BananaItem[]> {
  let per = String(period || "");
  if (per !== "DAY" && per !== "THREE_DAYS" && per !== "WEEK") per = "DAY";
  let path = "/rest/pc-direct/rank/banana";
  const q: Array<[string, string]> = [
    ["rankPeriod", per],
    ["rankLimit", "50"],
  ];
  if (kind === 3) {
    path = "/rest/pc-direct/rank/channel";
    q.push(["channelId", "63"]); // 文章
  }
  const env = await getJSON(path, q);
  if (env.result !== 0) throw new Error("acfun: banana rank failed");
  const out: BananaItem[] = [];
  const seen: Record<string, boolean> = {};
  for (const it of env.rankList || []) {
    const itemKind = Number(it.contentType) || 0;
    if (itemKind !== 2 && itemKind !== 3) continue;
    let id = firstNonEmpty(
      flex(it.resourceId),
      flex(it.contentId),
      flex(it.dougaId),
    );
    id = id.trim();
    const title = plainText(it.contentTitle);
    const cover = cleanCover(it.videoCover) || cleanCover(it.coverUrl);
    const authorID = firstNonEmpty(flex(it.authorId), flex(it.userId));
    let views = flex(it.viewCountShow).trim();
    if (views === "") views = formatCount(countOf(it.viewCount));
    if (!VIDEO_ID_RE.test(id) || title === "" || seen[id]) continue;
    seen[id] = true;
    out.push({
      kind: itemKind,
      id,
      title,
      cover,
      author: plainText(it.userName),
      authorID,
      views,
      bananas: countOf(it.bananaCount),
      duration: Math.round((Number(it.duration) || 0) / 1000),
      date: dateOfMillis(Number(it.contributeTime) || 0),
    });
  }
  return out;
}

// emotions maps the site's newer "acfun" emoticon ids to their image URLs.
export async function emotions(): Promise<Record<string, string>> {
  const env = await postForm("/rest/pc-direct/emotion/getUserEmotion", []);
  if (env.result !== 0) throw new Error("acfun: emotions failed");
  const out: Record<string, string> = {};
  for (const p of env.emotionPackageList || []) {
    for (const e of (p && p.emotions) || []) {
      const small = (e && e.smallImageInfo) || {};
      let src = String(small.thumbnailImageCdnUrl || "");
      if (src === "") {
        const cdn = small.thumbnailImage && small.thumbnailImage.cdnUrls;
        if (Array.isArray(cdn) && cdn.length > 0) {
          src = String((cdn[0] && cdn[0].url) || "");
        }
      }
      const id = flex(e && e.id).trim();
      if (id !== "" && src !== "") {
        // The host matches [key] in text: use "[id]" as key, matching the
        // [emot=acfun,id/] tokens parseCommentContent rewrites to [id].
        out["[" + id + "]"] = cleanCover(src.replace("http://", "https://"));
      }
    }
  }
  return out;
}

// ---------- video interactions ----------

// throwBanana feeds count bananas to a video, returning how many landed.
export async function throwBanana(videoID: string, count: number): Promise<number> {
  videoID = String(videoID || "").trim();
  if (!VIDEO_ID_RE.test(videoID)) throw new Error("acfun: invalid video id");
  count = Math.trunc(Number(count) || 0);
  if (!(count > 0)) count = 1;
  if (count > MAX_BANANAS_PER_THROW) count = MAX_BANANAS_PER_THROW;
  const env = await postForm("/rest/pc-direct/banana/throwBanana", [
    ["resourceId", videoID],
    ["count", String(count)],
    ["resourceType", "2"],
  ]);
  if (env.result !== 0) {
    throw new Error("acfun: " + (env.error_msg || "投蕉失败"));
  }
  let n = Number(env.extData && env.extData.bananaRealCount) || 0;
  if (n <= 0) n = count;
  return n;
}

// throwTheaterBanana feeds count bananas to a 剧场 episode. The web theater
// page throws with resourceId = the episode's itemId (not its videoId) and
// resourceType 18; sending the videoId with resourceType 2 makes AcFun answer
// "投蕉需要使用iPad或安卓小空".
export async function throwTheaterBanana(itemID: string, count: number): Promise<number> {
  itemID = String(itemID || "").trim();
  if (!VIDEO_ID_RE.test(itemID)) throw new Error("acfun: invalid theater episode id");
  count = Math.trunc(Number(count) || 0);
  if (!(count > 0)) count = 1;
  if (count > MAX_BANANAS_PER_THROW) count = MAX_BANANAS_PER_THROW;
  const env = await postForm("/rest/pc-direct/banana/throwBanana", [
    ["resourceId", itemID],
    ["count", String(count)],
    ["resourceType", "18"],
  ]);
  if (env.result !== 0) {
    throw new Error("acfun: " + (env.error_msg || "投蕉失败"));
  }
  let n = Number(env.extData && env.extData.bananaRealCount) || 0;
  if (n <= 0) n = count;
  return n;
}

// sendComment posts a top-level comment under a standalone video (sourceType 3).
export async function sendComment(videoID: string, content: string): Promise<void> {
  return sendCommentWithSource(videoID, "3", content);
}

// sendCommentWithSource posts a top-level comment under any source: "3" for a
// video or article, "2" for a 番剧 series, "4" for a 剧场 episode.
export async function sendCommentWithSource(sourceID: string, sourceType: string, content: string): Promise<void> {
  return replyComment(sourceID, sourceType, content, 0);
}

// replyComment posts a comment; replyTo > 0 answers that comment in its
// thread rather than starting a new root comment.
export async function replyComment(
  sourceID: string,
  sourceType: string,
  content: string,
  replyTo: number | string,
): Promise<void> {
  sourceID = String(sourceID || "").trim();
  content = String(content || "").trim();
  if (!VIDEO_ID_RE.test(sourceID)) throw new Error("acfun: invalid video id");
  if (sourceType === "") {
    sourceType = "3";
  } else if (sourceType !== "2" && sourceType !== "3" && sourceType !== "4") {
    throw new Error("acfun: invalid comment source type");
  }
  if (content === "") throw new Error("acfun: empty comment");
  const runes = Array.from(content);
  if (runes.length > MAX_COMMENT_RUNES) {
    throw new Error("acfun: comment is " + runes.length + " characters, the limit is " + MAX_COMMENT_RUNES);
  }
  const form: Array<[string, string]> = [
    ["sourceId", sourceID],
    ["sourceType", sourceType],
    ["content", content],
  ];
  const replyToID = Number(replyTo) || 0;
  if (replyToID > 0) {
    form.push(["replyToCommentId", String(replyToID)]);
  }
  const env = await postForm("/rest/pc-direct/comment/add", form);
  if (env.result !== 0) {
    throw new Error("acfun: " + (env.error_msg || "评论失败"));
  }
}

// setCommentLike 赞 or 取消赞 one comment.
export async function setCommentLike(
  sourceID: string,
  sourceType: string,
  commentID: number | string,
  like: boolean,
): Promise<void> {
  sourceID = String(sourceID || "").trim();
  if (!VIDEO_ID_RE.test(sourceID)) throw new Error("acfun: invalid source id");
  const cid = Number(commentID) || 0;
  if (!Number.isFinite(cid) || cid <= 0) throw new Error("acfun: invalid comment id");
  if (sourceType === "") sourceType = "3";
  const path = like ? "/rest/pc-direct/comment/like" : "/rest/pc-direct/comment/unlike";
  const env = await postForm(path, [
    ["commentId", String(cid)],
    ["sourceId", sourceID],
    ["sourceType", sourceType],
  ]);
  if (env.result !== 0) {
    throw new Error("acfun: " + (env.error_msg || (like ? "点赞失败" : "取消赞失败")));
  }
}

// sendDanmaku publishes a bullet at position on a video or an episode.
export async function sendDanmaku(dm: DanmakuPost): Promise<void> {
  dm = dm || { body: "" };
  let acID = flex(dm.acID) || flex(dm.acid) || flex(dm.resourceId);
  acID = acID.trim();
  const body = String(dm.body || "").trim();
  if (!VIDEO_ID_RE.test(acID)) throw new Error("acfun: invalid video id");
  if (body === "") throw new Error("acfun: empty danmaku");
  const runes = Array.from(body);
  if (runes.length > MAX_DANMAKU_RUNES) {
    throw new Error("acfun: danmaku is " + runes.length + " characters, the limit is " + MAX_DANMAKU_RUNES);
  }
  const rawPos = dm.positionMS !== undefined ? dm.positionMS : dm.position;
  let pos = Number(rawPos) || 0;
  if (pos < 0) pos = 0;
  const form: Array<[string, string]> = [
    ["body", body],
    ["color", String(dm.color !== undefined ? dm.color : 16777215)],
    ["id", acID],
    ["mode", String(dm.mode !== undefined ? dm.mode : 1)],
    ["position", String(pos)],
    ["size", String(dm.size !== undefined ? dm.size : 25)],
    ["type", "douga"],
  ];
  const videoID = flex(dm.videoID);
  if (videoID !== "") form.push(["videoId", videoID]);
  const channelID = flex(dm.channelID);
  if (channelID !== "") form.push(["subChannelId", channelID]);
  const channelName = flex(dm.channelName);
  if (channelName !== "") form.push(["subChannelName", channelName]);
  const env = await postForm("/rest/pc-direct/new-danmaku/add", form);
  if (env.result !== 0) {
    throw new Error("acfun: " + (env.error_msg || "弹幕发送失败"));
  }
}
