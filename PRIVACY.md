# Privacy

Nexora implements local device-to-device features without a project-operated cloud account, telemetry collector, or relay. The OS, browser and source apps may have their own network behavior. Opening a shared web link contacts that website.

Data used by enabled features: pairing credentials, device names, network addresses, notifications and quick replies, media metadata, text/clipboard, links and received files. Pairing keys are protected using OS facilities; ordinary received content and local history are not necessarily encrypted at rest by Nexora. Access depends on your operating system and permissions. Grant only the features you need. Revoking permission or unpairing stops the relevant access but does not delete already saved files.

Diagnostic information can contain filenames and private network details; redact before sharing.

While a received-file notification exists, Nexora checks locally whether the active File Explorer tab shows Downloads or its PhoneBridge subfolder. It compares folder paths without reading folder contents or storing browsing history. The check stops when the last received-file notification is dismissed.

The dashboard stores the selected window theme and animation preference in local WebView2 storage. The message preview uses built-in sample text.


Windows checks the public GitHub repository and releases API shortly after startup and every six hours by default. This can be disabled in Settings → Updates. Manual checks are available. GitHub receives the IP address, versioned user agent and normal network metadata. A confirmed download also contacts GitHub asset servers. The updater does not send files, pairing keys, device names, clipboard data or notification content.


Android checks the same GitHub repository on launch when due and periodically when scheduled by Android. The setting is optional. GitHub receives the IP address and Nexora-Android user agent. Downloads require a user action. A read-only URI grants the installer access to one verified APK in app-private cache. No pairing or personal files are uploaded.

Android can show incoming file names and shared links on the unlocked phone. File names can be hidden. Android handles ordinary app notifications. The phone overlay has no media player. Media controls on the paired Windows PC continue to use opted-in media sessions.

For dismissal sync, the phone keeps up to 512 active delivery IDs with derived source identifiers and up to 512 pending IDs in app-private preferences scoped to the paired connection. The queue contains no message text or reply drafts. IDs are sent to the paired computer for removal. Acknowledged items leave the pending queue.

An optional local wake signal contains a one-use random value. It is sent only to the paired LAN peer. Media cover identifiers allow reuse of the current session’s previously acknowledged artwork without a new image transfer. User-selected file streams that cannot be rewound may require an app-private temporary copy during transfer. The app removes it when the operation finishes or is cancelled.

When automatic connection is active, Nexora shares battery percentage, power connection, lock status, display state and notification listener availability with the paired PC. The Windows dashboard shows the latest report. In Bluetooth mode a rotating BLE advertisement can be detected by nearby receivers. The PC uses the signal strength to estimate proximity. You can turn off Wi-Fi Direct preparation in Settings. Notification icons are cached in memory. LAN-only mode does not start the BLE or Direct transports.

The optional phone indicators use the existing authenticated channel. The dock configuration contains layout and colour preferences. It does not store phone status history.


## PC screen and clipboard images

Screen access requires separate PC consent for the paired phone. Previous
Remote Apps grants do not carry over. The primary display may show private
content, including notifications. Window masking is best effort. Never type
secrets. Locking Windows interrupts sharing. Revoke on the PC or in the tray.
The phone requests frames in the foreground over the authenticated local link.
Clipboard images are sent on demand and saved as ordinary received files.
They can remain in system clipboard history, downloads and backups after unpairing.
