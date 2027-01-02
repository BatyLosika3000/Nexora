<p align="center">
  <img src="source/android/res/mipmap-xxxhdpi/ic_launcher.png" width="100" alt="Логотип Nexora">
</p>
<h1 align="center">Nexora</h1>
<p align="center"><strong>Твой Android и Windows. Единое рабочее пространство.</strong></p>
<p align="center">Бесплатно · Открытый исходный код · Локальное соединение</p>

<p align="center">
  <a href="https://github.com/BatyLosika3000/Nexora/releases/download/v1.4.0/Nexora-1.4.0-Windows.zip"><strong>↓ Скачать Windows</strong></a>
  &nbsp;·&nbsp;
  <a href="https://github.com/BatyLosika3000/Nexora/releases/download/v1.4.0/Nexora-1.4.0.apk"><strong>↓ Скачать Android</strong></a>
  &nbsp;·&nbsp;
  <a href="https://github.com/BatyLosika3000/Nexora/releases/tag/v1.4.0">Описание релиза</a>
  &nbsp;·&nbsp;
  <a href="README.md">English</a>
</p>

<p align="center"><strong>v1.4.0</strong> · Стабильная версия · Windows 11 x64 · Android 10+</p>

**Новое** · Ускоренное восстановление связи при передаче файлов по LAN, трансляция экрана ПК с тачпадом и обмен изображениями через буфер обмена.

> **Обновление до 1.4.0** доступно в настройках с Windows 1.2.0-alpha9 и Android 1.2.0-alpha10. Проверьте обновления на обоих устройствах.

### Статус телефона в верхнем доке

Откройте «Верхний док» → «Внешний вид» → «Телефон». Выберите нужные показатели, расставьте их в удобном порядке и нажмите «Сохранить». По умолчанию они скрыты.

![Пример дока с подключением по Wi-Fi, зарядом 67%, блокировкой и статусом уведомлений](docs/screenshots/dock-phone-130.png)

## Nexora в действии

<p align="center">
  <a href="https://github.com/BatyLosika3000/Nexora/releases/download/v1.2.0-alpha11/Nexora-demo.mp4">
    <img src="docs/media/demo-cover.webp" alt="32-секундная демонстрация Nexora на Windows и Android" width="860">
  </a>
</p>

<p align="center">
  <a href="https://github.com/BatyLosika3000/Nexora/releases/download/v1.2.0-alpha11/Nexora-demo.mp4"><strong>▶ Смотреть видео (MP4 · 32 секунды)</strong></a>
</p>

## Возможности

| Функция | Что она даёт |
| --- | --- |
| **Передача файлов** | Обмен файлами в обе стороны по Wi-Fi, Wi-Fi Direct или поддерживаемой точке доступа. |
| **Уведомления** | Уведомления Android на ПК и быстрые ответы для поддерживаемых приложений. |
| **Передача вкладок** | Открытие ссылок и продолжение видео на другом устройстве там, где это поддерживается. |
| **Буфер обмена** | Отправка текста между Android и Windows. |
| **Медиауправление** | Управление музыкой телефона через анимированный верхний док. |
| **Оформление** | Темы, стеклянные эффекты, анимации, размеры и индикатор камеры. |

Для локальной работы не нужны аккаунт, подписка или внешний сервер. Интерфейс на русском и английском языках.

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

**Локальная сеть.** Телефон подключается по Wi-Fi, ПК — по Ethernet или Wi-Fi к той же локальной сети. В Windows выберите «Локальная сеть · QR», на Android — «Локальная сеть (Wi-Fi / Ethernet)». Bluetooth не нужен. Требуется проверка на реальных устройствах, интернет-режим не добавлен.

В режиме LAN ПК сам соединяется с телефоном, даже при получении файлов. Правила брандмауэра и профиль Windows не меняются. При необходимости IP телефона можно указать в настройках Nexora.

## Поддержать проект

Nexora — бесплатное приложение с открытым исходным кодом. Если оно оказалось полезным, можно добровольно [поддержать разработчика через DonationAlerts](https://www.donationalerts.com/r/batylosika3000). Пожертвования не требуются для использования функций приложения.
