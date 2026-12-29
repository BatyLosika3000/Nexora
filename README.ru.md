# Nexora

**Новая публичная предварительная версия — Windows и Android v1.2.0-alpha11.**

[**Скачать для Windows**](https://github.com/BatyLosika3000/Nexora/releases/download/v1.2.0-alpha11/Nexora-1.2.0-alpha11-Windows.zip) · [**Скачать для Android**](https://github.com/BatyLosika3000/Nexora/releases/download/v1.2.0-alpha11/Nexora-1.2.0-alpha11.apk) · [Описание релиза](https://github.com/BatyLosika3000/Nexora/releases/tag/v1.2.0-alpha11)

Это тестовая версия; встроенное обновление ещё проверяется. Исходники и инструкция по сборке этой версии находятся в Windows ZIP. Исходники в основной ветке репозитория относятся к предыдущей публичной версии. Скриншоты Windows ниже показывают Alpha 11; скриншоты Android относятся к предыдущей версии.

Локальная интеграция Android и Windows: уведомления и быстрые ответы, обмен файлами по Wi-Fi / Wi-Fi Direct / поддерживаемой точке доступа, Bluetooth для управления, передача ссылок и буфера обмена, музыкальный плеер, анимированная верхняя панель, темы и выбор монитора. Русский и английский языки.

Не нужен аккаунт, платная подписка или внешний сервер для локальной работы. Передача через интернет между удалёнными устройствами не реализована.

## Скриншоты

**Windows v1.2.0-alpha11 — настройки оформления и предпросмотр анимированного дока**

<p align="center">
  <img src="docs/screenshots/alpha11-settings.png" alt="Настройки и темы Nexora Alpha 11" width="780">
</p>

<p align="center">
  <img src="docs/screenshots/alpha11-dock.png" alt="Компактный док и параметры оформления" width="420">
  <img src="docs/screenshots/alpha11-notification.png" alt="Развёрнутое уведомление и быстрый ответ" width="420">
</p>

<p align="center">
  <img src="docs/screenshots/alpha11-effects.png" alt="Плеер и эффекты стекла" width="420">
  <img src="docs/screenshots/alpha11-light.png" alt="Светлая тема Air" width="420">
</p>

<p align="center">
  <img src="docs/screenshots/alpha11-size50.png" alt="Независимые размеры дока от 50 процентов" width="780">
</p>

Скриншоты Windows показывают интерфейс Alpha 11 и встроенный предпросмотр элементов.

**Приложение Android — предыдущая публичная версия**

<p align="center">
  <img src="docs/screenshots/android-main.webp" alt="Обзор Nexora на Android: подключение, передача файлов и буфер обмена" width="360">
</p>

![Уведомление о полученном файле на Android](docs/screenshots/android-notification.webp)

Обзор Android — реальный скриншот предыдущей версии; уведомление показано на нейтральном фоне без личных элементов рабочего стола.

## Установка
Windows 11 x64 (Windows 10 не проверялась), Android 10 и новее. Скачайте ZIP и APK из [Releases](https://github.com/BatyLosika3000/Nexora/releases). EXE и DLL должны быть в одной папке. См. [START-RU.txt](START-RU.txt). APK обновляет предыдущую версию с тем же идентификатором пакета и сертификатом. EXE не имеет Authenticode-подписи; не отключайте Defender и брандмауэр.

[Сборка](BUILD.md) · [Безопасность](SECURITY.md) · [Конфиденциальность](PRIVACY.md) · [Изменения](CHANGELOG.md) · [English](README.md)

Nexora распространяется под [лицензией MIT](LICENSE). Лицензии сторонних компонентов находятся в [source/windows/licenses](source/windows/licenses).

**Тестовый сетевой режим:** телефон подключается по Wi-Fi, ПК — по Ethernet или Wi-Fi к той же локальной сети. В Windows выберите «Локальная сеть · QR», на Android — «Локальная сеть (Wi-Fi / Ethernet)». Bluetooth не нужен. Требуется проверка на реальных устройствах, интернет-режим не добавлен.

В режиме LAN ПК сам соединяется с телефоном, даже при получении файлов. Правила брандмауэра и профиль Windows не меняются. При необходимости IP телефона можно указать в настройках Nexora.

## Поддержать проект

Nexora — бесплатное приложение с открытым исходным кодом. Если оно оказалось полезным, можно добровольно [поддержать разработчика через DonationAlerts](https://www.donationalerts.com/r/batylosika3000). Пожертвования не требуются для использования функций приложения.
