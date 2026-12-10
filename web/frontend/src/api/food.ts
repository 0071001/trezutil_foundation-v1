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
  published?: boolean
  prep_minutes?: number
  sort?: number
}
export interface Window { weekday: number; open: number; close: number }
export interface OwnedRestaurant extends Omit<Restaurant, 'open' | 'state' | 'next_opening' | 'distance_km'> {
  organization_id: string
  status: 'draft' | 'pending_review' | 'approved' | 'suspended'
  accepting: boolean
  review_note: string
}
export interface Management {
  restaurant: OwnedRestaurant
  hours: Window[]
  closures: string[] | null
  sections: { id: string; name: string; sort?: number }[]
  dishes: Dish[]
}
export interface ProfileInput {
  organization_id: string
  cuisines: string[]
  prep_minutes: number
  min_order_minor: number
  currency: string
  pickup_allowed: boolean
  latitude: number | null
  longitude: number | null
  accepting?: boolean
}
export interface GroupInput { name: string; min: number; max: number; options: { name: string; price_delta_minor: number; available?: boolean }[] }
export interface DishInput { section_id: string; available: boolean; allergens: string[]; prep_minutes?: number; sort?: number; option_groups: GroupInput[] }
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
  manage(storeId: string): Promise<Management> {
    return http.get<Management>(`/food/restaurants/${encodeURIComponent(storeId)}/manage`)
  },
  saveProfile(storeId: string, input: ProfileInput): Promise<OwnedRestaurant> {
    return http.put<OwnedRestaurant>(`/food/restaurants/${encodeURIComponent(storeId)}`, input)
  },
  setHours(storeId: string, windows: Window[]): Promise<unknown> {
    return http.put(`/food/restaurants/${encodeURIComponent(storeId)}/hours`, { windows })
  },
  setClosures(storeId: string, days: string[]): Promise<unknown> {
    return http.put(`/food/restaurants/${encodeURIComponent(storeId)}/closures`, { days })
  },
  setAccepting(storeId: string, accepting: boolean): Promise<unknown> {
    return http.post(`/food/restaurants/${encodeURIComponent(storeId)}/accepting`, { accepting })
  },
  submit(storeId: string): Promise<unknown> {
    return http.post(`/food/restaurants/${encodeURIComponent(storeId)}/submit`, {})
  },
  saveSection(storeId: string, name: string, sort: number, id = ''): Promise<{ id: string }> {
    return http.post<{ id: string }>(`/food/restaurants/${encodeURIComponent(storeId)}/sections`, { id, name, sort })
  },
  deleteSection(storeId: string, id: string): Promise<unknown> {
    return http.del(`/food/restaurants/${encodeURIComponent(storeId)}/sections/${encodeURIComponent(id)}`)
  },
  saveDish(storeId: string, listingId: string, input: DishInput): Promise<unknown> {
    return http.put(`/food/restaurants/${encodeURIComponent(storeId)}/dishes/${encodeURIComponent(listingId)}`, input)
  },
  setDishAvailable(storeId: string, listingId: string, available: boolean): Promise<unknown> {
    return http.post(`/food/restaurants/${encodeURIComponent(storeId)}/dishes/${encodeURIComponent(listingId)}/available`, { available })
  },
  pending(): Promise<{ restaurants: OwnedRestaurant[] }> {
    return http.get<{ restaurants: OwnedRestaurant[] }>('/food/admin/pending')
  },
  decide(storeId: string, decision: 'approve' | 'refuse' | 'suspend', note = ''): Promise<unknown> {
    return http.post(`/food/admin/restaurants/${encodeURIComponent(storeId)}/${decision}`, { note })
  },
  menu(storeId: string): Promise<RestaurantMenu> {
    return http.get<RestaurantMenu>(`/food/restaurants/${encodeURIComponent(storeId)}`)
  },
}
