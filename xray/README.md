# Установка Northbit routing в 3x-ui

Инструкция относится к каскаду Northbit: RU ENTRY с Xray 26.11.9 и FI EXIT. Она описывает ручное применение проверенной сборки; GitHub Actions не меняет сервер автоматически.

## 1. Получить и проверить GeoData

В Resource Directory Xray для текущей установки 3x-ui это обычно каталог рядом с bundled Xray binary (в нашем серверном размещении — `/usr/local/x-ui/bin`). Перед установкой проверьте фактический путь в unit/config вашей панели.

```bash
cd /tmp
BASE="https://raw.githubusercontent.com/ZelleoO/happ-routing/release"

curl -fL "$BASE/northbit-geosite.dat" -o northbit-geosite.dat
curl -fL "$BASE/northbit-geoip.dat" -o northbit-geoip.dat
curl -fL "$BASE/SHA256SUMS" -o SHA256SUMS

sha256sum -c --ignore-missing SHA256SUMS
```

Только если обе проверки прошли, установите файлы:

```bash
install -o root -g root -m 0644 northbit-geosite.dat /usr/local/x-ui/bin/northbit-geosite.dat
install -o root -g root -m 0644 northbit-geoip.dat /usr/local/x-ui/bin/northbit-geoip.dat
```

Не заменяйте стандартные `geosite.dat` и `geoip.dat`: Northbit использует отдельные имена и ссылки `ext:`.

## 2. Получить routing fragment

```bash
mkdir -p /tmp/northbit-xray
curl -fL "$BASE/xray/routing.json" -o /tmp/northbit-xray/routing.json
python3 -m json.tool /tmp/northbit-xray/routing.json
```

Файл содержит полный объект `routing`, включая служебное правило 3x-ui `api → api`. В интерфейсе 3x-ui откройте настройки Xray и замените объект `routing` содержимым файла. Не вставляйте его как отдельный outbound или inbound.

## 3. Проверить outbound tags

До применения убедитесь, что в `outbounds` существуют теги:

- `direct` — прямой выход с RU;
- `fi-exit` — VLESS + REALITY outbound с RU на FI;
- `blocked` — blackhole;
- `api` — служебный маршрут Xray API.

Для fail-closed поведения **обязательно** разместите `fi-exit` первым элементом `outbounds`. В routing fragment намеренно нет `network: tcp,udp` catch-all: при `IPIfNonMatch` он совпал бы на первом проходе и не позволил бы Xray проверить IP-правила во втором проходе. Если ни одно доменное или IP-правило не совпало, Xray использует первый outbound — `fi-exit`. Не добавляйте прямой fallback при ошибке FI.

## 4. Проверка и запуск

Перед перезапуском проверьте конфигурацию средствами установленной версии 3x-ui/Xray. В панели используйте проверку конфигурации, если она доступна. Не перезапускайте Xray, пока проверка не пройдена.

После успешной проверки сохраните настройки и перезапустите Xray через панель. Убедитесь, что процесс запущен, а затем тестируйте:

| Проверка | Ожидаемый выход |
| --- | --- |
| `api.ipify.org` | FI IP (по умолчанию) |
| российский сервис из `ru-services` | RU IP |
| иностранный сайт, отсутствующий в списках | FI IP |
| домен из явного proxy списка | FI IP |
| домен из явного direct исключения | RU IP |
| распознанный BitTorrent-протокол | заблокирован |

Проверяйте IP через несколько независимых ресурсов и очищайте DNS-кэш/соединения между тестами. CDN, кэш DNS и собственные правила приложений могут влиять на конкретный результат.

## Важные замечания

- Happ должен отправлять весь пользовательский трафик на RU ENTRY. Не применяйте старый клиентский selective-routing профиль одновременно с серверной маршрутизацией.
- В `domainStrategy: IPIfNonMatch` IP-правила проверяются, когда доменное правило не совпало.
- Приватные домены и IP блокируются. BitTorrent направляется в blackhole только когда Xray распознаёт протокол: его sniffing базовый и может не обнаружить зашифрованный или обфусцированный P2P-трафик.
- Приоритеты правил определены генератором; не переставляйте строки вручную.
- Файлы GeoData должны быть доступны пользователю, под которым запускается Xray.
- Репозиторий не содержит UUID, private keys, паролей, сертификатов или иных секретов серверов.
