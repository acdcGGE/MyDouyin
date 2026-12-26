// api-theater.ts — AcFun 剧场 (bangumi) catalog, series, playback and search,
// plus the 直播 search tab's live-homepage filter. Ported from
// internal/acfun/client.go: Theaters, TheaterSeries, TheaterPlay,
// BangumiEpisodeInfo, SearchTheaters, LiveRooms and acfunSearchLiveView.

import {
  apiBase,
  cleanCover,
  countOf,
  extractJSONObject,
  flex,
  formEncode,
  getJSON,
  pickStream,
  plainText,
  request,
  streamSources,
  trimMediaURL,
} from "./core";
import type { Play } from "./api";
import { liveRooms } from "./api-live";
import type { LiveRoom } from "./api-live";

// ---------- types ----------

export interface Theater {
  id: string;
  title: string;
  cover: string;
  status: string;
  followers: string;
  kind?: string;
  description?: string;
}

export interface TheaterEpisode {
  id: string;
  itemID: string;
  videoID: string;
  title: string;
  name: string;
  number: number;
  mkey: string;
}

export interface TheaterSeries {
  id: string;
  title: string;
  intro: string;
  cover: string;
  mkey: string;
  episodes: TheaterEpisode[];
  likes: number;
  bananas: number;
  liked: boolean;
  bananaed: boolean;
  collected: boolean;
}

// The episode of each 剧场 series resolved last: likes and bananas go to the
// episode playing (by its itemId, as the web theater page sends), while the
// counters belong to the series page.
interface TheaterCurrent {
  videoID: string;
  itemID: string;
}

const theaterCurrent: Record<string, TheaterCurrent> = {};

export function rememberTheaterVideo(bangumiID: string, videoID: string, itemID = ""): void {
  const bid = String(bangumiID == null ? "" : bangumiID).trim();
  const vid = String(videoID == null ? "" : videoID).trim();
  if (bid === "" || vid === "") return;
  const iid = String(itemID == null ? "" : itemID).trim();
  const prev = theaterCurrent[bid];
  const keep = prev && prev.videoID === vid ? prev.itemID : "";
  theaterCurrent[bid] = { videoID: vid, itemID: iid !== "" ? iid : keep };
}

export function currentTheaterVideo(bangumiID: string): string {
  const bid = String(bangumiID == null ? "" : bangumiID).trim();
  return bid === "" ? "" : (theaterCurrent[bid] && theaterCurrent[bid].videoID) || "";
}

export function currentTheaterItem(bangumiID: string): string {
  const bid = String(bangumiID == null ? "" : bangumiID).trim();
  return bid === "" ? "" : (theaterCurrent[bid] && theaterCurrent[bid].itemID) || "";
}

// ---------- local helpers ----------

const VIDEO_ID_RE = /^[0-9]{1,20}$/;
const FETCH_STREAM_MARKER = "/*<!-- fetch-stream -->*/";

const HTML_ENTITIES: Record<string, string> = {
  amp: "&",
  lt: "<",
  gt: ">",
  quot: '"',
  apos: "'",
  nbsp: " ",
  copy: "\u00a9",
  reg: "\u00ae",
  trade: "\u2122",
  hellip: "\u2026",
  mdash: "\u2014",
  ndash: "\u2013",
  middot: "\u00b7",
  laquo: "\u00ab",
  raquo: "\u00bb",
  ldquo: "\u201c",
  rdquo: "\u201d",
  lsquo: "\u2018",
  rsquo: "\u2019",
  times: "\u00d7",
  divide: "\u00f7",
  deg: "\u00b0",
};

// unescapeHTML mirrors Go's html.UnescapeString for the entities these pages
// carry, in one pass so "&amp;lt;" does not become "<".
function unescapeHTML(s: string): string {
  return String(s == null ? "" : s).replace(
    /&(#x[0-9a-fA-F]+|#\d+|[a-zA-Z][a-zA-Z0-9]+);/g,
    (all, body: string) => {
      if (body.charAt(0) === "#") {
        const hex = body.charAt(1) === "x" || body.charAt(1) === "X";
        const code = parseInt(body.slice(hex ? 2 : 1), hex ? 16 : 10);
        if (!isFinite(code) || code <= 0 || code > 0x10ffff) return all;
        if (code >= 0xd800 && code <= 0xdfff) return "\ufffd";
        return String.fromCodePoint(code);
      }
      const v = HTML_ENTITIES[body.toLowerCase()];
      return v !== undefined ? v : all;
    },
  );
}

function firstGroup(re: RegExp, s: string): string {
  const m = re.exec(String(s == null ? "" : s));
  return m && m[1] !== undefined ? m[1].trim() : "";
}

function firstNonEmpty(...values: any[]): string {
  for (const v of values) {
    if (v === null || v === undefined) continue;
    const s = String(v);
    if (s.trim() !== "") return s;
  }
  return "";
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

// integerText formats a JSON integer field the way Go's int64/int formatting
// does; a missing value becomes "0".
function integerText(v: any): string {
  if (typeof v === "number" && Number.isFinite(v)) return String(Math.trunc(v));
  const s = flex(v);
  return /^-?\d+$/.test(s) ? s : "0";
}

function tagNames(tags: any): string[] {
  const out: string[] = [];
  if (!Array.isArray(tags)) return out;
  for (const t of tags) {
    const name = String((t && t.name) == null ? "" : t.name).trim();
    if (name !== "") out.push(name);
  }
  return out;
}

// hotTagNames reads the 剧场 page's hotTags, which is either a list of tag
// objects or a list of plain names depending on the series.
function hotTagNames(raw: any): string[] {
  if (raw === undefined || raw === null) return [];
  if (!Array.isArray(raw)) return [];
  const allObjects = raw.every((v) => v !== null && typeof v === "object" && !Array.isArray(v));
  if (allObjects) {
    const names = tagNames(raw);
    if (names.length > 0) return names;
  }
  if (!raw.every((v) => v === null || v === undefined || typeof v === "string")) return [];
  const out: string[] = [];
  for (const n of raw) {
    const s = String(n == null ? "" : n).trim();
    if (s !== "") out.push(s);
  }
  return out;
}

function basePlay(): Play {
  return {
    url: "",
    quality: "",
    sources: [],
    title: "",
    description: "",
    cover: "",
    duration: 0,
    tags: [],
    author: "",
    authorID: "",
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
  };
}

// ---------- 剧场 catalog ----------

const THEATER_ITEM_RE =
  /<li class="ac-mod-li"[^>]*data-aid="(\d+)"[^>]*>([\s\S]*?)<\/li>/g;
const THEATER_TITLE_RE = /<div class="ac-mod-title" title="([^"]*)"/;
const THEATER_COVER_RE = /<img src="([^"]+)" class="ac-mod-cover"/;
const THEATER_STATUS_RE = /<em>([^<]*)<\/em>/;
const THEATER_FANS_RE = /class="ac-mod-cover-stats[^"]*">([^<]*)</;

// theaters lists AcFun's 剧场 catalog, 42 series per page. kind is the type
// filter id: 60 all, 61 番剧, 62 电视剧, 63 真人短剧, 64 漫剧, 65 AI剧.
export async function theaters(kind: string, page = 1): Promise<Theater[]> {
  let p = Math.trunc(Number(page));
  if (!Number.isFinite(p) || p < 1) p = 1;
  let k = String(kind == null ? "" : kind).trim();
  if (!VIDEO_ID_RE.test(k)) k = "60";

  const q: Array<[string, string]> = [];
  if (p > 1) {
    // Later pages come from the page's bigPipe endpoint, which renders
    // just the list widget.
    q.push(
      ["filters", k],
      ["pageNum", String(p)],
      ["quickViewId", "bangumiList"],
      ["ajaxpipe", "1"],
      ["reqID", "1"],
    );
  } else if (k !== "60") {
    q.push(["filters", k]);
  }
  let url = apiBase() + "/bangumilist";
  if (q.length) url += "?" + formEncode(q);

  let html = await request(url, "GET");
  if (p > 1) {
    let body = html;
    const cut = body.indexOf(FETCH_STREAM_MARKER);
    if (cut >= 0) body = body.slice(0, cut);
    try {
      const env = JSON.parse(body);
      if (env && typeof env.html === "string" && env.html !== "") html = env.html;
    } catch (_) {
      // Not a pagelet envelope: keep the raw response, as Go does.
    }
  }

  const out: Theater[] = [];
  THEATER_ITEM_RE.lastIndex = 0;
  let m: RegExpExecArray | null;
  while ((m = THEATER_ITEM_RE.exec(html)) !== null) {
    const id = m[1];
    const block = m[2] || "";
    const title = unescapeHTML(firstGroup(THEATER_TITLE_RE, block));
    const cover = unescapeHTML(firstGroup(THEATER_COVER_RE, block));
    if (!VIDEO_ID_RE.test(id) || title === "" || cover === "") continue;
    out.push({
      id,
      title,
      cover: cleanCover(cover),
      status: unescapeHTML(firstGroup(THEATER_STATUS_RE, block)),
      followers: firstGroup(THEATER_FANS_RE, block),
    });
  }
  THEATER_ITEM_RE.lastIndex = 0;
  return out;
}

// theaterSeries reads a 剧场 series page: its header and full episode list.
export async function theaterSeries(bangumiID: string): Promise<TheaterSeries> {
  const id = String(bangumiID == null ? "" : bangumiID).trim();
  if (!VIDEO_ID_RE.test(id)) throw new Error("acfun: invalid bangumi id");

  const raw = await request(
    apiBase() + "/bangumi/aa" + id,
    "GET",
    undefined,
    undefined,
    true,
  );
  const data = jsonObjectAfter(raw, "window.pageInfo = window.bangumiData") || {};
  // The series-level counters the web theater page shows; per-episode banana
  // counts can be smaller or missing, so prefer the bangumi totals.
  let bananas = countOf(data.bananaCount);
  const seriesBananas = countOf(data.bangumiBananaCount);
  if (seriesBananas > bananas) bananas = seriesBananas;
  const out: TheaterSeries = {
    id: flex(data.bangumiId),
    title: plainText(data.bangumiTitle),
    intro: String(data.bangumiIntro == null ? "" : data.bangumiIntro).trim(),
    cover: cleanCover(firstNonEmpty(data.bangumiCoverImageV, data.image)),
    mkey: data.mkey == null ? "" : String(data.mkey),
    episodes: [],
    likes: countOf(data.bangumiLikeCount),
    bananas,
    liked: !!data.bangumiIsLike,
    bananaed: !!data.isThrowBanana,
    collected: !!data.isFavorite,
  };

  const list = jsonObjectAfter(raw, "window.bangumiList") || {};
  const items = Array.isArray(list.items) ? list.items : [];
  for (const it of items) {
    if (!it) continue;
    const videoID = integerText(it.videoId);
    if (videoID === "0" || videoID === "") continue;
    const itemID = integerText(it.itemId);
    out.episodes.push({
      id: itemID,
      itemID,
      videoID,
      title: String(it.title == null ? "" : it.title).trim(),
      name: String(it.episodeName == null ? "" : it.episodeName).trim(),
      number: out.episodes.length + 1,
      mkey: out.mkey,
    });
  }
  return out;
}

// theaterPlay resolves one episode's HLS address through the play-info API.
export async function theaterPlay(
  videoID: string,
  bangumiID: string,
  mkey: string,
): Promise<Play> {
  const vid = String(videoID == null ? "" : videoID).trim();
  if (!VIDEO_ID_RE.test(vid)) throw new Error("acfun: invalid video id");
  const resourceID = String(bangumiID == null ? "" : bangumiID);
  const key = String(mkey == null ? "" : mkey);

  const env = await getJSON("/rest/pc-direct/play/playInfo/ksPlayJson", [
    ["videoId", vid],
    ["mkey", key],
    ["resourceId", resourceID],
    ["resourceType", "1"],
  ]);
  const result = Number((env && env.result) == null ? 0 : env.result);
  if (result !== 0) {
    const msg =
      env && env.error_msg != null && String(env.error_msg) !== ""
        ? String(env.error_msg)
        : "播放地址解析失败";
    throw new Error("acfun: " + msg);
  }

  const info = (env && env.playInfo) || {};
  let ks = info.ksPlayJson;
  if (String(ks == null ? "" : ks).trim() === "") ks = info.ksPlayJsonHevc;
  let parsed: any;
  try {
    parsed = JSON.parse(String(ks == null ? "" : ks));
  } catch (_) {
    throw new Error("acfun: invalid play data");
  }
  const sources = streamSources(parsed && typeof parsed === "object" ? parsed : {});
  const picked = pickStream(sources);
  const link = trimMediaURL(picked.url);
  if (!link) throw new Error("acfun: no play address");

  const play = basePlay();
  play.url = link;
  play.quality = picked.quality;
  play.sources = sources;
  play.videoID = vid;
  play.bangumiID = resourceID;
  play.mkey = key;
  play.isBangumi = true;
  return play;
}

// bangumiEpisodeInfo scrapes the bangumi series page with real-browser
// headers and returns the metadata for one episode identified by videoID.
export async function bangumiEpisodeInfo(
  bangumiID: string,
  videoID: string,
): Promise<Play> {
  const bid = String(bangumiID == null ? "" : bangumiID).trim();
  const vid = String(videoID == null ? "" : videoID).trim();
  if (bid === "" || vid === "") {
    throw new Error("acfun: bangumiID and videoID are both required");
  }
  if (!VIDEO_ID_RE.test(bid) || !VIDEO_ID_RE.test(vid)) {
    throw new Error("acfun: invalid bangumi or video id");
  }

  const html = await request(
    apiBase() + "/bangumi/aa" + bid,
    "GET",
    undefined,
    undefined,
    true,
  );
  const prefix = "window.pageInfo = window.bangumiData = ";
  const start = html.indexOf(prefix);
  if (start < 0) {
    throw new Error("acfun: bangumi page did not include bangumiData (anti-bot?)");
  }

  let raw: any;
  try {
    raw = extractJSONObject(html, start + prefix.length);
  } catch (e: any) {
    if (e && String(e.message || "") === "acfun: truncated page data") {
      throw new Error("acfun: truncated bangumi data");
    }
    throw e;
  }
  raw = raw || {};

  const styles = tagNames(raw.bangumiStyleList);
  const tags = styles.length > 0 ? styles : hotTagNames(raw.hotTags);
  const cur = raw.currentVideoInfo || {};

  const play = basePlay();
  play.title = firstNonEmpty(
    String(raw.episodeName == null ? "" : raw.episodeName).trim(),
    String(raw.title == null ? "" : raw.title).trim(),
  );
  play.description = plainText(firstNonEmpty(raw.bangumiIntro, raw.introduction));
  play.tags = tags;
  play.videoID = flex(raw.videoId);
  play.viewCount = countOf(raw.playCount);
  play.danmakuCount = countOf(cur.danmakuCountShow);
  play.commentCount = Number(raw.commentCount) || 0;
  play.favoriteCount = countOf(raw.stowCount);
  // Prefer the bangumi-series counter the web theater UI shows.
  play.likeCount = countOf(raw.bangumiLikeCount);
  play.uploadTime = flex(cur.uploadTime);
  play.bangumiID = bid;
  play.isBangumi = true;
  return play;
}

// ---------- 剧场 search ----------

const SEARCH_ID_RE = /href="\/bangumi\/aa(\d+)"/;
const SEARCH_TITLE_RE = /<div class="bangumi__main__title[^"]*"><a[^>]*>([^<]+)<\/a>/;
const SEARCH_COVER_RE = /class="bangumi__cover"[^>]*>\s*<img src="([^"]+)"/;
const SEARCH_STATUS_RE = /class="episode-info">([^<]*)</;
const SEARCH_FANS_RE = /class="info__sub-count[^"]*">([^<]*)</;

// bangumiSearchHTML returns the pagelet_bangumi HTML of a search page.
function bangumiSearchHTML(page: string): string {
  const marker = "bigPipe.onPageletArrive(";
  let i = 0;
  for (;;) {
    const j = page.indexOf(marker, i);
    if (j < 0) return "";
    const start = j + marker.length;
    let env: any = null;
    try {
      let k = start;
      while (k < page.length && /\s/.test(page.charAt(k))) k++;
      if (k < page.length && page.charAt(k) === "{") {
        env = extractJSONObject(page, k);
      }
    } catch (_) {
      env = null;
    }
    if (env && env.id === "pagelet_bangumi") {
      return typeof env.html === "string" ? env.html : "";
    }
    i = start;
  }
}

// searchTheaters finds 剧场 series by keyword. AcFun renders these search
// results on the server, so this reads the 番剧 pagelet out of the page.
export async function searchTheaters(keyword: string): Promise<Theater[]> {
  const kw = String(keyword == null ? "" : keyword).trim();
  if (kw === "") throw new Error("acfun: empty keyword");

  const qs = formEncode([
    ["keyword", kw],
    ["type", "bangumi"],
  ]);
  const raw = await request(apiBase() + "/search?" + qs, "GET");
  const html = bangumiSearchHTML(raw);

  const out: Theater[] = [];
  for (const block of html.split('<div class="search-bangumi"').slice(1)) {
    const id = firstGroup(SEARCH_ID_RE, block);
    const title = unescapeHTML(firstGroup(SEARCH_TITLE_RE, block));
    const cover = unescapeHTML(firstGroup(SEARCH_COVER_RE, block));
    if (!VIDEO_ID_RE.test(id) || title === "" || cover === "") continue;
    let fans = unescapeHTML(firstGroup(SEARCH_FANS_RE, block));
    fans = fans.replace(/追番$/, "").replace(/个$/, "");
    out.push({
      id,
      title,
      cover: cleanCover(cover),
      status: unescapeHTML(firstGroup(SEARCH_STATUS_RE, block)),
      followers: fans,
    });
  }
  return out;
}

// ---------- 直播 search ----------

// searchLive backs the 直播 search tab: AcFun has no public live-search
// endpoint, so the live homepage's rooms are filtered by keyword on their
// titles and streamer names (Go's acfunSearchLiveView).
export async function searchLive(keyword: string): Promise<LiveRoom[]> {
  const rooms = await liveRooms();
  const q = String(keyword == null ? "" : keyword).trim().toLowerCase();
  if (q === "") return rooms;
  return rooms.filter(
    (r) =>
      String(r.title || "").toLowerCase().includes(q) ||
      String(r.author || "").toLowerCase().includes(q),
  );
}
