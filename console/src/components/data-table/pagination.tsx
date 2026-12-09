import {
  ChevronLeftIcon,
  ChevronRightIcon,
  DoubleArrowLeftIcon,
  DoubleArrowRightIcon,
} from '@radix-ui/react-icons'
import { type Table } from '@tanstack/react-table'
import { cn, getPageNumbers } from '@/lib/utils'
import { Button } from '@/components/ui/button'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'

type DataTablePaginationProps<TData> = {
  table: Table<TData>
  className?: string
  locale?: 'en' | 'zh-CN'
  hasNextPage?: boolean
  pageSizes?: number[]
}

export function DataTablePagination<TData>({
  table,
  className,
  locale = 'en',
  hasNextPage = table.getCanNextPage(),
  pageSizes = [10, 20, 30, 40, 50],
}: DataTablePaginationProps<TData>) {
  const currentPage = table.getState().pagination.pageIndex + 1
  const totalPages = table.getPageCount()
  const knownCount = totalPages >= 0
  const pageNumbers = knownCount ? getPageNumbers(currentPage, totalPages) : []
  const zh = locale === 'zh-CN'
  const label = zh ? '每页条数' : 'Rows per page'
  const current = zh ? `第 ${currentPage} 页` : `Page ${currentPage}`
  const pageLabel = knownCount
    ? current + (zh ? ` / 共 ${totalPages} 页` : ` of ${totalPages}`)
    : current

  return (
    <div
      className={cn(
        'flex items-center justify-between overflow-clip px-2',
        '@max-2xl/content:flex-col-reverse @max-2xl/content:gap-4',
        className
      )}
      style={{ overflowClipMargin: 1 }}
    >
      <div className='flex w-full items-center justify-between'>
        <div className='flex w-[100px] items-center justify-center text-sm font-medium @2xl/content:hidden'>
          {pageLabel}
        </div>
        <div className='flex items-center gap-2 @max-2xl/content:flex-row-reverse'>
          <Select
            value={`${table.getState().pagination.pageSize}`}
            onValueChange={(value) => {
              table.setPageSize(Number(value))
            }}
          >
            <SelectTrigger aria-label={label} className='h-8 w-[70px]'>
              <SelectValue placeholder={table.getState().pagination.pageSize} />
            </SelectTrigger>
            <SelectContent side='top'>
              {pageSizes.map((pageSize) => (
                <SelectItem key={pageSize} value={`${pageSize}`}>
                  {pageSize}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
          <p className='hidden text-sm font-medium sm:block'>{label}</p>
        </div>
      </div>

      <div className='flex items-center sm:space-x-6 lg:space-x-8'>
        <div className='flex w-[100px] items-center justify-center text-sm font-medium @max-3xl/content:hidden'>
          {pageLabel}
        </div>
        <div className='flex items-center space-x-2'>
          <Button
            variant='outline'
            className='size-8 p-0 @max-md/content:hidden'
            onClick={() => table.setPageIndex(0)}
            disabled={!table.getCanPreviousPage()}
          >
            <span className='sr-only'>{zh ? '首页' : 'Go to first page'}</span>
            <DoubleArrowLeftIcon className='h-4 w-4' />
          </Button>
          <Button
            variant='outline'
            className='size-8 p-0'
            onClick={() => table.previousPage()}
            disabled={!table.getCanPreviousPage()}
          >
            <span className='sr-only'>
              {zh ? '上一页' : 'Go to previous page'}
            </span>
            <ChevronLeftIcon className='h-4 w-4' />
          </Button>

          {/* Page number buttons */}
          {pageNumbers.map((pageNumber, index) => (
            <div key={`${pageNumber}-${index}`} className='flex items-center'>
              {pageNumber === '...' ? (
                <span className='text-muted-foreground px-1 text-sm'>...</span>
              ) : (
                <Button
                  variant={currentPage === pageNumber ? 'default' : 'outline'}
                  aria-current={currentPage === pageNumber ? 'page' : undefined}
                  aria-label={
                    zh ? `前往第 ${pageNumber} 页` : `Go to page ${pageNumber}`
                  }
                  className='h-8 min-w-8 px-2'
                  onClick={() => table.setPageIndex((pageNumber as number) - 1)}
                >
                  {pageNumber}
                </Button>
              )}
            </div>
          ))}

          <Button
            variant='outline'
            className='size-8 p-0'
            onClick={() => table.nextPage()}
            disabled={!hasNextPage}
          >
            <span className='sr-only'>{zh ? '下一页' : 'Go to next page'}</span>
            <ChevronRightIcon className='h-4 w-4' />
          </Button>
          {knownCount && (
            <Button
              variant='outline'
              className='size-8 p-0 @max-md/content:hidden'
              onClick={() => table.setPageIndex(table.getPageCount() - 1)}
              disabled={!hasNextPage}
            >
              <span className='sr-only'>
                {zh ? '最后可浏览页' : 'Go to last page'}
              </span>
              <DoubleArrowRightIcon className='h-4 w-4' />
            </Button>
          )}
        </div>
      </div>
    </div>
  )
}
