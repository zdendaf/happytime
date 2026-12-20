package cz.happytime.app.ui

import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Shapes
import androidx.compose.material3.Typography
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp

/** Stejná paleta jako webový žebříček: inkoust, tlumená šedá a zlatý akcent. */
val Ink = Color(0xFF1F2437)
val Soft = Color(0xFF6B7189)
val Accent = Color(0xFFE8A400)
private val Night = Color(0xFF2B3150)

private val colors = lightColorScheme(
    primary = Night,
    onPrimary = Color.White,
    secondary = Accent,
    onSecondary = Ink,
    surface = Color.White,
    onSurface = Ink,
    onSurfaceVariant = Soft,
    background = Night,
    onBackground = Color.White,
    error = Color(0xFFB3261E),
)

private val shapes = Shapes(
    small = RoundedCornerShape(12.dp),
    medium = RoundedCornerShape(16.dp),
    large = RoundedCornerShape(24.dp),
)

private val base = Typography()
private val typography = base.copy(
    headlineMedium = base.headlineMedium.copy(fontWeight = FontWeight.Light, fontSize = 30.sp),
    titleLarge = base.titleLarge.copy(fontWeight = FontWeight.SemiBold),
    titleMedium = base.titleMedium.copy(fontWeight = FontWeight.SemiBold),
)

/** Nadpis nad fotkou potřebuje stín, aby byl čitelný i na světlém snímku. */
val OnPhotoShadow = TextStyle(
    shadow = androidx.compose.ui.graphics.Shadow(Color(0x59000000), blurRadius = 12f),
)

@Composable
fun HappyTheme(content: @Composable () -> Unit) {
    MaterialTheme(colorScheme = colors, shapes = shapes, typography = typography, content = content)
}

/** Průsvitná „sklíčková“ karta, přes kterou prosvítá fotka. */
@Composable
fun GlassCard(modifier: Modifier = Modifier, content: @Composable ColumnScope.() -> Unit) {
    Surface(
        modifier = modifier,
        shape = MaterialTheme.shapes.large,
        color = Color.White.copy(alpha = 0.86f),
        contentColor = Ink,
    ) {
        Column(Modifier.padding(20.dp), content = content)
    }
}
