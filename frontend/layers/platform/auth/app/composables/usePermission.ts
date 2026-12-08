import type { PermissionRequirement } from '@dokidoki/contracts'
import { computed } from 'vue'
import { useAuth } from './useAuth.ts'

export function usePermission() {
  const { permissions } = useAuth()

  const permSet = computed(() => new Set(permissions.value?.permissions ?? []))
  const roleSet = computed(() => new Set(permissions.value?.roles ?? []))

  function isSuperAdmin(): boolean {
    return roleSet.value.has('super_admin') || roleSet.value.has('admin') || permSet.value.has('*')
  }

  function has(code: string): boolean {
    if (!code) return true
    if (isSuperAdmin()) return true
    if (permSet.value.has(code)) return true
    const prefix = code.split(':')[0]
    if (prefix && permSet.value.has(`${prefix}:*`)) return true
    return false
  }

  function can(req?: PermissionRequirement): boolean {
    if (!req) return true
    if (isSuperAdmin()) return true
    if (req.allOf && req.allOf.length > 0 && !req.allOf.every(code => has(code))) {
      return false
    }
    if (req.anyOf && req.anyOf.length > 0 && !req.anyOf.some(code => has(code))) {
      return false
    }
    return true
  }

  return {
    permissions: permSet,
    roles: roleSet,
    isSuperAdmin,
    has,
    can,
  }
}
