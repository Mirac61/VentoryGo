import { afterEach, describe, expect, it, vi } from 'vitest'
import { api, setUnauthorizedHandler } from './api'

function answer(status: number, body: object, headers?: Record<string, string>) {
    vi.stubGlobal('fetch', async () => new Response(JSON.stringify(body), { status, headers }))
}

afterEach(() => {
    vi.unstubAllGlobals()
    setUnauthorizedHandler(null)
})

describe('Retry-After', () => {
    it.each([
        ['Sekunden', { 'Retry-After': '90' }, 90],
        ['fehlt', undefined, undefined],
        // The header may also be an HTTP date; it must not turn into NaN minutes.
        ['keine Zahl', { 'Retry-After': 'Wed, 21 Oct 2026 07:28:00 GMT' }, undefined],
    ])('%s', async (_name, headers, expected) => {
        answer(429, { message: 'too many' }, headers)
        await expect(api('/x')).rejects.toMatchObject({ status: 429, retryAfterSeconds: expected })
    })
})

describe('Fehlerantworten', () => {
    it('422 liefert die Feldfehler', async () => {
        answer(422, { code: 'VALIDATION_FAILED', message: 'invalid input', fields: { password: 'min' } })
        await expect(api('/x')).rejects.toMatchObject({ status: 422, fieldErrors: { password: 'min' } })
    })

    it('401 meldet die abgelaufene Session', async () => {
        const onUnauthorized = vi.fn()
        setUnauthorizedHandler(onUnauthorized)
        answer(401, {})
        await expect(api('/x')).rejects.toMatchObject({ status: 401 })
        expect(onUnauthorized).toHaveBeenCalledOnce()
    })

    it('401 mit skipUnauthorizedRedirect meldet nichts', async () => {
        const onUnauthorized = vi.fn()
        setUnauthorizedHandler(onUnauthorized)
        answer(401, {})
        await expect(api('/x', { skipUnauthorizedRedirect: true })).rejects.toMatchObject({ status: 401 })
        expect(onUnauthorized).not.toHaveBeenCalled()
    })
})
