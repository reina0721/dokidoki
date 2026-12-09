import { create } from 'zustand'

interface DemoUser {
  accountNo: string
  email: string
  role: string[]
  exp: number
}

interface DemoSession {
  user: DemoUser | null
  setUser: (user: DemoUser) => void
  reset: () => void
}

// The upstream sign-in example keeps its simulated identity in this tab alone.
export const useAuthStore = create<DemoSession>((set) => ({
  user: null,
  setUser: (user) => set({ user }),
  reset: () => set({ user: null }),
}))