## Nexora 1.3.0

- **Верхний док Windows.** В разделе «Верхний док» → «Внешний вид» → «Телефон» выберите показатели заряда, питания, соединения, блокировки, экрана и службы уведомлений. Можно настроить порядок, интервалы, цвет и порог низкого заряда. По умолчанию показатели скрыты.
- **Чёткие проценты и значки.** Док и предпросмотр рисуют цифры из контуров шрифта в размере экрана. У значков сглажены края.
- **Связь.** В режиме Bluetooth + Wi-Fi поддерживается фоновый обмен через BLE и предварительная подготовка Wi-Fi Direct при сближении устройств. В режиме локальной сети при отправке файла, текста или ссылки ПК ждёт восстановления связи до 25 секунд.
- **Android.** При сохранённом доступе к уведомлениям Nexora запрашивает повторное подключение службы после обновления. Если Android его задерживает, в приложении доступна кнопка «Переподключить службу».

Откройте «Настройки» → «Обновления» на обоих устройствах. Прямое обновление доступно с 1.2.0-alpha9 на Windows и с 1.2.0-alpha10 на Android. Для установки вручную распакуйте ZIP, оставьте DLL рядом с EXE и установите APK из этого релиза поверх прежней версии.

## Windows and Android

Customise phone status indicators in the top dock. The live view and preview use native-size glyphs. Bluetooth mode adds background BLE traffic and nearby Wi-Fi Direct preparation. LAN transfers can wait up to 25 seconds for reconnection. Android retries notification listener binding after updates when permission is already granted.

Update both devices. For a manual installation, extract the ZIP, run Nexora-1.3.0.exe alongside Nexora.Radio.dll and install Nexora-1.3.0.apk over the previous app. Android uses the same signing certificate as 1.2.1. Windows binaries have no Authenticode signature.

Android certificate SHA-256 `3eae7509876e2c4325ade2619cc3374c521fe2406ae0e0a6c91253cabe5dd8c2`
