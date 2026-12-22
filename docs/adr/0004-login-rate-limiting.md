# 4. Rate-Limiting am Login

Status: Angenommen
Datum: 2026-12-01
Ticket: [#47](https://github.com/Mirac61/VentoryGo/issues/47), Teil von [#36](https://github.com/Mirac61/VentoryGo/issues/36); schließt den offenen Punkt
„Rate-Limiting am Login“ aus [ADR 0001](0001-authentifizierung.md)

## Entscheidung

| Limit | Gilt für | Default |
|---|---|---|
| E-Mail + IP | Login | 6 Versuche, danach je 3, mit wachsenden Pausen: 3, 7, 15, 30, dann je 60 Minuten |
| IP | Login und Registrierung zusammen | 30 in 15 Minuten |
| E-Mail | Login, über alle IPs | 100 pro Stunde |

- Es wird keine dauerhafte Sperre gespeichert. Die längste Pause ist mit den Defaults 60 Minuten.
- Die Stufe wird nach einem erfolgreichen Login zurückgesetzt oder wenn 24 Stunden lang kein
  Versuch gezählt wurde. Es gibt kein kurzes Zeitfenster, das den Zähler leert: Sonst bliebe
  ein Angreifer, der knapp darunter bleibt, dauerhaft ohne Pause.
- Prüfen und Zählen passieren in einem Schritt vor der Passwortprüfung. Unbekannte E-Mails
  zählen wie bekannte. Ein Limit zählt keine Anfrage, die es selbst abweist. Die Limits davor
  haben sie dann schon gezählt.
- Geprüft wird in der Reihenfolge IP, E-Mail + IP, E-Mail. Eine gesperrte IP verbraucht so
  nicht das Kontingent des Kontos.
- Überschreitung: `429` mit `Retry-After`.
- Fällt die Ablage beim Prüfen aus, wird die Anfrage mit `500` abgelehnt. Scheitert nur das
  Zurücksetzen nach einem erfolgreichen Login, gelingt der Login trotzdem.
- E-Mail-Adressen sind bei Login und Registrierung höchstens 254 Zeichen lang.
- Standardmäßig an. Abschalten geht nur ausdrücklich mit `RATE_LIMIT_ENABLED=false`.
- Keinem Proxy wird vertraut, solange `TRUSTED_PROXIES` leer ist.
- Gezählt wird im Arbeitsspeicher hinter dem Interface `RateLimitStore`.

## Verworfen

- **Festes Fenster oder Token-Bucket für E-Mail + IP:** bremst anhaltendes Raten schwächer.
- **Wachsende Pausen je E-Mail allein:** Ein Fremder könnte ein Konto mit wenigen Anfragen
  immer länger sperren.
- **Dauerhafte Sperre:** Ohne E-Mail-Versand gibt es kein „Passwort vergessen“ und damit
  keinen Weg zurück.

## Konsequenzen

- Wer von einer IP ununterbrochen weitermacht, kommt je E-Mail auf höchstens 18 Versuche in
  der ersten Stunde, etwa 87 am ersten Tag und danach 72 pro Tag.
- Ein Angriff über viele IPs kann ein Konto trotzdem sperren, auch für den Betroffenen mit
  richtigem Passwort. Wer in jedem Fenster neu auffüllt, hält die Sperre beliebig lange
  aufrecht. Das ist bewusst in Kauf genommen.
- 100 pro Stunde ist eine Abwägung: Ein niedrigerer Wert bremst verteiltes Raten stärker,
  zum Sperren eines Kontos reichen dann aber weniger IPs. Das feste Fenster lässt rund um
  den Fensterwechsel bis zu 200 Versuche kurz hintereinander zu. Erfolgreiche Logins zählen
  mit und setzen diesen Zähler nicht zurück.
- Greift das E-Mail-Limit, zählt der Versuch des Betroffenen dennoch für IP und E-Mail + IP.
  Er kann dort eine neue Pause auslösen. Beispiel mit den Defaults: Das Konto wird in Minute 0
  gesperrt, und der Betroffene versucht es sofort und nach jeder eigenen Pause so oft, wie
  seine Stufe zulässt. Er kommt dann erst in Minute 115 hinein statt in Minute 60.
- `Retry-After` nennt nur die Wartezeit des Limits, das gerade abweist, und kann deshalb zu
  niedrig sein. Im Beispiel meldet die Antwort in Minute 55 noch 5 Minuten, in Minute 60
  folgen weitere 55. Das Frontend zeigt den Wert so an.
- Das IP-Limit zählt auch erfolgreiche Logins. Hinter einer gemeinsamen IP teilen sich alle
  das Kontingent.
- IPv6-Adressen werden einzeln gezählt. Wer ein ganzes Präfix besitzt, umgeht die Limits mit
  IP-Bezug; es bleibt das Limit je E-Mail, für die Registrierung keines.
- Ein Neustart leert alle Zähler. Bei mehreren Instanzen braucht es eine geteilte Ablage.
- `POST /api/auth/accept-invite` ([#86](https://github.com/Mirac61/VentoryGo/issues/86))
  bekommt `LimitIP`, sobald es den Endpoint gibt.
