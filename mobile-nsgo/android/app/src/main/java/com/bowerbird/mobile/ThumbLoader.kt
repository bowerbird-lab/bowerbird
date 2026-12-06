package com.bowerbird.mobile

import android.content.Context
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.os.Handler
import android.os.Looper
import android.util.LruCache
import android.widget.ImageView
import java.io.File
import java.io.FileOutputStream
import java.lang.ref.WeakReference
import java.net.HttpURLConnection
import java.net.URL
import java.security.MessageDigest
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.LinkedBlockingDeque
import java.util.concurrent.ThreadPoolExecutor
import java.util.concurrent.TimeUnit

/**
 * Multi-threaded thumbnail loader with memory LruCache, LIFO priority scheduling
 * (most recently bound visible tiles load first), in-flight request deduplication,
 * and LRU-cached cache keys.
 */
object ThumbLoader {
    private val HEX_CHARS = "0123456789abcdef".toCharArray()
    private val main = Handler(Looper.getMainLooper())

    private class LifoBlockingDeque : LinkedBlockingDeque<Runnable>() {
        override fun offer(e: Runnable): Boolean = offerFirst(e)
        override fun offer(e: Runnable, timeout: Long, unit: TimeUnit): Boolean = offerFirst(e, timeout, unit)
    }

    private val pool = ThreadPoolExecutor(
        4,
        4,
        30L,
        TimeUnit.SECONDS,
        LifoBlockingDeque()
    ) { r ->
        Thread(r, "bb-thumbs").apply { isDaemon = true }
    }
    private val decodedAtPx = ConcurrentHashMap<String, Int>()
    private val keyCache = LruCache<String, String>(2048)

    private class PendingTarget(val view: WeakReference<ImageView>, val expectedKey: String)
    private val inFlight = HashMap<String, MutableList<PendingTarget>>()

    private val memCache: LruCache<String, Bitmap> by lazy {
        val maxKb = (Runtime.getRuntime().maxMemory() / 1024L).toInt()
        val cacheKb = minOf(maxKb / 6, 64 * 1024)
        object : LruCache<String, Bitmap>(cacheKb) {
            override fun sizeOf(key: String, value: Bitmap): Int = value.byteCount / 1024
        }
    }

    fun peekMemory(url: String): Bitmap? {
        if (url.isBlank()) return null
        return memCache.get(cacheKey(url))
    }

    fun load(context: Context, imageView: ImageView, url: String, targetPx: Int) {
        if (url.isBlank()) {
            imageView.tag = null
            imageView.setImageDrawable(null)
            return
        }
        val key = cacheKey(url)
        imageView.tag = key
        val sizePx = maxOf(targetPx, 240)
        val cached = memCache.get(key)
        if (cached != null) {
            imageView.setImageBitmap(cached)
            val prevTarget = decodedAtPx[key] ?: 0
            val maxDim = maxOf(cached.width, cached.height)
            if (maxDim >= sizePx || prevTarget >= sizePx) {
                return
            }
        } else {
            imageView.setImageDrawable(null)
        }
        val ref = WeakReference(imageView)
        val appCtx = context.applicationContext
        val inflightKey = "$key@$sizePx"
        val shouldStart = synchronized(inFlight) {
            val existing = inFlight[inflightKey]
            if (existing != null) {
                existing.add(PendingTarget(ref, key))
                false
            } else {
                inFlight[inflightKey] = mutableListOf(PendingTarget(ref, key))
                true
            }
        }
        if (!shouldStart) return

        pool.execute {
            val stillNeeded = synchronized(inFlight) {
                val list = inFlight[inflightKey]
                list != null && list.any { it.view.get()?.tag == it.expectedKey }
            }
            if (!stillNeeded) {
                synchronized(inFlight) { inFlight.remove(inflightKey) }
                return@execute
            }
            var bmp: Bitmap? = null
            try {
                bmp = loadOrFetch(appCtx, url, key, sizePx)
            } finally {
                val waiters = synchronized(inFlight) { inFlight.remove(inflightKey) }
                if (bmp != null) {
                    decodedAtPx[key] = sizePx
                    memCache.put(key, bmp)
                    val loaded = bmp
                    if (waiters != null && waiters.isNotEmpty()) {
                        main.post {
                            for (w in waiters) {
                                val view = w.view.get() ?: continue
                                if (view.tag == w.expectedKey) {
                                    view.setImageBitmap(loaded)
                                }
                            }
                        }
                    }
                }
            }
        }
    }

    private fun loadOrFetch(context: Context, url: String, key: String, targetPx: Int): Bitmap? {
        val diskDir = File(context.cacheDir, "thumbs_v1").apply { mkdirs() }
        val diskFile = File(diskDir, key)
        if (diskFile.isFile && diskFile.length() > 0) {
            decodeFileSampled(diskFile, targetPx)?.let { return it }
            diskFile.delete()
        }
        var conn: HttpURLConnection? = null
        try {
            conn = (URL(url).openConnection() as HttpURLConnection).apply {
                connectTimeout = 8000
                readTimeout = 15000
                useCaches = false
            }
            if (conn.responseCode !in 200..299) return null
            val tmp = File(diskDir, ".$key.part")
            conn.inputStream.use { input ->
                FileOutputStream(tmp).use { output ->
                    input.copyTo(output, 16384)
                }
            }
            if (tmp.length() <= 0) {
                tmp.delete()
                return null
            }
            tmp.renameTo(diskFile)
            return decodeFileSampled(diskFile, targetPx)
        } catch (_: Throwable) {
            return null
        } finally {
            conn?.disconnect()
        }
    }

    private fun decodeFileSampled(file: File, targetPx: Int): Bitmap? {
        val opts = BitmapFactory.Options().apply { inJustDecodeBounds = true }
        BitmapFactory.decodeFile(file.absolutePath, opts)
        if (opts.outWidth <= 0 || opts.outHeight <= 0) return null
        var sample = 1
        while (opts.outWidth / (sample * 2) >= targetPx && opts.outHeight / (sample * 2) >= targetPx) {
            sample *= 2
        }
        val decOpts = BitmapFactory.Options().apply {
            inSampleSize = sample
            inPreferredConfig = Bitmap.Config.ARGB_8888
        }
        return BitmapFactory.decodeFile(file.absolutePath, decOpts)
    }

    private fun cacheKey(rawUrl: String): String {
        keyCache.get(rawUrl)?.let { return it }
        val clean = stripTokenParam(rawUrl)
        val digest = MessageDigest.getInstance("SHA-256").digest(clean.toByteArray())
        val chars = CharArray(digest.size * 2)
        for (i in digest.indices) {
            val v = digest[i].toInt() and 0xFF
            chars[i * 2] = HEX_CHARS[v ushr 4]
            chars[i * 2 + 1] = HEX_CHARS[v and 0x0F]
        }
        val key = String(chars)
        keyCache.put(rawUrl, key)
        return key
    }

    private fun stripTokenParam(rawUrl: String): String {
        val idx = rawUrl.indexOf("token=")
        if (idx <= 0) return rawUrl
        val prev = rawUrl[idx - 1]
        if (prev != '?' && prev != '&') return rawUrl
        val end = rawUrl.indexOf('&', idx)
        return if (end < 0) {
            rawUrl.substring(0, idx)
        } else {
            rawUrl.substring(0, idx) + rawUrl.substring(end)
        }
    }
}
