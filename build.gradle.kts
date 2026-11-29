plugins {
    id("org.jetbrains.kotlin.jvm") version "2.4.10"
    id("org.jetbrains.kotlin.plugin.serialization") version "2.4.10"
    id("org.jetbrains.intellij.platform") version "2.18.1"
}

group = "com.codexvn.bundled.mcp"
version = "0.2.0"

// Pass -PideLocalPath=<IDE install path> to build against a locally installed IDE;
// by default the IntelliJ IDEA 2026.3 platform is resolved from JetBrains repositories.
val ideLocalPath = providers.gradleProperty("ideLocalPath")

repositories {
    mavenCentral()
    intellijPlatform {
        defaultRepositories()
    }
}

dependencies {
    intellijPlatform {
        if (ideLocalPath.isPresent) {
            local(ideLocalPath.get())
        } else {
            intellijIdea("2026.3")
        }
        bundledPlugin("com.intellij.mcpServer")
    }
}

kotlin {
    compilerOptions.jvmTarget = org.jetbrains.kotlin.gradle.dsl.JvmTarget.JVM_21
}

intellijPlatform {
    pluginConfiguration {
        ideaVersion {
            sinceBuild = "263"
            untilBuild = provider { null }
        }
    }
}
