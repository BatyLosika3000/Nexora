Nexora 1.1.24 Windows; Android remains 1.1.23.

# Build from source

Source locations: source/windows (Go, native C++/WinRT and Chrome/Edge extension); source/android (Java, Android resources).

## Windows x64
Install Go 1.26.12, llvm-mingw (UCRT x64) and C++/WinRT headers. For the release DLL used here, the toolchain was llvm-mingw 20261215 and C++/WinRT 3.0.260818.1-3 from MSYS2. In source/windows:

```sh
x86_64-w64-mingw32-windres -i nexora.rc -O coff -o resource.syso
x86_64-w64-mingw32-clang++ -std=c++20 -O2 -Wall -Wextra -I/path/to/clang64/include -shared -static radio/radio.cpp -o Nexora.Radio.dll -lwindowsapp -lruntimeobject -lole32 -luuid -lkernel32
go run ./radio/hashgen Nexora.Radio.dll radio_hash_windows.go
go mod verify
go test ./...
go test -race ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -buildvcs=false -trimpath -ldflags="-s -w -H windowsgui" -o Nexora-1.1.24.exe .
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go test -buildvcs=false -c -o windows-tests.exe .
node --test tests/browser.test.cjs
```

Regenerate the DLL hash whenever the native DLL changes. Keep the DLL next to the executable. On Windows run the compiled tests, including TestNativeRadioABI.

## Android
Install Android SDK API 35, build tools 35, JDK/ECJ, ZXing Core 3.5.3 (Maven coordinate com.google.zxing:core:3.5.3). Set ANDROID_JAR, LAMBDA_STUBS, ECJ and ZXING to the corresponding absolute file paths and add build-tools to PATH. From repository root:

```sh
mkdir -p out/classes out/dex
java -jar "$ECJ" -proc:none -source 1.8 -target 1.8 -bootclasspath "$ANDROID_JAR:$LAMBDA_STUBS" -classpath "$ZXING" -d out/classes source/android/*.java
(cd out/classes && jar cf ../classes.jar .)
d8 --lib "$ANDROID_JAR" --min-api 29 --output out/dex out/classes.jar "$ZXING"
aapt package -f -M source/android/AndroidManifest.xml -S source/android/res -A source/android/assets -I "$ANDROID_JAR" -F out/base.apk
(cd out/dex && zip -q ../base.apk classes.dex)
zipalign -f 4 out/base.apk out/aligned.apk
apksigner sign --ks /private/path/to/owner-keystore --out out/Nexora-1.1.23.apk out/aligned.apk
apksigner verify --verbose --print-certs out/Nexora-1.1.23.apk
```

Never commit a keystore or password. A different signing certificate requires uninstalling the previous APK; official updates require the original owner's private signing key. Application package ID remains local.phonebridge. Android JVM tests are in source/android/tests; they cover localization, palette, timing and video metadata. Windows/Android hardware integration requires manual testing.
