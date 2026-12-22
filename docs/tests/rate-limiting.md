# Testmatrix: Rate-Limiting (#47)

Entscheidung und Zahlen: [ADR 0004](../adr/0004-login-rate-limiting.md).
Ausführen: `cd backend && go test -short -race ./...`

Die Tests liegen in `backend/internal/auth/rate-limit_test.go` (Limiter, Handler) und `backend/proxy_test.go` (Router, Proxy).
Die Zeit ist in den Tests eine Fake-Uhr, kein Test wartet wirklich.

## Entscheidungstabelle Login

`TestLoginDecisionTable`: ein Login-Versuch, je ein Limit blockiert oder keines.

| Fall | IP | E-Mail+IP | E-Mail | Konto/Passwort | Ergebnis |
|---|---|---|---|---|---|
| R1 | blockiert | frei | frei | gültig | 429 + `Retry-After` |
| R2 | frei | blockiert | frei | gültig | 429 + `Retry-After` |
| R3 | frei | frei | blockiert | gültig | 429 + `Retry-After` |
| R4 | frei | frei | frei | E-Mail unbekannt | 401 |
| R5 | frei | frei | frei | falsches Passwort | 401 |
| R6 | frei | frei | frei | richtig | 204 + Cookie |

## Stufen und Pausen

| Test | Prüft |
|---|---|
| `TestStagedRulePausesGrowAndLastOneRepeats` | Pausen wachsen, die letzte wiederholt sich |
| `TestLoginStagesWithDefaultLimits` | 6, dann je 3 Versuche mit den Default-Werten |
| `TestStagedRuleCountsSlowAttempts` | Langsame Versuche zählen mit |
| `TestStagedRuleForgetsOnlyAfterQuietPeriod` | Stufe beginnt erst nach 24 h Ruhe neu |
| `TestStagedRuleQuietPeriodIgnoresRejectedAttempts` | Abgewiesene Versuche verlängern die Ruhezeit nicht |
| `TestWindowRuleAllowsAgainAfterWindow` | Fenster-Limit erlaubt nach Ablauf wieder |

## Zurücksetzen und Ausfall

| Test | Prüft |
|---|---|
| `TestSuccessfulLoginResetsEmailAndIPCounter` | Erfolgreicher Login setzt E-Mail+IP zurück |
| `TestSuccessfulLoginResetsOnlyItsOwnCounter` | Andere Zähler bleiben unberührt |
| `TestFailedResetDoesNotBreakLogin` | Zurücksetzen scheitert, Login gelingt trotzdem |
| `TestRejectedRequestNeverReachesTheHandler` | Ablage fällt aus: 500, Handler läuft nicht |
| `TestStoreResetAndIndependentKeys` | `Reset` löscht nur den eigenen Schlüssel |
| `TestStoreDeletesExpiredEntries` | Abgelaufene Einträge werden gelöscht |

## Welcher Zähler greift wann

| Test | Prüft |
|---|---|
| `TestEmailAndIPLimitDoesNotLockOutOtherIPs` | E-Mail+IP sperrt keine andere IP aus |
| `TestBlockedIPDoesNotUseUpEmailCounters` | Gesperrte IP verbraucht weder E-Mail+IP noch E-Mail |
| `TestEmailLimitHoldsAcrossIPsAndSpellings` | E-Mail-Limit gilt über IPs und Schreibweisen |
| `TestEmailSpellingAndIPv6Counters` | Schreibweise und IPv6 landen im richtigen Zähler |
| `TestIPLimitCoversRegisterAndLogin` | IP-Limit zählt Login und Registrierung zusammen |
| `TestUnknownEmailIsLimitedLikeKnownOne` | Unbekannte E-Mail zählt wie bekannte |

## Antwort und Reihenfolge

| Test | Prüft |
|---|---|
| `TestLoginBlocksWith429BeforeCheckingPassword` | 429 kommt vor der Passwortprüfung |
| `TestConcurrentLoginsReachPasswordCheckAtMostLimitTimes` | Von 50 parallelen Logins prüfen höchstens n das Passwort (`-race`) |
| `TestRetryAfterRoundsUpToWholeSeconds` | `Retry-After` wird auf ganze Sekunden aufgerundet |
| `TestLoginEmailLengthBoundary` | Login: E-Mail höchstens 254 Zeichen |
| `TestRegisterEmailLengthBoundary` | Registrierung: E-Mail höchstens 254 Zeichen |
| `TestNilRateLimitsDisableLimiting` | `nil` schaltet die Limits ab |

## Konfiguration

| Test | Prüft |
|---|---|
| `TestRateLimitsFromEnvDefaults` | Default-Werte |
| `TestRateLimitsFromEnvOverrides` | Werte aus der Umgebung überschreiben |
| `TestRateLimitsFromEnvCanBeEnabledExplicitly` | `RATE_LIMIT_ENABLED=true` |
| `TestRateLimitsFromEnvCanBeDisabled` | `RATE_LIMIT_ENABLED=false` |
| `TestRateLimitsFromEnvRejectsInvalidValues` | Ungültiger Wert bricht den Start ab |
| `TestResetAfterMustExceedLongestPause` | `RESET_AFTER` muss länger sein als die längste Pause |

## Proxy und Router

| Test | Prüft |
|---|---|
| `TestForwardedForIsIgnoredByDefault` | `X-Forwarded-For` wird standardmäßig ignoriert |
| `TestForwardedForCountsOnlyFromTrustedProxy` | Nur ein vertrauter Proxy setzt die Client-IP |
| `TestForgedForwardedForEntryIsIgnoredBehindTrustedProxy` | Gefälschte Einträge davor zählen nicht |
| `TestSpellingsOfOneAddressShareALimit` | Schreibweisen derselben Adresse teilen sich ein Limit |
| `TestInvalidTrustedProxyIsRejected` | Ungültiges `TRUSTED_PROXIES` wird abgelehnt |
| `TestAuthRoutesAreRateLimited` | Login und Register sind im echten Router verdrahtet |

## Nicht abgedeckt

- **Postgres-Tests** (`TestPostgres*`): brauchen `TEST_DATABASE_URL`. Das Rate-Limiting nutzt keine DB, sie betreffen Mandanten und Nummernkreise.
- **Live-Check hinter echtem Proxy** (`TRUSTED_PROXIES` mit echtem `X-Forwarded-For`): nur als Router-Test geprüft.
- **`accept-invite`:** Der Endpoint fehlt noch (#86), das IP-Limit muss dann davorgesetzt werden.
- **Mehrere Instanzen:** Der Speicher liegt im Arbeitsspeicher. Das `RateLimitStore`-Interface erlaubt eine geteilte Ablage, getestet ist nur `MemoryRateLimitStore`.
