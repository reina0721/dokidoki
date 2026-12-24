import { act, cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { Button, THEME_PREF_WEB_STORAGE_FULL_KEY } from '@dokidoki/design-system'
import { createWebHostPorts, createWebNavigationPort } from '@dokidoki/host-ports'
import { AppShellProvider, CommunityAppShell, useAppShell, useAuthIntent } from './index.ts'

afterEach(() => {
  cleanup()
  localStorage.clear()
  delete document.documentElement.dataset.wallpaper
})

function ShellProbe({
  onProtectedRun,
  onFeedbackResult,
}: {
  readonly onProtectedRun: () => void
  readonly onFeedbackResult?: (tag: string) => void
}) {
  const { requireAuthThen, session } = useAuthIntent()
  const {
    selectPalette,
    setAcrylicEnabled,
    toggleDarkMode,
    isDark,
    visualPrefs,
    effectiveSeedHex,
    showAlert,
    confirm,
  } = useAppShell()

  return (
    <div>
      <span data-testid="auth-state">{session.authenticated ? session.displayName : 'guest'}</span>
      <span data-testid="seed-state">{effectiveSeedHex}</span>
      <span data-testid="theme-state">{isDark ? 'dark' : 'light'}</span>
      <span data-testid="acrylic-state">{visualPrefs.acrylicEnabled ? 'on' : 'off'}</span>
      <Button onClick={() => requireAuthThen('加入稍后再看', onProtectedRun)}>收藏</Button>
      <Button onClick={() => selectPalette('blue')}>智乃蓝</Button>
      <Button onClick={() => void toggleDarkMode({ x: 320, y: 48 })}>切换昼夜</Button>
      <Button onClick={() => setAcrylicEnabled(false)}>关闭毛玻璃</Button>
      <Button
        testId="probe-show-alert-soft"
        onClick={() =>
          void showAlert({ severity: 'success', title: '投稿发布成功', description: '轻回执提示' }).then(() =>
            onFeedbackResult?.('alert-soft-done'),
          )
        }
      >
        全局轻回执
      </Button>
      <Button
        testId="probe-show-alert"
        onClick={() =>
          void showAlert({
            severity: 'info',
            dismissible: false,
            title: 'DokiDoki 提示您',
            description: '全局阻断提醒',
          }).then(() => onFeedbackResult?.('alert-done'))
        }
      >
        全局提示窗
      </Button>
      <Button
        testId="probe-confirm"
        onClick={() =>
          void confirm({ title: '清空记录？', description: '将移除全部本地检索历史' }).then(ok =>
            onFeedbackResult?.(ok ? 'confirm-yes' : 'confirm-no'),
          )
        }
      >
        全局确认窗
      </Button>
    </div>
  )
}

describe('app-shell clean visual state, searchable settings workbench, shortcuts, and account menu safety', () => {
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

  it('switches to Chino Blue via dual-theme stylesheet without inline style pollution and round-trips dark/light cleanly', async () => {
    const ports = createWebHostPorts()
    render(
      <AppShellProvider ports={ports}>
        <ShellProbe onProtectedRun={() => {}} />
      </AppShellProvider>,
    )

    fireEvent.click(screen.getByRole('button', { name: '智乃蓝' }))
    expect(screen.getByTestId('seed-state').textContent).toBe('#4581e1')
    expect(document.documentElement.dataset.seed).toBe('#4581e1')
    expect(document.documentElement.style.getPropertyValue('--dkf-bg')).toBe('')
    const paletteSheet = document.head.querySelector('style[data-dkf-palette="true"]')
    expect(paletteSheet?.textContent).toContain('--dkf-bg: #ffffff;')
    expect(paletteSheet?.textContent).toContain('--dkf-accent: #4581e1;')

    fireEvent.click(screen.getByRole('button', { name: '切换昼夜' }))
    await waitFor(() => {
      expect(screen.getByTestId('theme-state').textContent).toBe('dark')
      expect(document.documentElement.dataset.theme).toBe('dark')
    })

    fireEvent.click(screen.getByRole('button', { name: '切换昼夜' }))
    await waitFor(() => {
      expect(screen.getByTestId('theme-state').textContent).toBe('light')
      expect(document.documentElement.dataset.theme).toBe('light')
    })

    fireEvent.click(screen.getByRole('button', { name: '关闭毛玻璃' }))
    expect(screen.getByTestId('acrylic-state').textContent).toBe('off')
    expect(document.documentElement.dataset.acrylic).toBe('off')
  })

  it('supports global `/` search focus, `?` shortcut guide, searchable Settings Workbench, opt-in wallpaper reset, and non-destructive account menu trigger', async () => {
    const ports = createWebHostPorts()
    render(
      <AppShellProvider ports={ports} initialSession={{ authenticated: true, displayName: 'MioHoshino' }}>
        <CommunityAppShell>
          <div>Stage Body</div>
        </CommunityAppShell>
      </AppShellProvider>,
    )

    // 1. Clicking account capsule opens menu WITHOUT signing the user out immediately
    const accountBtn = screen.getByTestId('shell-account-btn')
    expect(accountBtn.textContent).toContain('MioHoshino')
    fireEvent.click(accountBtn)
    expect(screen.getByTestId('shell-account-btn').textContent).toContain('MioHoshino')

    // 2. Pressing `/` outside editable fields focuses TopBar Autocomplete search input & triggers pulse
    fireEvent.keyDown(window, { key: '/' })
    expect(document.activeElement).toBe(screen.getByTestId('shell-search-input'))
    expect(screen.getByTestId('shell-search-wrap').getAttribute('data-shortcut-pulse')).toBe('odd')

    // Blur search input, then press `?` to open Settings Workbench directly on Shortcuts tab
    ;(document.activeElement as HTMLElement | null)?.blur()
    fireEvent.keyDown(window, { key: '?' })
    await waitFor(() => {
      expect(screen.getByTestId('settings-shortcuts-panel')).toBeTruthy()
    })

    // 3. Search filter inside Settings Workbench finds Appearance wallpaper controls across tabs
    const settingsSearch = screen.getByTestId('settings-search-input')
    fireEvent.change(settingsSearch, { target: { value: '樱风晨雾' } })
    expect(screen.getByTestId('settings-wallpaper-group')).toBeTruthy()

    // Opt into Sakura Morning Mist wallpaper, then reset back to pure canvas
    fireEvent.click(screen.getByTestId('settings-wallpaper-group-sakura-breeze'))
    expect(document.documentElement.dataset.wallpaper).toBe('sakura-breeze')

    fireEvent.click(screen.getByTestId('wallpaper-reset-btn'))
    expect(document.documentElement.dataset.wallpaper).toBeUndefined()
  })

  it('exposes risk-tiered global showAlert (soft-dismiss vs blocking swing) and confirm queues via useAppShell', async () => {
    const events: string[] = []
    const ports = createWebHostPorts()

    render(
      <AppShellProvider ports={ports}>
        <ShellProbe onProtectedRun={() => {}} onFeedbackResult={tag => events.push(tag)} />
      </AppShellProvider>,
    )

    // L1 success notice: clear non-grayscale backdrop + soft-dismissible
    fireEvent.click(screen.getByTestId('probe-show-alert-soft'))
    const softAlert = screen.getByTestId('shell-alert-modal')
    expect(softAlert.getAttribute('data-dismissible')).toBe('true')
    expect(screen.getByTestId('shell-alert-modal-backdrop').className).toContain('dkf-overlay-backdrop')
    fireEvent.click(screen.getByTestId('shell-alert-modal-ack'))
    await waitFor(() => {
      expect(events).toEqual(['alert-soft-done'])
    })

    // L2 explicit dismissible: false notice: grayscale veil + pendulum swing on outside press
    fireEvent.click(screen.getByTestId('probe-show-alert'))
    const alertModal = screen.getByTestId('shell-alert-modal')
    expect(alertModal.getAttribute('data-dismissible')).toBe('false')
    fireEvent.pointerDown(screen.getByTestId('shell-alert-modal-backdrop'), { button: 0 })
    expect(alertModal.getAttribute('data-swing-count')).toBe('1')
    fireEvent.click(screen.getByTestId('shell-alert-modal-ack'))
    await waitFor(() => {
      expect(events).toEqual(['alert-soft-done', 'alert-done'])
    })

    fireEvent.click(screen.getByTestId('probe-confirm'))
    const confirmModal = screen.getByTestId('shell-confirm-dialog')
    fireEvent.pointerDown(screen.getByTestId('shell-confirm-dialog-backdrop'), { button: 0 })
    expect(confirmModal.getAttribute('data-swing-count')).toBe('1')
    fireEvent.click(screen.getByTestId('shell-confirm-dialog-confirm'))
    await waitFor(() => {
      expect(events).toEqual(['alert-soft-done', 'alert-done', 'confirm-yes'])
    })
  })

  it('lazy-mounts split-pane SettingsCenterModal, synchronizes cross-tab storage preferences, and wires BrandLogo through renderLink', async () => {
    const navigated: string[] = []
    const ports = createWebHostPorts()

    render(
      <AppShellProvider
        ports={ports}
        renderLink={({ href, children, className, onClick, ...rest }) => (
          <a
            {...rest}
            href={href}
            className={className}
            data-router-link="true"
            onClick={e => {
              e.preventDefault()
              navigated.push(href)
              onClick?.(e)
            }}
          >
            {children}
          </a>
        )}
      >
        <CommunityAppShell>
          <div>Stage Body</div>
        </CommunityAppShell>
      </AppShellProvider>,
    )

    // 1. SettingsCenterModal is lazy and not mounted until first opened
    expect(screen.queryByTestId('appearance-modal')).toBeNull()
    fireEvent.click(screen.getByTestId('open-appearance-btn'))
    await waitFor(() => {
      expect(screen.getByTestId('settings-content-scroll-viewport')).toBeTruthy()
    })
    expect(screen.getByTestId('settings-tabbar')).toBeTruthy()
    expect(screen.getByTestId('settings-search-input')).toBeTruthy()

    // 2. Cross-tab storage event updates theme & seed live
    const remotePrefs = JSON.stringify({
      themeType: 'dark',
      paletteId: 'blue',
      customSeedHex: '#4581e1',
      acrylicEnabled: true,
      coloredDock: false,
      reducedMotion: false,
      wallpaperId: 'none',
    })
    window.dispatchEvent(
      new StorageEvent('storage', {
        key: THEME_PREF_WEB_STORAGE_FULL_KEY,
        newValue: remotePrefs,
      }),
    )
    await waitFor(() => {
      expect(document.documentElement.dataset.theme).toBe('dark')
      expect(document.documentElement.dataset.seed).toBe('#4581e1')
    })

    // 3. BrandLogo routes through renderLink SPA bridge
    const logoLink = document.querySelector<HTMLAnchorElement>('.dkf-shell-brand[data-router-link="true"]')
    expect(logoLink).not.toBeNull()
    fireEvent.click(logoLink!)
    expect(navigated).toEqual(['/'])
  })

  it('mounts persistent TopRouteProgressBar, non-blocking offline/reconnected & version-skew strip, and cross-route background task tray', async () => {
    const basePorts = createWebHostPorts()
    const ports = {
      ...basePorts,
      navigation: createWebNavigationPort({ onReload: () => {} }),
    }

    function ResilienceProbe() {
      const {
        networkStatus,
        setSimulatedOffline,
        upsertBackgroundTask,
        clearCompletedBackgroundTasks,
      } = useAppShell()

      return (
        <div>
          <span data-testid="probe-net-status">{networkStatus}</span>
          <Button testId="probe-offline-on" onClick={() => setSimulatedOffline(true)}>
            离线
          </Button>
          <Button testId="probe-offline-off" onClick={() => setSimulatedOffline(false)}>
            恢复
          </Button>
          <Button
            testId="probe-add-task"
            onClick={() =>
              upsertBackgroundTask({
                id: 'up-1',
                title: '星轨剪辑.mp4',
                progress: 64,
                status: 'running',
              })
            }
          >
            新增任务
          </Button>
          <Button
            testId="probe-complete-task"
            onClick={() =>
              upsertBackgroundTask({
                id: 'up-1',
                title: '星轨剪辑.mp4',
                progress: 100,
                status: 'completed',
              })
            }
          >
            完成任务
          </Button>
          <Button testId="probe-clear-tasks" onClick={clearCompletedBackgroundTasks}>
            清空已完成
          </Button>
        </div>
      )
    }

    const { rerender } = render(
      <AppShellProvider ports={ports} routeLoading={true}>
        <CommunityAppShell>
          <ResilienceProbe />
        </CommunityAppShell>
      </AppShellProvider>,
    )

    // 1. Persistent TopRouteProgressBar reflects external routeLoading after 120ms spin-delay
    const progressBar = screen.getByTestId('shell-route-progress')
    await waitFor(() => {
      expect(progressBar.getAttribute('data-active')).toBe('true')
    })

    rerender(
      <AppShellProvider ports={ports} routeLoading={false}>
        <CommunityAppShell>
          <ResilienceProbe />
        </CommunityAppShell>
      </AppShellProvider>,
    )
    await waitFor(() => {
      expect(screen.getByTestId('shell-route-progress').getAttribute('data-active')).toBe('false')
    })

    // 2. Offline -> Reconnected connectivity banner unfolds below TopBar without blocking
    expect(screen.getByTestId('shell-connectivity-region').getAttribute('data-open')).toBe('false')
    fireEvent.click(screen.getByTestId('probe-offline-on'))
    expect(screen.getByTestId('probe-net-status').textContent).toBe('offline')
    expect(screen.getByTestId('shell-connectivity-region').getAttribute('data-open')).toBe('true')
    expect(screen.getByTestId('shell-connectivity-banner').getAttribute('data-banner-kind')).toBe('offline')

    fireEvent.click(screen.getByTestId('probe-offline-off'))
    expect(screen.getByTestId('probe-net-status').textContent).toBe('reconnected')
    expect(screen.getByTestId('shell-connectivity-banner').getAttribute('data-banner-kind')).toBe('reconnected')

    // 3. Background task pill mounts in TopBar and opens Popover tray
    expect(screen.queryByTestId('shell-bg-tasks-trigger')).toBeNull()
    fireEvent.click(screen.getByTestId('probe-add-task'))
    const taskTrigger = screen.getByTestId('shell-bg-tasks-trigger')
    expect(taskTrigger).toBeTruthy()
    fireEvent.click(taskTrigger)
    await waitFor(() => {
      expect(screen.getByTestId('shell-bg-tasks-popover')).toBeTruthy()
    })
    expect(screen.getByText('星轨剪辑.mp4')).toBeTruthy()

    fireEvent.click(screen.getByTestId('probe-complete-task'))
    fireEvent.click(screen.getByTestId('probe-clear-tasks'))
    await waitFor(() => {
      expect(screen.queryByTestId('shell-bg-tasks-trigger')).toBeNull()
    })

    // 4. Exhausted vite:preloadError switches banner to version-skew recovery CTA
    const preloadEvt = new Event('vite:preloadError', { cancelable: true })
    act(() => {
      // Trip the 30s reload cooldown once via NavigationPort -> next preloadError surfaces manual reload banner
      ports.navigation.clearVersionSkewReloadGuard()
      ports.navigation.attemptVersionSkewReload()
      window.dispatchEvent(preloadEvt)
    })
    await waitFor(() => {
      expect(screen.getByTestId('shell-connectivity-banner').getAttribute('data-banner-kind')).toBe('version-skew')
    })
    ports.navigation.clearVersionSkewReloadGuard()
  })
})
