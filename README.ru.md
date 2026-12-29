# Nexora

**Новая публичная предварительная версия — Windows и Android v1.2.0-alpha11.**

[**Скачать для Windows**](https://github.com/BatyLosika3000/Nexora/releases/download/v1.2.0-alpha11/Nexora-1.2.0-alpha11-Windows.zip) · [**Скачать для Android**](https://github.com/BatyLosika3000/Nexora/releases/download/v1.2.0-alpha11/Nexora-1.2.0-alpha11.apk) · [Описание релиза](https://github.com/BatyLosika3000/Nexora/releases/tag/v1.2.0-alpha11)

Это тестовая версия; встроенное обновление ещё проверяется. Исходники и инструкция по сборке этой версии находятся в Windows ZIP. Исходники в основной ветке репозитория относятся к предыдущей публичной версии. Скриншоты ниже — реальные кадры обоих приложений Alpha 11.

Локальная интеграция Android и Windows: уведомления и быстрые ответы, обмен файлами по Wi-Fi / Wi-Fi Direct / поддерживаемой точке доступа, Bluetooth для управления, передача ссылок и буфера обмена, музыкальный плеер, анимированная верхняя панель, темы и выбор монитора. Русский и английский языки.

Не нужен аккаунт, платная подписка или внешний сервер для локальной работы. Передача через интернет между удалёнными устройствами не реализована.

## Скриншоты — v1.2.0-alpha11

Реальные кадры из записей Windows и Android. Обои, значки файлов и данные системной строки скрыты или обрезаны.

**Windows — темы и анимированный верхний док**

<p align="center">
  <img src="docs/screenshots/recorded-win-themes.webp" alt="Темы и настройки оформления Windows" width="780">
</p>

<p align="center">
  <img src="docs/screenshots/recorded-win-dock.webp" alt="Предпросмотр уведомления и настройки размера дока" width="420">
  <img src="docs/screenshots/recorded-win-effects.webp" alt="Стекло и свечение верхнего дока" width="420">
</p>

<p align="center">
  <img src="docs/screenshots/recorded-win-player.webp" alt="Управление плеером и размеры дока" width="780">
</p>

**Android — индикатор камеры и карточки уведомлений**

<p align="center">
  <img src="docs/screenshots/recorded-android-themes.webp" alt="Темы Android" width="310">
  <img src="docs/screenshots/recorded-android-camera.webp" alt="Предпросмотр настройки индикатора камеры" width="310">
</p>

<p align="center">
  <img src="docs/screenshots/recorded-android-card.webp" alt="Индикатор камеры и предпросмотр карточки уведомления" width="650">
</p>

## Установка
Windows 11 x64 (Windows 10 не проверялась), Android 10 и новее. Скачайте ZIP и APK из [Releases](https://github.com/BatyLosika3000/Nexora/releases). EXE и DLL должны быть в одной папке. См. [START-RU.txt](START-RU.txt). APK обновляет предыдущую версию с тем же идентификатором пакета и сертификатом. EXE не имеет Authenticode-подписи; не отключайте Defender и брандмауэр.

[Сборка](BUILD.md) · [Безопасность](SECURITY.md) · [Конфиденциальность](PRIVACY.md) · [Изменения](CHANGELOG.md) · [English](README.md)

Nexora распространяется под [лицензией MIT](LICENSE). Лицензии сторонних компонентов находятся в [source/windows/licenses](source/windows/licenses).

**Тестовый сетевой режим:** телефон подключается по Wi-Fi, ПК — по Ethernet или Wi-Fi к той же локальной сети. В Windows выберите «Локальная сеть · QR», на Android — «Локальная сеть (Wi-Fi / Ethernet)». Bluetooth не нужен. Требуется проверка на реальных устройствах, интернет-режим не добавлен.

В режиме LAN ПК сам соединяется с телефоном, даже при получении файлов. Правила брандмауэра и профиль Windows не меняются. При необходимости IP телефона можно указать в настройках Nexora.

## Поддержать проект

Nexora — бесплатное приложение с открытым исходным кодом. Если оно оказалось полезным, можно добровольно [поддержать разработчика через DonationAlerts](https://www.donationalerts.com/r/batylosika3000). Пожертвования не требуются для использования функций приложения.
