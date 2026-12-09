import { Link } from '@tanstack/react-router'
import { Button } from '@/components/ui/button'

export function NotFoundError() {
  return (
    <main className='mx-auto grid min-h-svh max-w-sm content-center gap-4 px-6'>
      <h1 className='text-xl font-semibold'>找不到此页面</h1>
      <Button asChild>
        <Link to='/users'>返回用户目录</Link>
      </Button>
    </main>
  )
}
