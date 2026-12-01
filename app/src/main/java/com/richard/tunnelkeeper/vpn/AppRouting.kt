package com.richard.tunnelkeeper.vpn

import android.content.Context
import android.content.pm.PackageManager
import android.net.VpnService

internal enum class AppRouteMode(val label: String) {
    ALL("全部应用"), INCLUDE("仅选中应用使用 VPN"), EXCLUDE("选中应用绕过 VPN")
}

internal data class AppRouting(val mode: AppRouteMode, val packages: Set<String>) {
    fun save(context: Context) {
        require(mode != AppRouteMode.INCLUDE || packages.isNotEmpty())
        context.getSharedPreferences("app-routing", Context.MODE_PRIVATE).edit()
            .putString("mode", mode.name).putStringSet("packages", packages.toSet()).apply()
    }

    fun applyTo(builder: VpnService.Builder) {
        if (mode == AppRouteMode.ALL) return
        var applied = 0
        for (name in packages) {
            try {
                if (mode == AppRouteMode.INCLUDE) builder.addAllowedApplication(name)
                else builder.addDisallowedApplication(name)
                applied++
            } catch (_: PackageManager.NameNotFoundException) {
                // Apps may be uninstalled between saving the selection and connecting.
            }
        }
        require(mode != AppRouteMode.INCLUDE || applied > 0) { "选中的应用均未安装，请更新应用分流名单" }
    }

    companion object {
        fun load(context: Context): AppRouting {
            val prefs = context.getSharedPreferences("app-routing", Context.MODE_PRIVATE).all
            val mode = AppRouteMode.valueOf(prefs["mode"] as? String ?: AppRouteMode.ALL.name)
            return AppRouting(mode, (prefs["packages"] as? Set<*>)?.filterIsInstance<String>()?.toSet().orEmpty())
        }
    }
}
