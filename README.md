# Nexora

**Newest public preview — Windows and Android v1.2.0-alpha11.**

[**Download for Windows**](https://github.com/BatyLosika3000/Nexora/releases/download/v1.2.0-alpha11/Nexora-1.2.0-alpha11-Windows.zip) · [**Download for Android**](https://github.com/BatyLosika3000/Nexora/releases/download/v1.2.0-alpha11/Nexora-1.2.0-alpha11.apk) · [Release notes](https://github.com/BatyLosika3000/Nexora/releases/tag/v1.2.0-alpha11)

This is an experimental pre-release. In-app update testing is ongoing. The matching source and build instructions are included in the Windows ZIP; the repository's main branch and screenshots below describe the earlier public preview.

Local Android–Windows integration. No cloud account, paid relay or subscription is required for local features.

- Notifications and supported quick replies on the PC.
- Files in both directions using shared Wi-Fi, Wi-Fi Direct or a supported phone hotspot; Bluetooth for control and eligible small transfers.
- Clipboard and browser handoff, including video position where supported.
- Custom animated top panel, notification history and media controls, monitor and appearance settings.
- Russian and English UI.

## Screenshots

<p align="center">
  <img src="docs/screenshots/windows-main.webp" alt="Nexora Windows main window, notification history and quick reply" width="650">
</p>

**Top panel — file transfers and media controls**

![Archive preparation, media player, Wi-Fi receive progress and received file](docs/screenshots/panel-expanded.webp)

**Compact states**

![Success indicator, notification counter and compact media controls](docs/screenshots/panel-compact.webp)

The main window is an actual screenshot from Windows 1.1.24. Panel images are edited presentations based on actual screenshots, with desktop wallpaper replaced, UI enlarged for clarity and album art substituted.

**Android companion**

<p align="center">
  <img src="docs/screenshots/android-main.webp" alt="Nexora Android overview with connection, file transfer and clipboard controls" width="360">
</p>

![Android file received notification](docs/screenshots/android-notification.webp)

The Android overview is an actual screenshot; the notification preview has a neutral replacement background and personal home-screen content removed.

## Requirements
Windows 11 x64 (Windows 10 compatibility is not verified), Android 10+; Bluetooth and Wi-Fi adapters for Bluetooth mode. Local network mode also supports Ethernet PCs without Bluetooth or Wi-Fi adapters. Wi-Fi Direct depends on drivers and Android behavior. Browser handoff supports Chrome/Edge with the unpacked extension.

## Install / update
Download the Windows ZIP and Android APK from [Releases](https://github.com/BatyLosika3000/Nexora/releases). Keep the executable and native radio DLL together. Follow [START-EN.txt](START-EN.txt). The APK retains the previous Android application ID and signing certificate. Windows binaries are not Authenticode-signed; do not disable security software.

## Source and security
[Build instructions](BUILD.md) · [Security](SECURITY.md) · [Privacy](PRIVACY.md) · [Changelog](CHANGELOG.md) · [Русский](README.ru.md)

Nexora is distributed under the [MIT License](LICENSE). Third-party notices are in [source/windows/licenses](source/windows/licenses).

**Local network mode:** select Local network · QR on Windows and Local network (Wi-Fi / Ethernet) during Android setup. Both devices must be on the same accessible local network. No remote internet relay. This build requires physical testing.

In LAN mode Windows connects to the phone, even for incoming files. No firewall rules or Windows network profiles are modified. Optional manual phone IP is available in Nexora settings.

## Support the project

Nexora is free and open source. If you find it useful, you can optionally [support the developer via DonationAlerts](https://www.donationalerts.com/r/batylosika3000). Donations are not required to use any feature.
