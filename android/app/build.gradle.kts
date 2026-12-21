import java.util.Properties

plugins {
    id("com.android.application")
    id("org.jetbrains.kotlin.android")
    id("org.jetbrains.kotlin.plugin.compose")
    id("org.jetbrains.kotlin.plugin.serialization")
}

android {
    namespace = "cz.happytime.app"
    compileSdk = 35

    defaultConfig {
        applicationId = "cz.happytime.app"
        minSdk = 26
        targetSdk = 35
        versionCode = 10
        versionName = "0.9.1"
        testInstrumentationRunner = "androidx.test.runner.AndroidJUnitRunner"
    }

    // Podpis release buildu: soubor s klíčem leží mimo repozitář (výchozí ~/.config/happytime/signing.properties,
    // jinak `-PsigningProps=/cesta`). Klíče storeFile, storePassword, keyAlias, keyPassword. Bez souboru vznikne nepodepsaný APK.
    val signingFile = File((project.findProperty("signingProps") as String?)
        ?: "${System.getProperty("user.home")}/.config/happytime/signing.properties")
    val releaseSigning = if (signingFile.isFile) {
        val props = Properties().apply { signingFile.inputStream().use { load(it) } }
        signingConfigs.create("release") {
            storeFile = File(props.getProperty("storeFile"))
            storePassword = props.getProperty("storePassword")
            keyAlias = props.getProperty("keyAlias")
            keyPassword = props.getProperty("keyPassword")
        }
    } else null

    buildTypes {
        debug {
            // Výchozí: emulátor -> backend na hostiteli. Přepsat lze `-PdebugApiBaseUrl=http://localhost:8080/`
            // (telefon + `adb reverse`) nebo adresou počítače v LAN. Cleartext je povolen jen v debugu.
            val base = (project.findProperty("debugApiBaseUrl") as String?) ?: "http://10.0.2.2:8080/"
            buildConfigField("String", "API_BASE_URL", "\"$base\"")
            manifestPlaceholders["usesCleartext"] = "true"
        }
        release {
            val base = (project.findProperty("apiBaseUrl") as String?) ?: "https://example.invalid/"
            buildConfigField("String", "API_BASE_URL", "\"$base\"")
            manifestPlaceholders["usesCleartext"] = "false"
            isMinifyEnabled = false
            signingConfig = releaseSigning
        }
    }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
    kotlinOptions { jvmTarget = "17" }

    buildFeatures {
        compose = true
        buildConfig = true
    }
}

dependencies {
    val composeBom = platform("androidx.compose:compose-bom:2024.10.01")
    implementation(composeBom)
    implementation("androidx.compose.material3:material3")
    implementation("androidx.compose.ui:ui")
    implementation("androidx.compose.ui:ui-tooling-preview")
    debugImplementation("androidx.compose.ui:ui-tooling")
    implementation("androidx.activity:activity-compose:1.9.3")
    implementation("androidx.core:core-ktx:1.15.0")
    implementation("androidx.lifecycle:lifecycle-runtime-ktx:2.8.7")

    implementation("org.jetbrains.kotlinx:kotlinx-coroutines-android:1.9.0")
    implementation("org.jetbrains.kotlinx:kotlinx-serialization-json:1.7.3")
    implementation("com.squareup.retrofit2:retrofit:2.11.0")
    implementation("com.squareup.okhttp3:okhttp:4.12.0")
    implementation("com.jakewharton.retrofit:retrofit2-kotlinx-serialization-converter:1.0.0")

    // Parta (SPEC-2.2.md): QR vysílač (ZXing core), QR čtečka (CameraX + ML Kit, model je součástí aplikace)
    implementation("com.google.zxing:core:3.5.3")
    val cameraX = "1.4.1"
    implementation("androidx.camera:camera-core:$cameraX")
    implementation("androidx.camera:camera-camera2:$cameraX")
    implementation("androidx.camera:camera-lifecycle:$cameraX")
    implementation("androidx.camera:camera-view:$cameraX")
    implementation("com.google.mlkit:barcode-scanning:17.3.0")

    testImplementation("junit:junit:4.13.2")
}
