import { ApiError } from './api'

function rateLimitMessage(retryAfterSeconds?: number): string {
    if (retryAfterSeconds === undefined) {
        return 'Zu viele Versuche. Bitte versuche es später erneut.'
    }
    const minutes = Math.ceil(retryAfterSeconds / 60)
    return `Zu viele Versuche. Bitte versuche es in ${minutes === 1 ? '1 Minute' : `${minutes} Minuten`} erneut.`
}

// Handler.Login gibt bei falschen Daten 401 + {"error": "invalid email or
// password"} zurück — bewusst ohne Unterschied zwischen "Mail existiert
// nicht" und "Passwort falsch", das übernimmt das UI hier 1:1.
export function loginErrorMessage(error: unknown): string {
    if (error instanceof ApiError && error.status === 401) {
        return 'E-Mail oder Passwort ist falsch'
    }
    if (error instanceof ApiError && error.status === 429) {
        return rateLimitMessage(error.retryAfterSeconds)
    }
    return 'Anmeldung fehlgeschlagen. Bitte versuche es erneut.'
}

// Handler.Register gibt bei Duplikat 409 + {"error": "email already
// registered"} zurück.
export function registerErrorMessage(error: unknown): string {
    if (error instanceof ApiError && error.status === 409) {
        return 'E-Mail ist bereits registriert'
    }
    if (error instanceof ApiError && error.status === 429) {
        return rateLimitMessage(error.retryAfterSeconds)
    }
    return 'Registrierung fehlgeschlagen. Bitte versuche es erneut.'
}
