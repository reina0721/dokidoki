import { type FormEvent, useEffect, useRef, useState } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { useRouter } from '@tanstack/react-router'
import { Loader2 } from 'lucide-react'
import { apiData, ApiError, requestErrorMessage } from '@/lib/api'
import type { components } from '@/lib/contract.gen'
import {
  announceSessionChange,
  loginTarget,
  sessionOptions,
} from '@/lib/session'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'

type Schema = components['schemas']
type Factor = 'totp' | 'email' | null

export function UserAuthForm({ redirectTo }: { redirectTo?: string }) {
  const router = useRouter()
  const client = useQueryClient()
  const [identifier, setIdentifier] = useState('')
  const [password, setPassword] = useState('')
  const [factor, setFactor] = useState<Factor>(null)
  const [proof, setProof] = useState('')
  const [email, setEmail] = useState('')
  const [notice, setNotice] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const currentRequest = useRef<AbortController | null>(null)
  useEffect(() => () => currentRequest.current?.abort(), [])

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (currentRequest.current) return
    const request = new AbortController()
    currentRequest.current = request
    setBusy(true)
    setError('')
    setNotice('')
    const payload: Schema['AccountsLoginRequest'] = {
      identifier: identifier.trim(),
      password,
    }
    if (factor === 'totp') payload.totpCode = proof.trim()
    if (factor === 'email') payload.verificationCode = proof.trim()
    try {
      await apiData<Schema['AccountsAuthSessionData']>('/api/v1/auth/login', {
        method: 'POST',
        signal: request.signal,
        body: JSON.stringify(payload),
      })
      setPassword('')
      setProof('')
      client.clear()
      announceSessionChange()
      const session = await client.fetchQuery(sessionOptions)
      if (request.signal.aborted) return
      if (!session) {
        setError('登录已返回，但未找到会话。请确认浏览器允许本站 Cookie。')
        return
      }
      await router.navigate({ href: loginTarget(redirectTo), replace: true })
    } catch (cause) {
      if (request.signal.aborted) return
      if (
        cause instanceof ApiError &&
        ['accounts.totp_required', 'accounts.email_code_required'].includes(
          cause.code ?? ''
        )
      ) {
        setFactor(cause.code === 'accounts.totp_required' ? 'totp' : 'email')
        setEmail(identifier.includes('@') ? identifier.trim() : '')
        setProof('')
        setNotice(cause.message)
      } else {
        setError(requestErrorMessage(cause))
      }
    } finally {
      currentRequest.current = null
      if (!request.signal.aborted) setBusy(false)
    }
  }

  async function sendCode() {
    if (currentRequest.current) return
    const request = new AbortController()
    currentRequest.current = request
    setBusy(true)
    setError('')
    setNotice('')
    try {
      const payload: Schema['VerificationSendEmailCodeRequest'] = {
        email: email.trim(),
        purpose: 'login',
      }
      await apiData('/api/v1/verification/email-codes', {
        method: 'POST',
        signal: request.signal,
        body: JSON.stringify(payload),
      })
      setNotice('验证码已发送，请查收绑定邮箱。')
    } catch (cause) {
      if (request.signal.aborted) return
      setError(requestErrorMessage(cause))
    } finally {
      currentRequest.current = null
      if (!request.signal.aborted) setBusy(false)
    }
  }

  return (
    <form onSubmit={submit} className='grid gap-4'>
      <fieldset disabled={busy} className='grid gap-4'>
        <div className='grid gap-2'>
          <Label htmlFor='identifier'>邮箱、用户名或 UID</Label>
          <Input
            id='identifier'
            autoComplete='username'
            required
            value={identifier}
            onChange={(e) => {
              setIdentifier(e.target.value)
              setFactor(null)
              setProof('')
              setNotice('')
              setError('')
            }}
          />
        </div>
        <div className='grid gap-2'>
          <Label htmlFor='password'>密码</Label>
          <Input
            id='password'
            type='password'
            autoComplete='current-password'
            required
            value={password}
            onChange={(e) => setPassword(e.target.value)}
          />
        </div>
        {factor === 'email' && (
          <div className='grid gap-2'>
            <Label htmlFor='email'>绑定邮箱</Label>
            <div className='flex gap-2'>
              <Input
                id='email'
                type='email'
                value={email}
                onChange={(e) => setEmail(e.target.value)}
                autoComplete='email'
              />
              <Button
                type='button'
                variant='outline'
                disabled={!email.trim()}
                onClick={sendCode}
              >
                发送验证码
              </Button>
            </div>
          </div>
        )}
        {factor && (
          <div className='grid gap-2'>
            <Label htmlFor='proof'>
              {factor === 'totp' ? '身份验证器验证码或恢复码' : '邮箱验证码'}
            </Label>
            <Input
              id='proof'
              autoComplete='one-time-code'
              required
              value={proof}
              onChange={(e) => setProof(e.target.value)}
              inputMode={factor === 'email' ? 'numeric' : 'text'}
              pattern={factor === 'email' ? '[0-9]{6}' : undefined}
            />
          </div>
        )}
        {notice && (
          <p role='status' className='text-muted-foreground text-sm'>
            {notice}
          </p>
        )}
        {error && (
          <p role='alert' className='text-destructive text-sm'>
            {error}
          </p>
        )}
        <Button type='submit' disabled={busy}>
          {busy && <Loader2 aria-hidden className='animate-spin' />}
          登录
        </Button>
      </fieldset>
    </form>
  )
}
