import { Link, useSearch } from '@tanstack/react-router'
import { LayoutGrid } from 'lucide-react'
import {
  Card,
  CardContent,
  CardDescription,
  CardFooter,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import { UserAuthForm } from './components/user-auth-form'

export function SignIn() {
  const { redirect } = useSearch({ from: '/(auth)/sign-in' })
  return (
    <main className='mx-auto grid min-h-svh w-full max-w-md content-center gap-5 p-6'>
      <div className='flex items-center gap-2 text-sm font-medium'>
        <span className='bg-primary text-primary-foreground grid size-8 place-items-center rounded-lg'>
          <LayoutGrid className='size-4' />
        </span>
        DokiDoki 参考控制台
      </div>
      <Card>
        <CardHeader>
          <CardTitle className='text-xl'>
            <h1>登录控制台</h1>
          </CardTitle>
          <CardDescription>
            使用 DokiDoki 账号查看你有权访问的管理数据。
          </CardDescription>
        </CardHeader>
        <CardContent>
          <UserAuthForm redirectTo={redirect} />
        </CardContent>
        <CardFooter>
          <Link
            to='/design'
            className='text-muted-foreground hover:text-foreground text-sm underline underline-offset-4'
          >
            查看公开设计样板
          </Link>
        </CardFooter>
      </Card>
    </main>
  )
}
