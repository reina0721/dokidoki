import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { Button } from '@dokidoki/design-system'
import { createWebHostPorts } from '@dokidoki/host-ports'
import { AppShellProvider, useAppShell, useAuthIntent } from './index.ts'

afterEach(() => {
  cleanup()
})

function ShellProbe({ onProtectedRun }: { readonly onProtectedRun: () => void }) {
  const { requireAuthThen, session } = useAuthIntent()
  const { selectPalette, setAcrylicEnabled, visualPrefs, effectiveSeedHex } = useAppShell()

  return (
    <div>
      <span data-testid="auth-state">{session.authenticated ? session.displayName : 'guest'}</span>
      <span data-testid="seed-state">{effectiveSeedHex}</span>
      <span data-testid="acrylic-state">{visualPrefs.acrylicEnabled ? 'on' : 'off'}</span>
      <Button onClick={() => requireAuthThen('加入稍后再看', onProtectedRun)}>收藏</Button>
      <Button onClick={() => selectPalette('blue')}>智乃蓝</Button>
      <Button onClick={() => setAcrylicEnabled(false)}>关闭毛玻璃</Button>
    </div>
  )
}

describe('app-shell clean visual state, appearance palette switch, and in-place login continuation', () => {
  it('resumes guest protected action seamlessly after in-place login', async () => {
    const protectedAction = vi.fn()
    const ports = createWebHostPorts()

    render(
      <AppShellProvider ports={ports}>
        <ShellProbe onProtectedRun={protectedAction} />
      </AppShellProvider>,
    )

    fireEvent.click(screen.getByRole('button', { name: '收藏' }))
    expect(protectedAction).not.toHaveBeenCalled()
    expect(screen.getByText(/完成登录后将自动继续「加入稍后再看」/)).toBeTruthy()

    const form = screen.getByTestId('shell-login-form')
    fireEvent.submit(form)

    await waitFor(() => {
      expect(protectedAction).toHaveBeenCalledTimes(1)
    })
    expect(screen.getByTestId('auth-state').textContent).toBe('KiraCreator')
  })

  it('switches to Chino Blue while keeping light canvas pure #ffffff and persists acrylic toggle', () => {
    const ports = createWebHostPorts()
    render(
      <AppShellProvider ports={ports}>
        <ShellProbe onProtectedRun={() => {}} />
      </AppShellProvider>,
    )

    fireEvent.click(screen.getByRole('button', { name: '智乃蓝' }))
    expect(screen.getByTestId('seed-state').textContent).toBe('#4581e1')
    expect(document.documentElement.dataset.seed).toBe('#4581e1')
    expect(document.documentElement.style.getPropertyValue('--dkf-bg')).toBe('#ffffff')

    fireEvent.click(screen.getByRole('button', { name: '关闭毛玻璃' }))
    expect(screen.getByTestId('acrylic-state').textContent).toBe('off')
    expect(document.documentElement.dataset.acrylic).toBe('off')
  })
})
