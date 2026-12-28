# Changelog

## 1.1.24 — Windows / browser setup
- Repair missing or outdated bundled extension files when Nexora starts.
- Auto-register the stable installed executable for Chrome and Edge in both registry views for the current user.
- Guided browser setup opens the selected extension page and copies the persistent folder path; browser confirmation remains required.
- Avoid launching an archived build from a stale tray startup command.
- No changes to Android 1.1.23 or the transport protocol.

## 1.1.23 — dual-mode LAN test candidate
- Preserve Bluetooth + Wi-Fi mode and add Wi-Fi/Ethernet-only operation without Bluetooth.
- Initiate LAN control and both file transfer directions from Windows to Android, without new Windows inbound TCP listeners or firewall/profile modification.
- Authenticated UDP search and optional phone IPv4 hint in Nexora settings.
- Preserve pairing on same-mode updates and retain unlimited file size subject to storage/filesystem constraints.
- Go tests (including race and reverse TLS transfers), browser and Android JVM tests passed; physical devices still need testing.

## 1.1.22 — LAN test candidate
- Opt-in QR pairing over local IPv4, including PCs connected via Ethernet with no Bluetooth or Wi-Fi adapter.
- Local TCP control uses existing authenticated AES-GCM frames; authenticated UDP discovery can recover changed local IPv4 addresses.
- Files use pinned TLS 1.3 over the common LAN, irrespective of size; Bluetooth and Wi-Fi Direct are not used in LAN mode.
- Android can operate without Bluetooth permission in LAN mode. Existing Bluetooth pairing remains compatible.
- Physical device and firewall tests pending.

## 1.1.21 — security release candidate
- Removed diagnostic ADB-only Android components from the public build.
- Replaced home-network addresses in test fixtures with illustrative private addresses.
- Authenticated Wi-Fi transfer sockets before entering the transfer worker, with bounded parallel handshakes and a deadline.
- Bounded unauthenticated Bluetooth and local browser IPC connections.
- Check available space before Windows reception and during Android upload preparation. No new file-size cap.
- Require explicit URI read permission for external Android file shares, reject own folder descriptor and filter obscured touches on the file-send button.
- Android now declares minimum API 29 (Android 10) to match the MediaStore.Downloads implementation.
- Kept the APK signing certificate and pairing protocol; applied version 1.1.22 to Android, Windows and browser extension.

## 1.1.20
Russian/English localization on Windows and Android, browser localization.
