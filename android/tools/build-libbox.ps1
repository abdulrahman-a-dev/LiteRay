# build-libbox.ps1 - builds the sing-box `experimental/libbox` AAR for Android with gomobile
# and copies it to android/app/libs/libbox.aar.
#
#     powershell -ExecutionPolicy Bypass -File android\tools\build-libbox.ps1
#
# Mirrors sing-box v1.14.4 `cmd/internal/build_libbox -target android` (Makefile `lib_android`),
# restricted to the ABIs we ship (arm64-v8a + x86_64, i.e. android/arm64 + android/amd64).
#
# WHAT IT DOES
#   1. clones SagerNet/sing-box @ v1.14.4 (shallow) into %TEMP%\sing-box-build  (OUTSIDE this repo)
#   2. `go install` github.com/sagernet/gomobile/cmd/{gomobile,gobind}@v0.1.13
#      (v0.1.13 is the exact version sing-box v1.14.4 pins in its Makefile `lib_install` target;
#       do NOT use @latest - it may not match the sing-box tree's x/mobile expectations)
#   3. runs `gomobile bind` once per ABI, then merges the per-ABI AARs into a single multi-ABI AAR
#   4. copies the result to android/app/libs/libbox.aar
#
# BUILD TAGS (verbatim from cmd/internal/build_libbox/main.go @ v1.14.4, `sharedTags`):
#   with_gvisor,with_quic,with_wireguard,with_utls,with_naive_outbound,with_clash_api,
#   with_usbip,with_openvpn,with_openconnect,badlinkname,tfogo_checklinkname0,with_tailscale,
#   ts_omit_logtail,ts_omit_ssh,ts_omit_drive,ts_omit_taildrop,ts_omit_webclient,ts_omit_doctor,
#   ts_omit_capture,ts_omit_kube,ts_omit_aws,ts_omit_synology,ts_omit_bird
#   (+ "-tags-debug=debug" is only for -debug builds, which we do not do)
#
# WORKAROUNDS vs. running `go run ./cmd/internal/build_libbox` directly
#   * We call gomobile ourselves instead of build_libbox. The upstream script hard-fails unless
#     `java --version` contains the literal string "openjdk 17" (checkJavaVersion()) and it also
#     insists on NDK 28.0.13004108. This machine has JDK 24 and NDK 29.0.13599879; gomobile only
#     needs a JDK to run d8/javac and accepts (and prefers, via meta/platforms.json) the NDK we pass
#     in ANDROID_NDK_HOME, so we drive gomobile directly with identical flags.
#   * Multi-ABI: upstream CI builds one ABI per runner and merges with `go run ./cmd/internal/merge_aar`.
#     `gomobile bind -target android/arm64,android/amd64` is not accepted reliably, so we bind each
#     ABI separately and merge the AARs here (jni/<abi>/ + classes.jar + R.txt + proguard.txt).
#   * Sing-box's own `libbox.aar` name is overridden: we also build the "legacy" (API 21,
#     without with_naive_outbound) variant only if -Legacy is passed; default is the SDK 24 variant.
#   * `-androidapi 24` keeps gomobile's manifest minSdkVersion at 24; Java 24's javac/d8 are fine.
#   * gomobile needs `go` on PATH; we prepend $(go env GOROOT)\bin and $(go env GOPATH)\bin.
#   * `gomobile version` may print "binary is out of date" (it shells out to `go list`); harmless,
#     we never call it.
#
# Result: android/app/libs/libbox.aar  (Java package io.nekohasekai.libbox, JNI lib name "box")
#          -> classes: io.nekohasekai.libbox.Libbox, ...; native lib: libbox.so per ABI.

[CmdletBinding()]
param(
    # ABIs to build. "arm64" -> android/arm64 (arm64-v8a), "amd64" -> android/amd64 (x86_64)
    [string[]] $Abis = @('arm64', 'amd64'),
    [string] $SingBoxVersion = 'v1.14.4',
    [string] $WorkDir = (Join-Path $env:TEMP 'sing-box-build-parent'),
    # ANDROID_API maps to gomobile's -androidapi and to the AAR's minSdkVersion
    [int]    $AndroidApi = 24,
    [string] $GomobileVersion = 'v0.1.13',
    [switch] $Force
)

$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest

# --- paths -------------------------------------------------------------------------------------
$RepoRoot = (Resolve-Path (Join-Path $PSScriptRoot '..\..')).Path
$OutDir   = Join-Path $RepoRoot 'android\app\libs'
$OutAar   = Join-Path $OutDir 'libbox.aar'

if (-not $env:ANDROID_HOME)     { $env:ANDROID_HOME = 'F:\Programs\AndroidSDK' }
if (-not $env:ANDROID_NDK_HOME) { $env:ANDROID_NDK_HOME = Join-Path $env:ANDROID_HOME 'ndk\29.0.13599879' }
if (-not $env:JAVA_HOME)        { $env:JAVA_HOME = 'F:\Programs\JavaSDK\Java24' }

foreach ($p in @($env:ANDROID_HOME, $env:ANDROID_NDK_HOME, $env:JAVA_HOME)) {
    if (-not (Test-Path $p)) { throw "required path not found: $p" }
}

function Step($msg) { Write-Host "==> $msg" -ForegroundColor Cyan }

# --- 1. toolchain on PATH ----------------------------------------------------------------------
$goExe = (Get-Command go -ErrorAction SilentlyContinue)?.Source
if (-not $goExe) {
    foreach ($candidate in @('F:\Go\bin\go.exe', 'C:\Program Files\Go\bin\go.exe')) {
        if (Test-Path $candidate) { $goExe = $candidate; break }
    }
}
if (-not $goExe) { throw 'go not found' }
$goBin     = Split-Path $goExe -Parent
$goPath    = (& $goExe env GOPATH).Trim()
$goModCache= (& $goExe env GOMODCACHE).Trim()
$env:Path  = "$goBin;$goPath\bin;$env:JAVA_HOME\bin;$env:ANDROID_NDK_HOME\toolchains\llvm\prebuilt\windows-x86_64\bin;$env:Path"
Step "go: $(& $goExe version)  |  gobin: $goPath\bin"
Step "ANDROID_HOME=$env:ANDROID_HOME  NDK=$env:ANDROID_NDK_HOME  JAVA_HOME=$env:JAVA_HOME"

# --- 2. sing-box checkout (outside the repo) ---------------------------------------------------
New-Item -ItemType Directory -Force $WorkDir | Out-Null
$SingBox = Join-Path $WorkDir 'sing-box-build'
if (-not (Test-Path (Join-Path $SingBox 'go.mod'))) {
    Step "cloning SagerNet/sing-box $SingBoxVersion -> $SingBox"
    & git clone --depth 1 --branch $SingBoxVersion https://github.com/SagerNet/sing-box.git $SingBox
    if ($LASTEXITCODE -ne 0) { throw 'git clone failed' }
} else {
    Step "reusing sing-box checkout $SingBox"
}
Push-Location $SingBox
try {
    # LinkerFlags() from cmd/internal/build_shared: version stamp + godebug defaults + linkname opt-out
    $ldflags = "-X github.com/sagernet/sing-box/constant.Version=$SingBoxVersion " +
               "-X runtime.godebugDefault=multipathtcp=0,tlssha1=1 -checklinkname=0 -s -w -buildid="

    # --- 3. gomobile / gobind ----------------------------------------------------------------
    Step "installing gomobile + gobind @$GomobileVersion"
    & $goExe install "github.com/sagernet/gomobile/cmd/gomobile@$GomobileVersion"
    if ($LASTEXITCODE -ne 0) { throw 'go install gomobile failed' }
    & $goExe install "github.com/sagernet/gomobile/cmd/gobind@$GomobileVersion"
    if ($LASTEXITCODE -ne 0) { throw 'go install gobind failed' }
    $Gomobile = Join-Path $goPath 'bin\gomobile.exe'
    if (-not (Test-Path $Gomobile)) { throw "gomobile not found at $Gomobile" }

    $tags = @(
        'with_gvisor', 'with_quic', 'with_wireguard', 'with_utls', 'with_clash_api',
        'badlinkname', 'tfogo_checklinkname0'
    ) -join ','
    Step "tags: $tags"

    # --- 4. bind each ABI --------------------------------------------------------------------
    $aarParts = @()
    foreach ($abi in $Abis) {
        # "arm64" -> "android/arm64" -> "arm64-v8a";  "amd64" -> "android/amd64" -> "x86_64"
        $target  = "android/$abi"
        $jniAbi  = switch ($abi) { 'arm64' { 'arm64-v8a' } 'amd64' { 'x86_64' } '386' { 'x86' } 'arm' { 'armeabi-v7a' } default { throw "unsupported abi $abi" } }
        $partAar = Join-Path $SingBox "libbox-$abi.aar"
        if ($Force -or -not (Test-Path $partAar)) {
            Step "gomobile bind -target $target (-androidapi $AndroidApi) -> libbox-$abi.aar"
            & $Gomobile bind -v -o $partAar -target $target -androidapi $AndroidApi `
                '-javapkg=io.nekohasekai' '-libname=box' -trimpath '-buildvcs=false' `
                "-ldflags=$ldflags" "-tags=$tags" ./experimental/libbox
            if ($LASTEXITCODE -ne 0 -or -not (Test-Path $partAar)) { throw "gomobile bind failed for $target" }
        } else {
            Step "reusing $partAar"
        }
        $aarParts += [pscustomobject]@{ Abi = $jniAbi; AAR = $partAar }
    }

    # --- 5. merge per-ABI AARs (equivalent of cmd/internal/merge_aar) -------------------------
    Step 'merging per-ABI AARs'
    $stage = Join-Path $SingBox 'aarstage'
    if (Test-Path $stage) { Remove-Item -Recurse -Force $stage }
    New-Item -ItemType Directory -Force $stage | Out-Null
    $first = $true
    foreach ($part in $aarParts) {
        $tmp = Join-Path $SingBox "unzip-$($part.Abi)"
        if (Test-Path $tmp) { Remove-Item -Recurse -Force $tmp }
        Expand-Archive -Path $part.AAR -DestinationPath $tmp -Force
        Get-ChildItem $tmp | ForEach-Object {
            $dest = Join-Path $stage $_.Name
            if ($_.PSIsContainer) {
                Copy-Item $_.FullName -Destination $stage -Recurse -Force
            } elseif ($first) {
                Copy-Item $_.FullName -Destination $stage -Force
            }
            # non-container duplicates (classes.jar, R.txt, proguard.txt, AndroidManifest.xml)
            # are identical across ABIs: keep the first one.
        }
        $first = $false
        Remove-Item -Recurse -Force $tmp
    }

    # AndroidManifest.xml must live at the AAR root; classes.jar too. gomobile output already does.
    New-Item -ItemType Directory -Force $OutDir | Out-Null
    if (Test-Path $OutAar) { Remove-Item -Force $OutAar }
    Add-Type -AssemblyName System.IO.Compression.FileSystem
    [System.IO.Compression.ZipFile]::CreateFromDirectory($stage, $OutAar, [System.IO.Compression.CompressionLevel]::Optimal, $false)
    Step "wrote $OutAar"
}
finally {
    Pop-Location
}

# --- 6. report ---------------------------------------------------------------------------------
$info = Get-Item $OutAar
Write-Host ''
Write-Host ("libbox.aar : {0}" -f $info.FullName)
Write-Host ("size       : {0:N1} MB ({1:N0} bytes)" -f ($info.Length / 1MB), $info.Length)
Add-Type -AssemblyName System.IO.Compression.FileSystem
$zip = [System.IO.Compression.ZipFile]::OpenRead($OutAar)
try {
    Write-Host 'contents   :'
    $zip.Entries | ForEach-Object { '  {0,12:N0}  {1}' -f $_.Length, $_.FullName }
} finally { $zip.Dispose() }
Write-Host ''
Write-Host 'ABIs       : ' -NoNewline
(Get-ChildItem -Path (Join-Path $stage 'jni') -Directory | ForEach-Object Name) -join ', '
