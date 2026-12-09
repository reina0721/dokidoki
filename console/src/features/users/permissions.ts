export function canReadUsers(permissions: readonly string[]) {
  return permissions.includes('admin.users.read') || permissions.includes('*')
}
