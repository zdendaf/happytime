package cz.happytime.app.ui

import android.graphics.BitmapFactory
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.tween
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import cz.happytime.app.BuildConfig
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import okhttp3.OkHttpClient
import okhttp3.Request
import java.io.File
import java.util.concurrent.TimeUnit

private const val MAX_BYTES = 6L shl 20
private val MAX_AGE_MS = TimeUnit.HOURS.toMillis(1)
private val client = OkHttpClient.Builder().callTimeout(20, TimeUnit.SECONDS).build()

private fun decode(file: File): ImageBitmap? =
    runCatching { BitmapFactory.decodeFile(file.path)?.asImageBitmap() }.getOrNull()

/** Stáhne aktuální fotku ze serveru (stejná jako na webu); při chybě nechá starou. */
private fun download(file: File) {
    runCatching {
        client.newCall(Request.Builder().url(BuildConfig.API_BASE_URL + "bg.jpg").build()).execute().use { resp ->
            val ct = resp.header("Content-Type").orEmpty()
            if (!resp.isSuccessful || !ct.startsWith("image/jpeg")) return
            val source = resp.body?.source() ?: return
            if (source.request(MAX_BYTES + 1)) return // větší než povolený limit
            val bytes = source.readByteArray()
            val tmp = File(file.path + ".tmp")
            tmp.writeBytes(bytes)
            tmp.renameTo(file)
        }
    }
}

/**
 * Fotka přes celou obrazovku. Nejdřív se ukáže uložená (nebo jen přechod barev),
 * novou si aplikace stáhne nejvýš jednou za hodinu a plynule ji prolne.
 */
@Composable
fun PhotoBackground(modifier: Modifier = Modifier) {
    val context = LocalContext.current
    var photo by remember { mutableStateOf<ImageBitmap?>(null) }

    LaunchedEffect(Unit) {
        val file = File(context.cacheDir, "background.jpg")
        withContext(Dispatchers.IO) {
            decode(file)?.let { photo = it }
            if (!file.exists() || System.currentTimeMillis() - file.lastModified() > MAX_AGE_MS) {
                download(file)
                decode(file)?.let { photo = it }
            }
        }
    }

    val alpha by animateFloatAsState(if (photo != null) 1f else 0f, tween(1200), label = "photo")
    Box(
        modifier.background(Brush.linearGradient(listOf(Color(0xFF4A5584), Color(0xFF2B3150), Color(0xFF1D2140)))),
    ) {
        photo?.let {
            Image(it, contentDescription = null, contentScale = ContentScale.Crop, modifier = Modifier.fillMaxSize().alpha(alpha))
        }
        // Jemný závoj, aby bílý text zůstal čitelný i na světlé fotce.
        Box(
            Modifier.fillMaxSize().background(Brush.verticalGradient(listOf(Color(0x1F141830), Color(0x66141830)))),
        )
    }
}
