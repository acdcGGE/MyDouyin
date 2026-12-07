package dev.margbug.mydouyin.tv.core

import java.io.File
import kotlinx.serialization.KSerializer
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * Every JSON wire fixture generated from Go's internal/core structs
 * (internal/core/testdata/contract_fixtures.json) must decode cleanly into the shell's models.
 */
class ContractJsonTest {
    private val fixtures: JsonObject by lazy {
        val file = generateSequence(File("").absoluteFile) { it.parentFile }
            .map { File(it, "internal/core/testdata/contract_fixtures.json") }
            .first { it.exists() }
        CoreJson.parseToJsonElement(file.readText()).jsonObject
    }

    private fun raw(key: String): String =
        (fixtures[key] ?: error("missing fixture $key")).toString()

    private fun <T> fixture(key: String, s: KSerializer<T>): T =
        CoreJson.decodeFromString(s, raw(key))

    @Test
    fun startCoreConfigAndResult() {
        val cfg = fixture("startCoreConfig", CoreStartConfig.serializer())
        assertEquals("android-tv-uuid", cfg.deviceId)
        assertTrue(cfg.enableRemoteWeb)
        val reencoded = CoreJson.parseToJsonElement(CoreJson.encodeToString(CoreStartConfig.serializer(), cfg)) as JsonObject
        assertEquals(fixtures["startCoreConfig"]!!.jsonObject.keys, reencoded.keys)

        val ready = CoreRuntime.parse(raw("startCoreResult"))
        assertTrue(ready is CoreStart.Ready)
        val endpoint: CoreEndpoint = (ready as CoreStart.Ready).endpoint
        assertEquals("http://127.0.0.1:43210", endpoint.apiBaseUrl)
        assertTrue(CoreRuntime.parse("""{"error":"bind: address in use"}""") is CoreStart.Failed)
    }

    @Test
    fun errorBody() {
        val e: ErrorDetail = fixture("errorBody", ErrorBody.serializer()).error
        assertEquals("need_login", e.code)
        assertEquals(ErrorAction.LOGIN, e.action)
    }

    @Test
    fun domainModels() {
        val mode = fixture("modeInfo", ModeInfo.serializer())
        assertEquals(Mode.TVBOX, mode.id)
        assertEquals("#0EA5E9", mode.accentColor)
        val modes = fixture("modesResponse", ModesResponse.serializer()).modes
        assertEquals(Mode.TVBOX, modes.single().id)

        val card = fixture("mediaCard", MediaCard.serializer())
        assertEquals(Mode.BILI, card.source)
        assertEquals(Aspect.LANDSCAPE, card.aspect)
        assertEquals(CoverFormat.AUTO, card.coverFormat)
        assertEquals(145, card.progressSec)

        val channels: List<ChannelTab> = fixture("channelsResponse", ChannelsResponse.serializer()).channels
        assertEquals(listOf(ChannelKind.SHELVES, ChannelKind.LIVE), channels.map { it.kind })

        val feed = fixture("feedPage", FeedPage.serializer())
        assertNull(feed.hero)
        assertEquals(Aspect.POSTER, feed.shelves.single().aspect)
        assertEquals("全部", feed.filters.single().options.single().label)

        val detail = fixture("detail", Detail.serializer())
        assertEquals("BV1xx411c7mD", detail.card!!.id)
        assertEquals(2700, detail.routes.single().episodes.single().durationSec)
        assertTrue(detail.canCollect)

        val placeholderDetail = CoreJson.decodeFromString(Detail.serializer(), """{"card":{},"routes":[]}""")
        assertNull("placeholder card {} is read as absent", placeholderDetail.card)
    }

    @Test
    fun playRequestSessionProgressAndSocial() {
        val req = fixture("playRequest", PlayRequest.serializer())
        assertEquals(Mode.BILI, req.source)
        val session = fixture("playSession", PlaySession.serializer())
        assertEquals(StreamType.HLS, session.streamKind)
        assertEquals(DanmakuMode.VOD, session.danmaku.mode)
        assertTrue(session.subtitles.single().bilingual)
        assertEquals(SubtitleFormat.VTT, session.subtitles.single().format)
        val actions: PlayActions = session.actions
        assertEquals(1234L, actions.likeCount)
        assertNull(session.nextCard)
        assertEquals(session, CoreJson.decodeFromString(PlaySession.serializer(), CoreJson.encodeToString(PlaySession.serializer(), session)))

        val progress = fixture("progressReport", ProgressReport.serializer())
        assertEquals("sess-1", progress.sessionId)
        assertEquals(145, progress.positionSec)

        val interact = fixture("interaction", InteractRequest.serializer())
        assertEquals(InteractAction.LIKE, interact.action)
        assertTrue(interact.on)

        val comments = fixture("commentPage", CommentPage.serializer())
        assertEquals("c1", comments.items.single().id)
        assertTrue(comments.hasMore)

        val search = fixture("searchResponse", SearchResponse.serializer())
        assertEquals(Mode.BILI, search.sections.single().source)

        val danmaku: DanmakuItem = fixture("danmakuPage", DanmakuPage.serializer()).items.single()
        assertEquals("前方高能", danmaku.text)

        val qrStart = fixture("qrStart", QrStart.serializer())
        assertEquals(5, qrStart.pollIntervalSec)

        val qrPoll = fixture("qrPoll", QrPoll.serializer())
        assertEquals("https://example.com/qr-refreshed", qrPoll.qrUrl)
        assertTrue(qrPoll.slowDown)
    }

    @Test
    fun healthHistorySourcesAuthAndCompanionModels() {
        val health = fixture("health", Health.serializer())
        assertTrue(health.ok)
        assertEquals("http://192.168.1.100:43212/remote", health.remoteWebUrl)

        val update = fixture("tvUpdate", TvUpdate.serializer())
        assertTrue(update.newer)
        assertEquals("0.2.91", update.latest)
        assertEquals("mydouyin-tv-0.2.91-arm64-v8a.apk", update.asset)
        val download = fixture("tvDownload", TvDownload.serializer())
        assertEquals("ready", download.state)
        assertEquals(18145861L, download.total)
        assertTrue(download.path.endsWith("/cache/core/update/1/mydouyin-tv-0.2.91-arm64-v8a.apk"))

        val suggest = fixture("suggestResponse", SuggestResponse.serializer())
        assertEquals(listOf("三体"), suggest.suggestions)

        val history = fixture("historyResponse", HistoryResponse.serializer())
        assertEquals("BV1xx411c7mD", history.items.single().id)

        val sources = fixture("tvboxSources", TvboxSources.serializer())
        assertEquals("sub-1", sources.activeSubId)
        assertEquals("sub-1", sources.subscriptions.single().id)

        val disk = fixture("diskListing", DiskListing.serializer())
        val entry: DiskEntry = disk.entries.single()
        assertEquals("remote:d1:/a.mp4", entry.id)
        assertTrue(entry.isVideo)

        val lives = fixture("liveGroups", LiveGroups.serializer())
        val group: LiveGroup = lives.groups.single()
        assertEquals("CCTV1", group.channels.single().name)

        val auth = fixture("authStatus", AuthStatus.serializer())
        val biliAuth: AuthModeStatus = auth.modes["bili"]!!
        assertTrue(biliAuth.signedIn)
        assertEquals("user1", biliAuth.account)

        val proxy = fixture("proxyUpdate", ProxyUpdate.serializer())
        assertEquals("http://127.0.0.1:7890", proxy.proxyUrl)

        val peers = fixture("companionPeers", CompanionPeers.serializer())
        val peer: CompanionPeer = peers.peers.single()
        assertEquals("peer-1", peer.id)

        val pairReq = fixture("pairRequest", PairRequest.serializer())
        assertEquals("123456", pairReq.code)

        val pairRes = fixture("pairResult", PairResult.serializer())
        assertTrue(pairRes.paired)

        val compStatus = fixture("companionStatus", CompanionStatus.serializer())
        assertTrue(compStatus.paired && compStatus.online)
        assertEquals(listOf("handoff", "history"), compStatus.capabilities)
    }

    @Test
    fun eventsAndBridgeFrames() {
        assertEquals(CoreEvent.RemoteSearch("三体", "all"), CoreEvent.parse(raw("eventRemoteSearch")))
        val req = fixture("bridgeRequest", BridgeRequest.serializer())
        assertEquals("webview.eval", req.method)
        val evalParams = CoreJson.decodeFromJsonElement(WebEvalParams.serializer(), req.params)
        assertEquals(15000L, evalParams.timeoutMs)
        assertTrue(evalParams.blank)
        val resp = fixture("bridgeReply", BridgeResponse.serializer())
        assertEquals("req-1", resp.id)
        assertEquals("2", (resp.result as JsonObject)["value"]!!.jsonPrimitive.content)
    }

    @Test
    fun everyEventTypeParses() {
        val frames = mapOf(
            """{"type":"remote.open","payload":{"source":"youtube","id":"abc"}}""" to CoreEvent.RemoteOpen(Mode.YOUTUBE, "abc"),
            """{"type":"remote.source_added","payload":{"kind":"sub","name":"饭太硬"}}""" to CoreEvent.SourceAdded("sub", "饭太硬"),
            """{"type":"remote.proxy_updated","payload":{"proxyUrl":"http://10.0.0.2:7890"}}""" to CoreEvent.ProxyUpdated("http://10.0.0.2:7890"),
            """{"type":"remote.key","payload":{"key":"play_pause"}}""" to CoreEvent.RemoteKeyPressed("play_pause"),
            """{"type":"companion.status","payload":{"paired":true,"online":true,"peerName":"书房"}}""" to CoreEvent.CompanionChanged(true, true, "书房"),
            """{"type":"auth.updated","payload":{"mode":"bili","signedIn":true,"account":"u"}}""" to CoreEvent.AuthUpdated(Mode.BILI, true, "u"),
            """{"type":"toast","payload":{"message":"已添加","level":"warn"}}""" to CoreEvent.Toast("已添加", ToastLevel.WARN),
            """{"type":"future.thing","payload":{}}""" to CoreEvent.Unknown("future.thing"),
        )
        frames.forEach { (frame, expected) -> assertEquals(frame, expected, CoreEvent.parse(frame)) }

        val handoff = CoreEvent.parse("""{"type":"companion.handoff","payload":{"card":{"source":"tvbox","id":"m1","title":"三体"},"positionSec":600,"episode":3}}""")
        assertEquals(600, (handoff as CoreEvent.Handoff).positionSec)
        assertEquals(Mode.TVBOX, handoff.card.source)
        assertTrue(CoreEvent.parse("""{"type":"remote.open","payload":{"id":1}}""") is CoreEvent.Unknown)
        assertTrue(CoreEvent.parse("not json") is CoreEvent.Unknown)
    }

    @Test
    fun danmakuAcceptsBilibiliNumbersAndStrings() {
        val page = CoreJson.decodeFromString(
            DanmakuPage.serializer(),
            """{"items":[{"timeSec":1.5,"text":"前方高能","color":16711680,"mode":5,"size":25},{"timeSec":2,"text":"hi","color":"#00ff00","mode":"scroll"}]}""",
        )
        assertEquals("16711680", page.items[0].color)
        assertEquals("5", page.items[0].mode)
        assertEquals("#00ff00", page.items[1].color)
    }

    /** Go encodes nil slices, maps and pointers as null, and empty strings for unset enums. */
    @Test
    fun goStyleNullsAndEmptyStrings() {
        val page = CoreJson.decodeFromString(
            FeedPage.serializer(),
            """{"hero":null,"shelves":[{"id":"s","title":"t","aspect":"","items":null,"hasMore":false,"cursor":""}],"items":null,"filters":null,"nextCursor":"","hasMore":false}""",
        )
        assertEquals(Aspect.LANDSCAPE, page.shelves.single().aspect)
        assertTrue(page.items.isEmpty())
        val card = CoreJson.decodeFromString(
            MediaCard.serializer(),
            """{"source":"tvbox","id":"a","coverFormat":"","aspect":"2:3","watchedAt":null,"extra":null,"episode":3}""",
        )
        assertEquals(CoverFormat.AUTO, card.coverFormat)
        assertEquals("1-based episode number → 0-based index", 2, card.episodeIndex)
        assertEquals(0, MediaCard(source = Mode.TVBOX, id = "x").episodeIndex)
    }

    /** PUT /api/v1/settings replaces the whole object: every Go Settings field must survive a round trip. */
    @Test
    fun settingsRoundTripTheCoreFieldNames() {
        val core = fixtures["settings"]!!.jsonObject
        val s = CoreJson.decodeFromString(TvSettings.serializer(), core.toString())
        assertEquals(listOf("剧透"), s.danmakuBlock)
        assertEquals(Mode.TVBOX, s.defaultMode)
        assertEquals("1080P", s.preferredQuality)
        val back = CoreJson.parseToJsonElement(CoreJson.encodeToString(TvSettings.serializer(), s)) as JsonObject
        assertEquals(core.keys, back.keys)
        core.forEach { (k, v) ->
            val a = (v as? kotlinx.serialization.json.JsonPrimitive)?.content?.toDoubleOrNull()
            val b = (back[k] as? kotlinx.serialization.json.JsonPrimitive)?.content?.toDoubleOrNull()
            if (a != null && b != null) assertEquals(k, a, b, 1e-6) else assertEquals(k, v, back[k])
        }
    }

    /** The core decodes `card.watchedAt` as Go `*time.Time`: an empty string would fail the whole report. */
    @Test
    fun progressReportNeverSendsAnEmptyTime() {
        val report = ProgressReport(sessionId = "s", source = Mode.BILI, id = "BV1", positionSec = 10, durationSec = 60, card = MediaCard(source = Mode.BILI, id = "BV1", title = "t"))
        val json = CoreJson.parseToJsonElement(CoreJson.encodeToString(ProgressReport.serializer(), report)) as JsonObject
        assertFalse((json["card"] as JsonObject).containsKey("watchedAt"))
        assertEquals("t", (json["card"] as JsonObject)["title"]!!.jsonPrimitive.content)
    }

    @Test
    fun tvboxSourcesCarrySkippedType3() {
        val s = CoreJson.decodeFromString(TvboxSources.serializer(), """{"subscriptions":[],"disks":null,"lives":[],"activeSubId":"","tmdbKey":"","sites":[],"skippedType3":["csp_XBPQ","csp_Bili"],"engineUrl":"","filterAds":true}""")
        assertEquals(listOf("csp_XBPQ", "csp_Bili"), s.skippedType3)
    }

    /** The core's webview.eval script is an expression; it is inlined (no eval, which CSP may block). */
    @Test
    fun webEvalScriptInlinesTheExpressionAndKeysTheCallback() {
        val js = "(async () => { return 1\n})().then(v => JSON.stringify(v));"
        val script = NativeReverseBridge.awaitScript("e7", js)
        assertTrue(script.contains("return (\n(async () => { return 1\n})().then(v => JSON.stringify(v))\n);"))
        assertTrue(script.contains("__mydouyinBridge.done(\"e7\""))
        assertFalse(script.contains("eval("))
    }

    /** Android 5.1's stock WebView cannot parse those async scripts: it is turned away up front (#221). */
    @Test
    fun aWebViewBeforeChrome66IsTooOldForTheCoreScripts() {
        val stock51 = "Mozilla/5.0 (Linux; Android 5.1.1; MiBOX3 Build/LMY47V; wv) AppleWebKit/537.36 (KHTML, like Gecko) Version/4.0 Chrome/39.0.0.0 Safari/537.36"
        val updated = "Mozilla/5.0 (Linux; Android 12; sdk_google_atv64_arm64 Build/STTE.230319.008; wv) AppleWebKit/537.36 (KHTML, like Gecko) Version/4.0 Chrome/95.0.4638.74 Mobile Safari/537.36"
        assertTrue(NativeReverseBridge.chromeMajor(stock51)!! < NativeReverseBridge.MIN_WEBVIEW_CHROME)
        assertTrue(NativeReverseBridge.chromeMajor(updated)!! >= NativeReverseBridge.MIN_WEBVIEW_CHROME)
        assertEquals(null, NativeReverseBridge.chromeMajor("Dalvik/2.1.0 (Linux; U; Android 5.1.1)"))
    }

    @Test
    fun unknownFieldsAndMissingOptionalsAreTolerated() {
        val card = CoreJson.decodeFromString(MediaCard.serializer(), """{"source":"hongguo","id":"d1","aspect":"9:16","coverFormat":"heic","newField":42}""")
        assertEquals(Aspect.VERTICAL, card.aspect)
        assertEquals(CoverFormat.HEIC, card.coverFormat)
        assertFalse(card.isLive)
        val detail = CoreJson.decodeFromString(Detail.serializer(), """{"card":{"source":"renren","id":"r1","title":"t"},"routes":[]}""")
        assertEquals("r1", detail.card!!.id)
    }
}
