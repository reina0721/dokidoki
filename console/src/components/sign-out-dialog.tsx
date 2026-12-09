import { useState } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { useLocation, useNavigate } from '@tanstack/react-router'
import { apiData, ApiError, requestErrorMessage } from '@/lib/api'
import { announceSessionChange } from '@/lib/session'
import { ConfirmDialog } from '@/components/confirm-dialog'

interface SignOutDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
}

export function SignOutDialog({ open, onOpenChange }: SignOutDialogProps) {
  const navigate = useNavigate()
  const location = useLocation()
  const client = useQueryClient()
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')

  async function signOut() {
    if (busy) return
    setBusy(true)
    setError('')
    try {
      await apiData<void>('/api/v1/auth/logout', { method: 'POST' })
    } catch (cause) {
      if (!(cause instanceof ApiError && cause.status === 401)) {
        setError(requestErrorMessage(cause))
        setBusy(false)
        return
      }
    }
    client.clear()
    announceSessionChange()
    onOpenChange(false)
    await navigate({
      to: '/sign-in',
      search: { redirect: location.href },
      replace: true,
    })
  }

  return (
    <ConfirmDialog
      open={open}
      onOpenChange={(next) => {
        if (!busy) {
          setError('')
          onOpenChange(next)
        }
      }}
      title='退出登录'
      desc='退出当前 DokiDoki 会话？'
      confirmText='退出登录'
      cancelBtnText='取消'
      isLoading={busy}
      destructive
      handleConfirm={signOut}
      className='sm:max-w-sm'
    >
      {error && (
        <p role='alert' className='text-destructive text-sm'>
          {error}
        </p>
      )}
    </ConfirmDialog>
  )
}
