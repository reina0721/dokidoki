import { Link, useRouter } from '@tanstack/react-router'
import { Button } from '@/components/ui/button'

export function GeneralError() {
  const router = useRouter()
  return (
    <main className='mx-auto grid min-h-svh max-w-sm content-center gap-4 px-6'>
      <h1 className='text-xl font-semibold'>页面加载失败</h1>
      <Button onClick={() => void router.invalidate()}>重试</Button>
      <Button asChild variant='outline'>
        <Link to='/users'>返回用户目录</Link>
      </Button>
    </main>
  )
}
