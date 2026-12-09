import { LayoutDashboard, UsersRound } from 'lucide-react'
import type { NavGroup } from '../types'

export const sidebarData: { navGroups: NavGroup[] } = {
  navGroups: [
    {
      title: '控制台',
      items: [
        { title: '用户列表', url: '/users', icon: UsersRound },
        { title: '设计示例', url: '/design', icon: LayoutDashboard },
      ],
    },
  ],
}
