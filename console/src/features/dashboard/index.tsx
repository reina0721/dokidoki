import {
  Activity,
  ArrowUpRight,
  CreditCard,
  DollarSign,
  Users,
} from 'lucide-react'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { Header } from '@/components/layout/header'
import { Main } from '@/components/layout/main'
import { ThemeSwitch } from '@/components/theme-switch'
import { AnalyticsChart } from './components/analytics-chart'
import { Overview } from './components/overview'
import { RecentSales } from './components/recent-sales'

const metrics = [
  {
    label: '总收入',
    value: '$45,231.89',
    change: '较上月 +20.1%',
    icon: DollarSign,
  },
  { label: '订阅数', value: '2,350', change: '较上月 +180.1%', icon: Users },
  {
    label: '成交笔数',
    value: '12,234',
    change: '较上月 +19%',
    icon: CreditCard,
  },
  {
    label: '在线人数',
    value: '573',
    change: '过去一小时 +201',
    icon: Activity,
  },
]

export function Dashboard() {
  return (
    <>
      <Header>
        <span className='text-sm'>设计示例</span>
        <div className='ms-auto'>
          <ThemeSwitch />
        </div>
      </Header>
      <Main>
        <div className='mb-4 flex flex-wrap items-center gap-3'>
          <h1 className='text-2xl font-bold tracking-tight'>工作台</h1>
          <Badge variant='secondary'>示例数据</Badge>
          <Button asChild variant='outline' size='sm' className='ms-auto'>
            <a href='/examples/'>
              浏览完整原版面板 <ArrowUpRight aria-hidden />
            </a>
          </Button>
        </div>
        <Tabs defaultValue='overview' className='space-y-2'>
          <TabsList aria-label='工作台视图'>
            <TabsTrigger value='overview'>概览</TabsTrigger>
            <TabsTrigger value='analytics'>访问分析</TabsTrigger>
          </TabsList>
          <TabsContent value='overview' className='space-y-4'>
            <div className='grid gap-4 sm:grid-cols-2 lg:grid-cols-4'>
              {metrics.map(({ label, value, change, icon: Icon }) => (
                <Card key={label}>
                  <CardHeader className='flex flex-row items-center justify-between space-y-0 pb-2'>
                    <CardTitle className='text-sm font-medium'>
                      {label}
                    </CardTitle>
                    <Icon className='text-muted-foreground size-4' />
                  </CardHeader>
                  <CardContent>
                    <div className='text-2xl font-bold'>{value}</div>
                    <p className='text-muted-foreground text-xs'>{change}</p>
                  </CardContent>
                </Card>
              ))}
            </div>
            <div className='grid gap-4 lg:grid-cols-7'>
              <Card className='min-w-0 lg:col-span-4'>
                <CardHeader>
                  <CardTitle>月度收入</CardTitle>
                </CardHeader>
                <CardContent className='px-2 sm:px-6'>
                  <Overview />
                </CardContent>
              </Card>
              <Card className='min-w-0 lg:col-span-3'>
                <CardHeader>
                  <CardTitle>最近成交</CardTitle>
                </CardHeader>
                <CardContent>
                  <RecentSales />
                </CardContent>
              </Card>
            </div>
          </TabsContent>
          <TabsContent value='analytics'>
            <Card className='min-w-0'>
              <CardHeader>
                <CardTitle>访问趋势</CardTitle>
                <CardDescription>本周点击量与独立访客数</CardDescription>
              </CardHeader>
              <CardContent>
                <AnalyticsChart />
              </CardContent>
            </Card>
          </TabsContent>
        </Tabs>
      </Main>
    </>
  )
}
