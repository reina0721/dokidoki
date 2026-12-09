import { z } from 'zod'

const maxUid = '9223372036854775807'

export function isValidUid(value: string) {
  return (
    /^[1-9]\d*$/.test(value) &&
    (value.length < maxUid.length ||
      (value.length === maxUid.length && value <= maxUid))
  )
}

export const usersSearchSchema = z.object({
  uid: z
    .union([z.string(), z.number().int().positive().safe().transform(String)])
    .refine(isValidUid)
    .optional(),
  pendingOnly: z.boolean().optional(),
  sortBy: z.enum(['uid', 'updatedAt']).optional(),
  sortOrder: z.enum(['asc', 'desc']).optional(),
  page: z.number().int().min(1).max(10000).optional(),
  pageSize: z.number().int().min(1).max(100).optional(),
})

export type UsersSearch = z.output<typeof usersSearchSchema>
