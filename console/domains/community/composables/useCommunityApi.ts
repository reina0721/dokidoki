import { useApiClient } from '~/platform/data'
import {
  createCommunityApi,
  localDateTimeInputToMs,
  msToLocalDateTimeInput,
  parseCsvPositiveInts,
  parseCsvStrings,
} from '../api/communityApi.ts'

export function useCommunityApi() {
  return createCommunityApi(useApiClient())
}

export {
  localDateTimeInputToMs,
  msToLocalDateTimeInput,
  parseCsvPositiveInts,
  parseCsvStrings,
}
