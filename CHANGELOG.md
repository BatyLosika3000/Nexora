## Nexora 1.4.0

- Переподключение по локальной сети ускорено. Пока файл ждёт отправки, Windows повторяет запрос связи и ищет телефон одновременно с проверкой последнего адреса. Android быстрее повторяет попытки после сбоя.
- Экран ПК на телефоне с масштабированием и тачпадом. Для выделения коснитесь дважды и ведите палец, удерживая второе касание.
- Обмен фотографиями через буфер обмена.

Обновите обе части. На Windows распакуйте ZIP и оставьте EXE рядом с Nexora.Radio.dll. На Android установите APK поверх текущего приложения. При трансляции могут быть видны уведомления и окно Nexora. Перед показом закройте личные данные.

Реальное время восстановления зависит от Wi-Fi и ограничений фоновой работы Android. На физической паре устройств эта сборка ещё не проверена.

## English

Faster LAN recovery while waiting to send files, PC screen sharing with zoom and touchpad gestures, and clipboard image sharing. Update both devices. Keep the Windows executable and Nexora.Radio.dll together. Install the Android APK over the previous version. Notifications can be visible during screen sharing. Physical device validation is pending.

# Nexora 1.4.0-alpha8

- A second tap followed by movement starts a single drag without a preceding click.
- Use the selection shortcut to start a drag with one finger.
- Show the Nexora dashboard and notification surfaces in screen capture. Remote input into Nexora stays restricted.
- Retry transient capture failures without sending incomplete frames.
- Update both clients. Android versionCode 91. Hardware testing is pending.
# Nexora 1.4.0-alpha7

- Double-tap and hold the second contact to select text and drag with the left button.
- Release on lift, cancellation, input disconnect or watchdog timeout.
- Update changed screen regions, with full frames on resize and recovery.
- New touchpad feedback, shortcut menu and zoom indicator.
- Install Windows and Android together. Android versionCode 90.
# Nexora 1.4.0-alpha5

- Split pointer and screen traffic over two encrypted connections.
- Render the cursor locally. Merge pending pointer motion and anchor scrolling.
- Added a touchpad, zoom controls, full screen and three capture resolutions.
- Request capture exclusion for the private Windows notification surface.
- Install both parts. Android versionCode 88. Device validation is pending.
# Nexora 1.4.0-alpha4

- Replaced the Remote Apps mobile dashboard with interactive primary monitor sharing.
- Added manual clipboard image transfer in both directions. Received copies stay on disk.
- New PC consent is required. Previously paired devices can keep their pairing.
- Android versionCode 87. Install both builds together. Hardware testing is pending.
# 1.4.0-alpha3 (manual test)

- Reconnect idle LAN sessions on demand and replace stalled Android sockets.
  Log digest, recovery, route selection and TLS preparation separately.
- Keep Android receive banners at fixed window bounds during both animations.
- Show a paired-device, single-use permission prompt inside the PC dashboard.
- Traverse embedded document controls, check renderer ownership, add text input,
  find items across pages and select visible controls from a window image.
- Add an argument-free, signed Google Chrome entry for standing access.
- Android versionCode 86. Original signing certificate verified against alpha2.

# 1.4.0-alpha2 (manual test)

- Unblock dashboard close and add explicit full-exit action.
- Request high-density icons and avoid stretching small source art.
- Expand safe UIA traversal, display paged controls and partial-tree status.
- Replace PrintWindow with selected-window Windows Graphics Capture; report
  actionable failures and release the capture pool.
- Optional persistent opt-in for the authenticated paired phone, ordinary
  operations without repeated PC dialogs, revocable by owner; secure desktop
  and protected windows remain unsupported.
- Android versionCode 85; original signing certificate required.

# Changelog

## 1.4.0-alpha1

- Add per-session Remote Apps access, revocation from the PC, incremental views and lightweight media commands.
- Add native Windows UI Automation, Explorer, media and Chrome/Edge adapters, plus optional per-window viewing.
- Add the Android Remote Apps screen, signed as local.phonebridge with versionCode 84.
- Distribute test builds separately from the stable GitHub channel.

## 1.3.0

- Add seven optional phone indicators to the Windows dock with layout and colour settings, smooth icons and native-size percentage labels.
- Support low-energy BLE status and notification traffic and proximity-based Wi-Fi Direct preparation.
- Recover a stale LAN connection on demand before sending files, links or text to the same paired phone.
- Retry notification listener binding after Android package replacement and expose a reconnect action.
- Retain the Android package and signing certificate for upgrades to versionCode 83.

## 1.2.1

- Release the dashboard process on close while keeping tray services active.
- Send selected Android text, share image captions and accept content URIs for images and plain text.

## 1.2.0 — Windows x64 and Android

- A detail close button clears only the selected PC notification. Compact and expanded content now occupy separate animation phases.
- The dock reuses static graphics, releases frame buffers on collapse and reduces idle UI work. Android defers the application list, batch-renders rows and removes cancelled tasks from scheduled queues.
- Parallel LAN discovery, last successful address first, bounded reconnect delays and one-shot event hints with a tested polling fallback. Media cover acknowledgements avoid sending unchanged artwork on each heartbeat.
- Android can read a seekable document directly, buffer downloads and coalesce progress updates. The PC negotiates 22 KiB upload blocks on Bluetooth. A confirmed network failure permits one new upload with a fresh ID. Existing length, digest and peer checks still apply.
- Release-channel builds use version 1.2.0 and Android versionCode 79. Both clients include GitHub error diagnostics.


## 1.2.0 Alpha 12 — Windows and Android

- GitHub error details, direct verified release asset downloads and a Releases page shortcut. Windows respects configured static system proxies.
- Android guards update worker and activity lifecycle callbacks, records failed/interrupted checks and throttles automatic retries.
- Live GitHub repository and release metadata verified. Device-specific Android crash still requires physical-device confirmation.

## 1.2.0 Alpha 11 — Windows and Android

- Windows uses the dock material behind selectable message text and a dedicated Reply field. Hover, opening and list transitions use elapsed time and respect reduced motion.
- Android reports dismissed notification revisions over the paired link. Windows removes matching cards, actions and counters. A new post with a reused Android key survives delayed or repeated acknowledgements.
- Transfer receipt banners animate out of the phone camera and back. The editor can replay the transition. Android continues to show regular app notifications.
- Removed both player modes from the Android overlay and its editor. Windows retains media controls.

## 1.2.0 Alpha 10 — Windows and Android
- Independent 50–140% sizing for six dock modes. Windows display and language buttons, balanced settings columns.
- Android camera indicator editor and preview, seven indicator choices, 20 themes, optional floating player, inbox and progress cards.
- Android GitHub Releases checks, verified APK download and handoff to Android for installation.

## 1.2.0 Alpha 9 — Windows
- Six desktop preview modes with live editing and cancellation.
- Six additional window and dock palettes and a new palette selector.
- Optional periodic GitHub Releases checks, manual check, confirm-to-install, verified staging and restart.

## 1.2.0 Alpha 8 — Windows
- Integrated caption with drag, double-click, minimise, restore and close to tray.
- Shared dock lighting, rim, shadow, glow and connection line settings. Four effect presets and native colour pickers.
- Separate click-through shadow layer and preview of six dock states.
- Legacy appearance preferences remain valid. No Android changes.

## 1.2.0 Alpha 7 — Windows
- Independent dashboard themes, motion preference and interactive message sample.
- Orbit, Aurora and Dusk panel presets. Floating and edge-attached contours share the CPU and GPU geometry and pointer tests.
- Font-based measurement and clipped native selectable text with a smooth scroll thumb. Vector send and reply controls.
- Existing panel preferences are retained. The Android client is unchanged.

## 1.2.0 Alpha 6 — Windows
- Keep the Walk worker hidden and use one WebView2 dashboard for all internal pages, including appearance, pairing, browser extension, diagnostics and graphics.
- Dedicated content scrollbar, fixed navigation and header, scroll reset on page change.
- Live preview with transactional Save and Cancel. Cancel on leaving the editor or hiding/closing the dashboard.
- Request-matched anonymous-pipe IPC and graceful dashboard shutdown. Android 1.1.23 is unchanged.

## 1.2.0 Alpha 5 — Windows
- Wails and React dashboard with a collapsible sidebar, in-memory received history and grouped settings.
- Native tray, top panel and auxiliary dialogs. Requires WebView2 for the new window.

## 1.2.0 Alpha 4 — Windows
- Repaint the full window when switching between dashboard and settings.
- Rounded cards, gradient buttons, larger switches and compact navigation.
- Dark extension path and editable slider values for panel appearance.

## 1.2.0 Alpha 3 — Windows
- One dashboard for transfers, notifications and quick replies.
- Grouped settings, themed IP input and separate connection diagnostics.
- Mark local file alerts as seen when Downloads or the received-files folder is viewed in File Explorer.

## 1.2.0 Alpha 2 — Windows
- Compact transfer card with a single percentage and animated cancel control.
- Smooth exit for the last file badge, including deletion and the idle indicator.
- Crossfade drag targets, transfer progress, results and the returning panel.
- Retain the current visibility of each layer when reversing a transition.

## 1.2.0 Alpha 1 — Windows
- Hardware Direct2D / DirectComposition surface for the compact panel, media player and incoming banners.
- Tray menu selects CPU or GPU and reports average frame submission time.
- The history, reply editor, drop zone and desktop settings retain their existing renderers.
- Android 1.1.23 remains compatible.

## 1.1.25 — Windows test build
- Smooth fractional panel contours and keep the native window inside the glass rim.
- Collapse notification panels on outside click or after ten seconds of inactivity. Preserve unfinished replies.
- Remove header close buttons and retain individual dismissal and clear-all controls.
- Reconcile received-file cards with disk every three seconds and before opening the folder.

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
