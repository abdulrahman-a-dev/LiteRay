package app.literay.spike

import android.app.Activity
import android.content.Intent
import android.net.VpnService
import android.os.Bundle
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.runtime.*
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent

class MainActivity : ComponentActivity() {
    private var pending = ""
    private val perm = registerForActivityResult(androidx.activity.result.contract.ActivityResultContracts.StartActivityForResult()) {
        if (it.resultCode == Activity.RESULT_OK) startService(Intent(this, SpikeVpnService::class.java).putExtra("config", pending))
    }
    override fun onCreate(s: Bundle?) {
        super.onCreate(s)
        setContent { var th by remember { mutableIntStateOf(Prefs(this).theme) }
        LiteRayTheme(dark = if (th == 0) isSystemInDarkTheme() else th == 2) {
            App({ cfg ->
                pending = cfg; val i = VpnService.prepare(this@MainActivity)
                if (i != null) perm.launch(i) else startService(Intent(this@MainActivity, SpikeVpnService::class.java).putExtra("config", cfg))
            }, { startService(Intent(this@MainActivity, SpikeVpnService::class.java).setAction("stop")) }, { th = it })
        } }
    }
}
