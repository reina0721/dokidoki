import { Avatar, AvatarFallback } from '@/components/ui/avatar'

const sales = [
  {
    name: 'Olivia Martin',
    initials: 'OM',
    email: 'olivia@example.com',
    amount: '$1,999.00',
  },
  {
    name: 'Jackson Lee',
    initials: 'JL',
    email: 'jackson@example.com',
    amount: '$39.00',
  },
  {
    name: 'Isabella Nguyen',
    initials: 'IN',
    email: 'isabella@example.com',
    amount: '$299.00',
  },
  {
    name: 'William Kim',
    initials: 'WK',
    email: 'william@example.com',
    amount: '$99.00',
  },
  {
    name: 'Sofia Davis',
    initials: 'SD',
    email: 'sofia@example.com',
    amount: '$39.00',
  },
]

export function RecentSales() {
  return (
    <ul className='space-y-6'>
      {sales.map(({ name, initials, email, amount }) => (
        <li key={email} className='flex items-center gap-3'>
          <Avatar className='size-9'>
            <AvatarFallback>{initials}</AvatarFallback>
          </Avatar>
          <div className='min-w-0 flex-1'>
            <p className='truncate text-sm font-medium'>{name}</p>
            <p className='text-muted-foreground truncate text-xs'>{email}</p>
          </div>
          <span className='text-sm font-medium tabular-nums'>+{amount}</span>
        </li>
      ))}
    </ul>
  )
}
