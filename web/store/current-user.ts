import { create } from "zustand"
import { CurrentUser, getCurrentUser } from "@/lib/api/auth"
import { onAuthChange } from "@/lib/auth"

interface CurrentUserState {
  user: CurrentUser | null
  loaded: boolean
  loading: boolean
  load: (force?: boolean) => Promise<CurrentUser | null>
  setUser: (user: CurrentUser | null) => void
  setAccessToken: (accessToken: string | null) => void
  clear: () => void
}

let inflightRequest: Promise<CurrentUser | null> | null = null

export const useCurrentUserStore = create<CurrentUserState>((set, get) => ({
  user: null,
  loaded: false,
  loading: false,

  load: async (force = false) => {
    const state = get()
    if (!force && state.loaded) {
      return state.user
    }
    if (!force && inflightRequest) {
      return inflightRequest
    }
    set({ loading: true })
    const request = getCurrentUser()
      .then((user) => {
        set({ user, loaded: true, loading: false })
        return user
      })
      .catch(() => {
        set({ loaded: true, loading: false })
        return null
      })
      .finally(() => {
        if (inflightRequest === request) {
          inflightRequest = null
        }
      })
    inflightRequest = request
    return request
  },

  setUser: (user) => {
    set({ user, loaded: true, loading: false })
  },

  setAccessToken: (accessToken) => {
    set((state) => ({
      user: state.user ? { ...state.user, accessToken } : state.user,
      loaded: state.loaded || state.user !== null,
    }))
  },

  clear: () => {
    inflightRequest = null
    set({ user: null, loaded: false, loading: false })
  },
}))

onAuthChange(() => {
  useCurrentUserStore.getState().clear()
})
