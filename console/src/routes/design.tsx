import { createFileRoute } from '@tanstack/react-router'
import { AuthenticatedLayout } from '@/components/layout/authenticated-layout'
import { Dashboard } from '@/features/dashboard'

export const Route = createFileRoute('/design')({
  component: () => (
    <AuthenticatedLayout demo>
      <Dashboard />
    </AuthenticatedLayout>
  ),
})
