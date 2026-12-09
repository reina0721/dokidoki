import { useState } from 'react'
import { LogOut } from 'lucide-react'
import { useSession } from '@/lib/session'
import { useLayout } from '@/context/layout-provider'
import {
  Sidebar,
  SidebarContent,
  SidebarFooter,
  SidebarHeader,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarRail,
} from '@/components/ui/sidebar'
import { SignOutDialog } from '@/components/sign-out-dialog'
import { AppTitle } from './app-title'
import { sidebarData } from './data/sidebar-data'
import { NavGroup } from './nav-group'

function AccountMenu() {
  const { data: session } = useSession()
  const [open, setOpen] = useState(false)
  if (!session) return null
  return (
    <SidebarMenu>
      <SidebarMenuItem>
        <SidebarMenuButton
          onClick={() => setOpen(true)}
          tooltip='退出登录'
          aria-label='退出登录'
        >
          <LogOut />
          <span>退出登录</span>
          <span className='text-muted-foreground ms-auto truncate text-xs'>
            UID {session.uid}
          </span>
        </SidebarMenuButton>
        <SignOutDialog open={open} onOpenChange={setOpen} />
      </SidebarMenuItem>
    </SidebarMenu>
  )
}

export function AppSidebar({ demo }: { demo: boolean }) {
  const { variant, collapsible } = useLayout()
  return (
    <Sidebar collapsible={collapsible} variant={variant}>
      <SidebarHeader>
        <AppTitle />
      </SidebarHeader>
      <SidebarContent>
        {sidebarData.navGroups.map((group) => (
          <NavGroup key={group.title} {...group} />
        ))}
      </SidebarContent>
      {!demo && (
        <SidebarFooter>
          <AccountMenu />
        </SidebarFooter>
      )}
      <SidebarRail />
    </Sidebar>
  )
}
