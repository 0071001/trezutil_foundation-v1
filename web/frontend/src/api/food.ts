import { http } from '@/api/client'

export type NotOrderable = '' | 'not_approved' | 'paused' | 'closed'

export interface Restaurant {
  store_id: string
  name: string
  description: string
  address: string
  cuisines: string[]
  prep_minutes: number
  min_order_minor: number
  currency: string
  pickup_allowed: boolean
  rating: number
  rating_count: number
  latitude?: number
  longitude?: number
  open: boolean
  state: NotOrderable
  next_opening?: string
  distance_km?: number
}

export interface DishOption { id: string; name: string; price_delta_minor: number; available: boolean }
export interface OptionGroup { id: string; name: string; min: number; max: number; options: DishOption[] }
export interface Dish {
  listing_id: string
  section_id: string
  title: string
  description: string
  image_url: string
  price_minor: number
  currency: string
  sold_out: boolean
  allergens: string[] | null
  option_groups: OptionGroup[]
}
export interface RestaurantMenu {
  restaurant: Restaurant
  hours: { weekday: number; open: number; close: number }[]
  sections: { id: string; name: string }[]
  dishes: Dish[]
}

export const foodApi = {
  /** The position is only sent to search; the server does not keep it. */
  nearby(lat: number, lng: number, options: { radiusKm?: number; openOnly?: boolean } = {}): Promise<{ restaurants: Restaurant[] }> {
    const q = new URLSearchParams({ lat: lat.toFixed(5), lng: lng.toFixed(5), radius_km: String(options.radiusKm ?? 5) })
    if (options.openOnly) q.set('open', '1')
    return http.get<{ restaurants: Restaurant[] }>(`/food/nearby?${q.toString()}`)
  },
  menu(storeId: string): Promise<RestaurantMenu> {
    return http.get<RestaurantMenu>(`/food/restaurants/${encodeURIComponent(storeId)}`)
  },
}
