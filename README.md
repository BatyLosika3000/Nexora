# Nexora

**Newest public preview — Windows and Android v1.2.0-alpha11.**

[**Download for Windows**](https://github.com/BatyLosika3000/Nexora/releases/download/v1.2.0-alpha11/Nexora-1.2.0-alpha11-Windows.zip) · [**Download for Android**](https://github.com/BatyLosika3000/Nexora/releases/download/v1.2.0-alpha11/Nexora-1.2.0-alpha11.apk) · [Release notes](https://github.com/BatyLosika3000/Nexora/releases/tag/v1.2.0-alpha11)

This is an experimental pre-release. In-app update testing is ongoing. The matching source and build instructions are included in the Windows ZIP; the repository's main branch contains the earlier public preview source. Screenshots below are real frames from both Alpha 11 applications.

Local Android–Windows integration. No cloud account, paid relay or subscription is required for local features.

- Notifications and supported quick replies on the PC.
- Files in both directions using shared Wi-Fi, Wi-Fi Direct or a supported phone hotspot; Bluetooth for control and eligible small transfers.
- Clipboard and browser handoff, including video position where supported.
- Custom animated top panel, notification history and media controls, monitor and appearance settings.
- Russian and English UI.

## Screenshots — v1.2.0-alpha11

Real frames from Windows and Android screen recordings. Desktop backgrounds, file icons and system status details have been cropped or obscured.

**Windows — themes and animated top dock**

<p align="center">
  <img src="docs/screenshots/recorded-win-themes.webp" alt="Windows theme and appearance settings" width="780">
</p>

<p align="center">
  <img src="docs/screenshots/recorded-win-dock.webp" alt="Top dock notification preview and sizing" width="420">
  <img src="docs/screenshots/recorded-win-effects.webp" alt="Top dock glass and glow effects" width="420">
</p>

<p align="center">
  <img src="docs/screenshots/recorded-win-player.webp" alt="Media controls and dock size settings" width="780">
</p>

**Android — camera indicator and notification cards**

<p align="center">
  <img src="docs/screenshots/recorded-android-themes.webp" alt="Android appearance themes" width="310">
  <img src="docs/screenshots/recorded-android-camera.webp" alt="Camera-ring customization preview" width="310">
</p>

<p align="center">
  <img src="docs/screenshots/recorded-android-card.webp" alt="Camera indicator and notification card preview" width="650">
</p>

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
