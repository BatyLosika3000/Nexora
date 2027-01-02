<p align="center">
  <img src="source/android/res/mipmap-xxxhdpi/ic_launcher.png" width="100" alt="Nexora logo">
</p>
<h1 align="center">Nexora</h1>
<p align="center"><strong>Your Android phone and Windows PC. One connected workspace.</strong></p>
<p align="center">Free and open source · Local connection · No subscriptions</p>

<p align="center">
  <a href="https://github.com/BatyLosika3000/Nexora/releases/download/v1.4.0/Nexora-1.4.0-Windows.zip"><strong>↓ Download Windows</strong></a>
  &nbsp;·&nbsp;
  <a href="https://github.com/BatyLosika3000/Nexora/releases/download/v1.4.0/Nexora-1.4.0.apk"><strong>↓ Download Android</strong></a>
  &nbsp;·&nbsp;
  <a href="https://github.com/BatyLosika3000/Nexora/releases/tag/v1.4.0">Release notes</a>
  &nbsp;·&nbsp;
  <a href="README.ru.md">Русский</a>
</p>

<p align="center"><strong>v1.4.0</strong> · Stable release · Windows 11 x64 · Android 10+</p>

**New** · Faster LAN recovery during file transfers, PC screen sharing with touchpad controls, and clipboard image transfer.

> **Upgrade to 1.4.0** from Windows 1.2.0-alpha9 or Android 1.2.0-alpha10 and later through Settings → Updates on each device.

### Phone status in the top dock

Open the top dock appearance editor and select Phone. Choose which indicators to show, arrange them and save. They are hidden by default.

![Dock preview with Wi-Fi, 67% battery, lock and notification indicators](docs/screenshots/dock-phone-130.png)

## See Nexora in action

<p align="center">
  <a href="https://github.com/BatyLosika3000/Nexora/releases/download/v1.2.0-alpha11/Nexora-demo.mp4">
    <img src="docs/media/demo-cover.webp" alt="Watch the 32-second Nexora Windows and Android demo" width="860">
  </a>
</p>

<p align="center">
  <a href="https://github.com/BatyLosika3000/Nexora/releases/download/v1.2.0-alpha11/Nexora-demo.mp4"><strong>▶ Watch the demo (MP4 · 32 seconds)</strong></a>
</p>

## What you can do

| Feature | Experience |
| --- | --- |
| **File sharing** | Send files in both directions over local Wi-Fi, Wi-Fi Direct or supported hotspot connections. |
| **Notifications** | See Android notifications on Windows and send supported quick replies. |
| **Browser handoff** | Continue supported links and videos between your devices. |
| **Clipboard** | Share text between Android and Windows. |
| **Media controls** | Manage phone playback and see its controls on the animated top dock. |
| **Personalization** | Customize themes, glass effects, animation, sizes and camera indicators. |

No cloud account or external relay is required for local features. Interfaces are available in English and Russian.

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

**Local network mode.** Select Local network · QR on Windows and Local network (Wi-Fi / Ethernet) during Android setup. Both devices must be on the same accessible local network. No remote internet relay. This build requires physical testing.

In LAN mode Windows connects to the phone, even for incoming files. No firewall rules or Windows network profiles are modified. Optional manual phone IP is available in Nexora settings.

## Support the project

Nexora is free and open source. If you find it useful, you can optionally [support the developer via DonationAlerts](https://www.donationalerts.com/r/batylosika3000). Donations are not required to use any feature.
