import { useHighSec } from '~/platform/auth'
import { useApiClient } from '~/platform/data'
import { createCommerceApi, HighSecCancelledError } from '../api/commerceApi.ts'

export { HighSecCancelledError }

export function useCommerceApi() {
  const client = useApiClient()
  const highSec = useHighSec()
  return createCommerceApi(client, () => highSec.ensureElevated())
}
