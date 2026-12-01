package com.richard.tunnelkeeper

import android.content.Intent
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.selection.toggleable
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.unit.dp
import androidx.compose.ui.window.Dialog
import com.richard.tunnelkeeper.vpn.AppRouteMode
import com.richard.tunnelkeeper.vpn.AppRouting
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext

@Composable
internal fun AppRoutingDialog(onClose: () -> Unit) {
    val context = LocalContext.current
    val saved = remember { AppRouting.load(context) }
    var mode by rememberSaveable { mutableStateOf(saved.mode) }
    var selection by rememberSaveable { mutableStateOf(ArrayList(saved.packages)) }
    var search by rememberSaveable { mutableStateOf("") }
    var apps by remember { mutableStateOf<List<Pair<String, String>>?>(null) }
    LaunchedEffect(mode != AppRouteMode.ALL) {
        if (mode != AppRouteMode.ALL && apps == null) apps = withContext(Dispatchers.IO) {
            val pm = context.packageManager
            val launcher = Intent(Intent.ACTION_MAIN).addCategory(Intent.CATEGORY_LAUNCHER)
            val labels = pm.queryIntentActivities(launcher, 0)
                .distinctBy { it.activityInfo.packageName }
                .associate { it.activityInfo.packageName to it.loadLabel(pm).toString() }.toMutableMap()
            saved.packages.forEach { labels.putIfAbsent(it, it) }
            labels.toList().sortedBy { it.second.lowercase() }
        }
    }
    val shown = remember(apps, search) {
        apps.orEmpty().filter { it.first.contains(search, true) || it.second.contains(search, true) }
    }
    Dialog(onDismissRequest = onClose) {
        Surface(shape = MaterialTheme.shapes.large) {
            Column(Modifier.fillMaxWidth().padding(16.dp)) {
                Text("应用分流", style = MaterialTheme.typography.titleLarge)
                Text("对所有服务器生效。已连接时，全部断开并重连后应用。", style = MaterialTheme.typography.bodySmall)
                LazyColumn(Modifier.weight(1f, fill = false)) {
                    items(AppRouteMode.entries.toList()) { option ->
                        Row(Modifier.fillMaxWidth().selectable(mode == option, role = Role.RadioButton) { mode = option }
                            .heightIn(min = 44.dp), verticalAlignment = Alignment.CenterVertically) {
                            RadioButton(mode == option, onClick = null)
                            Spacer(Modifier.width(8.dp))
                            Text(option.label)
                        }
                    }
                    if (mode != AppRouteMode.ALL) {
                        item {
                            OutlinedTextField(search, { search = it }, singleLine = true,
                                label = { Text("搜索应用或包名") }, modifier = Modifier.fillMaxWidth())
                            Text("已选 ${selection.size} 个应用", style = MaterialTheme.typography.labelMedium)
                            if (apps == null) Text("正在读取应用…")
                            else if (shown.isEmpty()) Text("没有匹配的应用")
                        }
                        items(shown, key = { it.first }) { (name, label) ->
                            val checked = name in selection
                            Row(Modifier.fillMaxWidth().toggleable(checked, role = Role.Checkbox) {
                                selection = ArrayList(if (it) selection + name else selection - name)
                            }.padding(vertical = 6.dp), verticalAlignment = Alignment.CenterVertically) {
                                Checkbox(checked, onCheckedChange = null)
                                Spacer(Modifier.width(8.dp))
                                Column { Text(label); Text(name, style = MaterialTheme.typography.bodySmall) }
                            }
                        }
                    }
                }
                Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.End) {
                    TextButton(onClick = onClose) { Text("取消") }
                    TextButton(enabled = mode != AppRouteMode.INCLUDE || selection.isNotEmpty(), onClick = {
                        AppRouting(mode, selection.toSet()).save(context)
                        onClose()
                    }) { Text("保存") }
                }
            }
        }
    }
}
