import { Outlet } from '@tanstack/react-router'
import { getCookie } from '@/lib/cookies'
import { LayoutProvider } from '@/context/layout-provider'
import { SearchProvider } from '@/context/search-provider'
import { SidebarInset, SidebarProvider } from '@/components/ui/sidebar'
import { SkipToMain } from '@/components/skip-to-main'
import { AppSidebar } from './app-sidebar'

export function AuthenticatedLayout({
  children,
  demo = false,
}: {
  children?: React.ReactNode
  demo?: boolean
}) {
  return (
    <SearchProvider>
      <LayoutProvider>
        <SidebarProvider defaultOpen={getCookie('sidebar_state') !== 'false'}>
          <SkipToMain />
          <AppSidebar demo={demo} />
          <SidebarInset className='@container/content min-w-0'>
            {children ?? <Outlet />}
          </SidebarInset>
        </SidebarProvider>
      </LayoutProvider>
    </SearchProvider>
  )
}
