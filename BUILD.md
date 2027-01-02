Nexora 1.4.0 Windows x64 and Android, versionCode 92.

The percentage label is rasterized at native device size using Open Sans Semibold outlines, shared by runtime and preview. Font source and license: source/windows/fonts/README.md and source/windows/licenses/Open-Sans-Apache-2.0.txt.

The React bundle is included. To rebuild it from source/windows run npm ci and then npx esbuild app.jsx --bundle --minify --outfile=frontend/app.js. The Wails window runs as a child process. The legacy window remains hidden. The child process uses anonymous pipes and is closed when the tray app exits.
# Build from source

Source locations: source/windows (Go, native C++/WinRT and Chrome/Edge extension); source/android (Java, Android resources).

## Windows x64
Install Go 1.26.12, llvm-mingw (UCRT x64) and C++/WinRT headers. For the release DLL used here, the toolchain was llvm-mingw 20261215 and C++/WinRT 3.0.260818.1-3 from MSYS2. In source/windows:

```sh
x86_64-w64-mingw32-windres -i nexora.rc -O coff -o resource.syso
x86_64-w64-mingw32-clang++ -std=c++20 -O2 -Wall -Wextra -I/path/to/clang64/include -ffile-prefix-map=/path/to/clang64/include=include -shared -static radio/radio.cpp graphics/panel.cpp graphics/explorer.cpp remote/native.cpp remote/music.cpp -o Nexora.Radio.dll -luser32 -lshell32 -loleaut32 -ldcomp -ld2d1 -ld3d11 -lwindowsapp -lruntimeobject -lole32 -luuid -lkernel32 -lwtsapi32 -ldwmapi -lgdi32 -ladvapi32 -lwintrust -lcrypt32
go run ./radio/hashgen Nexora.Radio.dll radio_hash_windows.go
go mod verify
go test ./...
go test -race ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -tags production -buildvcs=false -trimpath -ldflags="-s -w -H windowsgui" -o Nexora-1.4.0.exe .
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go test -tags production -buildvcs=false -c -o windows-tests.exe .
node --test tests/*.test.cjs
```

Optional dashboard regression check (Linux or Windows with Python Playwright and a Chromium executable): generate a fixture with NEXORA_PREVIEW_FIXTURE set to an absolute PNG path and run go test -run "TestDashboardPreviewAllModes|TestDockStates" -count=1. Set DOCK_SAMPLE to another PNG path for the player fixture during generation and testing. Use the same variable and NEXORA_TEST_CHROMIUM pointing to Chromium when running python tests/dashboard_ui_test.py. The UI test uses a mock bridge.

Regenerate the DLL hash whenever the native DLL changes. Keep the DLL next to the executable. On Windows run the compiled tests, including TestNativeRadioABI and TestPanelDevice on a Windows desktop with hardware D3D11.

## Android
Install Android SDK API 35, build tools 35, JDK/ECJ, ZXing Core 3.5.3 (Maven coordinate com.google.zxing:core:3.5.3). Set ANDROID_JAR, LAMBDA_STUBS, ECJ and ZXING to the corresponding absolute file paths and add build-tools to PATH. From repository root:

```sh
mkdir -p out/classes out/dex
java -jar "$ECJ" -proc:none -source 1.8 -target 1.8 -bootclasspath "$ANDROID_JAR:$LAMBDA_STUBS" -classpath "$ZXING" -d out/classes source/android/*.java
(cd out/classes && jar cf ../classes.jar .)
d8 --lib "$ANDROID_JAR" --min-api 29 --output out/dex out/classes.jar "$ZXING"
aapt package -f -M source/android/AndroidManifest.xml -S source/android/res -I "$ANDROID_JAR" -F out/base.apk
(cd out/dex && zip -q ../base.apk classes.dex)
zipalign -f 4 out/base.apk out/aligned.apk
apksigner sign --ks /private/path/to/owner-keystore --out out/Nexora-1.4.0.apk out/aligned.apk
apksigner verify --verbose --print-certs out/Nexora-1.4.0.apk
```

Keep the keystore and its password outside the project. Official updates require the original signing key. Application package ID remains local.phonebridge. Android JVM tests are in source/android/tests; they cover dismissal queue replay, camera motion, localization, palette, timing and video metadata. Windows/Android hardware integration requires manual testing.

## Regression and interoperability checks

From the package root after building the Java classes, run these steps using a JDK and ECJ. Use the same Android boot class path as the main build. The interop test launches a local JVM peer using pipes and an ephemeral test pairing. The phone framing class runs unchanged.

    mkdir -p out/tests
    java -jar "$ECJ" -proc:none -source 1.8 -target 1.8 -bootclasspath "$ANDROID_JAR:$LAMBDA_STUBS" -classpath "out/classes:$ZXING" -d out/tests source/android/Palette.java source/android/tests/*.java
    export NEXORA_JAVA_CP="$PWD/out/tests:$PWD/out/classes"
    for test in ListenerRecovery GattFrames SharedText UpdatePolicy CameraFlight DismissQueue ReleaseVersion Palette Language VideoPosition RadioTiming LanLink TransferProgress LanPulse UploadSource StableUpgrade RemotePolicy RemoteVisual LanHandoff
    do
        java -cp "$NEXORA_JAVA_CP:$ANDROID_JAR:$ZXING" "local.phonebridge.${test}Test" || exit 1
    done
    (cd source/windows && go test -count=1 -run 'TestRemote|TestPhone|TestNearArrivalThenFastTransfer|TestBleJavaInterop|TestAndroidDataPath|TestUploadInterruptedThenNewOffer|TestRetryAfterBrokenWiFi' -v)

These shell examples use POSIX paths. Set NEXORA_TEST_ARCHIVE to the absolute path of the finished ZIP to run TestPackagedUpdate. Never put signing keys inside the package.


## Screen protocol and regression tests

Run the following from source/windows after setting NEXORA_JAVA_CP above.
Use a JDK 17+ compiler for the optional test-only TLS peer.

    mkdir -p ../../out/probe
    javac -d ../../out/probe tests/WifiProbe.java
    export PB_PROBE="$PWD/../../out/probe"
    export NEXORA_TEST_EXE="$PWD/../../Nexora-1.4.0.exe"
    export NEXORA_TEST_DLL="$PWD/../../Nexora.Radio.dll"
    export NEXORA_TEST_ARCHIVE="/absolute/path/Nexora-1.4.0-Windows.zip"
    go test -count=1 -v ./...
    go test -count=1 -race ./...
    node --test tests/*.test.cjs
    python3 tests/remote_video_test.py
    python3 tests/remote_navigation_test.py

Set NEXORA_TEST_CHROMIUM for the Playwright media check. Navigation uses local Chromium pages. Media uses a local audio
fixture and an extension API adapter. The optional tests/remote_chrome_test.py
requires Chrome for Testing, an isolated Linux profile and permission to use
local IPC. Set NEXORA_CHROME to that binary. This test uses a disposable host.

For an opt-in, read-only Windows smoke test, put the compiled windows-tests.exe
next to its matching Nexora.Radio.dll. Run this in PowerShell in that folder.

    $env:NEXORA_REMOTE_CHECK = '1'
    .\windows-tests.exe -test.run '^TestRemoteWindowsReadOnly$' -test.v
    Remove-Item Env:NEXORA_REMOTE_CHECK

Switch within five seconds to an unlocked, non-elevated Explorer window showing
a local test folder. Repeat for Calculator, a browser and applications such as
VLC, 7-Zip and Notepad++. Counts are logged without paths or labels. This probe
does not exercise the paired client, command execution or the browser bridge.
Use CHECKS-RU.txt for the two-device checklist.

## Portable C++ checks

From source/windows with a C++20 compiler, run each file as a separate test.

    for src in remote/tests/*.cpp tests/frame_geometry_test.cpp
    do
        g++ -std=c++20 -Wall -Wextra "$src" -o /tmp/nexora-check && /tmp/nexora-check || exit 1
    done

These exercise classification, budget limits and geometry. Live Windows UI
Automation providers, the signed Chrome installation and WGC require Windows.
