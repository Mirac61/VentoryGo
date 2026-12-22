import { describe, expect, it } from 'vitest'
import { ApiError } from './api'
import { loginErrorMessage, registerErrorMessage } from './errorMessages'

const fail = (status: number, retryAfter?: number) => new ApiError(status, 'server text', undefined, retryAfter)

const WRONG_CREDENTIALS = 'E-Mail oder Passwort ist falsch'
const DUPLICATE = 'E-Mail ist bereits registriert'
const LOGIN_FAILED = 'Anmeldung fehlgeschlagen. Bitte versuche es erneut.'
const REGISTER_FAILED = 'Registrierung fehlgeschlagen. Bitte versuche es erneut.'
const LATER = 'Zu viele Versuche. Bitte versuche es später erneut.'
const inMinutes = (text: string) => `Zu viele Versuche. Bitte versuche es in ${text} erneut.`

describe('Entscheidungstabelle: Status → Meldung', () => {
    it.each([
        ['401', fail(401), WRONG_CREDENTIALS, REGISTER_FAILED],
        ['409', fail(409), LOGIN_FAILED, DUPLICATE],
        ['429 ohne Retry-After', fail(429), LATER, LATER],
        ['429 mit Retry-After', fail(429, 90), inMinutes('2 Minuten'), inMinutes('2 Minuten')],
        ['500', fail(500), LOGIN_FAILED, REGISTER_FAILED],
        ['Netzwerkfehler', new TypeError('Failed to fetch'), LOGIN_FAILED, REGISTER_FAILED],
    ])('%s', (_name, error, login, register) => {
        expect(loginErrorMessage(error)).toBe(login)
        expect(registerErrorMessage(error)).toBe(register)
    })
})

describe('Grenzwerte: Wartezeit wird auf ganze Minuten aufgerundet', () => {
    it.each([
        [1, '1 Minute'],
        [59, '1 Minute'],
        [60, '1 Minute'],
        [61, '2 Minuten'],
        [120, '2 Minuten'],
        [121, '3 Minuten'],
    ])('%i Sekunden → %s', (seconds, text) => {
        expect(loginErrorMessage(fail(429, seconds))).toBe(inMinutes(text))
    })
})
