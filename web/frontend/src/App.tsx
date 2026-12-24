import { useRouteSeo } from '@/lib/seo'
import { CourierPage } from '@/delivery/CourierPage'
import { lazy, Suspense, useEffect } from 'react'
import { BrowserRouter, Navigate, Route, Routes, useLocation } from 'react-router'
import { I18nProvider } from '@/lib/i18n'
import { SessionProvider } from '@/lib/session'
import { Login } from '@/auth/Login'
import { Comparison } from '@/commerce/Comparison'
import { Thread, Welcome } from '@/conversation/ConversationScreens'
import { OperationView } from '@/operations/OperationView'
import { OperationsList, OrderView, Overview, Purchases, Suppliers } from '@/pages/Lists'
import { Legal } from '@/pages/Legal'
import { SupplierOnboarding } from '@/pages/SupplierOnboarding'
import { Shell } from '@/shell/Shell'
import { VoiceMode } from '@/voice/VoiceMode'
import { MobileOnly, MissionsRoute, SettingsRoute } from '@/mobile/routes'
import { Profile } from '@/mobile/Profile'
import { Search } from '@/mobile/Search'
import { Notifications } from '@/mobile/Notifications'
import { Confirmation } from '@/mobile/Confirmation'
import { NegotiationsList, NegotiationView } from '@/negotiation/Negotiations'
import { SupplierRequest, SupplierRequests } from '@/supplier/Requests'
import { MyOffers } from '@/supplier/MyOffers'
import { Dashboard } from '@/business/Dashboard'
import { BusinessBookings, BusinessOrders } from '@/business/Sales'
import { BusinessDeliveries } from '@/business/Deliveries'
import { BusinessOffers, BusinessStock } from '@/business/Catalogue'
import { BusinessAnalytics, BusinessCustomers, BusinessFinance } from '@/business/Money'
import { BusinessSettings, BusinessTeam, BusinessUsage } from '@/business/Company'
import { ProcurementCompany, ProcurementHome, ProcurementRegister } from '@/procurement/Home'
import { NewProcurement } from '@/procurement/NewRequest'
import { ProcurementRequest } from '@/procurement/Request'
import { ProcurementMinutes } from '@/procurement/Pv'
import { ProFormaInvitation, ProFormaList } from '@/procurement/Supplier'
import { AutomationsPage } from '@/automation/AutomationsPage'
import { BusinessRestaurant } from '@/business/Restaurant'
import { FoodOrderPage } from '@/food/FoodOrderPage'
import { NearbyPage } from '@/food/NearbyPage'
import { RestaurantPage } from '@/food/RestaurantPage'
import '@/styles/food.css'
import '@/styles/headers.css'
import { sectionOf } from '@/lib/section'
import { trackView } from '@/lib/traffic'
import { FestiveLayer } from '@/festive/Festive'

// Screens most visitors never open are loaded when they are: the administration (its own charts and tables) and the live
// delivery map (its map library) stay out of the first download, which is what a phone on a mobile network waits for.
const AdminApp = lazy(() => import('@/admin/AdminApp').then((m) => ({ default: m.AdminApp })))
const TrackPage = lazy(() => import('@/delivery/TrackPage').then((m) => ({ default: m.TrackPage })))
const Later = ({ children }: { children: React.ReactNode }) => <Suspense fallback={null}>{children}</Suspense>


/** Which picture the page headers show (styles/headers.css). */
function useSectionArt() {
  const { pathname } = useLocation()
  useEffect(() => { document.documentElement.dataset.section = sectionOf(pathname) }, [pathname])
}

/*
 * Trezutil on the web: a conversation first. Every address of the client space is here; the earlier addresses
 * (storefront, seller console, administration) lead home.
 */

/** Reports each screen the visitor opens (see lib/traffic.ts for what is and is not measured). */
function useAudience() {
  const { pathname, search } = useLocation()
  useEffect(() => { trackView(pathname, search) }, [pathname]) // eslint-disable-line react-hooks/exhaustive-deps
}

export function AppRoutes() {
  useRouteSeo()
  useSectionArt()
  useAudience()
  return (
    <Routes>
      <Route path="/login" element={<Login />} />
      <Route path="/suivi/:token" element={<Later><TrackPage /></Later>} />
      <Route path="/voice" element={<VoiceMode />} />
      <Route path="/legal" element={<Legal />} />
      <Route path="/legal/:doc" element={<Legal />} />
      <Route path="/admin/*" element={<Later><AdminApp /></Later>} />
      <Route path="/procurement/:id/pv" element={<ProcurementMinutes />} />
      <Route element={<Shell />}>
        <Route index element={<Welcome />} />
        <Route path="c/:id" element={<Thread />} />
        <Route path="c/:id/compare/:turnId" element={<Comparison />} />
        <Route path="operations" element={<MissionsRoute desktop={<OperationsList />} />} />
        <Route path="operations/:id" element={<OperationView />} />
        <Route path="purchases" element={<Purchases />} />
        <Route path="purchases/:orderId" element={<OrderView />} />
        <Route path="suppliers" element={<Suppliers />} />
        <Route path="supplier" element={<SupplierOnboarding />} />
        <Route path="supplier/requests" element={<SupplierRequests />} />
        <Route path="supplier/requests/:pid" element={<SupplierRequest />} />
        <Route path="supplier/offers" element={<MyOffers />} />
        <Route path="business" element={<Dashboard />} />
        <Route path="business/analytics" element={<BusinessAnalytics />} />
        <Route path="business/orders" element={<BusinessOrders />} />
        <Route path="business/bookings" element={<BusinessBookings />} />
        <Route path="business/deliveries" element={<BusinessDeliveries />} />
        <Route path="courier" element={<CourierPage />} />
        <Route path="automations" element={<AutomationsPage />} />
        <Route path="food" element={<NearbyPage />} />
        <Route path="food/orders/:orderId" element={<FoodOrderPage />} />
        <Route path="food/:storeId" element={<RestaurantPage />} />
        <Route path="business/restaurant" element={<BusinessRestaurant />} />
        <Route path="business/offers" element={<BusinessOffers />} />
        <Route path="business/stock" element={<BusinessStock />} />
        <Route path="business/customers" element={<BusinessCustomers />} />
        <Route path="business/finance" element={<BusinessFinance />} />
        <Route path="business/team" element={<BusinessTeam />} />
        <Route path="procurement" element={<ProcurementHome />} />
        <Route path="procurement/new" element={<NewProcurement />} />
        <Route path="procurement/register" element={<ProcurementRegister />} />
        <Route path="procurement/company" element={<ProcurementCompany />} />
        <Route path="procurement/:id" element={<ProcurementRequest />} />
        <Route path="proforma" element={<ProFormaList />} />
        <Route path="proforma/:id" element={<ProFormaInvitation />} />
        <Route path="business/settings" element={<BusinessSettings />} />
        <Route path="business/usage" element={<BusinessUsage />} />
        <Route path="negotiations" element={<NegotiationsList />} />
        <Route path="negotiations/:id" element={<NegotiationView />} />
        <Route path="overview" element={<Overview />} />
        <Route path="profile" element={<MobileOnly><Profile /></MobileOnly>} />
        <Route path="search" element={<MobileOnly><Search /></MobileOnly>} />
        <Route path="notifications" element={<MobileOnly><Notifications /></MobileOnly>} />
        <Route path="confirmed/:orderId" element={<MobileOnly><Confirmation /></MobileOnly>} />
        <Route path="settings" element={<SettingsRoute />} />
        <Route path="settings/:section" element={<SettingsRoute />} />
        <Route path="*" element={<Navigate to="/" replace />} />
      </Route>
    </Routes>
  )
}

/** The festive decoration is for the public screens: not the administration, not a live tracking page. */
function Festivities() {
  const { pathname } = useLocation()
  return /^\/(admin|suivi)(\/|$)/.test(pathname) ? null : <FestiveLayer />
}

export default function App() {
  return (
    <BrowserRouter>
      <I18nProvider>
        <SessionProvider>
          <AppRoutes />
          <Festivities />
        </SessionProvider>
      </I18nProvider>
    </BrowserRouter>
  )
}
