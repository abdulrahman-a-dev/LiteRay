package app.literay.spike

import android.app.Notification
import app.literay.R
import android.app.NotificationChannel
import android.app.NotificationManager
import android.content.Intent
import android.net.ConnectivityManager
import android.net.VpnService
import android.os.ParcelFileDescriptor
import io.nekohasekai.libbox.*
import java.net.NetworkInterface as JNetIf

private class Strs(private val l: List<String>) : StringIterator {
    private var i = 0
    override fun hasNext() = i < l.size
    override fun len() = l.size
    override fun next() = l[i++]
}

private fun RoutePrefixIterator.forEach(f: (RoutePrefix) -> Unit) { while (hasNext()) f(next()) }

/** Phase-1 spike: runs a user-supplied sing-box JSON (with a tun inbound) through libbox. */
class SpikeVpnService : VpnService(), PlatformInterface, CommandServerHandler {
    private var server: CommandServer? = null
    private var tun: ParcelFileDescriptor? = null
    private var client: CommandClient? = null

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        if (intent?.action == "stop") { stop(); return START_NOT_STICKY }
        val config = intent?.getStringExtra("config") ?: return START_NOT_STICKY
        startForeground(1, notification())
        Thread {
            try {
                val o = SetupOptions()
                o.basePath = filesDir.path; o.workingPath = filesDir.path; o.tempPath = cacheDir.path
                Libbox.setup(o)
                Libbox.checkConfig(config)
                server = Libbox.newCommandServer(this, this).also { it.start(); it.startOrReloadService(config, OverrideOptions()) }
                Status.msg = "connected"
                try {
                    val opts = CommandClientOptions()
                    opts.addCommand(Libbox.CommandStatus)
                    opts.setStatusInterval(1_000_000_000L)
                    val handler = object : CommandClientHandler {
                        override fun writeStatus(s: StatusMessage) {
                            Status.up = s.uplink
                            Status.down = s.downlink
                            Status.upTotal = s.uplinkTotal
                            Status.downTotal = s.downlinkTotal
                            Status.conns = s.connectionsIn + s.connectionsOut
                        }
                        override fun clearLogs() {}
                        override fun connected() {}
                        override fun disconnected(message: String) {}
                        override fun initializeClashMode(modes: StringIterator, current: String) {}
                        override fun setDefaultLogLevel(level: Int) {}
                        override fun updateClashMode(mode: String) {}
                        override fun writeConnectionEvents(e: ConnectionEvents) {}
                        override fun writeGroups(g: OutboundGroupIterator) {}
                        override fun writeLogs(l: LogIterator) {}
                        override fun writeOutbounds(o: OutboundGroupItemIterator) {}
                    }
                    client = Libbox.newCommandClient(handler, opts)
                    client?.connect()
                } catch (e: Throwable) { /* counters are best-effort */ }
            } catch (e: Throwable) { Status.msg = "error: $e"; stop() }
        }.start()
        return START_NOT_STICKY
    }

    private fun stop() {
        try { client?.disconnect() } catch (_: Throwable) {}
        client = null
        Status.up = 0L; Status.down = 0L; Status.upTotal = 0L; Status.downTotal = 0L; Status.conns = 0
        runCatching { server?.closeService(); server?.close() }
        server = null; tun?.close(); tun = null
        stopForeground(STOP_FOREGROUND_REMOVE); stopSelf()
        if (!Status.msg.startsWith("error")) Status.msg = "stopped"
    }

    private fun notification(): Notification {
        val nm = getSystemService(NotificationManager::class.java)
        nm.createNotificationChannel(NotificationChannel("vpn", "VPN", NotificationManager.IMPORTANCE_LOW))
        return Notification.Builder(this, "vpn").setContentTitle("LiteRay spike").setSmallIcon(R.drawable.ic_stat_vpn).build()
    }

    // --- PlatformInterface ---
    override fun openTun(o: TunOptions): Int {
        val b = Builder().setSession("LiteRay").setMtu(o.mtu)
        o.inet4Address.forEach { b.addAddress(it.address(), it.prefix()) }
        o.inet6Address.forEach { b.addAddress(it.address(), it.prefix()) }
        if (o.autoRoute) {
            b.addDnsServer(o.dnsServerAddress.next())
            val r4 = o.inet4RouteAddress; var any = false
            r4.forEach { b.addRoute(it.address(), it.prefix()); any = true }
            if (!any) b.addRoute("0.0.0.0", 0)
            val r6 = o.inet6RouteAddress; any = false
            r6.forEach { b.addRoute(it.address(), it.prefix()); any = true }
            if (!any) b.addRoute("::", 0)
        }
        val inc = o.includePackage; while (inc.hasNext()) b.addAllowedApplication(inc.next())
        val exc = o.excludePackage; while (exc.hasNext()) b.addDisallowedApplication(exc.next())
        b.addDisallowedApplication(packageName)
        tun = b.establish() ?: error("establish() returned null (VPN permission missing?)")
        return tun!!.fd
    }
    override fun usePlatformAutoDetectInterfaceControl() = true
    override fun autoDetectInterfaceControl(fd: Int) { protect(fd) }
    private var netCb: ConnectivityManager.NetworkCallback? = null
    // Underlying (non-VPN) network: activeNetwork would be our own tun once it is up.
    private fun underlying(cm: ConnectivityManager): android.net.Network? = cm.allNetworks.filter {
        val c = cm.getNetworkCapabilities(it)
        c != null && c.hasCapability(android.net.NetworkCapabilities.NET_CAPABILITY_INTERNET) && !c.hasTransport(android.net.NetworkCapabilities.TRANSPORT_VPN)
    }.maxByOrNull {
        val c = cm.getNetworkCapabilities(it)!!
        (if (c.hasCapability(android.net.NetworkCapabilities.NET_CAPABILITY_VALIDATED)) 2 else 0) + (if (c.hasTransport(android.net.NetworkCapabilities.TRANSPORT_WIFI)) 1 else 0)
    }
    override fun startDefaultInterfaceMonitor(l: InterfaceUpdateListener) {
        val cm = getSystemService(ConnectivityManager::class.java)
        var last: String? = null
        fun push() {
            val n = underlying(cm)
            val name = n?.let { cm.getLinkProperties(it)?.interfaceName }
            if (name == last && last != null) return // onCapabilitiesChanged fires on every signal-strength change; don't make the core re-check routes for nothing
            last = name
            if (name == null) l.updateDefaultInterface("", -1, false, false)
            else l.updateDefaultInterface(name, JNetIf.getByName(name)?.index ?: 0, false, false)
        }
        push()
        val cb = object : ConnectivityManager.NetworkCallback() {
            override fun onAvailable(n: android.net.Network) = push()
            override fun onLost(n: android.net.Network) = push()
            override fun onCapabilitiesChanged(n: android.net.Network, c: android.net.NetworkCapabilities) = push()
        }
        netCb = cb
        cm.registerNetworkCallback(android.net.NetworkRequest.Builder().addCapability(android.net.NetworkCapabilities.NET_CAPABILITY_INTERNET).addCapability(android.net.NetworkCapabilities.NET_CAPABILITY_NOT_VPN).build(), cb)
    }
    override fun closeDefaultInterfaceMonitor(l: InterfaceUpdateListener) {
        netCb?.let { getSystemService(ConnectivityManager::class.java).unregisterNetworkCallback(it) }; netCb = null
    }
    private fun ifIndex(name: String): Int = JNetIf.getByName(name)?.index
        ?: try { java.io.File("/sys/class/net/$name/ifindex").readText().trim().toInt() } catch (e: Exception) { 0 }
    // From ConnectivityManager, not java.net.NetworkInterface: netlink is blocked for apps on Android 11+.
    override fun getInterfaces(): NetworkInterfaceIterator {
        val cm = getSystemService(ConnectivityManager::class.java)
        val list = cm.allNetworks.mapNotNull { n ->
            val lp = cm.getLinkProperties(n) ?: return@mapNotNull null
            val name = lp.interfaceName ?: return@mapNotNull null
            io.nekohasekai.libbox.NetworkInterface().also { r ->
                r.index = ifIndex(name); r.name = name
                r.mtu = if (android.os.Build.VERSION.SDK_INT >= 29 && lp.mtu > 0) lp.mtu else 1500
                r.addresses = Strs(lp.linkAddresses.map { a -> a.address.hostAddress!!.substringBefore('%') + "/" + a.prefixLength })
                r.dnsServer = Strs(lp.dnsServers.map { d -> d.hostAddress!!.substringBefore('%') }); r.gateway = Strs(emptyList())
                val c = cm.getNetworkCapabilities(n)
                // Go net.Flags: Up=1 Broadcast=2 PointToPoint=8 Multicast=16 Running=32 (unset flags = "down", core drops it)
                r.flags = if (c?.hasTransport(android.net.NetworkCapabilities.TRANSPORT_VPN) == true) 1 or 8 or 16 or 32 else 1 or 2 or 16 or 32
                r.type = when {
                    c == null -> Libbox.InterfaceTypeOther
                    c.hasTransport(android.net.NetworkCapabilities.TRANSPORT_WIFI) -> Libbox.InterfaceTypeWIFI
                    c.hasTransport(android.net.NetworkCapabilities.TRANSPORT_CELLULAR) -> Libbox.InterfaceTypeCellular
                    c.hasTransport(android.net.NetworkCapabilities.TRANSPORT_ETHERNET) -> Libbox.InterfaceTypeEthernet
                    else -> Libbox.InterfaceTypeOther
                }
                r.metered = c?.hasCapability(android.net.NetworkCapabilities.NET_CAPABILITY_NOT_METERED) == false
            }
        }
        val it = list.iterator()
        return object : NetworkInterfaceIterator {
            override fun hasNext() = it.hasNext()
            override fun next() = it.next()
        }
    }
    override fun underNetworkExtension() = false
    override fun includeAllNetworks() = false
    override fun clearDNSCache() {}
    override fun readWIFIState(): WIFIState? = null
    override fun localDNSTransport(): LocalDNSTransport? = null
    override fun registerMyInterface(name: String) {}
    override fun findConnectionOwner(p: Int, s: String, sp: Int, d: String, dp: Int): ConnectionOwner = error("unsupported")
    override fun sendNotification(n: io.nekohasekai.libbox.Notification) {}
    override fun cancelNotification(a: String, b: Int) {}
    override fun startNeighborMonitor(l: NeighborUpdateListener) {}
    override fun closeNeighborMonitor(l: NeighborUpdateListener) {}
    override fun usePlatformBridge() = false
    override fun createBridge(o: BridgeOptions): BridgeSession = error("unsupported")
    override fun usePlatformShell() = false
    override fun checkPlatformShell() {}
    override fun openShellSession(u: PlatformUser, a: String, b: StringIterator, c: String, d: Int, e: Int): ShellSession = error("unsupported")
    override fun lookupUser(n: String): PlatformUser = error("unsupported")
    override fun lookupSFTPServer(): String = error("unsupported")
    override fun readSystemSSHHostKey(): String = error("unsupported")
    override fun tailscaleHostname() = ""

    // --- CommandServerHandler ---
    override fun serviceStop() { stop() }
    override fun serviceReload() {}
    override fun getSystemProxyStatus(): SystemProxyStatus = SystemProxyStatus()
    override fun setSystemProxyEnabled(e: Boolean) {}
    override fun connectSSHAgent(): Int = error("unsupported")
    override fun triggerNativeCrash() {}
    override fun writeDebugMessage(m: String) { android.util.Log.d("libbox", m) }
}

object Status {
    @Volatile var msg = "idle"
    @Volatile var up = 0L
    @Volatile var down = 0L
    @Volatile var upTotal = 0L
    @Volatile var downTotal = 0L
    @Volatile var conns = 0
}
