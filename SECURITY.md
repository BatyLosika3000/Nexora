# Security

## Supported version
This package targets Windows 1.4.0 and Android 1.4.0. Physical validation is outstanding. Report suspected vulnerabilities privately to the maintainer using GitHub private vulnerability reporting once the repository owner enables it. Do not post pairing QR codes, pairing secrets, signing material, private notification content or full diagnostic logs publicly.

## Design
- Local authenticated control messages use AES-GCM with fresh challenges and nonces; pairing keys are stored using Android Keystore and Windows DPAPI.
- Wi-Fi file transfer uses TLS 1.3, a pinned ephemeral public key conveyed over the paired channel, a one-time transfer token and SHA-256 integrity verification.
- Unauthenticated sockets are time-bounded and concurrency-limited. File size has no new application cap; reception depends on available space and filesystem limits.
- Browser native messaging restricts extension identity and uses local capability-based IPC.
- The paired device is trusted. A compromised device or stolen unlocked account can still expose data. Receiving a file does not establish that its contents are safe. Do not execute unknown files.
- No independent penetration test, physical device regression test or Windows Authenticode signature is provided. Keep OS and dependencies updated.

LAN mode is explicitly selected during QR pairing. Android listens on local Wi-Fi TCP/UDP 47521. Windows initiates TCP control and pinned TLS file connections in both directions; no inbound Windows TCP listener is needed in this mode. Windows does not modify firewall rules or network profiles. Only directly attached private IPv4 peers on physical adapters are selected. UDP discovery uses HMAC-SHA256 with a nonce and authenticates the responding IPv4. TCP control authenticates both peers using fresh challenges before accepting AES-GCM frames. In LAN mode file endpoint addresses must match the authenticated control peer. No router port forwarding is required or recommended. If discovery fails, specify the phone IP in the application settings. Router isolation, VPN and administrator network policy can still prevent operation.

Browser setup repairs only bundled files in the Nexora installation and its own per-user Native Messaging registrations. It does not force-install extensions, modify browser management policies or edit browser profile files.

The updater trusts release publishers of BatyLosika3000/Nexora. It checks the repository ID, transport, archive size, GitHub asset SHA-256 and executable architecture. The digest is supplied by the same service as the binary. No independent publisher signature is enforced.

## LAN hints

A paired Android endpoint can supply 16 random bytes through the encrypted control link. Windows sends those bytes once via UDP to the address of the authenticated TCP peer. Android checks the peer, current token and expiration and consumes the hint before polling. The datagram cannot carry a command or initiate a file write. A test datagram must arrive before longer polling intervals are negotiated. The existing authenticated channel still handles all actions.


## PC screen and clipboard images

Screen access requires separate PC consent for the paired phone. Previous
Remote Apps grants do not carry over. The primary display may show private
content, including notifications. Window masking is best effort. Never type
secrets. Locking Windows interrupts sharing. Revoke on the PC or in the tray.
The phone requests frames in the foreground over the authenticated local link.
Clipboard images are sent on demand and saved as ordinary received files.
They can remain in system clipboard history, downloads and backups after unpairing.
