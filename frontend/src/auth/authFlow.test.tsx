// Only fetch is faked; router, AuthProvider, RequireAuth and both pages are real.
import { act, cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { BrowserRouter, Route, Routes } from 'react-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import Login from '../login/login'
import Register from '../register/register'
import { RequireAuth } from '../routes/RequireAuth'
import { AuthProvider } from './AuthProvider'

type Reply = () => Response | Promise<Response>

const json = (status: number, body: object, headers?: Record<string, string>): Reply =>
    () => new Response(JSON.stringify(body), { status, headers })
const noContent: Reply = () => new Response(null, { status: 204 })
const USER = { id: '1', email: 'a@example.com', createdAt: '2026-01-01T00:00:00Z' }
const tooMany = json(429, { code: 'RATE_LIMITED', message: 'too many' }, { 'Retry-After': '120' })

let replies: Record<string, Reply>
let calls: string[]
let loggedIn: boolean

beforeEach(() => {
    calls = []
    loggedIn = false
    replies = {
        'GET /api/auth/me': () => (loggedIn ? json(200, USER)() : json(401, {})()),
        'POST /api/auth/login': () => {
            loggedIn = true
            return noContent()
        },
        'POST /api/auth/register': json(201, USER),
    }
    vi.stubGlobal('fetch', async (path: string, init: RequestInit) => {
        const key = `${init.method} ${path}`
        calls.push(key)
        const reply = replies[key]
        if (!reply) throw new Error(`unexpected request: ${key}`)
        return reply()
    })
})

afterEach(() => {
    cleanup()
    vi.unstubAllGlobals()
})

function open(path: string) {
    window.history.pushState(null, '', path)
    render(
        <BrowserRouter>
            <AuthProvider>
                <Routes>
                    <Route path="/login" element={<Login />} />
                    <Route path="/register" element={<Register />} />
                    <Route path="/dashboard" element={<RequireAuth><p>Dashboard</p></RequireAuth>} />
                    <Route path="/invoices/:id" element={<RequireAuth><p>Rechnung</p></RequireAuth>} />
                </Routes>
            </AuthProvider>
        </BrowserRouter>,
    )
}

const type = (label: string | RegExp, value: string) =>
    fireEvent.change(screen.getByLabelText(label), { target: { value } })

const click = (name: string) => fireEvent.click(screen.getByRole('button', { name }))

function submitLogin() {
    type('E-Mail', USER.email)
    type('Passwort', 'correct-horse-battery')
    click('Anmelden')
}

function submitRegister(confirm = 'correct-horse-battery') {
    type('E-Mail', USER.email)
    type('Passwort', 'correct-horse-battery')
    type('Passwort wiederholen', confirm)
    click('Registrieren')
}

const alertText = async () => (await screen.findByRole('alert')).textContent

describe('Login', () => {
    it('Erfolg führt aufs Dashboard', async () => {
        open('/login')
        submitLogin()
        await screen.findByText('Dashboard')
    })

    it('führt zurück auf die ursprünglich geöffnete geschützte Seite', async () => {
        open('/invoices/42')
        await screen.findByRole('button', { name: 'Anmelden' })
        submitLogin()
        await screen.findByText('Rechnung')
        expect(window.location.pathname).toBe('/invoices/42')
    })

    it.each([
        ['401', json(401, {}), 'E-Mail oder Passwort ist falsch'],
        ['429', tooMany, 'Zu viele Versuche. Bitte versuche es in 2 Minuten erneut.'],
    ])('%s zeigt die Meldung und erlaubt einen neuen Versuch', async (_status, reply, message) => {
        replies['POST /api/auth/login'] = reply
        open('/login')
        submitLogin()
        expect(await alertText()).toBe(message)
        expect(screen.getByRole<HTMLButtonElement>('button', { name: 'Anmelden' }).disabled).toBe(false)
    })
})

describe('Registrierung', () => {
    it('Erfolg meldet an und führt aufs Dashboard', async () => {
        open('/register')
        submitRegister()
        await screen.findByText('Dashboard')
        expect(calls).toContain('POST /api/auth/login')
    })

    it('ungleiche Passwörter schicken nichts an den Server', async () => {
        open('/register')
        submitRegister('something-else-entirely')
        await screen.findByText('Passwörter stimmen nicht überein')
        expect(calls).not.toContain('POST /api/auth/register')
    })

    it.each([
        ['409', json(409, { message: 'email already registered' }), 'E-Mail ist bereits registriert'],
        ['429', tooMany, 'Zu viele Versuche. Bitte versuche es in 2 Minuten erneut.'],
    ])('%s zeigt die Meldung', async (_status, reply, message) => {
        replies['POST /api/auth/register'] = reply
        open('/register')
        submitRegister()
        expect(await alertText()).toBe(message)
    })

    it('422 zeigt den Fehler am betroffenen Feld', async () => {
        replies['POST /api/auth/register'] = json(422, { message: 'invalid input', fields: { password: 'min' } })
        open('/register')
        submitRegister()
        await screen.findByText('Passwort muss mindestens 12 Zeichen lang sein')
        expect(screen.getByLabelText(/^Passwort$/).getAttribute('aria-invalid')).toBe('true')
    })

    it('Konto angelegt, Anmeldung gescheitert: meldet nicht "Registrierung fehlgeschlagen"', async () => {
        replies['POST /api/auth/login'] = tooMany
        open('/register')
        submitRegister()
        expect(await alertText()).toBe(
            'Konto wurde erstellt, die automatische Anmeldung ist aber fehlgeschlagen. Bitte melde dich manuell an.',
        )
    })
})

describe('Session beim Start', () => {
    it('ein spätes 401 vom ersten /me wirft die frische Anmeldung nicht raus', async () => {
        let answerFirstMe!: (response: Response) => void
        const me = replies['GET /api/auth/me']
        replies['GET /api/auth/me'] = () => {
            replies['GET /api/auth/me'] = me
            return new Promise<Response>((resolve) => (answerFirstMe = resolve))
        }

        open('/login')
        submitLogin()
        // RequireAuth renders nothing until the first /me has answered.
        await waitFor(() => expect(window.location.pathname).toBe('/dashboard'))

        await act(async () => answerFirstMe(json(401, {})() as Response))

        expect(screen.queryByText('Dashboard')).not.toBeNull()
    })
})
