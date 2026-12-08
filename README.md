# Northbit Routing

Единая система правил маршрутизации для каскадного VPN Northbit: **Happ → RU ENTRY → FI EXIT**.

Основная цель: российские ресурсы выходят через российский VPS, зарубежные — через финский VPS. Весь пользовательский трафик телефона сначала попадает на RU ENTRY; выбор маршрута выполняет серверный Xray. Если правило не совпало, используется FI EXIT. Прямого резервного выхода при недоступности FI нет.

## Схема

~~~text
Телефон / Happ
      |
      | полный туннель VLESS + REALITY
      v
RU ENTRY (Xray / 3x-ui)
      |
      +-- BLOCK  : private IP/domains, BitTorrent
      |
      +-- DIRECT : явные исключения, российские сервисы и RU IP
      |            выход с публичного IP RU VPS
      |
      +-- FI EXIT: явные proxy-списки и весь остальной TCP/UDP
                   выход с публичного IP FI VPS
~~~

**Важно:** не импортируйте старый Happ selective-routing профиль для этой схемы. Он был создан для клиентской выборочной маршрутизации и может отправлять часть трафика телефона мимо RU ENTRY. В Northbit клиент должен использовать полный туннель, а разделение DIRECT/FI происходит на сервере.

## Главный источник политики

Серверная политика находится в **northbit-routing.json**. Старый **happ-routing.json** оставлен для совместимости с прежними экспортами Happ/Mihomo. Его ручные исключения компилируются в агрегированные наборы **routing-direct** и **routing-proxy**, которые также используются Xray.

## Порядок правил Xray

Генератор выпускает **xray/routing.json** со следующими приоритетами:

| Приоритет | Условие | Маршрут |
| --- | --- | --- |
| 1 | Служебный inbound **api** | **api** |
| 2 | Распознанный протокол BitTorrent | **blocked** |
| 3 | Приватные домены | **blocked** |
| 4 | Приватные IP-адреса | **blocked** |
| 5 | Ручные прямые доменные исключения из **routing-direct** | **direct** |
| 6 | Домены из **routing-proxy** (включая RKN/foreign-geoblock) | **fi-exit** |
| 7 | Домены российского набора **ru-services** | **direct** |
| 8 | Ручные прямые IP-исключения | **direct** |
| 9 | IP-наборы из **routing-proxy** | **fi-exit** |
| 10 | Российские IP и адреса российских сервисов | **direct** |

Точечное прямое доменное исключение имеет приоритет над proxy IP-набором. Явное proxy-доменное правило имеет приоритет над общим российским доменным набором. Все незнакомые назначения идут через FI, а не напрямую.

В routing fragment намеренно **нет** правила `network: tcp,udp`: при `IPIfNonMatch` такой catch-all совпал бы на первом проходе и не дал бы Xray выполнить второй проход по IP-правилам. Для неизвестных назначений Xray использует первый outbound, поэтому **fi-exit должен стоять первым в `outbounds`**. Это обязательное условие fail-closed поведения.

Распознавание BitTorrent в Xray основано на базовом sniffing и не гарантирует обнаружение зашифрованного или обфусцированного P2P-трафика. Это дополнительное правило, а не полноценный сетевой запрет всего BitTorrent.

Используется **domainStrategy: IPIfNonMatch**: если доменное правило не совпало, Xray может разрешить домен и применить IP-правила. Подробнее: https://xtls.github.io/en/config/routing.

## Источники данных

| Набор | Источник | Назначение |
| --- | --- | --- |
| AI, Gemini, Instagram, YouTube, Twitter, TikTok, Telegram, Cloudflare, Kinopub | MetaCubeX/meta-rules-dat | Домены и IP выбранных сервисов, отправляемых через FI |
| RKN domains/IP и foreign-geoblock | Noktomezo/RussiaFancyLists | Ограниченные в России ресурсы и зарубежные геоблокировки |
| **ru-services** | kyoresuas/ru-direct, ru-standard.domains.txt | Домены основных российских сервисов |
| **ru-country** | MetaCubeX geoip/ru.list | Российские IPv4/IPv6-сети |
| **ru-services-v4/v6** | kyoresuas/ru-direct | Дополнительные IP-адреса российских сервисов |
| **private** | MetaCubeX/meta-rules-dat | Приватные домены и IP для блокировки |

Источники и форматы находятся в **sources.json**. Выходные теги и категории — в **northbit-routing.json** и **happ-routing.json**. Не добавляйте серверные UUID, REALITY private keys, пароли или адреса внутренних панелей в этот репозиторий.

Списки могут содержать неточности и пересечения, особенно IP общих CDN. Поэтому proxy-доменные исключения имеют более высокий приоритет, чем общий российский доменный список. Наличие домена или IP в наборе не гарантирует доступность сервиса.

## Артефакты сборки

Опубликованные сборки размещаются в ветке **release**:

- **northbit-geosite.dat** — отдельная GeoSite база Northbit;
- **northbit-geoip.dat** — отдельная GeoIP база Northbit;
- **xray/routing.json** — готовый объект routing для Xray;
- **northbit-routing.json** — исходная серверная политика;
- **manifest.json** и **SHA256SUMS** — состав сборки и контрольные суммы.

Файлы имеют отдельные имена и не заменяют встроенные **geosite.dat** и **geoip.dat** Xray. В правилах используются ссылки вида **ext:northbit-geosite.dat:ru-services**; Xray загружает их из Resource Directory. См. https://xtls.github.io/en/config/routing.

Пошаговое применение на установленном 3x-ui описано в **xray/README.md**. До установки проверьте контрольные суммы и конфигурацию Xray. Не применяйте generated routing к серверу вслепую: outbound tags должны совпадать с тегами вашей панели.

Для текущего Northbit каскада ожидаются outbound tags:

| Tag | Назначение |
| --- | --- |
| **direct** | Прямой выход с RU ENTRY |
| **fi-exit** | VLESS + REALITY соединение с RU на FI |
| **blocked** | Blackhole |
| **api** | Служебный маршрут Xray API |

**fi-exit** обязательно должен стоять первым элементом `outbounds`: Xray использует первый outbound для назначений, не совпавших с правилами даже после второго прохода `IPIfNonMatch`. Сам репозиторий не добавляет outbound и не хранит никаких серверных секретов.

## Сборка и обновления

GitHub Actions:
- ежедневно обновляет источники и публикует артефакты;
- запускается вручную через **Actions → Update geodata → Run workflow**;
- при Pull Request выполняет тесты, но не публикует в **release**.

Для локальной сборки нужны Go из **go.mod**, Python 3 и Mihomo v1.19.33:

~~~sh
go test ./...
python3 -m unittest discover -s scripts
go run .
python3 scripts/profile.py
bash scripts/mihomo.sh
~~~

Артефакты появятся в **dist/**. Сборка скачивает источники, проверяет их формат, нормализует домены/IP, создаёт protobuf GeoSite/GeoIP, Xray routing fragment, MRS-правила и SHA-256 manifest. Ошибка загрузки или проверки останавливает публикацию; предыдущий **release** остаётся доступен.

## Совместимость с прежними экспортами

**happ-routing.json**, **happ-import-link.txt**, **geosite.dat**, **geoip.dat** и **mihomo-rules.yaml** остаются в сборке для совместимости со старой схемой Happ/Mihomo. Они не являются источником маршрутизации сервера Northbit. Для каскада используйте только **northbit-geosite.dat**, **northbit-geoip.dat** и **xray/routing.json**.

## Лицензии и атрибуция

- MetaCubeX/meta-rules-dat — GPL-3.0.
- Noktomezo/RussiaFancyLists — MIT.
- kyoresuas/ru-direct — MIT.
- Код и агрегированные GeoData распространяются в соответствии с лицензиями исходных компонентов. Копии лицензий и уведомления находятся в **LICENSE**, **NOTICE** и **licenses/**.
