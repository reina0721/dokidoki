import { useId, useState, type FormEvent, type ReactNode } from 'react'
import {
  type ColumnDef,
  type ColumnFiltersState,
  flexRender,
  functionalUpdate,
  getCoreRowModel,
  useReactTable,
} from '@tanstack/react-table'
import { SearchIcon } from 'lucide-react'
import type { components } from '@/lib/contract.gen'
import { cn } from '@/lib/utils'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { DataTableColumnHeader } from '@/components/data-table/column-header'
import { DataTablePagination } from '@/components/data-table/pagination'
import { DataTableToolbar } from '@/components/data-table/toolbar'
import { getUsersPageBounds } from './pagination'
import { isValidUid, type UsersSearch } from './search'

export type UserProfile = components['schemas']['ProfilesProfileData']

const formatDate = new Intl.DateTimeFormat('zh-CN', {
  dateStyle: 'medium',
  timeStyle: 'short',
})

function UpdatedTime({ value }: { value?: string }) {
  if (!value || !Number.isFinite(Date.parse(value))) return <>—</>
  return <time dateTime={value}>{formatDate.format(new Date(value))}</time>
}

const sorts = [
  { value: 'uid:asc', label: 'UID 从小到大', sortBy: 'uid', sortOrder: 'asc' },
  {
    value: 'uid:desc',
    label: 'UID 从大到小',
    sortBy: 'uid',
    sortOrder: 'desc',
  },
  {
    value: 'updatedAt:desc',
    label: '最近更新优先',
    sortBy: 'updatedAt',
    sortOrder: 'desc',
  },
  {
    value: 'updatedAt:asc',
    label: '最早更新优先',
    sortBy: 'updatedAt',
    sortOrder: 'asc',
  },
] as const

function UidFilter({
  uid,
  onSearch,
}: {
  uid: string
  onSearch: (uid?: string) => void
}) {
  const [draft, setDraft] = useState({ source: uid, value: uid, error: false })
  const errorId = useId()
  if (draft.source !== uid) setDraft({ source: uid, value: uid, error: false })

  function submit(event: FormEvent) {
    event.preventDefault()
    const input = draft.value.trim()
    if (input && !isValidUid(input)) {
      setDraft({ ...draft, error: true })
      return
    }
    onSearch(input || undefined)
  }

  return (
    <form onSubmit={submit} className='max-w-full space-y-1'>
      <div className='flex gap-2'>
        <Input
          aria-label='用户 UID'
          aria-invalid={draft.error}
          aria-describedby={draft.error ? errorId : undefined}
          placeholder='输入用户 UID'
          inputMode='numeric'
          value={draft.value}
          onChange={(event) =>
            setDraft({ source: uid, value: event.target.value, error: false })
          }
          className='w-full sm:w-44'
        />
        <Button type='submit' variant='outline'>
          <SearchIcon />
          查询
        </Button>
      </div>
      {draft.error && (
        <p id={errorId} role='alert' className='text-destructive text-sm'>
          请输入有效的正整数 UID。
        </p>
      )}
    </form>
  )
}

function MobileSort({
  search,
  onChange,
}: Pick<UsersTableProps, 'search' | 'onChange'>) {
  return (
    <div className='flex items-center gap-2 md:hidden'>
      <Label htmlFor='users-sort'>排序</Label>
      <Select
        value={`${search.sortBy ?? 'uid'}:${search.sortOrder ?? 'asc'}`}
        onValueChange={(selected) => {
          const sort = sorts.find(({ value }) => value === selected)
          if (sort)
            onChange({
              sortBy: sort.sortBy,
              sortOrder: sort.sortOrder,
              page: 1,
            })
        }}
      >
        <SelectTrigger id='users-sort' aria-label='排序'>
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          {sorts.map((sort) => (
            <SelectItem key={sort.value} value={sort.value}>
              {sort.label}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
    </div>
  )
}
const columns: ColumnDef<UserProfile>[] = [
  {
    accessorKey: 'username',
    header: '用户',
    enableSorting: false,
    enableHiding: false,
    meta: { className: 'ps-4', tdClassName: 'py-3 whitespace-normal' },
    cell: ({ row: { original: user } }) => (
      <>
        <div className='font-medium break-all'>
          {user.nickname || user.username}
        </div>
        {user.nickname && (
          <div className='text-muted-foreground text-xs break-all'>
            @{user.username}
          </div>
        )}
        <div className='text-muted-foreground mt-1 text-xs tabular-nums sm:hidden'>
          UID {user.uid}
        </div>
        <div className='text-muted-foreground mt-1 text-xs md:hidden'>
          更新于 <UpdatedTime value={user.updatedAt} />
        </div>
      </>
    ),
  },
  {
    accessorKey: 'uid',
    header: ({ column }) => (
      <DataTableColumnHeader column={column} title='UID' locale='zh-CN' />
    ),
    meta: {
      className: 'hidden sm:table-cell',
      tdClassName: 'font-mono text-xs',
    },
  },
  {
    accessorKey: 'pendingReview',
    header: '资料审核',
    enableSorting: false,
    cell: ({ row }) => (
      <Badge variant={row.original.pendingReview ? 'secondary' : 'outline'}>
        {row.original.pendingReview ? '待审核' : '无待审资料'}
      </Badge>
    ),
  },
  {
    accessorKey: 'updatedAt',
    header: ({ column }) => (
      <DataTableColumnHeader column={column} title='最近更新' locale='zh-CN' />
    ),
    meta: {
      className: 'hidden md:table-cell',
      tdClassName: 'text-muted-foreground',
    },
    cell: ({ row }) => <UpdatedTime value={row.original.updatedAt} />,
  },
]

type UsersTableProps = {
  users: UserProfile[]
  meta?: components['schemas']['PageMeta']
  status?: ReactNode
  search: UsersSearch
  onChange: (search: Partial<UsersSearch>) => void
}

export function UsersTable({
  users,
  meta,
  search,
  onChange,
  status,
}: UsersTableProps) {
  const page = search.page ?? 1
  const pageSize = search.pageSize ?? 20
  const pagination = { pageIndex: page - 1, pageSize }
  const sorting = [
    { id: search.sortBy ?? 'uid', desc: search.sortOrder === 'desc' },
  ]
  const columnFilters: ColumnFiltersState = []
  if (search.uid) columnFilters.push({ id: 'uid', value: search.uid })
  if (search.pendingOnly)
    columnFilters.push({ id: 'pendingReview', value: ['pending'] })
  const { pageCount, hasNextPage, limited } = getUsersPageBounds(
    page,
    pageSize,
    meta
  )
  // eslint-disable-next-line react-hooks/incompatible-library -- TanStack Table exposes live column and pagination methods.
  const table = useReactTable({
    data: users,
    columns,
    getCoreRowModel: getCoreRowModel(),
    getRowId: (user) => user.accountId,
    manualPagination: true,
    manualSorting: true,
    manualFiltering: true,
    pageCount,
    state: { pagination, sorting, columnFilters },
    enableMultiSort: false,
    enableSortingRemoval: false,
    onSortingChange: (updater) => {
      const [sort] = functionalUpdate(updater, sorting)
      if (sort?.id === 'uid' || sort?.id === 'updatedAt') {
        onChange({
          page: 1,
          sortBy: sort.id,
          sortOrder: sort.desc ? 'desc' : 'asc',
        })
      }
    },
    onColumnFiltersChange: (updater) => {
      const next = functionalUpdate(updater, columnFilters)
      const uid = next.find((filter) => filter.id === 'uid')?.value
      const review = next.find((filter) => filter.id === 'pendingReview')?.value
      onChange({
        page: 1,
        uid: typeof uid === 'string' ? uid : undefined,
        pendingOnly: Array.isArray(review) && review.includes('pending'),
      })
    },
    onPaginationChange: (updater) => {
      const next = functionalUpdate(updater, pagination)
      onChange({
        page: next.pageSize === pageSize ? next.pageIndex + 1 : 1,
        pageSize: next.pageSize,
      })
    },
  })
  const pageSizes = [...new Set([10, 20, 30, 40, 50, 100, pageSize])].sort(
    (a, b) => a - b
  )
  return (
    <div className='flex min-w-0 flex-1 flex-col gap-4'>
      <DataTableToolbar
        table={table}
        locale='zh-CN'
        columnLabels={{
          uid: 'UID',
          pendingReview: '资料审核',
          updatedAt: '最近更新',
        }}
        searchControl={
          <UidFilter
            uid={search.uid ?? ''}
            onSearch={(uid) => onChange({ uid, page: 1 })}
          />
        }
        filters={[
          {
            columnId: 'pendingReview',
            title: '审核筛选',
            options: [{ label: '仅待审资料', value: 'pending' }],
          },
        ]}
        actions={<MobileSort search={search} onChange={onChange} />}
      />
      <div className='overflow-hidden rounded-md border'>
        <Table aria-label='用户资料'>
          <TableHeader>
            {table.getHeaderGroups().map((group) => (
              <TableRow key={group.id} className='group/row'>
                {group.headers.map((header) => (
                  <TableHead
                    key={header.id}
                    colSpan={header.colSpan}
                    className={header.column.columnDef.meta?.className}
                  >
                    {flexRender(
                      header.column.columnDef.header,
                      header.getContext()
                    )}
                  </TableHead>
                ))}
              </TableRow>
            ))}
          </TableHeader>
          <TableBody>
            {status ? (
              <TableRow>
                <TableCell
                  colSpan={table.getVisibleLeafColumns().length}
                  className='h-24 whitespace-normal'
                >
                  {status}
                </TableCell>
              </TableRow>
            ) : table.getRowModel().rows.length ? (
              table.getRowModel().rows.map((row) => (
                <TableRow key={row.id} className='group/row'>
                  {row.getVisibleCells().map((cell) => (
                    <TableCell
                      key={cell.id}
                      className={cn(
                        cell.column.columnDef.meta?.className,
                        cell.column.columnDef.meta?.tdClassName
                      )}
                    >
                      {flexRender(
                        cell.column.columnDef.cell,
                        cell.getContext()
                      )}
                    </TableCell>
                  ))}
                </TableRow>
              ))
            ) : (
              <TableRow>
                <TableCell
                  colSpan={columns.length}
                  className='h-24 text-center'
                >
                  <span role='status'>没有符合条件的用户</span>
                </TableCell>
              </TableRow>
            )}
          </TableBody>
        </Table>
      </div>
      {meta?.total !== undefined && (
        <p className='text-muted-foreground px-2 text-sm'>
          共 {meta.total} 位用户
        </p>
      )}
      <DataTablePagination
        table={table}
        locale='zh-CN'
        hasNextPage={hasNextPage}
        pageSizes={pageSizes}
      />
      {limited && (
        <p className='text-muted-foreground text-sm'>
          最多可浏览前 10,000 条记录。请输入 UID 缩小范围。
        </p>
      )}
    </div>
  )
}
